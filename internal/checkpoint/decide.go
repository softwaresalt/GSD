package checkpoint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
)

// supportedSchemaVersion is the only schema_version this implementation understands.
const supportedSchemaVersion = 1

var (
	agentValues         = map[string]bool{"ship": true, "stage": true}
	harnessStatuses     = map[string]bool{"active": true, "resolved": true}
	harnessTopLevelKeys = map[string]bool{
		"schema_version": true, "agent": true, "session_id": true, "phase": true, "status": true,
		"created_at": true, "updated_at": true, "context": true, "progress": true, "resume_hint": true,
	}
	progressKeys = map[string]bool{"tasks_completed": true, "tasks_remaining": true, "files_modified": true, "decisions": true}

	historicalOptionalKeys = map[string]bool{
		"agent": true, "session_id": true, "phase": true, "created_at": true, "updated_at": true,
		"context": true, "progress": true, "resume_hint": true,
	}
)

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func malformed(format string, a ...any) Outcome {
	return Outcome{Class: ClassQuarantined, Token: TokenRecordMalformed, Blocking: true, Reason: fmt.Sprintf(format, a...)}
}

// ClassifyBytes parses raw bytes, treating an unparseable or duplicate-key
// document as CHECKPOINT_RECORD_MALFORMED, then applies the single decision
// procedure. It never panics.
func ClassifyBytes(data []byte, origin Origin) Outcome {
	res := ops.ParseBoundedJSON(data, "", ops.BoundedLimits{})
	if q := res.Quarantine; q != nil {
		return malformed("unparseable document (%s): %s", q.Reason, q.Detail)
	}
	if key, dup := firstDuplicateKey(data); dup {
		return malformed("duplicate key %q", key)
	}
	return ValidateCheckpointPayload(res.Value, origin)
}

// ValidateCheckpointPayload is THE single decision procedure over a decoded
// payload. It is TOTAL: every input returns an Outcome (never a panic, never an
// unclassified result), and the outcome is data, not an exception.
func ValidateCheckpointPayload(payload any, origin Origin) (out Outcome) {
	defer func() {
		if r := recover(); r != nil {
			out = malformed("internal classification failure: %v", r)
		}
	}()
	switch origin {
	case OriginHarness:
		return validateHarness(payload)
	case OriginHistorical:
		return validateHistorical(payload)
	default:
		return malformed("unknown origin %q", string(origin))
	}
}

// schemaVersion reports (version, present, ok). ok is false when the field is
// present but not an integer number.
func schemaVersion(obj map[string]any) (int, bool, bool) {
	v, present := obj["schema_version"]
	if !present {
		return 0, false, true
	}
	switch n := v.(type) {
	case json.Number:
		i, err := n.Int64()
		if err != nil || i < math.MinInt32 || i > math.MaxInt32 {
			return 0, true, false
		}
		return int(i), true, true
	case float64:
		if n != math.Trunc(n) || math.Abs(n) > math.MaxInt32 {
			return 0, true, false
		}
		return int(n), true, true
	case int:
		return n, true, true
	case int64:
		return int(n), true, true
	}
	return 0, true, false
}

func optString(obj map[string]any, key string) (string, bool, bool) {
	v, present := obj[key]
	if !present {
		return "", false, true
	}
	s, ok := v.(string)
	return s, true, ok
}

func optObject(obj map[string]any, key string) (map[string]any, bool) {
	v, present := obj[key]
	if !present {
		return nil, true
	}
	m, ok := v.(map[string]any)
	return m, ok
}

// hintState reports whether resume_hint is present, usable, and well-typed.
func hintState(obj map[string]any) (present, usable, typed bool) {
	h, present, typed := optString(obj, "resume_hint")
	return present, typed && strings.TrimSpace(h) != "", typed
}

func validateHistorical(payload any) Outcome {
	root, ok := payload.(map[string]any)
	if !ok {
		return malformed("root is not a JSON object")
	}
	// A JSON null in an optional field is absent, not a wrong type (policy).
	obj := make(map[string]any, len(root))
	for k, v := range root {
		if v == nil && historicalOptionalKeys[k] {
			continue
		}
		obj[k] = v
	}
	status, present, typed := optString(obj, "status")
	switch {
	case !present:
		return malformed("missing status")
	case !typed:
		return malformed("status has the wrong type")
	case !terminalStatuses[status] && !nonTerminalStatuses[status]:
		return malformed("unrecognized status %q", status)
	}
	terminal := terminalStatuses[status]

	ver, verPresent, verOK := schemaVersion(obj)
	if !verOK {
		return malformed("schema_version has the wrong type")
	}
	if verPresent && ver != supportedSchemaVersion {
		return malformed("schema_version %d is not understood (only %d)", ver, supportedSchemaVersion)
	}
	if !verPresent && !terminal {
		return malformed("non-terminal record without schema_version")
	}
	for _, k := range []string{"agent", "session_id", "phase", "created_at", "updated_at"} {
		if _, _, ok := optString(obj, k); !ok {
			return malformed("%s has the wrong type", k)
		}
	}
	for _, k := range []string{"context", "progress"} {
		if _, ok := optObject(obj, k); !ok {
			return malformed("%s has the wrong type", k)
		}
	}
	_, usable, hintTyped := hintState(obj)
	if !hintTyped {
		return malformed("resume_hint has the wrong type")
	}
	switch {
	case usable && verPresent:
		return Outcome{Class: ClassValid}
	case usable:
		return Outcome{Class: ClassLegacyNoSchemaVersion, Reason: "terminal record predates schema_version"}
	case terminal:
		return Outcome{Class: ClassLegacyNoSchemaVersion, Token: TokenLegacyHintlessResolved,
			Reason: fmt.Sprintf("terminal record (%s) carries no usable resume_hint", status)}
	default:
		return Outcome{Class: ClassQuarantined, Token: TokenActiveHintless, Blocking: true,
			Reason: fmt.Sprintf("non-terminal record (%s) has a missing, empty, or whitespace-only resume_hint", status)}
	}
}

func validateHarness(payload any) Outcome {
	obj, ok := payload.(map[string]any)
	if !ok {
		return malformed("payload is not a JSON object")
	}
	for _, k := range sortedKeys(obj) {
		if !harnessTopLevelKeys[k] {
			return malformed("unknown top-level key %q (closed V1 namespace; nest domain data under context)", k)
		}
	}
	ver, present, verOK := schemaVersion(obj)
	if !present || !verOK || ver != supportedSchemaVersion {
		return malformed("schema_version must be %d", supportedSchemaVersion)
	}
	agent, _, agentOK := optString(obj, "agent")
	if !agentOK || !agentValues[agent] {
		return malformed("agent must be ship or stage")
	}
	for _, k := range []string{"session_id", "phase"} {
		s, _, ok := optString(obj, k)
		if !ok || strings.TrimSpace(s) == "" {
			return malformed("%s must be a non-empty string", k)
		}
	}
	for _, k := range []string{"created_at", "updated_at"} {
		if _, _, ok := optString(obj, k); !ok {
			return malformed("%s has the wrong type", k)
		}
	}
	if st, present, typed := optString(obj, "status"); present && (!typed || !harnessStatuses[st]) {
		return malformed("status must be active or resolved at create")
	}
	if _, ok := optObject(obj, "context"); !ok {
		return malformed("context must be an object")
	}
	prog, ok := optObject(obj, "progress")
	if !ok {
		return malformed("progress must be an object")
	}
	for _, k := range sortedKeys(prog) {
		if !progressKeys[k] {
			return malformed("unknown progress key %q", k)
		}
	}
	present, usable, typed := hintState(obj)
	switch {
	case !present:
		return Outcome{Class: ClassQuarantined, Token: TokenResumeHintMissing, Blocking: true, Reason: "resume_hint is missing"}
	case !typed:
		return malformed("resume_hint has the wrong type")
	case !usable:
		return Outcome{Class: ClassQuarantined, Token: TokenResumeHintEmpty, Blocking: true, Reason: "resume_hint is empty or whitespace-only"}
	}
	return Outcome{Class: ClassValid}
}

// firstDuplicateKey reports the first object key that repeats within one object.
func firstDuplicateKey(data []byte) (string, bool) {
	type frame struct {
		obj       bool
		keys      map[string]bool
		expectKey bool
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var stack []frame
	for {
		tok, err := dec.Token()
		if err != nil {
			return "", false
		}
		if d, isDelim := tok.(json.Delim); isDelim {
			switch d {
			case '{', '[':
				if n := len(stack); n > 0 && stack[n-1].obj {
					stack[n-1].expectKey = true // the container is that key's value
				}
				stack = append(stack, frame{obj: d == '{', keys: map[string]bool{}, expectKey: d == '{'})
			default:
				if len(stack) > 0 {
					stack = stack[:len(stack)-1]
				}
			}
			continue
		}
		if n := len(stack); n > 0 && stack[n-1].obj {
			top := &stack[n-1]
			if top.expectKey {
				key, _ := tok.(string)
				if top.keys[key] {
					return key, true
				}
				top.keys[key] = true
				top.expectKey = false
			} else {
				top.expectKey = true
			}
		}
	}
}
