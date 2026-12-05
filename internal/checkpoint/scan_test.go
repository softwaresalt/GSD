package checkpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

// corpus writes a fixture store and returns the workspace and a content-hash map.
func corpus(t *testing.T, files map[string]string) (string, map[string]string) {
	t.Helper()
	ws := t.TempDir()
	hashes := map[string]string{}
	for name, body := range files {
		p := filepath.Join(ws, ".backlogit", "checkpoints", filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		sum := sha256.Sum256([]byte(body))
		hashes[p] = hex.EncodeToString(sum[:])
	}
	return ws, hashes
}

var fixtureCorpus = map[string]string{
	"valid.json":             rec(1, "resolved", "Resume at 172.005-T."),
	"legacy-hintless.json":   rec(1, "shipped", nil),
	"legacy-no-schema.json":  rec(nil, "abandoned", "ok"),
	"active-hintless.json":   rec(1, "active", " "),
	"queued-hintless.json":   rec(1, "queued", nil),
	"future-schema.json":     rec(2, "resolved", "h"),
	"torn.json":              `{"schema_version":1,"agent":"ship","context":{"a":`,
	"archive/old-valid.json": rec(1, "resolved", "archived hint"),
	"archive/old-torn.json":  `{"schema_version":1,"status":"re`,
	"unknown-status.json":    rec(1, "paused", "h"),
	"duplicate-keys.json":    `{"schema_version":1,"schema_version":1,"status":"active","agent":"ship","session_id":"s","phase":"p","resume_hint":"h"}`,
}

func TestScanClassifiesEveryRecordIntoExactlyOneBucket(t *testing.T) {
	ws, _ := corpus(t, fixtureCorpus)
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Total != len(fixtureCorpus) || len(rep.Records) != len(fixtureCorpus) {
		t.Fatalf("no record may be skipped: total=%d records=%d want=%d", rep.Total, len(rep.Records), len(fixtureCorpus))
	}
	if rep.Valid.Count+rep.Legacy.Count+rep.Blocking.Count != rep.Total {
		t.Fatalf("buckets must partition the corpus: %+v", rep)
	}
	for _, r := range rep.Records {
		if !validClass(r.Class) {
			t.Errorf("unclassified record %+v", r)
		}
	}
	wantLegacy := []string{"checkpoints/legacy-hintless.json", "checkpoints/legacy-no-schema.json"}
	got := append([]string(nil), rep.Legacy.Files...)
	sort.Strings(got)
	if !reflect.DeepEqual(got, wantLegacy) || rep.Legacy.Count != 2 {
		t.Fatalf("legacy set enumerated by filename and count: got %v (%d), want %v", got, rep.Legacy.Count, wantLegacy)
	}
	tokens := map[string]Token{}
	for _, r := range rep.Records {
		tokens[r.File] = r.Token
	}
	if tokens["checkpoints/active-hintless.json"] != TokenActiveHintless || tokens["checkpoints/queued-hintless.json"] != TokenActiveHintless {
		t.Errorf("non-terminal hintless must be CHECKPOINT_ACTIVE_HINTLESS: %v", tokens)
	}
	for _, f := range []string{"future-schema.json", "torn.json", "unknown-status.json", "duplicate-keys.json", "archive/old-torn.json"} {
		f = "checkpoints/" + f
		if tokens[f] != TokenRecordMalformed {
			t.Errorf("%s must be CHECKPOINT_RECORD_MALFORMED, got %q", f, tokens[f])
		}
	}
	if rep.Blocking.Count != 7 || rep.ExitCode() != ScanExitBlocking {
		t.Fatalf("blocking set must cover both branches with the distinct exit: %+v exit=%d", rep.Blocking, rep.ExitCode())
	}
}

// A minimal terminal record carrying only a status is a report-only legacy
// record (Startup Recovery Step 2 exemption), never a blocking anomaly.
func TestScanMinimalResolvedRecordIsLegacyNotBlocking(t *testing.T) {
	ws, _ := corpus(t, map[string]string{"minimal.json": `{"status":"resolved"}`})
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocking.Count != 0 || rep.ExitCode() != 0 {
		t.Fatalf("minimal resolved record must not block: %+v exit=%d", rep.Blocking, rep.ExitCode())
	}
	if !reflect.DeepEqual(rep.Legacy.Files, []string{"checkpoints/minimal.json"}) {
		t.Fatalf("minimal resolved record must be legacy: %+v", rep)
	}
}

func TestScanNeverRewritesAndIsDeterministic(t *testing.T) {
	ws, hashes := corpus(t, fixtureCorpus)
	a, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := Scan(ws)
	if !reflect.DeepEqual(a, b) {
		t.Fatal("scan must be deterministic over the same corpus")
	}
	for p, want := range hashes {
		body, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("record removed: %s", p)
		}
		sum := sha256.Sum256(body)
		if hex.EncodeToString(sum[:]) != want {
			t.Fatalf("historical record rewritten: %s", p)
		}
	}
}

func TestScanCleanCorpusExitsZero(t *testing.T) {
	ws, _ := corpus(t, map[string]string{
		"a.json": rec(1, "resolved", "hint"),
		"b.json": rec(1, "shipped", nil),
	})
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocking.Count != 0 || rep.ExitCode() != 0 || rep.Legacy.Count != 1 || rep.Valid.Count != 1 {
		t.Fatalf("unexpected report %+v", rep)
	}
}

func TestScanFailsClosedOnLinkedStoreAndReportsLinkedSubdirectory(t *testing.T) {
	real := corpusDir(t, map[string]string{"a.json": rec(1, "resolved", "hint")})
	t.Run("symlinked store root is an error", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(real, filepath.Join(ws, ".backlogit", "checkpoints")); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		if _, err := Scan(ws); err == nil {
			t.Fatal("a symlinked store must fail closed, not scan as empty")
		}
	})
	t.Run("store path that is a file is an error", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(ws, ".backlogit", "checkpoints"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := Scan(ws); err == nil {
			t.Fatal("a non-directory store must fail closed")
		}
	})
	t.Run("missing store is an empty corpus", func(t *testing.T) {
		ws := t.TempDir()
		if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
			t.Fatal(err)
		}
		rep, err := Scan(ws)
		if err != nil || rep.Total != 0 || rep.ExitCode() != 0 {
			t.Fatalf("only a genuinely missing store is empty: %+v %v", rep, err)
		}
	})
	t.Run("symlinked subdirectory is a blocking record", func(t *testing.T) {
		ws, _ := corpus(t, map[string]string{"valid.json": rec(1, "resolved", "hint")})
		link := filepath.Join(ws, ".backlogit", "checkpoints", "archive")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		rep, err := Scan(ws)
		if err != nil {
			t.Fatal(err)
		}
		if rep.Blocking.Count != 1 || rep.Blocking.Files[0] != "checkpoints/archive" || rep.ExitCode() != ScanExitBlocking {
			t.Fatalf("a linked subdirectory must be reported blocking, not skipped: %+v", rep)
		}
	})
}

func corpusDir(t *testing.T, files map[string]string) string {
	t.Helper()
	ws, _ := corpus(t, files)
	return filepath.Join(ws, ".backlogit", "checkpoints")
}

func TestScanOriginIsNotAParameter(t *testing.T) {
	spec := ScanSpec()
	if !spec.MCP || len(spec.Params) != 1 || spec.Params[0].Name != "strict_archive" || spec.Params[0].Required {
		t.Fatalf("scan must expose only optional strict_archive, never origin: %+v", spec)
	}
}

func TestScanClassifiesASymlinkedRecordAsBlockingNeverFollowed(t *testing.T) {
	ws, _ := corpus(t, map[string]string{"real.json": rec(1, "resolved", "hint")})
	outside := filepath.Join(t.TempDir(), "outside.json")
	if err := os.WriteFile(outside, []byte(rec(1, "resolved", "outside hint")), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(ws, ".backlogit", "checkpoints", "linked.json")
	if err := os.Symlink(outside, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Total != 2 || rep.Blocking.Count != 1 || rep.Blocking.Files[0] != "checkpoints/linked.json" {
		t.Fatalf("a symlinked record must be reported blocking, not followed or skipped: %+v", rep)
	}
}

func writeAt(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestScanCoversArchiveCheckpointsWithDisjointIdentifiers(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	writeAt(t, filepath.Join(root, "checkpoints", "live.json"), rec(1, "resolved", "hint"))
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "old.json"), rec(1, "active", nil))
	writeAt(t, filepath.Join(root, "checkpoints", "archive", "checkpoints", "old.json"), rec(1, "resolved", "nested hint"))
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, r := range rep.Records {
		ids = append(ids, r.File)
	}
	want := []string{"archive/checkpoints/old.json", "checkpoints/archive/checkpoints/old.json", "checkpoints/live.json"}
	if !reflect.DeepEqual(ids, want) || rep.Total != 3 {
		t.Fatalf("identifiers must be store-rooted and disjoint: got %v want %v", ids, want)
	}
	if rep.ArchivedUnresolved.Count != 1 || rep.ArchivedUnresolved.Files[0] != "archive/checkpoints/old.json" || rep.Blocking.Count != 0 {
		t.Fatalf("the archived hintless active record must be unresolved and non-blocking by default: %+v", rep)
	}
}

func TestScanFailsClosedOnLinkedArchive(t *testing.T) {
	real := corpusDir(t, map[string]string{"a.json": rec(1, "resolved", "hint")})
	for _, tc := range []struct{ name, link string }{
		{"archive", "archive"},
		{"archive/checkpoints", filepath.Join("archive", "checkpoints")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, _ := corpus(t, map[string]string{"valid.json": rec(1, "resolved", "hint")})
			root := filepath.Join(ws, ".backlogit")
			if tc.name == "archive/checkpoints" {
				if err := os.MkdirAll(filepath.Join(root, "archive"), 0o755); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.Symlink(real, filepath.Join(root, tc.link)); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			if _, err := Scan(ws); err == nil {
				t.Fatal("a symlinked archive must fail closed")
			}
		})
	}
}

func TestScanSeparatesDispositionSidecarsAndAmendments(t *testing.T) {
	ws := t.TempDir()
	targetPath := "archive/checkpoints/history/session.json"
	targetAbs := filepath.Join(ws, ".backlogit", filepath.FromSlash(targetPath))
	targetBytes := []byte(`{"schema_version":1,"status":"resolved"}`)
	writeAt(t, targetAbs, string(targetBytes))
	targetSHA := sha256Hex(targetBytes)

	amendmentPath := filepath.Join(ws, ".backlogit", "archive", "checkpoint-amendments", "history", "session.json.amendment.json")
	writeAt(t, amendmentPath, `{"schema_id":"checkpoint-amendment","schema_version":"1.0.0","target_path":"`+targetPath+`","target_sha256":"`+targetSHA+`","target_record_type":"checkpoint","source_schema_id":"gsd-checkpoint-v1","target_compatibility_view":"ARCHIVED_VALID","overlay":{"status":"resolved","resume_hint":"operator-reviewed terminal projection"},"assumptions":["archive evidence is authoritative"],"evidence":"operator review","actor":"ship","applied_at_utc":"2026-12-03T23:00:00Z","reason":"archive disposition"}`)
	sidecarPath := filepath.Join(ws, ".backlogit", "archive", "checkpoints", "history", "session.disposition.json")
	writeAt(t, sidecarPath, `{"target_path":"`+targetPath+`","disposition":"resolve","reason":"reviewed","actor":"ship","disposed_at_utc":"2026-12-03T23:00:00Z","original_sha256":"`+targetSHA+`"}`)

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	data := scanReportMap(t, rep)
	assertCount := func(key string, want int) {
		items, ok := data[key].([]any)
		if !ok || len(items) != want {
			t.Fatalf("U9:%s: %s evidence = %#v, want count %d", t.Name(), key, data[key], want)
		}
	}
	assertCount("sidecars", 1)
	assertCount("amendments", 1)
	assertCount("repairs", 0)
	if rep.Total != 1 {
		t.Fatalf("U9:%s: sidecars and amendments must not enter checkpoint total: total=%d", t.Name(), rep.Total)
	}
	encoded, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), "ARCHIVED_AMENDED") || !strings.Contains(string(encoded), targetSHA) {
		t.Fatalf("U9:%s: amended audit projection missing: %s", t.Name(), encoded)
	}
}

func TestScanArchiveBlockingModesAndSessionAttestation(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "old.json"), rec(1, "active", nil))
	t.Chdir(ws)

	defaultRep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	defaultJSON := scanReportJSON(t, defaultRep)
	if defaultRep.ExitCode() != 0 || !strings.Contains(defaultJSON, "ARCHIVED_UNRESOLVED") {
		t.Fatalf("U9:%s:default: archive unresolved must be non-blocking: %s", t.Name(), defaultJSON)
	}

	result, err := ScanSpec().Handler(t.Context(), map[string]any{"strict_archive": true})
	if err != nil {
		t.Fatal(err)
	}
	strictJSON, err := json.Marshal(result.Data)
	if err != nil {
		t.Fatal(err)
	}
	if result.OK || result.Outcome != OutcomeScanBlocking || !strings.Contains(string(strictJSON), `"blocking"`) {
		t.Fatalf("U9:%s:strict: archive unresolved must block: %+v", t.Name(), result)
	}
}

func TestScanRejectsMisplacedArchiveRecordTypesInAllModes(t *testing.T) {
	for _, tc := range []struct {
		name string
		rel  string
	}{
		{"live disposition", "checkpoints/live.disposition.json"},
		{"live amendment", "checkpoints/live.amendment.json"},
		{"live repair", "checkpoints/live.repair.json"},
		{"archived checkpoint amendment", "archive/checkpoints/live.amendment.json"},
		{"archived checkpoint repair", "archive/checkpoints/live.repair.json"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(tc.rel)), `{}`)
			rep, err := Scan(ws)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Blocking.Count == 0 || rep.ExitCode() != ScanExitBlocking {
				t.Fatalf("U9:%s:%s: misplaced archive record type did not block: %+v", t.Name(), tc.name, rep)
			}
		})
	}
}

func TestScanRejectsOrphanAndMismatchedArchiveEvidence(t *testing.T) {
	for _, tc := range []struct {
		name string
		rel  string
		body string
	}{
		{
			name: "orphan amendment",
			rel:  "archive/checkpoint-amendments/orphan.json.amendment.json",
			body: `{"schema_id":"checkpoint-amendment","schema_version":"1.0.0","target_path":"archive/checkpoints/orphan.json","target_sha256":"` + strings.Repeat("0", 64) + `","target_record_type":"checkpoint","source_schema_id":"gsd-checkpoint-v1","target_compatibility_view":"ARCHIVED_VALID","overlay":{"status":"resolved"},"assumptions":["reviewed"],"evidence":"review","actor":"ship","applied_at_utc":"2026-12-03T23:00:00Z","reason":"reviewed"}`,
		},
		{
			name: "mismatched amendment target",
			rel:  "archive/checkpoint-amendments/wrong.json.amendment.json",
			body: `{"schema_id":"checkpoint-amendment","schema_version":"1.0.0","target_path":"archive/checkpoints/other.json","target_sha256":"` + strings.Repeat("0", 64) + `","target_record_type":"checkpoint","source_schema_id":"gsd-checkpoint-v1","target_compatibility_view":"ARCHIVED_VALID","overlay":{"status":"resolved"},"assumptions":["reviewed"],"evidence":"review","actor":"ship","applied_at_utc":"2026-12-03T23:00:00Z","reason":"reviewed"}`,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			writeAt(t, filepath.Join(ws, ".backlogit", filepath.FromSlash(tc.rel)), tc.body)
			rep, err := Scan(ws)
			if err != nil {
				t.Fatal(err)
			}
			if rep.Blocking.Count == 0 {
				t.Fatalf("U9:%s:%s: invalid archive evidence did not block: %+v", t.Name(), tc.name, rep)
			}
		})
	}
}

func TestScanDispositionHashContinuity(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	targetPath := "archive/checkpoints/torn.json"
	torn := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"cut`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(torn))
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "torn.disposition.json"),
		`{"target_path":"`+targetPath+`","disposition":"resolve","reason":"reviewed","actor":"ship","disposed_at_utc":"2026-12-03T23:00:00Z","original_sha256":"`+sha256Hex(torn)+`"}`)
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(scanReportJSON(t, rep), "CHECKPOINT_AMENDMENT_INTEGRITY_FAILED") {
		t.Fatalf("U9:%s: matching sidecar hash rejected: %+v", t.Name(), rep)
	}

	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), `{"schema_version":1,"status":"resolved","resume_hint":"repaired"}`)
	rep, err = Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Blocking.Count == 0 {
		t.Fatalf("U9:%s: unattested sidecar hash change did not block: %+v", t.Name(), rep)
	}
}

func TestScanDispositionHashContinuityThroughRepairAttestation(t *testing.T) {
	ws := t.TempDir()
	root := filepath.Join(ws, ".backlogit")
	targetPath := "archive/checkpoints/torn.json"
	original := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"cut`)
	repaired := []byte(`{"schema_version":1,"status":"resolved","resume_hint":"repaired"}`)
	writeAt(t, filepath.Join(root, filepath.FromSlash(targetPath)), string(repaired))
	writeAt(t, filepath.Join(root, "archive", "checkpoints", "torn.disposition.json"),
		`{"target_path":"`+targetPath+`","disposition":"resolve","reason":"reviewed","actor":"ship","disposed_at_utc":"2026-12-03T23:00:00Z","original_sha256":"`+sha256Hex(original)+`"}`)
	record := u8RepairRecord("archive/checkpoint-repairs/torn.json.repair.json", RepairHop{
		HopIndex: 0, Producer: "backlogit", ProducerVersion: "1.12.0",
		PreRepairSHA256: sha256Hex(original), PostRepairSHA256: sha256Hex(repaired),
		RepairKind: "truncated_json_recovery", RepairReason: "recover terminal JSON",
		RepairedAtUTC: "2026-12-03T23:00:00Z",
	})
	encoded, err := json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	repairPath := filepath.Join(root, "archive", "checkpoint-repairs", "torn.json.repair.json")
	writeAt(t, repairPath, string(encoded))

	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != 0 || len(rep.Repairs) != 1 || rep.Repairs[0].RepairHops != 1 {
		t.Fatalf("U9:%s: attested sidecar repair did not resolve: %+v", t.Name(), rep)
	}

	record.Hops[0].PostRepairSHA256 = strings.Repeat("0", 64)
	encoded, err = json.Marshal(record)
	if err != nil {
		t.Fatal(err)
	}
	writeAt(t, repairPath, string(encoded))
	rep, err = Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	if rep.ExitCode() != ScanExitBlocking {
		t.Fatalf("U9:%s: tampered repair chain did not block: %+v", t.Name(), rep)
	}
}

func TestScanStrictArchiveConfigIsMonotonic(t *testing.T) {
	ws := t.TempDir()
	writeAt(t, filepath.Join(ws, ".backlogit", "archive", "checkpoints", "old.json"), rec(1, "active", nil))
	writeAt(t, filepath.Join(ws, ".gsd", "config.yaml"), "checkpoints:\n  strict_archive: true\n")

	spec := ScanSpec()
	if len(spec.Params) != 1 || spec.Params[0].Name != "strict_archive" || spec.Params[0].Type != "boolean" {
		t.Fatalf("U9:%s: strict_archive must be the sole optional boolean parameter: %+v", t.Name(), spec.Params)
	}
	t.Chdir(ws)
	result, err := spec.Handler(t.Context(), map[string]any{"strict_archive": false})
	if err != nil {
		t.Fatal(err)
	}
	if result.OK {
		t.Fatalf("U9:%s: caller false downgraded configured strict archive: %+v", t.Name(), result)
	}
}

func TestScanReportNeverLeaksRawOperatorContent(t *testing.T) {
	const secret = "AKIA_FAKE_SECRET_TOKEN_9A2F"
	ws, _ := corpus(t, map[string]string{
		"status.json":    `{"schema_version":2,"status":"` + secret + `"}`,
		"key.json":       `{"` + secret + `":"value","status":"resolved"}`,
		"malformed.json": `{"status":"resolved","note":"` + secret,
	})
	rep, err := Scan(ws)
	if err != nil {
		t.Fatal(err)
	}
	encoded := scanReportJSON(t, rep)
	if strings.Contains(encoded, secret) {
		t.Fatalf("U9:%s: report leaked raw operator content: %s", t.Name(), encoded)
	}
}

func scanReportMap(t *testing.T, rep Report) map[string]any {
	t.Helper()
	raw := scanReportJSON(t, rep)
	var data map[string]any
	if err := json.Unmarshal([]byte(raw), &data); err != nil {
		t.Fatal(err)
	}
	return data
}

func scanReportJSON(t *testing.T, rep Report) string {
	t.Helper()
	raw, err := json.Marshal(rep)
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}
