package checkpoint

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

var allStatuses = []string{"queued", "active", "shipped", "abandoned", "resolved"}

func decode(t *testing.T, doc string) any {
	t.Helper()
	res := safefs.ParseBoundedJSON([]byte(doc), "fixture", safefs.BoundedLimits{})
	if res.Quarantine != nil {
		t.Fatalf("fixture did not parse: %s", res.Quarantine.Detail)
	}
	return res.Value
}

// rec builds a record JSON document. A nil field is omitted.
func rec(schema, status, hint any, extra ...string) string {
	parts := []string{`"agent":"ship"`, `"session_id":"s1"`, `"phase":"build"`}
	add := func(k string, v any) {
		if v == nil {
			return
		}
		b, _ := json.Marshal(v)
		parts = append(parts, fmt.Sprintf("%q:%s", k, b))
	}
	add("schema_version", schema)
	add("status", status)
	add("resume_hint", hint)
	parts = append(parts, extra...)
	return "{" + strings.Join(parts, ",") + "}"
}

func isHarnessToken(tok Token) bool {
	return tok == TokenResumeHintMissing || tok == TokenResumeHintEmpty
}

func isHistoricalToken(tok Token) bool {
	return tok == TokenLegacyHintlessResolved || tok == TokenActiveHintless
}

func validClass(c Class) bool {
	return c == ClassValid || c == ClassLegacyNoSchemaVersion || c == ClassQuarantined
}

// TestHarnessOriginTokens asserts the two harness tokens at author time.
func TestHarnessOriginTokens(t *testing.T) {
	cases := []struct {
		name string
		doc  string
		want Token
	}{
		{"missing", rec(1, "active", nil), TokenResumeHintMissing},
		{"empty", rec(1, "active", ""), TokenResumeHintEmpty},
		{"whitespace", rec(1, "active", " \t\n "), TokenResumeHintEmpty},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			out := ClassifyBytes([]byte(c.doc), OriginHarness)
			if out.Token != c.want || !out.Blocking {
				t.Fatalf("got %+v, want blocking token %s", out, c.want)
			}
		})
	}
	good := ClassifyBytes([]byte(rec(1, "active", "Resume at task 172.005-T.")), OriginHarness)
	if good.Class != ClassValid || good.Blocking || good.Token != TokenNone {
		t.Fatalf("specific hint must be VALID, got %+v", good)
	}
}

// TestOriginPartition asserts the structural origin partition over one corpus.
func TestOriginPartition(t *testing.T) {
	docs := []string{
		rec(1, "active", nil), rec(1, "active", ""), rec(1, "active", "  "),
		rec(1, "resolved", nil), rec(1, "abandoned", ""), rec(1, "active", "specific hint"),
		rec(nil, "resolved", nil), rec(2, "active", "x"), "[]", "{",
	}
	for _, d := range docs {
		h := ClassifyBytes([]byte(d), OriginHarness)
		if isHistoricalToken(h.Token) {
			t.Errorf("harness origin emitted historical token %s for %s", h.Token, d)
		}
		hi := ClassifyBytes([]byte(d), OriginHistorical)
		if isHarnessToken(hi.Token) {
			t.Errorf("historical origin emitted harness token %s for %s", hi.Token, d)
		}
	}
	// Malformed is reachable from both origins.
	for _, o := range []Origin{OriginHarness, OriginHistorical} {
		if out := ClassifyBytes([]byte("[]"), o); out.Token != TokenRecordMalformed || !out.Blocking {
			t.Errorf("origin %s: non-object root must be malformed+blocking, got %+v", o, out)
		}
	}
}

// TestTotalClassificationMatrix asserts every accepted status x hint usability cell.
func TestTotalClassificationMatrix(t *testing.T) {
	hints := map[string]any{"specific": "Next: resume 172.005-T.", "missing": nil, "empty": "", "whitespace": "  \t "}
	for _, st := range allStatuses {
		for hn, hv := range hints {
			t.Run(st+"/"+hn, func(t *testing.T) {
				out := ClassifyBytes([]byte(rec(1, st, hv)), OriginHistorical)
				terminal := IsTerminalStatus(st)
				switch {
				case hn == "specific":
					if out.Class != ClassValid || out.Blocking || out.Token != TokenNone {
						t.Fatalf("got %+v, want VALID", out)
					}
				case terminal:
					if out.Class != ClassLegacyNoSchemaVersion || out.Token != TokenLegacyHintlessResolved || out.Blocking {
						t.Fatalf("terminal hintless: got %+v, want non-blocking LEGACY_HINTLESS_RESOLVED", out)
					}
				default:
					if out.Class != ClassQuarantined || out.Token != TokenActiveHintless || !out.Blocking {
						t.Fatalf("non-terminal hintless: got %+v, want blocking ACTIVE_HINTLESS", out)
					}
				}
			})
		}
	}
}

func TestAbandonedIsTerminalAndNeverBlocks(t *testing.T) {
	out := ClassifyBytes([]byte(rec(1, "abandoned", nil)), OriginHistorical)
	if out.Blocking || out.Token == TokenActiveHintless {
		t.Fatalf("abandoned must be terminal and non-blocking, got %+v", out)
	}
	if !IsTerminalStatus("abandoned") || IsNonTerminalStatus("abandoned") {
		t.Fatal("abandoned must be named terminal")
	}
}

func TestNonTerminalHintlessNeverLegacy(t *testing.T) {
	for _, st := range []string{"active", "queued"} {
		for _, h := range []any{nil, "", " "} {
			out := ClassifyBytes([]byte(rec(1, st, h)), OriginHistorical)
			if out.Token == TokenLegacyHintlessResolved || out.Class == ClassLegacyNoSchemaVersion {
				t.Fatalf("%s hintless must never be legacy: %+v", st, out)
			}
		}
	}
}

// TestEveryMalformedClass asserts each enumerated malformed class on its own.
func TestEveryMalformedClass(t *testing.T) {
	cases := map[string]string{
		"unparseable":             `{"status":"active"`,
		"truncated mid-object":    `{"schema_version":1,"agent":"ship","context":{"a":`,
		"duplicate keys":          `{"schema_version":1,"status":"active","status":"resolved","agent":"ship","session_id":"s","phase":"p","resume_hint":"h"}`,
		"non-object root":         `["x"]`,
		"scalar root":             `42`,
		"missing status":          rec(1, nil, "h"),
		"wrong-typed status":      rec(1, 5, "h"),
		"unrecognized status":     rec(1, "paused", "h"),
		"future schema_version":   rec(2, "resolved", "h"),
		"negative schema_version": rec(-1, "resolved", "h"),
		"non-terminal v0":         rec(0, "active", "h"),
		"wrong-typed schema":      rec("1", "resolved", "h"),
		"agent wrong type":        `{"schema_version":1,"status":"active","agent":5,"session_id":"s","phase":"p","resume_hint":"h"}`,
		"session_id wrong type":   `{"schema_version":1,"status":"active","agent":"ship","session_id":5,"phase":"p","resume_hint":"h"}`,
		"phase wrong type":        `{"schema_version":1,"status":"active","agent":"ship","session_id":"s","phase":[],"resume_hint":"h"}`,
		"resume_hint wrong type":  rec(1, "active", 7),
		"context wrong type":      rec(1, "active", "h", `"context":"x"`),
		"progress wrong type":     rec(1, "active", "h", `"progress":[1]`),
		"non-terminal no schema":  rec(nil, "active", "h"),
	}
	for name, doc := range cases {
		t.Run(name, func(t *testing.T) {
			out := ClassifyBytes([]byte(doc), OriginHistorical)
			if out.Token != TokenRecordMalformed || !out.Blocking || out.Class != ClassQuarantined {
				t.Fatalf("got %+v, want blocking QUARANTINED CHECKPOINT_RECORD_MALFORMED", out)
			}
		})
	}
}

func TestTerminalWithoutSchemaVersionIsLegacyNonBlocking(t *testing.T) {
	for _, st := range []string{"shipped", "abandoned", "resolved"} {
		out := ClassifyBytes([]byte(rec(nil, st, "has hint")), OriginHistorical)
		if out.Class != ClassLegacyNoSchemaVersion || out.Blocking {
			t.Fatalf("%s without schema_version: got %+v, want non-blocking LEGACY_NO_SCHEMA_VERSION", st, out)
		}
	}
}

// TestTotalityAndDeterminism: the procedure returns a classified Outcome for every
// input (never panics, never unclassified) and is deterministic.
func TestTotalityAndDeterminism(t *testing.T) {
	inputs := []any{nil, 1, "s", true, []any{}, map[string]any{}, map[string]any{"status": nil}, 3.5}
	for _, o := range []Origin{OriginHarness, OriginHistorical} {
		for i, in := range inputs {
			a := ValidateCheckpointPayload(in, o)
			b := ValidateCheckpointPayload(in, o)
			if !validClass(a.Class) {
				t.Errorf("input %d origin %s: unclassified outcome %+v", i, o, a)
			}
			if a != b {
				t.Errorf("input %d origin %s: not deterministic %+v vs %+v", i, o, a, b)
			}
		}
	}
	// Unknown origin fails closed to malformed rather than passing.
	if out := ValidateCheckpointPayload(decode(t, rec(1, "active", "h")), Origin("operator")); !out.Blocking {
		t.Errorf("unknown origin must fail closed, got %+v", out)
	}
	// A decoded payload validates the same as its bytes.
	doc := rec(1, "active", nil)
	if ValidateCheckpointPayload(decode(t, doc), OriginHistorical) != ClassifyBytes([]byte(doc), OriginHistorical) {
		t.Error("decoded and byte entry points disagree")
	}
}

func TestHarnessClosedNamespace(t *testing.T) {
	reject := map[string]string{
		"unknown top-level key":  rec(1, "active", "h", `"surprise":1`),
		"disposition reserved":   rec(1, "active", "h", `"disposition":"x"`),
		"abandoned at create":    rec(1, "abandoned", "h"),
		"unknown progress key":   rec(1, "active", "h", `"progress":{"bogus":1}`),
		"missing schema_version": rec(nil, "active", "h"),
		"agent not ship/stage":   `{"schema_version":1,"agent":"operator","session_id":"s","phase":"p","resume_hint":"h"}`,
	}
	for name, doc := range reject {
		t.Run(name, func(t *testing.T) {
			out := ClassifyBytes([]byte(doc), OriginHarness)
			if !out.Blocking {
				t.Fatalf("harness origin must block: %+v", out)
			}
		})
	}
	ok := rec(1, "active", "h", `"context":{"shipment_id":"180-S","free":{"k":1}}`, `"progress":{"tasks_completed":["a"]}`)
	if out := ClassifyBytes([]byte(ok), OriginHarness); out.Blocking || out.Class != ClassValid {
		t.Fatalf("closed namespace with open context must pass, got %+v", out)
	}
}

// A JSON null in an optional field of a HISTORICAL record is absent, not a wrong type.
func TestHistoricalNullOptionalFieldIsAbsent(t *testing.T) {
	term := ClassifyBytes([]byte(`{"schema_version":1,"status":"shipped","resume_hint":null,"context":null,"progress":null,"phase":null}`), OriginHistorical)
	if term.Class != ClassLegacyNoSchemaVersion || term.Token != TokenLegacyHintlessResolved || term.Blocking {
		t.Fatalf("terminal + null hint must be reported legacy, got %+v", term)
	}
	active := ClassifyBytes([]byte(`{"schema_version":1,"status":"active","resume_hint":null}`), OriginHistorical)
	if active.Token != TokenActiveHintless || !active.Blocking {
		t.Fatalf("non-terminal + null hint must block as ACTIVE_HINTLESS, got %+v", active)
	}
	for _, doc := range []string{`{"schema_version":1,"status":null,"resume_hint":"h"}`, `{"schema_version":null,"status":"active","resume_hint":"h"}`} {
		if out := ClassifyBytes([]byte(doc), OriginHistorical); out.Token != TokenRecordMalformed {
			t.Fatalf("null status/schema_version is malformed: %s -> %+v", doc, out)
		}
	}
	// The harness origin stays strict.
	if out := ClassifyBytes([]byte(rec(1, "active", nil, `"context":null`)), OriginHarness); !out.Blocking {
		t.Fatalf("harness origin must not accept null context: %+v", out)
	}
}

func TestHarnessUnknownKeyReasonIsDeterministic(t *testing.T) {
	doc := rec(1, "active", "h", `"zeta":1`, `"alpha":2`)
	first := ClassifyBytes([]byte(doc), OriginHarness).Reason
	for i := 0; i < 20; i++ {
		if got := ClassifyBytes([]byte(doc), OriginHarness).Reason; got != first {
			t.Fatalf("reason varies between runs: %q vs %q", got, first)
		}
	}
}

func TestHistoricalCatalogAndCaseFoldEquivalence(t *testing.T) {
	for path, want := range map[string]RecordType{
		"archive/checkpoints/example.json":                     RecordTypeCheckpoint,
		"archive/checkpoints/example.disposition.json":         RecordTypeDispositionSidecar,
		"archive/checkpoint-amendments/example.amendment.json": RecordTypeAmendment,
		"archive/checkpoint-repairs/example.repair.json":       RecordTypeRepairAttestation,
		"archive/checkpoint-repairs/example.repair.txt":        RecordTypeUnknownJSON,
	} {
		if got := ClassifyRecordType(path); got != want {
			t.Errorf("%s: got %s, want %s", path, got, want)
		}
	}

	v1 := ClassifyBytes([]byte(rec(1, "SHIPPED", "h")), OriginHistorical)
	if v1.Class != ClassValid || v1.SchemaID != SchemaGSDCheckpointV1 || v1.NormalizedStatus != "shipped" {
		t.Fatalf("v1 catalog classification: %+v", v1)
	}
	v0 := ClassifyBytes([]byte(rec(0, "SHIPPED", "h")), OriginHistorical)
	if v0.Class != ClassLegacyNoSchemaVersion || v0.SchemaID != SchemaGSDCheckpointV0 || v0.CompatibilityState != CompatLiveTerminal {
		t.Fatalf("v0 catalog classification: %+v", v0)
	}
	legacy := ClassifyBytes([]byte(`{"status":"SHIPPED","resume_hint":"h","agent":"SHIP"}`), OriginHistorical)
	if legacy.Class != ClassLegacyNoSchemaVersion || legacy.SchemaID != SchemaAutoHarnessLegacy || legacy.NormalizedStatus != "shipped" {
		t.Fatalf("legacy catalog classification: %+v", legacy)
	}
	unknownLegacy := ClassifyBytes([]byte(`{"status":"AKIA_FAKE_SECRET_TOKEN","resume_hint":"h"}`), OriginHistorical)
	if unknownLegacy.Token != TokenRecordMalformed || unknownLegacy.SchemaID != SchemaUnknown || unknownLegacy.CompatibilityState != CompatUnknownSchema {
		t.Fatalf("unrecognized schema-less classification: %+v", unknownLegacy)
	}
	if strings.Contains(unknownLegacy.Reason, "AKIA_FAKE_SECRET_TOKEN") {
		t.Fatalf("schema-less reason leaked an untrusted token: %q", unknownLegacy.Reason)
	}
	unknown := ClassifyBytes([]byte(`{"schema_version":2,"status":"AKIA_FAKE_SECRET_TOKEN","resume_hint":"h"}`), OriginHistorical)
	if unknown.Token != TokenRecordMalformed || unknown.SchemaID != SchemaUnknown || unknown.CompatibilityState != CompatUnknownSchema {
		t.Fatalf("unknown schema classification: %+v", unknown)
	}
	if strings.Contains(unknown.Reason, "AKIA_FAKE_SECRET_TOKEN") {
		t.Fatalf("unknown schema reason leaked an untrusted token: %q", unknown.Reason)
	}
	sidecar := ValidateDispositionSidecar([]byte(`{"target_path":"archive/checkpoints/x.json","disposition":"QUARANTINE","reason":"r","actor":"ship","timestamp":"2026-12-03T00:00:00Z"}`))
	if sidecar.Class != ClassValid || sidecar.SchemaID != SchemaCheckpointDispositionV1 || sidecar.NormalizedStatus != "quarantine" {
		t.Fatalf("disposition classification: %+v", sidecar)
	}
	for _, status := range []string{"ACTIVE", "RESOLVED", "SHIPPED", "SHIP"} {
		out := ClassifyBytes([]byte(rec(1, status, "h", fmt.Sprintf(`"context":{"status":%q}`, status))), OriginHarness)
		if !out.Blocking || out.Token != TokenRecordMalformed {
			t.Fatalf("OriginHarness accepted uppercase %q: %+v", status, out)
		}
	}
}
