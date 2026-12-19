package safefs

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
	"unicode/utf8"
)

// QuarantineReason classifies why untrusted input was not accepted.
type QuarantineReason string

// Quarantine reasons.
const (
	QuarantineEmpty     QuarantineReason = "empty"
	QuarantineTruncated QuarantineReason = "truncated"
	QuarantineMalformed QuarantineReason = "malformed"
	QuarantineOversized QuarantineReason = "oversized"
	QuarantineTooDeep   QuarantineReason = "too_deep"
	QuarantineReadError QuarantineReason = "read_error"
)

// BoundedLimits bounds untrusted JSON input.
type BoundedLimits struct {
	MaxBytes int64
	MaxDepth int
}

// QuarantineRecord is the typed classification returned instead of an
// exception for malformed or partially written input. Raw preserves the bytes
// read (up to MaxBytes) so nothing is silently dropped.
type QuarantineRecord struct {
	Reason  QuarantineReason
	Path    string
	ByteLen int64
	Detail  string
	Raw     []byte
}

// ReadResult holds either a decoded Value or a Quarantine record.
type ReadResult struct {
	Value      any
	Quarantine *QuarantineRecord
}

// Default bounds applied when a limit is zero or negative: a bounded reader is
// never unbounded.
const (
	DefaultMaxBytes int64 = 10 << 20
	DefaultMaxDepth       = 128
)

func (l BoundedLimits) effective() BoundedLimits {
	if l.MaxBytes <= 0 {
		l.MaxBytes = DefaultMaxBytes
	}
	if l.MaxDepth <= 0 {
		l.MaxDepth = DefaultMaxDepth
	}
	return l
}

var closeBoundedJSONFile = func(f *os.File) error {
	return f.Close()
}

// ReadBoundedJSONAndVerifyClosed reads bounded JSON from path and returns any close failure on the underlying file handle.
func ReadBoundedJSONAndVerifyClosed(path string, limits BoundedLimits) (ReadResult, error) {
	return readBoundedJSON(path, limits)
}

// ReadBoundedJSON reads path with explicit bounds and never panics or returns an
// error: every failure is a QuarantineRecord. Oversized files are not fully read.
func ReadBoundedJSON(path string, limits BoundedLimits) ReadResult {
	res, _ := readBoundedJSON(path, limits)
	return res
}

func readBoundedJSON(path string, limits BoundedLimits) (res ReadResult, closeErr error) {
	limits = limits.effective()
	if st, err := os.Stat(path); err == nil && !st.Mode().IsRegular() {
		return quarantine(QuarantineReadError, path, 0, "path is not a regular file", nil), nil
	}
	f, err := os.Open(path)
	if err != nil {
		return quarantine(QuarantineReadError, path, 0, err.Error(), nil), nil
	}
	defer func() {
		if cerr := closeBoundedJSONFile(f); cerr != nil {
			closeErr = cerr
		}
	}()
	st, err := f.Stat()
	if err != nil {
		return quarantine(QuarantineReadError, path, 0, err.Error(), nil), nil
	}
	if st.IsDir() {
		return quarantine(QuarantineReadError, path, 0, "path is a directory", nil), nil
	}
	if limits.MaxBytes > 0 && st.Size() > limits.MaxBytes {
		head, _ := io.ReadAll(io.LimitReader(f, limits.MaxBytes))
		return quarantine(QuarantineOversized, path, st.Size(),
			fmt.Sprintf("size %d exceeds max %d", st.Size(), limits.MaxBytes), head), nil
	}
	lookahead := limits.MaxBytes
	if lookahead < math.MaxInt64 {
		lookahead++
	}
	data, err := io.ReadAll(io.LimitReader(f, lookahead))
	if err != nil {
		return quarantine(QuarantineReadError, path, st.Size(), err.Error(), data), nil
	}
	return ParseBoundedJSON(data, path, limits), nil
}

// ParseBoundedJSON classifies and decodes data. It never panics.
func ParseBoundedJSON(data []byte, path string, limits BoundedLimits) (res ReadResult) {
	limits = limits.effective()
	defer func() {
		if r := recover(); r != nil {
			res = quarantine(QuarantineMalformed, path, int64(len(data)), fmt.Sprintf("decoder panic: %v", r), data)
		}
	}()
	n := int64(len(data))
	if limits.MaxBytes > 0 && n > limits.MaxBytes {
		return quarantine(QuarantineOversized, path, n, fmt.Sprintf("size %d exceeds max %d", n, limits.MaxBytes), data[:limits.MaxBytes])
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return quarantine(QuarantineEmpty, path, n, "no content", data)
	}
	if limits.MaxDepth > 0 {
		if d := exceedsDepth(data, limits.MaxDepth); d {
			return quarantine(QuarantineTooDeep, path, n, fmt.Sprintf("nesting depth exceeds max %d", limits.MaxDepth), data)
		}
	}
	if !utf8.Valid(data) {
		return quarantine(QuarantineMalformed, path, n, "invalid UTF-8 in input", data)
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return quarantine(classifyDecodeErr(err), path, n, err.Error(), data)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		detail := "trailing data after top-level value"
		if err != nil {
			detail += ": " + err.Error()
		}
		return quarantine(QuarantineMalformed, path, n, detail, data)
	}
	if detail := scanSurrogates(data); detail != "" {
		return quarantine(QuarantineMalformed, path, n, detail, data)
	}
	if key, dup, err := findDuplicateKey(data); dup || err != nil {
		detail := fmt.Sprintf("duplicate object key %q", key)
		if err != nil {
			detail = "duplicate-key scan failed: " + err.Error()
		}
		return quarantine(QuarantineMalformed, path, n, detail, data)
	}
	return ReadResult{Value: v}
}

func classifyDecodeErr(err error) QuarantineReason {
	if errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, io.EOF) || strings.Contains(err.Error(), "unexpected end of JSON input") {
		return QuarantineTruncated
	}
	return QuarantineMalformed
}

// exceedsDepth scans bytes iteratively (string-aware) and reports whether the
// nesting depth ever exceeds max. It never recurses.
func exceedsDepth(data []byte, max int) bool {
	depth := 0
	inStr, esc := false, false
	for _, b := range data {
		if inStr {
			switch {
			case esc:
				esc = false
			case b == '\\':
				esc = true
			case b == '"':
				inStr = false
			}
			continue
		}
		switch b {
		case '"':
			inStr = true
		case '{', '[':
			depth++
			if depth > max {
				return true
			}
		case '}', ']':
			if depth > 0 {
				depth--
			}
		}
	}
	return false
}

func quarantine(reason QuarantineReason, path string, n int64, detail string, raw []byte) ReadResult {
	return ReadResult{Quarantine: &QuarantineRecord{
		Reason: reason, Path: path, ByteLen: n, Detail: detail, Raw: append([]byte(nil), raw...),
	}}
}

// scanSurrogates returns a non-empty detail when a JSON string contains an
// unpaired UTF-16 surrogate escape. It is string-aware so "\\uD800" (an
// escaped backslash followed by text) is not misread. Input is already known
// to be syntactically valid JSON.
func scanSurrogates(data []byte) string {
	const msg = "unpaired UTF-16 surrogate escape in JSON string"
	hex4 := func(i int) (rune, bool) {
		if i+6 > len(data) || data[i] != '\\' || data[i+1] != 'u' {
			return 0, false
		}
		var r rune
		for _, b := range data[i+2 : i+6] {
			switch {
			case b >= '0' && b <= '9':
				r = r<<4 | rune(b-'0')
			case b >= 'a' && b <= 'f':
				r = r<<4 | rune(b-'a'+10)
			case b >= 'A' && b <= 'F':
				r = r<<4 | rune(b-'A'+10)
			default:
				return 0, false
			}
		}
		return r, true
	}
	inStr := false
	for i := 0; i < len(data); i++ {
		b := data[i]
		if !inStr {
			if b == '"' {
				inStr = true
			}
			continue
		}
		switch b {
		case '"':
			inStr = false
		case '\\':
			if r, ok := hex4(i); ok {
				switch {
				case r >= 0xD800 && r <= 0xDBFF:
					lo, ok2 := hex4(i + 6)
					if !ok2 || lo < 0xDC00 || lo > 0xDFFF {
						return msg
					}
					i += 11
				case r >= 0xDC00 && r <= 0xDFFF:
					return msg
				default:
					i += 5
				}
			} else {
				i++
			}
		}
	}
	return ""
}

// findDuplicateKey walks the token stream and reports the first object key
// repeated within the same object, at any depth (keys are compared after
// escape decoding).
func findDuplicateKey(data []byte) (string, bool, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	type frame struct {
		isObj     bool
		expectKey bool
		seen      map[string]struct{}
	}
	var stack []frame
	for {
		tok, err := dec.Token()
		if err != nil {
			if errors.Is(err, io.EOF) && len(stack) == 0 {
				return "", false, nil
			}
			return "", false, err
		}
		if d, ok := tok.(json.Delim); ok {
			switch d {
			case '{':
				stack = append(stack, frame{isObj: true, expectKey: true, seen: map[string]struct{}{}})
			case '[':
				stack = append(stack, frame{})
			default:
				stack = stack[:len(stack)-1]
				if n := len(stack); n > 0 && stack[n-1].isObj {
					stack[n-1].expectKey = true
				}
			}
			continue
		}
		n := len(stack)
		if n == 0 || !stack[n-1].isObj {
			continue
		}
		top := &stack[n-1]
		if top.expectKey {
			key, _ := tok.(string)
			if _, dup := top.seen[key]; dup {
				return key, true, nil
			}
			top.seen[key] = struct{}{}
			top.expectKey = false
		} else {
			top.expectKey = true
		}
	}
}
