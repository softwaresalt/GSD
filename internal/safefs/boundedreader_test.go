package safefs

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

var defaultLimits = BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 64}

func TestParseBoundedJSON_AcceptsValidObject(t *testing.T) {
	res := ParseBoundedJSON([]byte(`{"a":1,"b":[true,null,"x"]}`), "mem", defaultLimits)
	if res.Quarantine != nil {
		t.Fatalf("unexpected quarantine: %+v", res.Quarantine)
	}
	m, ok := res.Value.(map[string]any)
	if !ok || len(m) != 2 {
		t.Fatalf("value = %#v", res.Value)
	}
}

func TestParseBoundedJSON_QuarantineReasons(t *testing.T) {
	cases := []struct {
		name   string
		data   string
		limits BoundedLimits
		reason QuarantineReason
	}{
		{"empty", ``, defaultLimits, QuarantineEmpty},
		{"whitespace", "  \n", defaultLimits, QuarantineEmpty},
		{"truncated object", `{"a":{"b":[1,2`, defaultLimits, QuarantineTruncated},
		{"truncated string", `{"a":"abc`, defaultLimits, QuarantineTruncated},
		{"malformed", `{"a":}`, defaultLimits, QuarantineMalformed},
		{"trailing garbage", `{"a":1} xx`, defaultLimits, QuarantineMalformed},
		{"oversized", `{"a":"` + strings.Repeat("x", 100) + `"}`, BoundedLimits{MaxBytes: 50, MaxDepth: 10}, QuarantineOversized},
		{"too deep", strings.Repeat("[", 20) + strings.Repeat("]", 20), BoundedLimits{MaxBytes: 1000, MaxDepth: 10}, QuarantineTooDeep},
		{"too deep unterminated", strings.Repeat("{\"a\":", 500), BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 10}, QuarantineTooDeep},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			res := ParseBoundedJSON([]byte(tc.data), "p", tc.limits)
			if res.Quarantine == nil {
				t.Fatalf("want quarantine %s, got value %#v", tc.reason, res.Value)
			}
			if res.Quarantine.Reason != tc.reason {
				t.Fatalf("reason = %s, want %s (%s)", res.Quarantine.Reason, tc.reason, res.Quarantine.Detail)
			}
			if res.Quarantine.Path != "p" || res.Quarantine.Detail == "" {
				t.Fatalf("incomplete record: %+v", res.Quarantine)
			}
			if res.Quarantine.ByteLen != int64(len(tc.data)) {
				t.Fatalf("ByteLen = %d, want %d", res.Quarantine.ByteLen, len(tc.data))
			}
		})
	}
}

func TestParseBoundedJSON_InvalidUTF8Quarantined(t *testing.T) {
	for _, in := range []string{"{\"a\xff\":1,\"a\xfe\":2}", "{\"a\":\"\xc3\x28\"}"} {
		res := ParseBoundedJSON([]byte(in), "p", defaultLimits)
		if res.Quarantine == nil || res.Quarantine.Reason != QuarantineMalformed || string(res.Quarantine.Raw) != in {
			t.Fatalf("%q: got %+v", in, res)
		}
	}
}

func TestReadBoundedJSON_MaxInt64LimitDoesNotOverflow(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.json")
	if err := os.WriteFile(p, []byte(`{"a":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	res := ReadBoundedJSON(p, BoundedLimits{MaxBytes: math.MaxInt64, MaxDepth: 5})
	if res.Quarantine != nil {
		t.Fatalf("got %+v", res.Quarantine)
	}
}

func TestParseBoundedJSON_DepthStringBracketsDoNotCount(t *testing.T) {
	res := ParseBoundedJSON([]byte(`{"a":"[[[[[[[[[[[[[[[["}`), "p", BoundedLimits{MaxBytes: 1000, MaxDepth: 2})
	if res.Quarantine != nil {
		t.Fatalf("brackets inside strings counted as depth: %+v", res.Quarantine)
	}
}

func TestParseBoundedJSON_QuarantineNeverDropsPartialBytes(t *testing.T) {
	data := `{"schema_version":1,"context":{"x":"abc`
	res := ParseBoundedJSON([]byte(data), "p", defaultLimits)
	if res.Quarantine == nil || string(res.Quarantine.Raw) != data {
		t.Fatalf("raw bytes not preserved: %+v", res.Quarantine)
	}
}

func TestParseBoundedJSON_NeverPanics(t *testing.T) {
	inputs := []string{"\x00", "\xff\xfe", "{", "}", "[", `"`, "nul", strings.Repeat("{", 100000), "{\"a\":1e999999}"}
	for _, in := range inputs {
		_ = ParseBoundedJSON([]byte(in), "p", BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 32})
	}
}

func TestReadBoundedJSON_MissingFileIsQuarantinedNotPanic(t *testing.T) {
	res := ReadBoundedJSON(filepath.Join(t.TempDir(), "absent.json"), defaultLimits)
	if res.Quarantine == nil || res.Quarantine.Reason != QuarantineReadError {
		t.Fatalf("got %+v", res.Quarantine)
	}
}

func TestReadBoundedJSON_OversizedFileNotFullyRead(t *testing.T) {
	p := filepath.Join(t.TempDir(), "big.json")
	if err := os.WriteFile(p, []byte(`{"a":"`+strings.Repeat("x", 5000)+`"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	res := ReadBoundedJSON(p, BoundedLimits{MaxBytes: 100, MaxDepth: 10})
	if res.Quarantine == nil || res.Quarantine.Reason != QuarantineOversized {
		t.Fatalf("got %+v", res.Quarantine)
	}
	if len(res.Quarantine.Raw) > 100 {
		t.Fatalf("Raw retained %d bytes beyond MaxBytes", len(res.Quarantine.Raw))
	}
	if res.Quarantine.ByteLen != 5008 {
		t.Fatalf("ByteLen = %d", res.Quarantine.ByteLen)
	}
}

func TestReadBoundedJSON_ZeroLimitsDefaultNotUnbounded(t *testing.T) {
	p := filepath.Join(t.TempDir(), "n.json")
	if err := os.WriteFile(p, []byte(`{"a":12345}`), 0o600); err != nil {
		t.Fatal(err)
	}
	res := ReadBoundedJSON(p, BoundedLimits{})
	if res.Quarantine != nil {
		t.Fatalf("zero limits must apply defaults, got %+v", res.Quarantine)
	}
}

func TestReadBoundedJSON_DirectoryIsQuarantined(t *testing.T) {
	res := ReadBoundedJSON(t.TempDir(), defaultLimits)
	if res.Quarantine == nil {
		t.Fatal("directory read must quarantine")
	}
}

// Frozen corpus: copies under testdata/checkpoints, never regenerated from
// live data. Expectations are keyed by file name in testdata/checkpoints/EXPECTED.
func TestReadBoundedJSON_FrozenCheckpointCorpus(t *testing.T) {
	dir := filepath.Join("testdata", "checkpoints")
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var records, torn, legacy, current int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
			continue
		}
		records++
		res := ReadBoundedJSON(filepath.Join(dir, e.Name()), defaultLimits)
		switch e.Name() {
		case "checkpoint-20260821-203531.json":
			torn++
			assertTorn(t, e.Name(), res, 4975)
		case "checkpoint-20260901-002917.json":
			torn++
			assertTorn(t, e.Name(), res, 5445)
		default:
			if res.Quarantine != nil {
				t.Fatalf("%s unexpectedly quarantined: %+v", e.Name(), res.Quarantine)
			}
			m, ok := res.Value.(map[string]any)
			if !ok {
				t.Fatalf("%s: value not an object", e.Name())
			}
			if _, has := m["schema_version"]; has {
				current++
			} else {
				legacy++
			}
		}
	}
	if torn != 2 {
		t.Fatalf("corpus must contain both torn records, found %d", torn)
	}
	if legacy < 1 || current < 1 {
		t.Fatalf("corpus must contain legacy (%d) and current (%d) records", legacy, current)
	}
	if records < 9 {
		t.Fatalf("corpus too small: %d", records)
	}
}

func assertTorn(t *testing.T, name string, res ReadResult, wantLen int64) {
	t.Helper()
	if res.Quarantine == nil {
		t.Fatalf("%s: torn record not quarantined", name)
	}
	if res.Quarantine.Reason != QuarantineTruncated {
		t.Fatalf("%s: reason = %s, want truncated", name, res.Quarantine.Reason)
	}
	if res.Quarantine.ByteLen != wantLen {
		t.Fatalf("%s: ByteLen = %d, want %d", name, res.Quarantine.ByteLen, wantLen)
	}
	if int64(len(res.Quarantine.Raw)) != wantLen {
		t.Fatalf("%s: Raw dropped bytes (%d)", name, len(res.Quarantine.Raw))
	}
}

func TestParseBoundedJSON_RejectsSurrogatesAndDuplicateKeys(t *testing.T) {
	bad := []string{
		`{"a":"\uD800"}`, `{"a":"\uD800x"}`, `{"a":"\uDC00"}`, `["\uDBFF\u0041"]`,
		`{"a":1,"a":2}`, `{"o":{"x":{"k":1,"k":2}}}`, `[{"k":1,"\u006b":2}]`,
		`{"pad":1e1000,"a":1,"a":2}`, `{"o":{"pad":[1e1000,-1e999],"a":1,"a":2}}`, `{"pad":1e1000,"o":{"k":1,"k":2}}`,
	}
	for _, d := range bad {
		res := ParseBoundedJSON([]byte(d), "mem", defaultLimits)
		if res.Quarantine == nil || res.Quarantine.Reason != QuarantineMalformed {
			t.Fatalf("%s: quarantine = %+v", d, res.Quarantine)
		}
		if string(res.Quarantine.Raw) != d {
			t.Fatalf("%s: raw not preserved: %q", d, res.Quarantine.Raw)
		}
	}
	for _, d := range []string{`{"a":"\uD83D\uDE00"}`, `{"a":{"k":1},"b":{"k":2}}`, `{"a":"\\uD800"}`} {
		if res := ParseBoundedJSON([]byte(d), "mem", defaultLimits); res.Quarantine != nil {
			t.Fatalf("%s: unexpected quarantine %+v", d, res.Quarantine)
		}
	}
}

func TestFindDuplicateKey_TokenErrorFailsClosed(t *testing.T) {
	if _, _, err := findDuplicateKey([]byte(`{"a":1,"b":`)); err == nil {
		t.Fatal("expected a non-EOF token error to be reported, not treated as no duplicate")
	}
	if _, dup, err := findDuplicateKey([]byte(`{"pad":1e1000,"a":1}`)); dup || err != nil {
		t.Fatalf("out-of-range number must scan cleanly: dup=%v err=%v", dup, err)
	}
}

func TestReadBoundedJSON_RejectsDuplicateKeys(t *testing.T) {
	p := filepath.Join(t.TempDir(), "d.json")
	if err := os.WriteFile(p, []byte(`{"a":{"b":1,"b":2}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	res := ReadBoundedJSON(p, defaultLimits)
	if res.Quarantine == nil || res.Quarantine.Reason != QuarantineMalformed {
		t.Fatalf("quarantine = %+v", res.Quarantine)
	}
}
