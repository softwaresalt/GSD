package checkpoint

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"reflect"
	"sort"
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
	if !spec.MCP || len(spec.Params) != 0 {
		t.Fatalf("scan must be MCP-projectable with no parameters: %+v", spec)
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
	if rep.Blocking.Count != 1 || rep.Blocking.Files[0] != "archive/checkpoints/old.json" {
		t.Fatalf("the archived hintless active record must block: %+v", rep.Blocking)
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
