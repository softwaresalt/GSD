package checkpoint

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// Invariant-based live-corpus audit (172.007-T). NO cardinality is pinned: record
// counts change on every checkpoint-writing session, so the live count is
// observed and reported, never asserted against a literal.

func liveCorpus(t *testing.T) Report {
	t.Helper()
	rep, err := Scan(repoRoot)
	if err != nil {
		t.Fatalf("live corpus scan: %v", err)
	}
	return rep
}

// Invariants 1-4 over the live store.
func TestLiveCorpusInvariants(t *testing.T) {
	rep := liveCorpus(t)

	// 1. Every record classifies into exactly one bucket; none is unclassified.
	seen := map[string]int{}
	for _, f := range rep.Valid.Files {
		seen[f]++
	}
	for _, f := range rep.Legacy.Files {
		seen[f]++
	}
	for _, f := range rep.Blocking.Files {
		seen[f]++
	}
	if len(seen) != rep.Total || len(rep.Records) != rep.Total {
		t.Fatalf("every record must land in exactly one bucket: buckets=%d total=%d", len(seen), rep.Total)
	}
	for f, n := range seen {
		if n != 1 {
			t.Errorf("%s is in %d buckets", f, n)
		}
	}
	for _, r := range rep.Records {
		if !validClass(r.Class) {
			t.Errorf("unclassified record %+v", r)
		}
	}

	// 2. The fail-closed bucket is empty: a non-empty bucket means startup halts.
	if rep.Blocking.Count != 0 {
		t.Fatalf("the fail-closed bucket must be empty, got %v", rep.Blocking.Files)
	}

	// 3. Every legacy record is TERMINAL; a non-terminal record is never legacy.
	for _, f := range rep.Legacy.Files {
		status := recordStatus(t, filepath.Join(repoRoot, ".backlogit", filepath.FromSlash(f)))
		if !IsTerminalStatus(status) {
			t.Errorf("legacy record %s is in non-terminal status %q", f, status)
		}
	}

	// 4. Total and deterministic: two runs yield identical results.
	if again := liveCorpus(t); !reflect.DeepEqual(rep, again) {
		t.Error("classification must be deterministic over the same corpus")
	}

	// 6. The legacy set is enumerated by filename and count; the count is
	// OBSERVED AND REPORTED, never asserted against a literal.
	legacy := append([]string(nil), rep.Legacy.Files...)
	sort.Strings(legacy)
	t.Logf("live corpus: total=%d valid=%d legacy=%d blocking=%d", rep.Total, rep.Valid.Count, rep.Legacy.Count, rep.Blocking.Count)
	t.Logf("legacy set (%d): %v", len(legacy), legacy)
}

func recordStatus(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Status string `json:"status"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatalf("%s: %v", path, err)
	}
	return doc.Status
}

// 5. The legacy set cannot silently grow: a record authored AFTER activation
// (harness origin, resume_hint required) can never enter it. Expressed over
// authorship, not cardinality.
func TestNewlyAuthoredRecordsNeverEnterTheLegacySet(t *testing.T) {
	for name, doc := range map[string]string{
		"hint missing":    rec(1, "resolved", nil),
		"hint empty":      rec(1, "resolved", ""),
		"hint whitespace": rec(1, "resolved", "   "),
		"completion only": `{"schema_version":1,"agent":"ship","session_id":"s","phase":"complete","status":"resolved"}`,
	} {
		t.Run(name, func(t *testing.T) {
			out := ClassifyBytes([]byte(doc), OriginHarness)
			if !out.Blocking {
				t.Fatalf("a newly authored hintless record must be refused at author time: %+v", out)
			}
			if out.Class == ClassLegacyNoSchemaVersion || out.Token == TokenLegacyHintlessResolved {
				t.Fatalf("a newly authored record can never be legacy: %+v", out)
			}
		})
	}
	// The same bytes written by a historical author remain classifiable as legacy,
	// which is exactly why only the harness-origin gate can stop growth.
	if out := ClassifyBytes([]byte(rec(1, "resolved", nil)), OriginHistorical); out.Class != ClassLegacyNoSchemaVersion {
		t.Fatalf("control: historical hintless terminal record is legacy, got %+v", out)
	}
}

// Synthetic corpora cover shapes the live corpus may not hold today.
func TestSyntheticCorpusCoversEveryShape(t *testing.T) {
	ws, _ := corpus(t, map[string]string{
		"valid.json":                 rec(1, "resolved", "Resume at 172.007-T."),
		"non-terminal-hintless.json": rec(1, "active", nil),
		"whitespace-hint.json":       rec(1, "queued", "  \t"),
		"abandoned.json":             rec(1, "abandoned", nil),
		"legacy-no-schema.json":      rec(nil, "shipped", "old but fine"),
		"future-schema.json":         rec(2, "resolved", "h"),
	})
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]Token{
		"checkpoints/valid.json":                 TokenNone,
		"checkpoints/non-terminal-hintless.json": TokenActiveHintless,
		"checkpoints/whitespace-hint.json":       TokenActiveHintless,
		"checkpoints/abandoned.json":             TokenLegacyHintlessResolved,
		"checkpoints/legacy-no-schema.json":      TokenNone,
		"checkpoints/future-schema.json":         TokenRecordMalformed,
	}
	for _, r := range rep.Records {
		if r.Token != want[r.File] {
			t.Errorf("%s: token %q, want %q", r.File, r.Token, want[r.File])
		}
	}
	if rep.Total != len(want) {
		t.Fatalf("no record may be unclassified: %d of %d", rep.Total, len(want))
	}
	// Abandoned is terminal: legacy (reported), never blocking.
	for _, f := range rep.Blocking.Files {
		if f == "checkpoints/abandoned.json" || f == "checkpoints/legacy-no-schema.json" || f == "checkpoints/valid.json" {
			t.Errorf("%s must never block", f)
		}
	}
	if rep.Blocking.Count != 3 {
		t.Errorf("blocking set must be the two hintless non-terminal records and the future schema, got %v", rep.Blocking.Files)
	}
}

// No committed checkpoint is modified, repaired, recreated or resolved by the audit.
func TestAuditNeverWritesToTheLiveStore(t *testing.T) {
	dir := filepath.Join(repoRoot, ".backlogit", "checkpoints")
	before := dirFingerprint(t, dir)
	_ = liveCorpus(t)
	if after := dirFingerprint(t, dir); !reflect.DeepEqual(before, after) {
		t.Fatal("the live checkpoint store changed during the audit")
	}
}

func dirFingerprint(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		b, _ := os.ReadFile(p)
		out[p] = sha256LF(string(b))
		return nil
	})
	return out
}
