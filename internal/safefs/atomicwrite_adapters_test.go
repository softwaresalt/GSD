package safefs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestR12CrossRuntimeProducerParity(t *testing.T) {
	const marker = "240.001-T:TestR12CrossRuntimeProducerParity"
	requireRuntimes := os.Getenv("GSD_REQUIRE_R12_RUNTIMES") == "1"
	pwshBin, pwshOK := firstAvailableRuntime("pwsh", "powershell.exe", "powershell")
	pythonBin, pythonOK := firstAvailableRuntime("python3", "python")
	nodeBin, nodeOK := firstAvailableRuntime("node")
	if requireRuntimes {
		for name, ok := range map[string]bool{"PowerShell": pwshOK, "Python": pythonOK, "Node": nodeOK} {
			if !ok {
				t.Fatalf("%s: required %s runtime is unavailable", marker, name)
			}
		}
	}

	large := bytes.Repeat([]byte("line-with-crlf\r\n"), 2800)
	fixtures := []struct {
		name string
		rel  string
		data []byte
	}{
		{name: "json_bom_crlf", rel: "docs/closure/evidence/out.json", data: []byte("\xef\xbb\xbf{\"ok\":true}\r\n\r\n")},
		{name: "yaml_lone_cr", rel: ".gsd/config.yaml", data: []byte("a: 1\rb: 2")},
		{name: "markdown_overwrite", rel: "docs/guide.md", data: []byte("\xef\xbb\xbf# Title\r\nBody")},
		{name: "spaces_and_brackets", rel: "sub dir [v1]/test file.json", data: []byte("\xef\xbb\xbf{\"v\":1}\r\n")},
		{name: "large_payload", rel: "docs/large.md", data: large},
		{name: "empty_payload", rel: "docs/empty.md"},
		{name: "bom_only_payload", rel: "docs/bom.md", data: []byte("\xef\xbb\xbf")},
		{name: "multiple_boms", rel: "docs/boms.md", data: []byte("\xef\xbb\xbf\xef\xbb\xbftext")},
		{name: "only_newlines", rel: "docs/nl.md", data: []byte("\r\n\n")},
		{name: "bat_crlf_exception", rel: "scripts/build.bat", data: []byte("\xef\xbb\xbf@echo off\necho hi\n\n")},
		{name: "dotfile_cmd_crlf_exception", rel: "scripts/.cmd", data: []byte("@echo off\recho ok")},
		{name: "raw_unmanaged", rel: "logs/stdout.raw", data: []byte("\xef\xbb\xbfraw\r\n\r\n")},
		{name: "dotfile_patch_unmanaged", rel: "diffs/.patch", data: []byte("diff --git a/x b/x\r\n")},
		{name: "golden_unmanaged", rel: "testdata/x.golden", data: []byte("\xef\xbb\xbfgolden\r\n")},
		{name: "archive_unmanaged", rel: ".backlogit/archive/244-S.md", data: []byte("\xef\xbb\xbf---\r\nid: 244-S\r\n---")},
		{name: "binary_nul_bytes", rel: "docs/has_nul.md", data: []byte("abc\x00def\r\n")},
		{name: "binary_invalid_utf8", rel: "docs/bad.md", data: []byte{0xff, 0xfe, '\r', '\n'}},
	}
	if len(fixtures) != 17 {
		t.Fatalf("%s: canonical fixture count = %d, want 17", marker, len(fixtures))
	}

	t.Setenv("GSD_MANAGED_WRITE_DST_PATH", filepath.Join(t.TempDir(), "overridden.txt"))
	t.Setenv("GSD_MANAGED_WRITE_REL_PATH", "overridden.txt")
	t.Setenv("NODE_OPTIONS", "--require=/definitely/not/a/module")
	t.Setenv("NODE_PATH", filepath.Join(t.TempDir(), "node-modules"))
	t.Setenv("NODE_EXTRA_CA_CERTS", filepath.Join(t.TempDir(), "certs.pem"))
	t.Setenv("NODE_REDIRECT_WARNINGS", filepath.Join(t.TempDir(), "warnings.log"))
	t.Setenv("PYTHONPATH", filepath.Join(t.TempDir(), "python-modules"))

	type producer struct {
		name string
		emit func(string, string, []byte) error
	}
	producers := []producer{{
		name: "Go",
		emit: func(root, rel string, data []byte) error {
			return AtomicWriteManagedTextForRelPath(filepath.Join(root, filepath.FromSlash(rel)), rel, data, 0o644)
		},
	}}
	if pwshOK {
		producers = append(producers, producer{
			name: "PowerShell",
			emit: func(root, rel string, data []byte) error {
				return WriteManagedTextViaPowerShell(context.Background(), pwshBin, filepath.Join(root, filepath.FromSlash(rel)), rel, data)
			},
		})
	}
	if pythonOK {
		producers = append(producers, producer{
			name: "Python",
			emit: func(root, rel string, data []byte) error {
				return WriteManagedTextInRootViaPython(context.Background(), pythonBin, root, rel, data)
			},
		})
	}
	if nodeOK {
		producers = append(producers, producer{
			name: "Node",
			emit: func(root, rel string, data []byte) error {
				return WriteManagedTextInRootViaNode(context.Background(), nodeBin, root, rel, data)
			},
		})
	}
	if requireRuntimes && len(producers) != 4 {
		t.Fatalf("%s: executed %d runtimes, want 4", marker, len(producers))
	}

	executed := make([]string, 0, len(producers))
	for _, producer := range producers {
		executed = append(executed, producer.name)
	}
	t.Logf("%s: executed_runtimes=%s", marker, strings.Join(executed, ","))

	for _, fixture := range fixtures {
		t.Run(fixture.name, func(t *testing.T) {
			var canonical string
			for _, producer := range producers {
				root := t.TempDir()
				dst := filepath.Join(root, filepath.FromSlash(fixture.rel))
				if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
					t.Fatal(err)
				}
				old := []byte("old destination\r\n")
				if err := os.WriteFile(dst, old, 0o644); err != nil {
					t.Fatal(err)
				}
				if err := producer.emit(root, fixture.rel, fixture.data); err != nil {
					t.Fatalf("%s: %s producer failed for %s: %v", marker, producer.name, fixture.rel, err)
				}
				got, err := os.ReadFile(dst)
				if err != nil {
					t.Fatal(err)
				}
				sum := sha256.Sum256(got)
				digest := hex.EncodeToString(sum[:])
				if canonical == "" {
					canonical = digest
				} else if digest != canonical {
					t.Fatalf("%s: %s SHA-256=%s, want Go=%s", marker, producer.name, digest, canonical)
				}
				expected := NormalizeManagedTextBytesForPath(fixture.rel, fixture.data)
				if !bytes.Equal(got, expected) {
					t.Fatalf("%s: %s output=%q, want %q", marker, producer.name, got, expected)
				}
				assertNoManagedWriteTemps(t, filepath.Dir(dst))
			}
		})
	}

	t.Run("script_contract_and_environment_sanitization", func(t *testing.T) {
		pythonScript := PythonWriteManagedTextScript()
		nodeScript := NodeWriteManagedTextScript()
		for needle, script := range map[string]string{
			"sys.stdin.buffer.read()":        pythonScript,
			"GSD_MANAGED_WRITE_STAGE_STDOUT": pythonScript,
			"sys.stdout.buffer.write":        pythonScript,
			"O_NOFOLLOW":                     pythonScript,
			"fs.readFileSync(0)":             nodeScript,
			"TextDecoder('utf-8', { fatal: true, ignoreBOM: true })": nodeScript,
			"process.stdout.write": nodeScript,
		} {
			if !strings.Contains(script, needle) {
				t.Fatalf("%s: script missing %q", marker, needle)
			}
		}
		root := t.TempDir()
		inside := filepath.Join(root, "tmp")
		outside := filepath.Join(t.TempDir(), "tmp")
		if err := os.MkdirAll(inside, 0o755); err != nil {
			t.Fatal(err)
		}
		input := []string{
			"PATH=ignored",
			"GSD_MANAGED_WRITE_DST_PATH=inherited",
			"NODE_OPTIONS=bad",
			"NODE_PATH=bad",
			"PYTHONPATH=bad",
			"TEMP=" + inside,
			"TMPDIR=" + outside,
		}
		got := managedWriteEnvironment(input, root, filepath.Join(root, "x"), "x")
		joined := strings.Join(got, "\n")
		if strings.Contains(joined, "NODE_OPTIONS=") || strings.Contains(joined, "NODE_PATH=") ||
			strings.Contains(joined, "PYTHONPATH=") || strings.Contains(joined, "TMPDIR=") {
			t.Fatalf("%s: inherited unsafe environment survived: %q", marker, got)
		}
		if !strings.Contains(joined, "TEMP="+inside) || strings.Count(joined, "GSD_MANAGED_WRITE_") != 3 {
			t.Fatalf("%s: sanitized environment omitted safe or required entries: %q", marker, got)
		}
	})

	t.Run("leaf_refusal_and_no_temp_leaks", func(t *testing.T) {
		for _, runtimeCase := range []struct {
			name string
			call func(string) error
		}{
			{
				name: "python",
				call: func(path string) error {
					return WriteManagedTextViaPython(context.Background(), "python3", path, "docs/refused.md", []byte("new\n"))
				},
			},
			{
				name: "node",
				call: func(path string) error {
					return WriteManagedTextViaNode(context.Background(), "node", path, "docs/refused.md", []byte("new\n"))
				},
			},
		} {
			if runtimeCase.name == "python" && !pythonOK || runtimeCase.name == "node" && !nodeOK {
				continue
			}
			t.Run(runtimeCase.name, func(t *testing.T) {
				root := t.TempDir()
				target := filepath.Join(root, "target.md")
				link := filepath.Join(root, "link.md")
				dir := filepath.Join(root, "directory.md")
				if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
					t.Fatal(err)
				}
				if err := os.Mkdir(dir, 0o755); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(target, link); err == nil {
					if err := runtimeCase.call(link); !errors.Is(err, ErrPathEscape) {
						t.Fatalf("%s: symlink error = %v, want ErrPathEscape", marker, err)
					}
				}
				if err := runtimeCase.call(dir); !errors.Is(err, ErrPathEscape) {
					t.Fatalf("%s: directory error = %v, want ErrPathEscape", marker, err)
				}
				assertNoManagedWriteTemps(t, root)
				got, err := os.ReadFile(target)
				if err != nil || string(got) != "keep\n" {
					t.Fatalf("%s: symlink target changed: %q, %v", marker, got, err)
				}
				if runtime.GOOS != "windows" {
					fifo := filepath.Join(root, "fifo.md")
					if _, err := exec.LookPath("mkfifo"); err == nil {
						if err := exec.Command("mkfifo", fifo).Run(); err != nil {
							t.Fatal(err)
						}
						if err := runtimeCase.call(fifo); !errors.Is(err, ErrPathEscape) {
							t.Fatalf("%s: FIFO error = %v, want ErrPathEscape", marker, err)
						}
					}
				}
			})
		}
	})

	t.Run("root_open_nofollow_identity_swap", func(t *testing.T) {
		if runtime.GOOS == "windows" || !pythonOK {
			t.Skip("POSIX symlink swap requires Python")
		}
		container := t.TempDir()
		workspace := filepath.Join(container, "workspace")
		moved := filepath.Join(container, "moved")
		outside := filepath.Join(container, "outside")
		for _, path := range []string{workspace, outside} {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		oldHook := managedWriteRootOpenHook
		managedWriteRootOpenHook = func(root string) {
			if err := os.Rename(root, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, root); err != nil {
				t.Fatal(err)
			}
		}
		defer func() { managedWriteRootOpenHook = oldHook }()
		err := WriteManagedTextInRootViaPython(context.Background(), pythonBin, workspace, "note.md", []byte("new\n"))
		managedWriteRootOpenHook = oldHook
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: root swap error = %v, want ErrPathEscape", marker, err)
		}
		assertPathBytes(t, filepath.Join(outside, "note.md"), nil, false)
		assertNoManagedWriteTemps(t, moved)
	})

	t.Run("descendant_symlink_ancestor_swap_host_handoff", func(t *testing.T) {
		if runtime.GOOS == "windows" || !pythonOK {
			t.Skip("POSIX ancestor swap requires Python")
		}
		root := t.TempDir()
		child := filepath.Join(root, "child")
		moved := filepath.Join(root, "moved-child")
		outside := filepath.Join(root, "outside")
		for _, path := range []string{child, outside} {
			if err := os.Mkdir(path, 0o700); err != nil {
				t.Fatal(err)
			}
		}
		original := filepath.Join(child, "note.md")
		if err := os.WriteFile(original, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		oldHook := managedWriteCommitHook
		managedWriteCommitHook = func(string) {
			if err := os.Rename(child, moved); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(outside, child); err != nil {
				t.Fatal(err)
			}
		}
		defer func() { managedWriteCommitHook = oldHook }()
		err := WriteManagedTextInRootViaPython(context.Background(), pythonBin, root, "child/note.md", []byte("new\n"))
		managedWriteCommitHook = oldHook
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: descendant swap error = %v, want ErrPathEscape", marker, err)
		}
		assertPathBytes(t, filepath.Join(moved, "note.md"), []byte("old\n"), true)
		assertPathBytes(t, filepath.Join(outside, "note.md"), nil, false)
		assertNoManagedWriteTemps(t, moved)
	})

	t.Run("cooperative_descendant_move_preserves_precommit_destination", func(t *testing.T) {
		if runtime.GOOS == "windows" || !nodeOK {
			t.Skip("POSIX cooperative move requires Node")
		}
		root := t.TempDir()
		child := filepath.Join(root, "child")
		moved := filepath.Join(root, "moved")
		if err := os.Mkdir(child, 0o700); err != nil {
			t.Fatal(err)
		}
		original := filepath.Join(child, "note.md")
		if err := os.WriteFile(original, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		oldHook := managedWriteCommitHook
		managedWriteCommitHook = func(string) {
			if err := os.Rename(child, moved); err != nil {
				t.Fatal(err)
			}
		}
		defer func() { managedWriteCommitHook = oldHook }()
		err := WriteManagedTextInRootViaNode(context.Background(), nodeBin, root, "child/note.md", []byte("new\n"))
		managedWriteCommitHook = oldHook
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: cooperative move error = %v, want ErrPathEscape", marker, err)
		}
		assertPathBytes(t, filepath.Join(moved, "note.md"), []byte("old\n"), true)
		assertNoManagedWriteTemps(t, moved)
	})

	t.Run("cooperative_competing_writers_are_serialized_without_leaks", func(t *testing.T) {
		if !pythonOK {
			t.Skip("cooperative writer regression requires Python")
		}
		root := t.TempDir()
		target := filepath.Join(root, "note.md")
		if err := os.WriteFile(target, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		firstHook := make(chan struct{})
		releaseFirst := make(chan struct{})
		var hookOnce sync.Once
		oldHook := managedWriteCommitHook
		managedWriteCommitHook = func(path string) {
			if path != target {
				return
			}
			hookOnce.Do(func() {
				close(firstHook)
				<-releaseFirst
			})
		}
		defer func() { managedWriteCommitHook = oldHook }()

		type result struct {
			name string
			err  error
		}
		results := make(chan result, 2)
		go func() {
			results <- result{name: "writer-one", err: WriteManagedTextInRootViaPython(
				context.Background(), pythonBin, root, "note.md", []byte("writer one\n"),
			)}
		}()
		<-firstHook
		go func() {
			results <- result{name: "writer-two", err: WriteManagedTextInRootViaPython(
				context.Background(), pythonBin, root, "note.md", []byte("writer two\n"),
			)}
		}()

		deadline := time.Now().Add(2 * time.Second)
		for {
			entries, err := os.ReadDir(root)
			if err != nil {
				t.Fatal(err)
			}
			temps := 0
			for _, entry := range entries {
				if strings.Contains(entry.Name(), ".tmp.") {
					temps++
				}
			}
			if temps == 2 {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("%s: second writer did not stage before the deadline", marker)
			}
			time.Sleep(5 * time.Millisecond)
		}
		close(releaseFirst)
		first, second := <-results, <-results
		successes := 0
		conflicts := 0
		for _, outcome := range []result{first, second} {
			switch {
			case outcome.err == nil:
				successes++
			case errors.Is(outcome.err, ErrPathEscape):
				conflicts++
			default:
				t.Fatalf("%s: %s: unexpected cooperative writer result: %v", marker, outcome.name, outcome.err)
			}
		}
		if successes != 1 || conflicts != 1 {
			t.Fatalf("%s: writer outcomes=%#v %#v", marker, first, second)
		}
		managedWriteCommitHook = oldHook
		assertNoManagedWriteTemps(t, root)
		got, err := os.ReadFile(target)
		if err != nil || string(got) != "writer one\n" {
			t.Fatalf("%s: committed bytes=%q err=%v", marker, got, err)
		}
	})

	t.Run("temporary replacement immediately before rename is refused", func(t *testing.T) {
		if !pythonOK {
			t.Skip("managed producer regression requires Python")
		}
		root := t.TempDir()
		target := filepath.Join(root, "note.md")
		if err := os.WriteFile(target, []byte("old\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		oldHook := managedWritePreRenameHook
		var displaced string
		managedWritePreRenameHook = func(_ string, tmpLeaf string) {
			tmpPath := filepath.Join(root, tmpLeaf)
			displaced = filepath.Join(root, "displaced-"+tmpLeaf)
			if err := os.Rename(tmpPath, displaced); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(tmpPath, []byte("replacement\n"), 0o600); err != nil {
				t.Fatal(err)
			}
		}
		defer func() { managedWritePreRenameHook = oldHook }()
		err := WriteManagedTextInRootViaPython(context.Background(), pythonBin, root, "note.md", []byte("new\n"))
		managedWritePreRenameHook = oldHook
		if !errors.Is(err, ErrPathEscape) {
			t.Fatalf("%s: replaced temporary error = %v, want ErrPathEscape", marker, err)
		}
		assertPathBytes(t, target, []byte("old\n"), true)
		if displaced != "" {
			_ = os.Remove(displaced)
		}
		assertNoManagedWriteTemps(t, root)
	})

	t.Run("posix_untrusted_parent_and_descendant_refusal", func(t *testing.T) {
		if runtime.GOOS == "windows" || !pythonOK {
			t.Skip("POSIX trust regression requires Python")
		}
		t.Run("parent", func(t *testing.T) {
			parent := filepath.Join(t.TempDir(), "writable-parent")
			root := filepath.Join(parent, "workspace")
			if err := os.MkdirAll(root, 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(parent, 0o777); err != nil {
				t.Fatal(err)
			}
			err := WriteManagedTextInRootViaPython(context.Background(), pythonBin, root, "note.md", []byte("new\n"))
			if !errors.Is(err, ErrPathEscape) {
				t.Fatalf("%s: untrusted parent error = %v, want ErrPathEscape", marker, err)
			}
			assertNoManagedWriteTemps(t, root)
		})
		t.Run("descendant", func(t *testing.T) {
			root := t.TempDir()
			child := filepath.Join(root, "child")
			if err := os.Mkdir(child, 0o777); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(child, 0o777); err != nil {
				t.Fatal(err)
			}
			err := WriteManagedTextInRootViaPython(context.Background(), pythonBin, root, "child/note.md", []byte("new\n"))
			if !errors.Is(err, ErrPathEscape) {
				t.Fatalf("%s: untrusted descendant error = %v, want ErrPathEscape", marker, err)
			}
			assertNoManagedWriteTemps(t, child)
		})
	})
}

func TestR12CrossRuntimeProducerAPIShape(t *testing.T) {
	_ = PythonWriteManagedTextScript
	_ = NodeWriteManagedTextScript
	_ = WriteManagedTextViaPython
	_ = WriteManagedTextInRootViaPython
	_ = WriteManagedTextViaNode
	_ = WriteManagedTextInRootViaNode
}

func TestPOSIXPreRenameRejectsMovedDescendant(t *testing.T) {
	const marker = "240.001-T:TestPOSIXPreRenameRejectsMovedDescendant"
	if runtime.GOOS == "windows" {
		t.Skip("POSIX descendant move regression")
	}
	root := t.TempDir()
	child := filepath.Join(root, "child")
	moved := filepath.Join(root, "moved-child")
	if err := os.Mkdir(child, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(child, "note.md")
	if err := os.WriteFile(target, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	pin, err := openManagedWritePin(root, "child/note.md")
	if err != nil {
		t.Fatal(err)
	}
	defer pin.close()

	oldHook := managedWritePreRenameHook
	managedWritePreRenameHook = func(_, _ string) {
		if err := os.Rename(child, moved); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { managedWritePreRenameHook = oldHook }()

	err = commitManagedTextOutput(pin, []byte("new\n"))
	if !errors.Is(err, ErrPathEscape) {
		t.Fatalf("%s: moved descendant error = %v, want ErrPathEscape", marker, err)
	}
	assertPathBytes(t, filepath.Join(moved, "note.md"), []byte("old\n"), true)
	assertNoManagedWriteTemps(t, moved)
}

func TestPOSIXRenameAndRollbackOrderingContract(t *testing.T) {
	const marker = "240.001-T:TestPOSIXRenameAndRollbackOrderingContract"
	source, err := os.ReadFile("atomicwrite_adapters_unix.go")
	if err != nil {
		t.Fatal(err)
	}
	text := string(source)
	commitStart := strings.Index(text, "func commitManagedTextAdapterPOSIX(")
	rollbackStart := strings.Index(text, "func rollbackManagedWritePOSIX(")
	if commitStart < 0 || rollbackStart < 0 || rollbackStart <= commitStart {
		t.Fatalf("%s: POSIX commit or rollback function not found", marker)
	}
	commit := text[commitStart:rollbackStart]
	hook := strings.Index(commit, "managedWritePreRenameHook(pin.destinationPath, tmpLeaf)")
	ancestorCheck := strings.Index(commit, "pin.verifyAncestors()")
	rename := strings.Index(commit, "unix.Renameat(parentFD, tmpLeaf, parentFD, pin.leafName)")
	if hook < 0 || ancestorCheck <= hook || rename <= ancestorCheck {
		t.Fatalf("%s: pinned ancestors must be revalidated after the hook and before Renameat", marker)
	}

	rollback := text[rollbackStart:]
	backupRename := strings.Index(rollback, "unix.Renameat(parentFD, backupLeaf, parentFD, pin.leafName)")
	destinationUnlink := strings.Index(rollback, "unix.Unlinkat(parentFD, pin.leafName, 0)")
	if backupRename < 0 || destinationUnlink <= backupRename ||
		!strings.Contains(rollback, "if pin.leafStat != nil {") {
		t.Fatalf("%s: original destination must be restored by replace-rename before the no-original unlink path", marker)
	}
}

func firstAvailableRuntime(candidates ...string) (string, bool) {
	for _, candidate := range candidates {
		resolved, err := resolveManagedRuntime(runtimeNameForCandidate(candidate), candidate)
		if err == nil {
			return resolved, true
		}
		if _, err := exec.LookPath(candidate); err == nil && !isWindowsStorePythonAlias(candidate) {
			return candidate, true
		}
	}
	return "", false
}

func runtimeNameForCandidate(candidate string) string {
	lower := strings.ToLower(filepath.Base(candidate))
	if strings.Contains(lower, "python") {
		return "python"
	}
	return "node"
}

func assertNoManagedWriteTemps(t *testing.T, dir string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return
		}
		t.Fatal(err)
	}
	for _, entry := range entries {
		name := entry.Name()
		if strings.Contains(name, ".tmp.") || strings.Contains(name, ".bak.") || strings.Contains(name, ".managed-write.lock") {
			t.Fatalf("managed-write temporary leaked in %s: %s", dir, name)
		}
	}
}

func assertPathBytes(t *testing.T, path string, want []byte, mustExist bool) {
	t.Helper()
	got, err := os.ReadFile(path)
	if !mustExist {
		if err == nil {
			t.Fatalf("unexpected file %s with bytes %q", path, got)
		}
		return
	}
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, want) {
		t.Fatalf("%s = %q, want %q", path, got, want)
	}
}
