package preprci

import (
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/ops"
)

func TestGenericCIGatesMarkdownAndLineHygiene(t *testing.T) {
	t.Run("markdown frontmatter and H1", func(t *testing.T) {
		ws, base := genericGateRepo(t, map[string][]byte{
			".gitattributes": []byte("*.md text eol=lf\n"),
			"baseline.md":    []byte("# baseline\n"),
		})
		for _, tc := range []struct {
			name string
			data string
			pass bool
		}{
			{name: "valid body H1", data: "---\ntitle: \"# metadata\"\n---\n# body\n", pass: true},
			{name: "invalid frontmatter", data: "---\ntitle: [broken\n---\n# body\n", pass: false},
			{name: "multiple body H1", data: "# one\n# two\n", pass: false},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if err := os.WriteFile(filepath.Join(ws, "fixture.md"), []byte(tc.data), 0o600); err != nil {
					t.Fatal(err)
				}
				commitAllPrePR(t, ws, "fixture")
				report, err := RunGenericCIGates(context.Background(), ws, base)
				if err != nil {
					t.Fatal(err)
				}
				if report.Pass != tc.pass {
					t.Fatalf("report=%#v want pass=%v", report, tc.pass)
				}
			})
		}
	})

	for _, tc := range []struct {
		name string
		data []byte
	}{
		{name: "invalid UTF-8", data: []byte{0xff, '\n'}},
		{name: "BOM", data: append([]byte{0xef, 0xbb, 0xbf}, []byte("text\n")...)},
		{name: "CR byte", data: []byte("one\r\ntwo\r\n")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws, base := genericGateRepo(t, map[string][]byte{
				".gitattributes": []byte("*.txt text eol=lf\n"),
			})
			commitRawGenericGateBlob(t, ws, "fixture.txt", tc.data)
			commitGenericGateIndex(t, ws, "candidate")
			report, err := RunGenericCIGates(context.Background(), ws, base)
			if err != nil {
				t.Fatal(err)
			}
			if report.Pass {
				t.Fatalf("invalid managed text passed: %#v", report)
			}
		})
	}
}

func TestGenericCIGatesRejectsLeadingHyphenMergeBase(t *testing.T) {
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	for _, mergeBase := range []string{"", " ", "-bad", " \t--output=bad"} {
		report, err := RunGenericCIGates(context.Background(), ws, mergeBase)
		if err == nil {
			t.Fatalf("mergeBase %q accepted: %#v", mergeBase, report)
		}
	}
}

func TestGenericCIGatesFiltersUnmanagedBinaryBeforeBlobFetch(t *testing.T) {
	large := bytes.Repeat([]byte{0xff}, genericGateMaxBlobBytes+1)
	ws, base := genericGateRepo(t, map[string][]byte{
		".gitattributes": []byte("*.bin -text\n"),
		"old.txt":        []byte("before\n"),
	})
	if err := os.Rename(filepath.Join(ws, "old.txt"), filepath.Join(ws, "renamed.txt")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "large.bin"), large, 0o600); err != nil {
		t.Fatal(err)
	}
	commitAllPrePR(t, ws, "candidate")

	original := genericGateExecFixedArgv
	t.Cleanup(func() { genericGateExecFixedArgv = original })
	var blobFetches int
	genericGateExecFixedArgv = func(ctx context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
		if len(spec.Argv) >= 3 && spec.Argv[0] == "git" && spec.Argv[2] == "cat-file" {
			blobFetches++
		}
		return original(ctx, spec)
	}
	report, err := RunGenericCIGates(context.Background(), ws, base)
	if err != nil || !report.Pass {
		t.Fatalf("large unmanaged binary rejected: report=%#v err=%v", report, err)
	}
	if blobFetches != 0 {
		t.Fatalf("unmanaged binary entered blob fetch: %d cat-file calls", blobFetches)
	}
}

func TestGenericCIGatesBatchesGitAndSharesBlobs(t *testing.T) {
	ws, base := genericGateRepo(t, map[string][]byte{
		".gitattributes": []byte("*.txt text eol=lf\n"),
	})
	for i := range 24 {
		rel := filepath.Join(ws, "docs", "file-"+strconv.Itoa(i)+".txt")
		if err := os.MkdirAll(filepath.Dir(rel), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(rel, []byte("shared\n"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commitAllPrePR(t, ws, "candidate")

	original := genericGateExecFixedArgv
	t.Cleanup(func() { genericGateExecFixedArgv = original })
	counts := map[string]int{}
	var catStdin string
	genericGateExecFixedArgv = func(ctx context.Context, spec ops.ExecSpec) (ops.ExecResult, error) {
		for _, command := range []string{"diff", "check-attr", "ls-tree", "cat-file"} {
			for _, arg := range spec.Argv {
				if arg == command {
					counts[command]++
					break
				}
			}
		}
		if containsArg(spec.Argv, "cat-file") {
			data, err := io.ReadAll(spec.Stdin)
			if err != nil {
				t.Fatal(err)
			}
			catStdin = string(data)
			spec.Stdin = strings.NewReader(catStdin)
		}
		return original(ctx, spec)
	}
	report, err := RunGenericCIGates(context.Background(), ws, base)
	if err != nil || !report.Pass {
		t.Fatalf("batched report=%#v err=%v", report, err)
	}
	for _, command := range []string{"diff", "check-attr", "ls-tree", "cat-file"} {
		if counts[command] != 1 {
			t.Fatalf("%s calls=%d want 1; counts=%v", command, counts[command], counts)
		}
	}
	oidLines := strings.Fields(catStdin)
	if len(oidLines) != 1 || len(oidLines[0]) != 40 {
		t.Fatalf("cat-file stdin is not one shared OID: %q", catStdin)
	}
}

func genericGateRepo(t *testing.T, files map[string][]byte) (workspace, base string) {
	t.Helper()
	ws := t.TempDir()
	mustGitInitPrePR(t, ws)
	for rel, data := range files {
		path := filepath.Join(ws, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	commitAllPrePR(t, ws, "baseline")
	return ws, gitSkillCPath(t, ws, "rev-parse", "HEAD")
}

func commitRawGenericGateBlob(t *testing.T, workspace, rel string, data []byte) {
	t.Helper()
	run := func(argv []string, stdin io.Reader) ops.ExecResult {
		t.Helper()
		result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
			Allowlist: []string{"git"}, Argv: argv, Dir: workspace, Env: os.Environ(),
			WorkspaceRoot: workspace, Stdin: stdin,
		})
		if err != nil || result.ExitCode != 0 {
			t.Fatalf("%v: err=%v stderr=%s", argv, err, result.Stderr)
		}
		return result
	}
	oid := strings.TrimSpace(string(run([]string{"git", "hash-object", "-w", "--stdin"}, bytes.NewReader(data)).Stdout))
	run([]string{"git", "update-index", "--add", "--cacheinfo", "100644," + oid + "," + rel}, nil)
}

func commitGenericGateIndex(t *testing.T, workspace, message string) {
	t.Helper()
	result, err := ops.ExecFixedArgv(context.Background(), ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "commit", "-qm", message},
		Dir: workspace, Env: os.Environ(), WorkspaceRoot: workspace,
	})
	if err != nil || result.ExitCode != 0 {
		t.Fatalf("git commit: err=%v stderr=%s", err, result.Stderr)
	}
}

func containsArg(args []string, want string) bool {
	for _, arg := range args {
		if arg == want {
			return true
		}
	}
	return false
}
