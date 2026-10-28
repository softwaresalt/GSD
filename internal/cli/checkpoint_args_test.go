package cli

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/checkpoint"
)

func writeFile(t *testing.T, path, body string) string {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func payloadWithContext(ctxJSON string) string {
	return `{"schema_version":1,"agent":"ship","session_id":"s1","phase":"build","resume_hint":"Resume at 172.005-T.","context":` + ctxJSON + `}`
}

// assertRefused asserts a hardening failure: non-zero exit, no delegated call,
// and nothing written into the checkpoint store.
func assertRefused(t *testing.T, f *fakeRunner, ws string, rc int, stderr string) {
	t.Helper()
	if rc == 0 {
		t.Fatalf("expected non-zero exit, stderr=%q", stderr)
	}
	if len(f.calls) != 0 {
		t.Fatalf("delegated create must never be reached, got %v", f.calls)
	}
	entries, _ := os.ReadDir(filepath.Join(ws, ".backlogit", "checkpoints"))
	if len(entries) != 0 {
		t.Fatalf("nothing may be written on failure, found %d entries", len(entries))
	}
}

func TestMutuallyExclusiveInputOptions(t *testing.T) {
	ws := newWorkspace(t)
	file := writeFile(t, filepath.Join(ws, "p.json"), goodPayload)
	for name, args := range map[string][]string{
		"both":    {"--state-dump-file", file, "--state-dump-json", goodPayload},
		"neither": {},
	} {
		t.Run(name, func(t *testing.T) {
			var f fakeRunner
			f.install(t)
			rc, _, errs := runCmd(t, ws, append([]string{"checkpoint", "create"}, args...)...)
			assertRefused(t, &f, ws, rc, errs)
		})
	}
}

func TestNoShapeGuessing(t *testing.T) {
	ws := newWorkspace(t)
	writeFile(t, filepath.Join(ws, "x.json"), goodPayload)
	t.Run("json-looking value as file path", func(t *testing.T) {
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", goodPayload)
		assertRefused(t, &f, ws, rc, errs)
	})
	t.Run("path-looking value as json", func(t *testing.T) {
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-json", "./x.json")
		assertRefused(t, &f, ws, rc, errs)
	})
}

func TestOriginIsNotAPublicOption(t *testing.T) {
	ws := newWorkspace(t)
	for _, args := range [][]string{
		{"--origin", "historical", "--state-dump-json", goodPayload},
		{"--origin=harness", "--state-dump-json", goodPayload},
		{"--state-dump-json", goodPayload, "--origin", "historical"},
	} {
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, append([]string{"checkpoint", "create"}, args...)...)
		assertRefused(t, &f, ws, rc, errs)
		if rc != 2 {
			t.Errorf("unknown option must be a usage error (2), got %d", rc)
		}
	}
	rc, out, errs := runCmd(t, ws, "checkpoint", "help")
	if rc != 0 || strings.Contains(strings.ToLower(out+errs), "--origin") {
		t.Fatalf("help must not advertise --origin (rc=%d): %q", rc, out+errs)
	}
}

func TestFileContainment(t *testing.T) {
	ws := newWorkspace(t)
	outside := writeFile(t, filepath.Join(t.TempDir(), "out.json"), goodPayload)
	rel, _ := filepath.Rel(ws, outside)
	for name, path := range map[string]string{
		"absolute outside": outside,
		"traversal":        filepath.Join("..", filepath.Base(filepath.Dir(outside)), "out.json"),
		"relative escape":  rel,
	} {
		t.Run(name, func(t *testing.T) {
			var f fakeRunner
			f.install(t)
			rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", path)
			assertRefused(t, &f, ws, rc, errs)
		})
	}
	t.Run("contained regular file accepted", func(t *testing.T) {
		var f fakeRunner
		f.install(t)
		in := writeFile(t, filepath.Join(ws, "sub", "in.json"), goodPayload)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", in)
		if rc != 0 || len(f.calls) != 1 {
			t.Fatalf("rc=%d calls=%d stderr=%q", rc, len(f.calls), errs)
		}
	})
}

func TestNonRegularAndLinkComponentsRejected(t *testing.T) {
	ws := newWorkspace(t)
	real := filepath.Join(ws, "real")
	writeFile(t, filepath.Join(real, "p.json"), goodPayload)
	if err := os.MkdirAll(filepath.Join(ws, "adir"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Run("directory", func(t *testing.T) {
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", "adir")
		assertRefused(t, &f, ws, rc, errs)
	})
	t.Run("symlinked file", func(t *testing.T) {
		link := filepath.Join(ws, "flink.json")
		if err := os.Symlink(filepath.Join(real, "p.json"), link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", "flink.json")
		assertRefused(t, &f, ws, rc, errs)
	})
	t.Run("symlinked directory component", func(t *testing.T) {
		link := filepath.Join(ws, "dlink")
		if err := os.Symlink(real, link); err != nil {
			t.Skipf("symlinks unavailable: %v", err)
		}
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", filepath.Join("dlink", "p.json"))
		assertRefused(t, &f, ws, rc, errs)
	})
	t.Run("junction component", func(t *testing.T) {
		if runtime.GOOS != "windows" {
			t.Skip("junctions are Windows-only")
		}
		j := filepath.Join(ws, "jct")
		if out, err := exec.Command("cmd", "/c", "mklink", "/J", j, real).CombinedOutput(); err != nil {
			t.Skipf("junction unavailable: %v %s", err, out)
		}
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", filepath.Join("jct", "p.json"))
		assertRefused(t, &f, ws, rc, errs)
	})
}

func TestBoundsEachIndependent(t *testing.T) {
	deep := strings.Repeat("[", checkpoint.MaxNestingDepth+2) + strings.Repeat("]", checkpoint.MaxNestingDepth+2)
	manyStrings := make([]string, 1000)
	for i := range manyStrings {
		manyStrings[i] = `"` + strings.Repeat("a", 70) + `"`
	}
	manyInts := make([]string, checkpoint.MaxCollectionLen+1)
	for i := range manyInts {
		manyInts[i] = "1"
	}
	cases := []struct {
		name string
		ctx  string
		code string
	}{
		{"serialized size", `{"a":[` + strings.Join(manyStrings, ",") + `]}`, "BOUND_SIZE"},
		{"nesting depth", `{"a":` + deep + `}`, "BOUND_DEPTH"},
		{"string length", `{"s":"` + strings.Repeat("a", checkpoint.MaxStringLen+1) + `"}`, "BOUND_STRING"},
		{"collection length", `{"a":[` + strings.Join(manyInts, ",") + `]}`, "BOUND_COLLECTION"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := newWorkspace(t)
			var f fakeRunner
			f.install(t)
			rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-json", payloadWithContext(c.ctx))
			assertRefused(t, &f, ws, rc, errs)
			if !strings.Contains(errs, c.code) {
				t.Fatalf("stderr must carry its own message %s, got %q", c.code, errs)
			}
			for _, other := range cases {
				if other.code != c.code && strings.Contains(errs, other.code) {
					t.Fatalf("bound %s leaked message %s: %q", c.code, other.code, errs)
				}
			}
		})
	}
	t.Run("at the limit accepted", func(t *testing.T) {
		ws := newWorkspace(t)
		var f fakeRunner
		f.install(t)
		ctx := fmt.Sprintf(`{"s":"%s","a":[%s]}`, strings.Repeat("a", checkpoint.MaxStringLen), strings.Join(manyInts[:checkpoint.MaxCollectionLen], ","))
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-json", payloadWithContext(ctx))
		if rc != 0 || len(f.calls) != 1 {
			t.Fatalf("limits are inclusive: rc=%d calls=%d stderr=%q", rc, len(f.calls), errs)
		}
	})
}

func TestArgvDisciplineAndTerminator(t *testing.T) {
	hostile := `{"schema_version":1,"agent":"ship","session_id":"a$(calc);b&c|d` + "`x`" + `","phase":"-rf","resume_hint":"--not-a-flag resume","context":{}}`
	t.Run("fixed argv, metacharacters and leading hyphens are plain values", func(t *testing.T) {
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, newWorkspace(t), "checkpoint", "create", "--state-dump-json", hostile)
		if rc != 0 || len(f.calls) != 1 {
			t.Fatalf("rc=%d calls=%d stderr=%q", rc, len(f.calls), errs)
		}
		argv := f.calls[0]
		if len(argv) != 5 {
			t.Fatalf("argv must be a fixed vector of 5 elements, got %v", argv)
		}
		for _, frag := range []string{`a$(calc);b&c|d`, `"phase":"-rf"`, `--not-a-flag resume`} {
			if !strings.Contains(argv[4], frag) {
				t.Errorf("payload fragment %q lost in %q", frag, argv[4])
			}
		}
		for _, sh := range []string{"sh", "bash", "cmd", "powershell", "pwsh"} {
			if argv[0] == sh {
				t.Fatalf("shell executable %q on the exec path", sh)
			}
		}
	})
	t.Run("leading-hyphen file name is a value", func(t *testing.T) {
		ws := newWorkspace(t)
		writeFile(t, filepath.Join(ws, "-lead.json"), goodPayload)
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-file", "-lead.json")
		if rc != 0 || len(f.calls) != 1 {
			t.Fatalf("rc=%d calls=%d stderr=%q", rc, len(f.calls), errs)
		}
	})
	t.Run("terminator honoured", func(t *testing.T) {
		ws := newWorkspace(t)
		var f fakeRunner
		f.install(t)
		if rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-json", goodPayload, "--"); rc != 0 || len(f.calls) != 1 {
			t.Fatalf("trailing -- must be accepted: rc=%d calls=%d stderr=%q", rc, len(f.calls), errs)
		}
		var g fakeRunner
		g.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--", "--state-dump-json", goodPayload)
		assertRefused(t, &g, ws, rc, errs)
	})
	t.Run("stray positional rejected", func(t *testing.T) {
		ws := newWorkspace(t)
		var f fakeRunner
		f.install(t)
		rc, _, errs := runCmd(t, ws, "checkpoint", "create", "--state-dump-json", goodPayload, "--", "extra")
		assertRefused(t, &f, ws, rc, errs)
	})
}
