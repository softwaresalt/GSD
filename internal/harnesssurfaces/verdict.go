package harnesssurfaces

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sync"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/schemas"
)

// Bounds for the Ship-side consumer of a captured `harness resolve --json` run.
const (
	MaxVerdictInputBytes = 1 << 20
	maxVerdictDepth      = 32
)

// Accepted is a captured resolver run that is a validated, consistent document.
type Accepted struct {
	State      ResolutionState
	ReasonCode string
	ExitCode   int
}

// NotObserved is the literal resolver-not-observed outcome. SubCode is a
// diagnostic only; nothing may branch on it.
type NotObserved struct {
	SubCode string
}

// Verdict is the outcome of AcceptResolution: exactly one of Accepted or
// NotObserved is non-nil.
type Verdict struct {
	Accepted    *Accepted
	NotObserved *NotObserved
}

func notObserved(sub string) Verdict { return Verdict{NotObserved: &NotObserved{SubCode: sub}} }

var (
	verdictSchemaOnce sync.Once
	verdictSchema     map[string]any
	verdictSchemaErr  error
)

func loadVerdictSchema() (map[string]any, error) {
	verdictSchemaOnce.Do(func() {
		verdictSchemaErr = json.Unmarshal(schemas.HarnessResolution100, &verdictSchema)
	})
	return verdictSchema, verdictSchemaErr
}

// AcceptResolution accepts a captured resolver run only when stdout is exactly
// one UTF-8 JSON document followed by at most one LF, the document is valid
// against the harness-resolution 1.0.0 schema, shipment, state, reason,
// exit_code and processStatus agree, and stderr is empty. It is total: every
// other input yields NotObserved.
func AcceptResolution(requestedShipment string, processStatus int, stdout, stderr []byte) (v Verdict) {
	defer func() {
		if recover() != nil {
			v = notObserved("internal-panic")
		}
	}()
	if len(stdout) > MaxVerdictInputBytes || len(stderr) > MaxVerdictInputBytes {
		return notObserved("input-too-large")
	}
	if len(stderr) != 0 {
		return notObserved("stderr-not-empty")
	}
	if len(stdout) == 0 {
		return notObserved("stdout-empty")
	}
	if !utf8.Valid(stdout) {
		return notObserved("stdout-not-utf8")
	}
	if stdout[0] != '{' {
		return notObserved("leading-output")
	}
	if !depthWithinBound(stdout) {
		return notObserved("nesting-too-deep")
	}
	dec := json.NewDecoder(bytes.NewReader(stdout))
	dec.UseNumber()
	value, err := decodeStrictValue(dec, 0)
	if err != nil {
		return notObserved("malformed-json")
	}
	rest := stdout[dec.InputOffset():]
	if len(rest) != 0 && !bytes.Equal(rest, []byte("\n")) {
		return notObserved("trailing-output")
	}
	doc, ok := value.(map[string]any)
	if !ok {
		return notObserved("not-an-object")
	}
	exitTok, ok := doc["exit_code"].(json.Number)
	if !ok || !isIntegerToken(exitTok.String()) {
		return notObserved("exit-code-not-integer-token")
	}
	schema, err := loadVerdictSchema()
	if err != nil {
		return notObserved("schema-unavailable")
	}
	numeric, err := numbersToFloat(doc)
	if err != nil {
		return notObserved("number-out-of-range")
	}
	if errs := jsonschema.Validate(schema, numeric); len(errs) != 0 {
		return notObserved("schema-invalid")
	}
	exit, err := exitTok.Int64()
	if err != nil {
		return notObserved("exit-code-out-of-range")
	}
	// A syntactically invalid requested ID yields SHIPMENT_ID_INVALID with a null shipment_id.
	var expectShipment any = requestedShipment
	if !shipmentIDRe.MatchString(requestedShipment) {
		expectShipment = nil
	}
	if doc["shipment_id"] != expectShipment {
		return notObserved("shipment-mismatch")
	}
	state, _ := doc["state"].(string)
	reason, _ := doc["reason_code"].(string)
	spec, ok := ReasonSpecFor(reason)
	if !ok || string(spec.State) != state {
		return notObserved("state-reason-mismatch")
	}
	want, ok := StateExit[ResolutionState(state)]
	if !ok || int64(want) != exit || int64(spec.ExitCode) != exit {
		return notObserved("exit-code-mismatch")
	}
	if int64(processStatus) != exit {
		return notObserved("process-status-mismatch")
	}
	return Verdict{Accepted: &Accepted{State: ResolutionState(state), ReasonCode: reason, ExitCode: int(exit)}}
}

// FormatVerdictLine renders the single line printed by `gsd harness verdict`.
func FormatVerdictLine(v Verdict) string {
	if v.Accepted != nil {
		return fmt.Sprintf("accepted %s %s %d", v.Accepted.State, v.Accepted.ReasonCode, v.Accepted.ExitCode)
	}
	sub := "unknown"
	if v.NotObserved != nil {
		sub = v.NotObserved.SubCode
	}
	return "resolver-not-observed " + sub
}

// ReadBoundedFile reads at most MaxVerdictInputBytes+1 bytes so that callers
// can detect oversized input without loading it.
func ReadBoundedFile(r io.Reader) ([]byte, error) {
	data, err := io.ReadAll(io.LimitReader(r, MaxVerdictInputBytes+1))
	if err != nil {
		return nil, err
	}
	return data, nil
}

func isIntegerToken(s string) bool {
	if s == "" {
		return false
	}
	i := 0
	if s[0] == '-' {
		i = 1
	}
	if i >= len(s) {
		return false
	}
	for ; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// depthWithinBound scans raw bytes (string-aware) before any decoding.
func depthWithinBound(data []byte) bool {
	depth := 0
	inString, escaped := false, false
	for _, c := range data {
		if inString {
			switch {
			case escaped:
				escaped = false
			case c == '\\':
				escaped = true
			case c == '"':
				inString = false
			}
			continue
		}
		switch c {
		case '"':
			inString = true
		case '{', '[':
			depth++
			if depth > maxVerdictDepth {
				return false
			}
		case '}', ']':
			depth--
		}
	}
	return true
}

var errDuplicateKey = errors.New("duplicate object key")

// decodeStrictValue builds a value from the token stream, rejecting duplicate keys.
func decodeStrictValue(dec *json.Decoder, depth int) (any, error) {
	if depth > maxVerdictDepth {
		return nil, errors.New("too deep")
	}
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		switch t {
		case '{':
			obj := map[string]any{}
			for dec.More() {
				keyTok, err := dec.Token()
				if err != nil {
					return nil, err
				}
				key, ok := keyTok.(string)
				if !ok {
					return nil, errors.New("non-string key")
				}
				if _, dup := obj[key]; dup {
					return nil, errDuplicateKey
				}
				val, err := decodeStrictValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				obj[key] = val
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return obj, nil
		case '[':
			arr := []any{}
			for dec.More() {
				val, err := decodeStrictValue(dec, depth+1)
				if err != nil {
					return nil, err
				}
				arr = append(arr, val)
			}
			if _, err := dec.Token(); err != nil {
				return nil, err
			}
			return arr, nil
		}
		return nil, errors.New("unexpected delimiter")
	default:
		return tok, nil
	}
}

func numbersToFloat(v any) (any, error) {
	switch t := v.(type) {
	case json.Number:
		f, err := t.Float64()
		if err != nil {
			return nil, err
		}
		return f, nil
	case map[string]any:
		for k, x := range t {
			c, err := numbersToFloat(x)
			if err != nil {
				return nil, err
			}
			t[k] = c
		}
		return t, nil
	case []any:
		for i, x := range t {
			c, err := numbersToFloat(x)
			if err != nil {
				return nil, err
			}
			t[i] = c
		}
		return t, nil
	}
	return v, nil
}
