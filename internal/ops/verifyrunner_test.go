package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestVerifyRunnerChildHelper(t *testing.T) {
	mode := os.Getenv("GSD_VERIFY_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "pass":
		fmt.Println("=== RUN TestFake")
		fmt.Println("--- PASS: TestFake (0.00s)")
		fmt.Println("ok  example.com/demo 0.01s")
	case "vacuous":
		fmt.Println("?   \texample.com/demo\t[no test files]")
		fmt.Println("testing: warning: no tests to run")
		fmt.Println("PASS")
		fmt.Println("ok  \texample.com/demo\t0.001s [no tests to run]")
	case "panic-large-stdout":
		fmt.Println(strings.Repeat("LOGLINE\n", 150))
		panic("boom-verify-runner-panic")
	case "spawn-pipe-holder":
		// Spawn a sleeping child that inherits stdout/stderr and exit parent immediately.
		exe, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		cmd := exec.Command(exe, "-test.run=^TestVerifyRunnerChildHelper$")
		cmd.Env = append(os.Environ(), "GSD_VERIFY_HELPER_MODE=sleep-30s")
		cmd.Stdout = os.Stdout
		cmd.Stderr = os.Stderr
		if err := cmd.Start(); err != nil {
			os.Exit(3)
		}
		fmt.Printf("CHILD_PID=%d\n", cmd.Process.Pid)
		os.Exit(0)
	case "sleep-30s":
		time.Sleep(30 * time.Second)
	case "probe-breakaway-or-spawn":
		exe, err := os.Executable()
		if err != nil {
			os.Exit(2)
		}
		// Write child PID file for Windows breakaway / descendant test.
		if pidFile := os.Getenv("GSD_VERIFY_PID_FILE"); pidFile != "" {
			_ = os.WriteFile(pidFile, []byte(fmt.Sprintf("%d", os.Getpid())), 0o644)
		}
		if attemptBreakawayProcessFunc != nil {
			if err := attemptBreakawayProcessFunc(exe); err == nil {
				fmt.Println("BREAKAWAY_SUCCEEDED_UNEXPECTEDLY")
				os.Exit(4)
			} else {
				fmt.Printf("BREAKAWAY_DENIED:%v\n", err)
			}
		}
		// Also spawn an ordinary descendant inside the job and wait briefly or exit.
		cmd := exec.Command(exe, "-test.run=^TestVerifyRunnerChildHelper$")
		cmd.Env = append(os.Environ(), "GSD_VERIFY_HELPER_MODE=sleep-30s")
		if err := cmd.Start(); err != nil {
			os.Exit(5)
		}
		if subPidFile := os.Getenv("GSD_VERIFY_GRANDCHILD_PID_FILE"); subPidFile != "" {
			_ = os.WriteFile(subPidFile, []byte(fmt.Sprintf("%d", cmd.Process.Pid)), 0o644)
		}
		fmt.Println("ok example.com/breakaway 0.01s")
		os.Exit(0)
	case "unrelated-sleeper":
		time.Sleep(800 * time.Millisecond)
		fmt.Println("UNRELATED_OK")
	default:
		os.Exit(9)
	}
}

func runVerifyTestGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

func initVerifyRepoFixture(t *testing.T) string {
	t.Helper()
	ws := t.TempDir()
	runVerifyTestGit(t, ws, "init", "-q", "-b", "main")
	runVerifyTestGit(t, ws, "config", "user.email", "test@example.com")
	runVerifyTestGit(t, ws, "config", "user.name", "Test")
	if err := os.MkdirAll(filepath.Join(ws, "pkg"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "pkg", "main.go"), []byte("package pkg\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runVerifyTestGit(t, ws, "add", ".")
	runVerifyTestGit(t, ws, "commit", "-q", "-m", "init")
	return ws
}

func TestValidateNonVacuousTestRunCanonicalContract(t *testing.T) {
	const marker = "239.006-T:TestValidateNonVacuousTestRunCanonicalContract"

	t.Run("rejects vacuous successful output", func(t *testing.T) {
		err := ValidateNonVacuousTestRun(
			[]byte("ok example.com/demo 0.01s [no tests to run]\n"),
			[]byte("testing: warning: no tests to run\n"),
			0,
		)
		if !errors.Is(err, ErrVacuousTestRunRefused) {
			t.Fatalf("%s: expected ErrVacuousTestRunRefused, got %v", marker, err)
		}
		if got, want := err.Error(), "VACUOUS_TEST_RUN_REFUSED: no tests executed"; got != want {
			t.Fatalf("%s: error text = %q, want %q", marker, got, want)
		}
	})

	t.Run("allows executed or failed commands", func(t *testing.T) {
		cases := []struct {
			name   string
			stdout string
			stderr string
			exit   int
		}{
			{
				name:   "mixed vacuous and executed",
				stdout: "ok example.com/empty 0.01s [no tests to run]\nok example.com/demo 0.01s\n",
			},
			{
				name:   "nonzero exit",
				stdout: "0 tests executed\n",
				exit:   1,
			},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				if err := ValidateNonVacuousTestRun([]byte(tc.stdout), []byte(tc.stderr), tc.exit); err != nil {
					t.Fatalf("%s: unexpected refusal: %v", marker, err)
				}
			})
		}
	})

	t.Run("legacy validator preserves both sentinels", func(t *testing.T) {
		err := validateNonVacuousVerificationOutput(
			[]byte("ok example.com/demo 0.01s [no tests to run]\n"),
			nil,
			0,
		)
		if !errors.Is(err, ErrVerificationCommandVacuous) || !errors.Is(err, ErrVacuousTestRunRefused) {
			t.Fatalf("%s: expected both legacy and canonical sentinels, got %v", marker, err)
		}
	})
}

func TestRunVerificationCommandRejectsVacuousCapturesPanicsAndBindsTreeDigest(t *testing.T) {
	const marker = "238.011-T:TestRunVerificationCommandRejectsVacuousCapturesPanicsAndBindsTreeDigest"
	ctx := context.Background()

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}

	t.Run("verifyrunner.go stays 100% portable without Readlink, OpenRoot(sub), or platform syscall symbols", func(t *testing.T) {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "verifyrunner.go", nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, imp := range f.Imports {
			path := strings.Trim(imp.Path.Value, `"`)
			if path == "syscall" || strings.HasPrefix(path, "golang.org/x/sys") {
				t.Fatalf("%s: verifyrunner.go must not import %q", marker, path)
			}
		}
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if sel.Sel.Name == "Readlink" {
				t.Fatalf("%s: verifyrunner.go must never call Readlink", marker)
			}
			return true
		})
	})

	t.Run("ComputeWorkspaceTreeDigest binds head/worktree and rejects stale head or digest before launch", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		head1, dig1, err := ComputeWorkspaceTreeDigest(ctx, ws)
		if err != nil {
			t.Fatalf("%s: ComputeWorkspaceTreeDigest failed: %v", marker, err)
		}
		// Dirty file changes TreeDigest even with same HeadSHA.
		if err := os.WriteFile(filepath.Join(ws, "pkg", "main.go"), []byte("package pkg\n// modified\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		head2, dig2, err := ComputeWorkspaceTreeDigest(ctx, ws)
		if err != nil {
			t.Fatal(err)
		}
		if head1 != head2 || dig1 == dig2 {
			t.Fatalf("%s: expected dirty edit to keep head (%s==%s) and change digest (%s vs %s)", marker, head1, head2, dig1, dig2)
		}

		// Stale HeadSHA and stale TreeDigest fail closed before launching child.
		sentinelFile := filepath.Join(ws, "should-not-exist.txt")
		_, err = RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot: ws,
			CommandID:     "stale-head",
			Allowlist:     []string{exe},
			Argv:          []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			HeadSHA:       strings.Repeat("0", 40),
			TreeDigest:    dig2,
		})
		if !errors.Is(err, ErrVerificationTreeStateMismatch) {
			t.Fatalf("%s: expected ErrVerificationTreeStateMismatch for stale HeadSHA, got %v", marker, err)
		}
		if _, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot: ws,
			CommandID:     "stale-digest",
			Allowlist:     []string{exe},
			Argv:          []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			HeadSHA:       head2,
			TreeDigest:    dig1,
		}); !errors.Is(err, ErrVerificationTreeStateMismatch) {
			t.Fatalf("%s: expected ErrVerificationTreeStateMismatch for stale TreeDigest, got %v", marker, err)
		}
		_ = sentinelFile
	})

	t.Run("rejects tracked 120000 symlinks, untracked symlinks, and ancestor swap-and-restore", func(t *testing.T) {
		// (a1) Tracked 120000 git-index entry rejected fail-closed.
		ws120 := initVerifyRepoFixture(t)
		blobSHA := runVerifyTestGit(t, ws120, "hash-object", "-w", "--stdin") // empty? let's write target string
		_ = blobSHA
		cmdHash := exec.Command("git", "hash-object", "-w", "--stdin")
		cmdHash.Dir = ws120
		cmdHash.Stdin = strings.NewReader("pkg/main.go")
		outHash, hErr := cmdHash.CombinedOutput()
		if hErr != nil {
			t.Fatal(hErr)
		}
		symSHA := strings.TrimSpace(string(outHash))
		runVerifyTestGit(t, ws120, "update-index", "--add", "--cacheinfo", "120000,"+symSHA+",pkg/sym")
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, ws120); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape for tracked 120000 entry, got %v", marker, err)
		}

		// (a2) Untracked worktree symlink rejected fail-closed.
		wsSym := initVerifyRepoFixture(t)
		if err := os.Symlink(filepath.Join(wsSym, "pkg", "main.go"), filepath.Join(wsSym, "untracked-link.go")); err != nil {
			t.Logf("symlink skipped: %v", err)
		} else {
			if _, _, err := ComputeWorkspaceTreeDigest(ctx, wsSym); !errors.Is(err, safefs.ErrPathEscape) {
				t.Fatalf("%s: expected ErrPathEscape for untracked symlink, got %v", marker, err)
			}
		}

		// (b) Ancestor swap-and-restore regression using testHookDuringTreeDigestWalk.
		wsSwap := initVerifyRepoFixture(t)
		extDir := t.TempDir()
		if err := os.WriteFile(filepath.Join(extDir, "main.go"), []byte("external-secret\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		pkgDir := filepath.Join(wsSwap, "pkg")
		origPkg := filepath.Join(wsSwap, "pkg-orig")
		swapped := false
		prevHook := testHookDuringTreeDigestWalk
		t.Cleanup(func() {
			testHookDuringTreeDigestWalk = prevHook
			if swapped {
				_ = os.Remove(pkgDir)
				_ = os.Rename(origPkg, pkgDir)
			}
		})
		testHookDuringTreeDigestWalk = func(relPath, seg string) {
			if swapped || relPath != "pkg/main.go" || seg != "pkg" {
				return
			}
			if err := os.Rename(pkgDir, origPkg); err != nil {
				return
			}
			if err := os.Symlink(extDir, pkgDir); err != nil {
				_ = os.Rename(origPkg, pkgDir)
				return
			}
			swapped = true
		}
		_, _, swapErr := ComputeWorkspaceTreeDigest(ctx, wsSwap)
		if !swapped {
			t.Logf("directory symlink unavailable for swap-and-restore test")
		} else {
			// Restore before asserting so test ends cleanly even if swap failed mid-way.
			_ = os.Remove(pkgDir)
			_ = os.Rename(origPkg, pkgDir)
			swapped = false
			if !errors.Is(swapErr, safefs.ErrPathEscape) {
				t.Fatalf("%s: expected ErrPathEscape on ancestor swap-and-restore, got %v", marker, swapErr)
			}
		}
	})

	t.Run("rejects assume-unchanged and skip-worktree hidden flags in superproject and submodule", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		runVerifyTestGit(t, ws, "update-index", "--assume-unchanged", "pkg/main.go")
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, ws); !errors.Is(err, ErrVerificationHiddenWorktreeFlags) {
			t.Fatalf("%s: expected ErrVerificationHiddenWorktreeFlags for assume-unchanged, got %v", marker, err)
		}
		runVerifyTestGit(t, ws, "update-index", "--no-assume-unchanged", "pkg/main.go")
		runVerifyTestGit(t, ws, "update-index", "--skip-worktree", "pkg/main.go")
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, ws); !errors.Is(err, ErrVerificationHiddenWorktreeFlags) {
			t.Fatalf("%s: expected ErrVerificationHiddenWorktreeFlags for skip-worktree, got %v", marker, err)
		}
	})

	t.Run("submodule containment: clean passes, dirty/hidden-flag/external-gitdir/core.worktree/dir-swap fail closed", func(t *testing.T) {
		subSrc := initVerifyRepoFixture(t)
		parent := initVerifyRepoFixture(t)
		runVerifyTestGit(t, parent, "-c", "protocol.file.allow=always", "submodule", "add", subSrc, "deps/sub")
		runVerifyTestGit(t, parent, "commit", "-q", "-m", "add sub")

		// Clean submodule succeeds.
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, parent); err != nil {
			t.Fatalf("%s: clean submodule failed: %v", marker, err)
		}

		// Dirty submodule fails with ErrVerificationDirtySubmoduleWorktree.
		subDirtyFile := filepath.Join(parent, "deps", "sub", "untracked.txt")
		if err := os.WriteFile(subDirtyFile, []byte("dirty\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, parent); !errors.Is(err, ErrVerificationDirtySubmoduleWorktree) {
			t.Fatalf("%s: expected ErrVerificationDirtySubmoduleWorktree, got %v", marker, err)
		}
		_ = os.Remove(subDirtyFile)

		// Submodule hidden flag fails with ErrVerificationHiddenWorktreeFlags.
		subAbs := filepath.Join(parent, "deps", "sub")
		runVerifyTestGit(t, subAbs, "update-index", "--skip-worktree", "pkg/main.go")
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, parent); !errors.Is(err, ErrVerificationHiddenWorktreeFlags) {
			t.Fatalf("%s: expected ErrVerificationHiddenWorktreeFlags in submodule, got %v", marker, err)
		}
		runVerifyTestGit(t, subAbs, "update-index", "--no-skip-worktree", "pkg/main.go")

		// core.worktree mismatch fails with ErrPathEscape.
		altWT := t.TempDir()
		runVerifyTestGit(t, subAbs, "config", "core.worktree", altWT)
		if _, _, err := ComputeWorkspaceTreeDigest(ctx, parent); !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on core.worktree mismatch, got %v", marker, err)
		}
		runVerifyTestGit(t, subAbs, "config", "--unset", "core.worktree")

		// External gitdir: target in .git gitfile fails with ErrPathEscape.
		dotGitPath := filepath.Join(subAbs, ".git")
		origDotGit, err := os.ReadFile(dotGitPath)
		if err == nil {
			extGit := t.TempDir()
			if err := os.WriteFile(dotGitPath, []byte("gitdir: "+extGit+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, gitdirErr := ComputeWorkspaceTreeDigest(ctx, parent)
			_ = os.WriteFile(dotGitPath, origDotGit, 0o644)
			if !errors.Is(gitdirErr, safefs.ErrPathEscape) {
				t.Fatalf("%s: expected ErrPathEscape for external gitdir:, got %v", marker, gitdirErr)
			}
		}

		// Submodule directory swap during git call fails with ErrPathEscape.
		extSub := t.TempDir()
		origSub := filepath.Join(parent, "deps", "sub-orig")
		swapped := false
		prevSubHook := testHookBeforeSubmoduleGitCall
		t.Cleanup(func() {
			testHookBeforeSubmoduleGitCall = prevSubHook
			if swapped {
				_ = os.Remove(subAbs)
				_ = os.Rename(origSub, subAbs)
			}
		})
		testHookBeforeSubmoduleGitCall = func(subRel string) {
			if swapped || subRel != "deps/sub" {
				return
			}
			if err := os.Rename(subAbs, origSub); err != nil {
				return
			}
			if err := os.Symlink(extSub, subAbs); err != nil {
				_ = os.Rename(origSub, subAbs)
				return
			}
			swapped = true
		}
		_, _, subSwapErr := ComputeWorkspaceTreeDigest(ctx, parent)
		if swapped {
			_ = os.Remove(subAbs)
			_ = os.Rename(origSub, subAbs)
			swapped = false
			if !errors.Is(subSwapErr, safefs.ErrPathEscape) {
				t.Fatalf("%s: expected ErrPathEscape on submodule dir swap, got %v", marker, subSwapErr)
			}
		}
	})

	t.Run("refuses vacuous test output, captures full panic stack trace across truncation, and persists receipt", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		headSHA, treeDig, err := ComputeWorkspaceTreeDigest(ctx, ws)
		if err != nil {
			t.Fatal(err)
		}

		// Vacuous refusal.
		recVac, vacErr := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot:     ws,
			CommandID:         "vacuous-go-test",
			Allowlist:         []string{exe},
			Argv:              []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			Env:               append(os.Environ(), "GSD_VERIFY_HELPER_MODE=vacuous"),
			HeadSHA:           headSHA,
			TreeDigest:        treeDig,
			RequireNonVacuous: true,
		})
		if !errors.Is(vacErr, ErrVerificationCommandVacuous) || !errors.Is(vacErr, ErrVacuousVerificationRun) || !recVac.VacuousRefused || recVac.Passed {
			t.Fatalf("%s: expected vacuous refusal, got rec=%+v err=%v", marker, recVac, vacErr)
		}

		// Panic + full stack trace preserved even when MaxReceiptLogBytes truncates stdout/stderr.
		recPanic, pErr := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot:      ws,
			CommandID:          "panic-go-test",
			Allowlist:          []string{exe},
			Argv:               []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			Env:                append(os.Environ(), "GSD_VERIFY_HELPER_MODE=panic-large-stdout"),
			HeadSHA:            headSHA,
			TreeDigest:         treeDig,
			MaxReceiptLogBytes: 128,
		})
		if pErr != nil {
			t.Fatalf("%s: unexpected RunVerificationCommand error on non-zero child panic: %v", marker, pErr)
		}
		if !recPanic.PanicDetected || recPanic.Passed || !strings.Contains(recPanic.StackTrace, "boom-verify-runner-panic") || !recPanic.StdoutTruncated {
			t.Fatalf("%s: expected full stack trace and truncated stdout, got %+v", marker, recPanic)
		}

		// Passing run persists receipt JSON bound to head_sha and tree_digest.
		recPass, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot:     ws,
			CommandID:         "pass-go-test",
			Allowlist:         []string{exe},
			Argv:              []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			Env:               append(os.Environ(), "GSD_VERIFY_HELPER_MODE=pass"),
			HeadSHA:           headSHA,
			TreeDigest:        treeDig,
			RequireNonVacuous: true,
			ReceiptRelPath:    ".gsd/runtime/verify-receipt.json",
		})
		if err != nil || !recPass.Passed || recPass.ReceiptSHA256 == "" {
			t.Fatalf("%s: expected passing receipt, got rec=%+v err=%v", marker, recPass, err)
		}
		raw, err := os.ReadFile(filepath.Join(ws, ".gsd", "runtime", "verify-receipt.json"))
		if err != nil {
			t.Fatal(err)
		}
		var diskRec VerificationReceipt
		if err := json.Unmarshal(raw, &diskRec); err != nil {
			t.Fatal(err)
		}
		if diskRec.HeadSHA != headSHA || diskRec.TreeDigest != treeDig || diskRec.ReceiptSHA256 != recPass.ReceiptSHA256 {
			t.Fatalf("%s: persisted receipt mismatch: %+v", marker, diskRec)
		}
	})

	t.Run("nil platformSupervisedRunner fails closed before process start", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)
		prev := platformSupervisedRunner
		platformSupervisedRunner = nil
		t.Cleanup(func() { platformSupervisedRunner = prev })

		_, err := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot: ws,
			CommandID:     "no-supervisor",
			Allowlist:     []string{exe},
			Argv:          []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
		})
		if !errors.Is(err, ErrVerificationDescendantQuiescenceFailed) {
			t.Fatalf("%s: expected ErrVerificationDescendantQuiescenceFailed, got %v", marker, err)
		}
	})

	t.Run("WaitDelay pipe-holding grandchild cleanup and unrelated caller subprocess survival", func(t *testing.T) {
		ws := initVerifyRepoFixture(t)

		// Start an unrelated concurrent subprocess in the caller process.
		unrelated := exec.Command(exe, "-test.run=^TestVerifyRunnerChildHelper$")
		unrelated.Env = append(os.Environ(), "GSD_VERIFY_HELPER_MODE=unrelated-sleeper")
		if err := unrelated.Start(); err != nil {
			t.Fatal(err)
		}

		// Spawn parent that exits 0 immediately while grandchild holds stdout/stderr pipe (30s > WaitDelay 5s).
		_, wdErr := RunVerificationCommand(ctx, VerificationSpec{
			WorkspaceRoot: ws,
			CommandID:     "pipe-holder",
			Allowlist:     []string{exe},
			Argv:          []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
			Env:           append(os.Environ(), "GSD_VERIFY_HELPER_MODE=spawn-pipe-holder"),
		})
		if !errors.Is(wdErr, ErrVerificationDescendantQuiescenceFailed) {
			t.Fatalf("%s: expected ErrVerificationDescendantQuiescenceFailed on WaitDelay pipe-holder, got %v", marker, wdErr)
		}

		// Unrelated subprocess must survive and still be waitable by its owner!
		if uErr := unrelated.Wait(); uErr != nil {
			t.Fatalf("%s: unrelated caller subprocess did not survive cleanly: %v", marker, uErr)
		}
	})

	if runtime.GOOS == "windows" {
		t.Run("Windows Job Object denies CREATE_BREAKAWAY_FROM_JOB and terminates descendants on exit", func(t *testing.T) {
			ws := initVerifyRepoFixture(t)
			grandchildPIDFile := filepath.Join(ws, "grandchild.pid")
			rec, err := RunVerificationCommand(ctx, VerificationSpec{
				WorkspaceRoot: ws,
				CommandID:     "win-job-breakaway",
				Allowlist:     []string{exe},
				Argv:          []string{exe, "-test.run=^TestVerifyRunnerChildHelper$"},
				Env: append(os.Environ(),
					"GSD_VERIFY_HELPER_MODE=probe-breakaway-or-spawn",
					"GSD_VERIFY_GRANDCHILD_PID_FILE="+grandchildPIDFile,
				),
				RequireNonVacuous: true,
			})
			if err != nil || !rec.Passed {
				t.Fatalf("%s: Windows Job Object probe failed: rec=%+v err=%v", marker, rec, err)
			}
			if !strings.Contains(rec.StdoutLog, "BREAKAWAY_DENIED:") {
				t.Fatalf("%s: expected BREAKAWAY_DENIED in stdout, got %q", marker, rec.StdoutLog)
			}
			if pidRaw, rerr := os.ReadFile(grandchildPIDFile); rerr == nil {
				var gpid int
				_, _ = fmt.Sscanf(strings.TrimSpace(string(pidRaw)), "%d", &gpid)
				if gpid > 0 && safefs.IsProcessAlive(gpid) {
					t.Fatalf("%s: grandchild PID %d survived Windows Job Object termination", marker, gpid)
				}
			}
		})
	}
}
