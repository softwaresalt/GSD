package toon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

const redPrefix = "241.001-T:"

var rosterTests = []string{
	"TestInlinePrimitiveArrayRoundTrip",
	"TestUniformTabularArrayRoundTrip",
	"TestKeyedTabularMapRoundTrip",
	"TestListFormRoundTrip",
	"TestEmptyRootRoundTrip",
	"TestCanonicalNumericFormatting",
	"TestAnalyzeShapeEnvelopeUniformity",
	"TestAdaptiveFormatsAndFallback",
	"TestJSONIngressHardening",
	"TestTOONIngressHardening",
	"TestStrictDecodeErrorsAreLineNumbered",
	"TestDeterministicFixturesReduceBytesAndTokens",
}

func TestRosterMarkersDistinct(t *testing.T) {
	seen := make(map[string]struct{}, len(rosterTests))
	for _, name := range rosterTests {
		marker := redPrefix + name
		if _, ok := seen[marker]; ok {
			t.Fatalf("duplicate roster marker %q", marker)
		}
		seen[marker] = struct{}{}
	}
}

func runRoster(t *testing.T, fn func(*testing.T)) {
	t.Helper()
	marker := redPrefix + t.Name()
	setRedMarker(marker)
	defer func() {
		setRedMarker("")
		recovered := recover()
		if recovered == nil {
			return
		}
		if got := fmt.Sprint(recovered); got != marker {
			t.Fatalf("%s: production stub emitted wrong marker %q", marker, got)
		}
		t.Errorf("%s: production stub is still unimplemented", marker)
	}()
	fn(t)
}

func TestInlinePrimitiveArrayRoundTrip(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{{Key: "tags", Value: []any{"a", "b", "c"}}}
		encoded := mustEncode(t, value)
		if got, want := string(encoded), "tags[3]: a,b,c"; got != want {
			t.Fatalf("Encode() = %q, want %q", got, want)
		}
		assertDecodedEqual(t, encoded, value)
	})
}

func TestUniformTabularArrayRoundTrip(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{{
			Key: "items",
			Value: []any{
				Object{{Key: "id", Value: json.Number("1")}, {Key: "nested", Value: Object{{Key: "a", Value: json.Number("10")}, {Key: "b", Value: json.Number("20")}}}},
				Object{{Key: "id", Value: json.Number("2")}, {Key: "nested", Value: Object{{Key: "a", Value: json.Number("30")}, {Key: "b", Value: json.Number("40")}}}},
			},
		}}
		encoded := mustEncode(t, value)
		if got, want := string(encoded), "items[2]{id,nested{a,b}}:\n  1,10,20\n  2,30,40"; got != want {
			t.Fatalf("Encode() = %q, want %q", got, want)
		}
		assertDecodedEqual(t, encoded, value)
	})
}

func TestListItemArrayHeadersEncodeObjectKeysOnce(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		for _, value := range []any{
			[]any{"alpha", "beta"},
			[]any{
				Object{{Key: "child key", Value: json.Number("1")}},
				Object{{Key: "child key", Value: json.Number("2")}},
			},
		} {
			input := Object{{Key: "items", Value: []any{
				Object{{Key: "quoted key", Value: value}},
			}}}
			encoded := mustEncode(t, input)
			if strings.Contains(string(encoded), `\"quoted key\"`) {
				t.Fatalf("Encode() double-encoded array-header key: %q", encoded)
			}
			if !strings.Contains(string(encoded), `"quoted key"[`) {
				t.Fatalf("Encode() did not quote array-header key exactly once: %q", encoded)
			}
			assertDecodedEqual(t, encoded, input)
		}
	})
}

func TestKeyedTabularMapRoundTrip(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		nodes := Object{
			{Key: "alpha", Value: Object{{Key: "dir", Value: "ops"}, {Key: "has_tests", Value: true}}},
			{Key: "beta", Value: Object{{Key: "dir", Value: "gate"}, {Key: "has_tests", Value: false}}},
		}
		value := Object{{Key: "nodes", Value: nodes}}
		encoded := mustEncode(t, value)
		if got, want := string(encoded), "nodes[2:]{dir,has_tests}:\n  alpha: ops,true\n  beta: gate,false"; got != want {
			t.Fatalf("Encode() = %q, want %q", got, want)
		}
		assertDecodedEqual(t, encoded, value)
	})
}

func TestListFormRoundTrip(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{{Key: "items", Value: []any{
			"alpha",
			Object{{Key: "enabled", Value: true}},
		}}}
		encoded := mustEncode(t, value)
		want := "items[2]:\n  - alpha\n  - enabled: true"
		if got := string(encoded); got != want {
			t.Fatalf("Encode() = %q, want %q", got, want)
		}
		assertDecodedEqual(t, encoded, value)
	})
}

func TestEmptyRootRoundTrip(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		encoded := mustEncode(t, Object{})
		if len(encoded) != 0 {
			t.Fatalf("Encode(empty Object) = %q, want empty bytes", encoded)
		}
		assertDecodedEqual(t, encoded, Object{})

		decoded, err := Decode(nil)
		if err != nil {
			t.Fatalf("Decode(empty TOON): %v", err)
		}
		if !reflect.DeepEqual(decoded, Object{}) {
			t.Fatalf("Decode(empty TOON) = %#v, want empty Object", decoded)
		}
	})
}

func TestCanonicalNumericFormatting(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{
			{Key: "large_integer", Value: json.Number("9007199254740993")},
			{Key: "decimal", Value: json.Number("1.2500")},
			{Key: "exponent", Value: json.Number("1e6")},
			{Key: "small", Value: json.Number("1e-7")},
			{Key: "large_exponent", Value: json.Number("1.2300e100000")},
		}
		encoded := mustEncode(t, value)
		want := "large_integer: 9007199254740993\ndecimal: 1.25\nexponent: 1000000\nsmall: 0.0000001\nlarge_exponent: 1.23e+100000"
		if got := string(encoded); got != want {
			t.Fatalf("Encode() = %q, want %q", got, want)
		}
		out, err := DecodeToJSON(encoded)
		if err != nil {
			t.Fatalf("DecodeToJSON(): %v", err)
		}
		wantJSON := []byte(`{"large_integer":9007199254740993,"decimal":1.25,"exponent":1000000,"small":0.0000001,"large_exponent":1.23e+100000}`)
		if !bytes.Equal(out, wantJSON) {
			t.Fatalf("DecodeToJSON() = %s, want %s", out, wantJSON)
		}

		for _, raw := range [][]byte{
			[]byte(`{"huge":1e100000}`),
			[]byte(`{"huge":1e-100000}`),
		} {
			encoded, err := EncodeJSONBytes(raw, WithMaxInputBytes(len(raw)))
			if err != nil {
				t.Fatalf("EncodeJSONBytes(%q): %v", raw, err)
			}
			if len(encoded) >= 100 {
				t.Fatalf("EncodeJSONBytes(%q) expanded to %d bytes", raw, len(encoded))
			}
		}
	})
}

func TestAnalyzeShapeEnvelopeUniformity(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{
			{Key: "ok", Value: true},
			{Key: "generated_at", Value: "2026-11-25T04:00:00Z"},
			{Key: "items", Value: []any{
				Object{{Key: "id", Value: json.Number("1")}, {Key: "status", Value: "queued"}},
				Object{{Key: "id", Value: json.Number("2")}, {Key: "status", Value: "active"}},
			}},
		}
		metrics := AnalyzeShape(value)
		if metrics.MaxDepth != 3 {
			t.Fatalf("MaxDepth = %d, want 3", metrics.MaxDepth)
		}
		if metrics.ObjectCollections != 1 {
			t.Fatalf("ObjectCollections = %d, want 1", metrics.ObjectCollections)
		}
		if metrics.Uniformity != 1 {
			t.Fatalf("Uniformity = %v, want 1", metrics.Uniformity)
		}
	})
}

func TestAdaptiveFormatsAndFallback(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		uniform := Object{{Key: "items", Value: []any{
			Object{{Key: "id", Value: json.Number("1")}},
			Object{{Key: "id", Value: json.Number("2")}},
		}}}
		payload, kind, err := EncodeAdaptive(uniform)
		if err != nil {
			t.Fatalf("EncodeAdaptive(uniform): %v", err)
		}
		if kind != FormatKindTOON {
			t.Fatalf("uniform kind = %q, want %q", kind, FormatKindTOON)
		}
		assertDecodedJSONEqual(t, payload, []byte(`{"items":[{"id":1},{"id":2}]}`))

		irregular := Object{{Key: "mixed", Value: []any{
			Object{{Key: "id", Value: json.Number("1")}},
			Object{{Key: "name", Value: "two"}},
		}}}
		payload, kind, err = EncodeAdaptive(irregular)
		if err != nil {
			t.Fatalf("EncodeAdaptive(irregular): %v", err)
		}
		if kind != FormatKindJSON {
			t.Fatalf("irregular kind = %q, want %q", kind, FormatKindJSON)
		}
		if !json.Valid(payload) {
			t.Fatalf("irregular payload is not JSON: %q", payload)
		}
		assertDecodedJSONEqual(t, payload, []byte(`{"mixed":[{"id":1},{"name":"two"}]}`))

		deep := Object{{
			Key: "a",
			Value: Object{{
				Key: "b",
				Value: Object{{
					Key: "c",
					Value: Object{{
						Key: "d",
						Value: Object{{
							Key:   "e",
							Value: true,
						}},
					}},
				}},
			}},
		}}
		payload, kind, err = EncodeAdaptive(deep, WithMaxTabularDepth(4))
		if err != nil {
			t.Fatalf("EncodeAdaptive(deep): %v", err)
		}
		if kind != FormatKindJSON {
			t.Fatalf("deep kind = %q, want %q", kind, FormatKindJSON)
		}
		assertDecodedJSONEqual(t, payload, []byte(`{"a":{"b":{"c":{"d":{"e":true}}}}}`))

		escapedPayload, kind, err := EncodeJSONBytesAdaptive([]byte(`{"html":"<tag>&"}`))
		if err != nil {
			t.Fatalf("EncodeJSONBytesAdaptive(): %v", err)
		}
		if kind != FormatKindTOON && kind != FormatKindJSON {
			t.Fatalf("escaped kind = %q", kind)
		}
		if bytes.Contains(escapedPayload, []byte(`\u003c`)) {
			t.Fatalf("adaptive output escaped HTML: %q", escapedPayload)
		}

		veryDeep := any(true)
		for i := 0; i <= DefaultMaxInputDepth; i++ {
			veryDeep = Object{{Key: "x", Value: veryDeep}}
		}
		_, kind, err = EncodeAdaptive(
			veryDeep,
			WithMaxInputDepth(DefaultMaxInputDepth+1),
			WithMaxTabularDepth(DefaultMaxInputDepth),
		)
		if err != nil {
			t.Fatalf("EncodeAdaptive(very deep): %v", err)
		}
		if kind != FormatKindJSON {
			t.Fatalf("very deep kind = %q, want %q", kind, FormatKindJSON)
		}
		_, kind, err = EncodeAdaptive(
			veryDeep,
			WithMaxInputDepth(DefaultMaxInputDepth+1),
			WithMaxTabularDepth(DefaultMaxInputDepth+1),
		)
		if err != nil {
			t.Fatalf("EncodeAdaptive(very deep, raised tabular limit): %v", err)
		}
		if kind != FormatKindTOON {
			t.Fatalf("raised tabular limit kind = %q, want %q", kind, FormatKindTOON)
		}
	})
}

func TestStrictV44IngressAndDelimiters(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		value := Object{{Key: "rows", Value: []any{
			Object{{Key: "id", Value: json.Number("1")}, {Key: "name", Value: "a,b|c"}},
			Object{{Key: "id", Value: json.Number("2")}, {Key: "name", Value: "d"}},
		}}}
		for _, delimiter := range []rune{'\t', '|'} {
			encoded, err := Encode(value, WithDelimiter(delimiter))
			if err != nil {
				t.Fatalf("Encode(delimiter %q): %v", delimiter, err)
			}
			decoded, err := Decode(encoded)
			if err != nil {
				t.Fatalf("Decode(delimiter %q, %q): %v", delimiter, encoded, err)
			}
			if !reflect.DeepEqual(decoded, value) {
				t.Fatalf("delimiter %q round trip = %#v, want %#v", delimiter, decoded, value)
			}
		}

		decoded, err := Decode([]byte("\ufeffa: 1"))
		if err != nil {
			t.Fatalf("Decode(leading BOM): %v", err)
		}
		if !reflect.DeepEqual(decoded, Object{{Key: "a", Value: json.Number("1")}}) {
			t.Fatalf("Decode(leading BOM) = %#v", decoded)
		}
		for _, raw := range []string{
			"a: \"\\uD800\"",
			"a: \"\\uDC00\"",
			"a: \"\\uD83D\\uDE00\"",
		} {
			if _, err := Decode([]byte(raw)); err == nil {
				t.Errorf("Decode(%q) accepted a TOON surrogate escape", raw)
			}
		}

		blankLineCases := []string{
			"items[2]{id,name}:\n  1,a\n\n  2,b",
			"items[2]:\n  - a\n\n  - b",
			"items[2:]{id}:\n  a: 1\n\n  b: 2",
		}
		for _, raw := range blankLineCases {
			_, err := Decode([]byte(raw))
			decodeErr, ok := err.(*DecodeError)
			if !ok {
				t.Errorf("Decode(%q) error = %T, want *DecodeError", raw, err)
				continue
			}
			if decodeErr.Line != 3 || !strings.Contains(decodeErr.Error(), "blank line") {
				t.Errorf("Decode(%q) = %v, want blank-line error on line 3", raw, err)
			}
		}
		if _, err := Decode([]byte("a: 1\n\nb: 2")); err != nil {
			t.Fatalf("root-level blank line should remain ignorable: %v", err)
		}
	})
}

func TestNestedFieldGroupsRespectMaxInputDepth(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		_, err := Decode([]byte("items[1]{a{b}}:\n  1"), WithMaxInputDepth(1))
		if err == nil {
			t.Fatal("Decode unexpectedly accepted nested field groups beyond MaxInputDepth")
		}
		if !strings.Contains(err.Error(), "field group depth 2 exceeds limit 1") {
			t.Fatalf("Decode error = %v, want pre-recursion field-group depth error", err)
		}
	})
}

func TestAdaptiveEmptyKeysFallBackToJSON(t *testing.T) {
	for _, raw := range [][]byte{
		[]byte(`{"":1}`),
		[]byte(`{"":[]}`),
		[]byte(`{"outer":{"":true}}`),
		[]byte(`{"items":[{"":1}]}`),
	} {
		encoded, kind, err := EncodeJSONBytesAdaptive(raw)
		if err != nil {
			t.Fatalf("EncodeJSONBytesAdaptive(%s): %v", raw, err)
		}
		if kind != FormatKindJSON {
			t.Fatalf("EncodeJSONBytesAdaptive(%s) kind = %q, want JSON fallback", raw, kind)
		}
		assertDecodedJSONEqual(t, encoded, raw)
	}
}

func TestJSONIngressHardening(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		invalid := []struct {
			name string
			raw  []byte
			opts []EncodeOption
		}{
			{name: "invalid UTF-8", raw: []byte{0xff}},
			{name: "oversized", raw: []byte(`{"a":1}`), opts: []EncodeOption{WithMaxInputBytes(4)}},
			{name: "excessive depth", raw: []byte(`{"a":{"b":{"c":1}}}`), opts: []EncodeOption{WithMaxInputDepth(1)}},
			{name: "lone high surrogate", raw: []byte(`{"x":"\uD800"}`)},
			{name: "lone low surrogate", raw: []byte(`{"x":"\uDC00"}`)},
			{name: "duplicate sibling key", raw: []byte(`{"a":1,"a":2}`)},
			{name: "NaN", raw: []byte(`NaN`)},
			{name: "positive infinity", raw: []byte(`+Inf`)},
			{name: "negative infinity", raw: []byte(`-Inf`)},
			{name: "empty", raw: nil},
			{name: "whitespace", raw: []byte(" \t\r\n")},
		}
		for _, tc := range invalid {
			if _, err := EncodeJSONBytes(tc.raw, tc.opts...); err == nil {
				t.Errorf("%s: EncodeJSONBytes(%q) unexpectedly succeeded", tc.name, tc.raw)
			}
		}
		if _, err := EncodeJSONBytes([]byte(`{"ok":true}`), WithMaxInputBytes(0), WithMaxInputDepth(0)); err != nil {
			t.Fatalf("non-positive limits were not clamped to defaults: %v", err)
		}
		if _, err := EncodeJSONStream([]byte(" \n\t\n")); err == nil {
			t.Fatal("EncodeJSONStream accepted whitespace-only JSONL")
		}
	})
}

func TestTOONIngressHardening(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		invalid := []struct {
			name string
			raw  []byte
		}{
			{name: "invalid UTF-8", raw: []byte{0xff}},
			{name: "inline allocation bomb", raw: []byte(`[2000000000]: x`)},
			{name: "keyed allocation bomb", raw: []byte(`[2000000000:]{id}:\n  a: 1`)},
			{name: "duplicate sibling key", raw: []byte("a: 1\na: 2")},
		}
		for _, tc := range invalid {
			if _, err := Decode(tc.raw); err == nil {
				t.Errorf("%s: Decode(%q) unexpectedly succeeded", tc.name, tc.raw)
			}
		}
		if _, err := Decode([]byte("a: 1"), WithMaxInputBytes(0), WithMaxInputDepth(0)); err != nil {
			t.Fatalf("Decode with clamped defaults: %v", err)
		}
	})
}

func TestStrictDecodeErrorsAreLineNumbered(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		cases := []struct {
			name string
			raw  string
		}{
			{name: "count mismatch", raw: "items[2]:\n  - a"},
			{name: "tabular width mismatch", raw: "items[2]{id,name}:\n  1,a\n  2"},
			{name: "depth jump", raw: "root:\n      child: true"},
			{name: "trailing root garbage", raw: "a: 1\n]\n"},
		}
		for _, tc := range cases {
			_, err := Decode([]byte(tc.raw))
			if err == nil {
				t.Errorf("%s: Decode(%q) unexpectedly succeeded", tc.name, tc.raw)
				continue
			}
			decodeErr, ok := err.(*DecodeError)
			if !ok {
				t.Errorf("%s: Decode(%q) error type = %T, want *DecodeError", tc.name, tc.raw, err)
				continue
			}
			if decodeErr.Line < 1 {
				t.Errorf("%s: Decode(%q) line = %d, want one-based line", tc.name, tc.raw, decodeErr.Line)
			}
		}
	})
}

func TestDeterministicFixturesReduceBytesAndTokens(t *testing.T) {
	runRoster(t, func(t *testing.T) {
		stashRows := make([]string, 0, 12)
		for i := 1; i <= 12; i++ {
			stashRows = append(stashRows, fmt.Sprintf(`{"stash_id":"%08X","priority":"high","kind":"feature","text":"Preserve harness evidence and deterministic task %02d","state":"active","deliberation_id":null}`, i+0xA1000000, i))
		}
		stashJSONL := []byte(strings.Join(stashRows, "\n") + "\n")
		stashJSON := compactJSONL(t, stashJSONL)
		assertFixtureSavings(t, stashJSON, func() ([]byte, FormatKind, error) {
			return EncodeJSONStreamAdaptive(stashJSONL)
		})

		dag := make([]Object, 0, 10)
		for i := 1; i <= 10; i++ {
			dag = append(dag, Object{
				{Key: "id", Value: fmt.Sprintf("241.%03d-T", i)},
				{Key: "eligible", Value: i%2 == 0},
				{Key: "blocked_by", Value: fmt.Sprintf("241.%03d-T", i-1)},
				{Key: "priority", Value: "high"},
			})
		}
		dagValue := Object{{Key: "ready", Value: true}, {Key: "nodes", Value: dag}}
		dagJSON := mustJSONMarshal(t, dagValue)
		assertFixtureSavings(t, dagJSON, func() ([]byte, FormatKind, error) {
			return EncodeJSONBytesAdaptive(dagJSON)
		})
	})
}

func mustEncode(t *testing.T, value any) []byte {
	t.Helper()
	encoded, err := Encode(value)
	if err != nil {
		t.Fatalf("Encode(): %v", err)
	}
	return encoded
}

func assertDecodedEqual(t *testing.T, raw []byte, want any) {
	t.Helper()
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatalf("Decode(): %v", err)
	}
	if !reflect.DeepEqual(decoded, want) {
		t.Fatalf("Decode() = %#v, want %#v", decoded, want)
	}
}

func assertDecodedJSONEqual(t *testing.T, payload, want []byte) {
	t.Helper()
	decoded, err := DecodeAdaptive(payload)
	if err != nil {
		t.Fatalf("DecodeAdaptive(): %v", err)
	}
	encoded, err := mustJSONMarshalError(jsonComparable(decoded))
	if err != nil {
		t.Fatalf("marshal decoded value: %v", err)
	}
	var gotValue any
	var wantValue any
	decoder := json.NewDecoder(bytes.NewReader(encoded))
	decoder.UseNumber()
	if err := decoder.Decode(&gotValue); err != nil {
		t.Fatalf("decode round trip JSON: %v", err)
	}
	wantDecoder := json.NewDecoder(bytes.NewReader(want))
	wantDecoder.UseNumber()
	if err := wantDecoder.Decode(&wantValue); err != nil {
		t.Fatalf("decode expected JSON: %v", err)
	}
	if !reflect.DeepEqual(gotValue, wantValue) {
		t.Fatalf("adaptive round trip = %s, want %s", encoded, want)
	}
}

func mustJSONMarshalError(value any) ([]byte, error) {
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSpace(buffer.Bytes()), nil
}

func assertFixtureSavings(t *testing.T, baseline []byte, encode func() ([]byte, FormatKind, error)) {
	t.Helper()
	payload, kind, err := encode()
	if err != nil {
		t.Fatalf("adaptive fixture encode: %v", err)
	}
	if kind != FormatKindTOON {
		t.Fatalf("fixture format = %q, want %q", kind, FormatKindTOON)
	}
	if got := savingsPercent(len(baseline), len(payload)); got < 35 {
		t.Fatalf("byte reduction = %.2f%%, want >= 35%% (JSON %d, TOON %d, payload %q)", got, len(baseline), len(payload), payload)
	}
	baseTokens := (len(baseline) + 3) / 4
	payloadTokens := (len(payload) + 3) / 4
	if got := savingsPercent(baseTokens, payloadTokens); got < 35 {
		t.Fatalf("token reduction = %.2f%%, want >= 35%% (JSON %d, TOON %d)", got, baseTokens, payloadTokens)
	}
	assertDecodedJSONEqual(t, payload, baseline)
}

func savingsPercent(before, after int) float64 {
	return 100 * float64(before-after) / float64(before)
}

func compactJSONL(t *testing.T, raw []byte) []byte {
	t.Helper()
	parts := bytes.Split(bytes.TrimSpace(raw), []byte("\n"))
	rows := make([]json.RawMessage, 0, len(parts))
	for _, part := range parts {
		rows = append(rows, json.RawMessage(part))
	}
	return mustJSONMarshal(t, rows)
}

func mustJSONMarshal(t *testing.T, value any) []byte {
	t.Helper()
	var buf bytes.Buffer
	encoder := json.NewEncoder(&buf)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(jsonComparable(value)); err != nil {
		t.Fatalf("json.Encode(%#v): %v", value, err)
	}
	return bytes.TrimSpace(buf.Bytes())
}

func jsonComparable(value any) any {
	switch value := value.(type) {
	case Object:
		object := make(map[string]any, len(value))
		for _, field := range value {
			object[field.Key] = jsonComparable(field.Value)
		}
		return object
	case []Object:
		array := make([]any, len(value))
		for i := range value {
			array[i] = jsonComparable(value[i])
		}
		return array
	case []any:
		array := make([]any, len(value))
		for i := range value {
			array[i] = jsonComparable(value[i])
		}
		return array
	default:
		return value
	}
}
