package docsonlycheck

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBaselineAndCompletionPhasesWithCleanSubmoduleGitlink(t *testing.T) {
	const marker = "231.010-T:TestBaselineAndCompletionPhasesWithCleanSubmoduleGitlink"
	root := t.TempDir()
	source := filepath.Join(root, "source")
	repo := filepath.Join(root, "repo")
	for _, dir := range []string{source, repo} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	write := func(dir, rel, content string) {
		t.Helper()
		path := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	for _, dir := range []string{source, repo} {
		git(dir, "init")
		git(dir, "config", "user.email", "test@example.com")
		git(dir, "config", "user.name", "Test")
	}
	write(source, "file.txt", "first\n")
	git(source, "add", ".")
	git(source, "commit", "-m", "first")
	first := git(source, "rev-parse", "HEAD")
	write(source, "file.txt", "second\n")
	git(source, "commit", "-am", "second")
	second := git(source, "rev-parse", "HEAD")
	if first == second {
		t.Fatal("fixture commits must differ")
	}

	write(repo, "docs/guide.md", "# Guide\n")
	write(repo, ".backlogit/queue/010-F.md", "---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nF\n")
	write(repo, ".backlogit/queue/010.001-T.md", "---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nT\n")
	write(repo, ".backlogit/queue/010-S.md", "---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nS\n")
	git(repo, "-c", "protocol.file.allow=always", "submodule", "add", source, "module")
	git(repo, "add", ".")
	git(repo, "commit", "-m", "initial")
	submodule := filepath.Join(repo, "module")
	git(submodule, "checkout", "--detach", first)
	if got := git(submodule, "status", "--porcelain=v1", "--untracked-files=all", "--no-renames"); got != "" {
		t.Fatalf("fixture submodule is not clean: %s", got)
	}
	if got := git(repo, "ls-files", "--stage", "module"); !strings.HasPrefix(got, "160000 "+second+" ") {
		t.Fatalf("fixture index is not the other gitlink: %s", got)
	}

	fingerprint, ok := GitlinkWorktreeFingerprint(repo, "module")
	baseline := BaselinePhase(repo, []string{"docs/guide.md"}, "docs", ".backlogit")
	completion := CompletionPhase(repo, []string{"docs/guide.md"}, "docs", ".backlogit", baseline.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if !ok || fingerprint != "160000 "+first {
		t.Fatalf("%s: fingerprint = %q, %t; want %q, true", marker, fingerprint, ok, "160000 "+first)
	}
	if baseline.ExitCode() != 0 {
		t.Fatalf("clean submodule baseline failed: %+v", baseline)
	}
	snapshot, err := TakeSnapshot(repo, nil)
	if err != nil {
		t.Fatal(err)
	}
	entry, found := snapshot.Entries["module"]
	if !found || entry.Index == nil || *entry.Index != "160000 "+second || entry.Worktree == nil || *entry.Worktree != "160000 "+first || unfingerprintable(entry) {
		t.Fatalf("wrong clean submodule snapshot: %+v", entry)
	}
	if completion.ExitCode() != 0 {
		t.Fatalf("unchanged clean submodule completion failed: %+v", completion)
	}

	write(submodule, "untracked.txt", "dirty\n")
	dirtyBaseline := BaselinePhase(repo, []string{"docs/guide.md"}, "docs", ".backlogit")
	dirtyCompletion := CompletionPhase(repo, []string{"docs/guide.md"}, "docs", ".backlogit", baseline.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	for _, check := range []struct {
		result CheckResult
		rule   string
	}{
		{dirtyBaseline, "SUBMODULE_DIRTY_AT_BASELINE"},
		{dirtyCompletion, "UNFINGERPRINTABLE_ENTRY"},
	} {
		found := false
		for _, violation := range check.result.Violations {
			if violation.Rule == check.rule && violation.Path == "module" {
				found = true
			}
		}
		if !found {
			t.Fatalf("expected %s for dirty submodule, got %+v", check.rule, check.result)
		}
	}
}

func TestGitlinkWorktreeFingerprintRejectsIgnoredNestedSubmoduleChanges(t *testing.T) {
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	initRepo := func(name string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		git(dir, "init")
		git(dir, "config", "user.email", "test@example.com")
		git(dir, "config", "user.name", "Test")
		return dir
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	inner := initRepo("inner")
	write(filepath.Join(inner, "file.txt"), "inner\n")
	git(inner, "add", ".")
	git(inner, "commit", "-m", "inner")

	middle := initRepo("middle")
	git(middle, "submodule", "add", inner, "nested")
	git(middle, "config", "-f", ".gitmodules", "submodule.nested.ignore", "all")
	git(middle, "add", ".")
	git(middle, "commit", "-m", "middle")

	repo := initRepo("repo")
	git(repo, "submodule", "add", middle, "module")
	git(repo, "commit", "-m", "outer")
	module := filepath.Join(repo, "module")
	git(module, "submodule", "update", "--init")

	if _, ok := GitlinkWorktreeFingerprint(repo, "module"); !ok {
		t.Fatal("clean nested submodule must fingerprint")
	}
	write(filepath.Join(module, "nested", "file.txt"), "changed\n")
	if got := git(module, "status", "--porcelain=v1", "--untracked-files=all", "--no-renames"); got != "" {
		t.Fatalf("fixture must hide nested change under ignore=all, got %q", got)
	}
	if fingerprint, ok := GitlinkWorktreeFingerprint(repo, "module"); ok {
		t.Fatalf("dirty nested submodule must not fingerprint as clean, got %q", fingerprint)
	}
}

func TestFrontmatterFingerprintsAndCheckOwnedPaths(t *testing.T) {
	doc1 := []byte("---\nid: 001.001-T\ntitle: Docs task\nstatus: pending\nlabels:\n  - docs\n  - harness-verification-gated\ncustom_fields:\n  harness_status: pending\n  owner_note: keep\n---\nBody content\r\n")
	doc2 := []byte("---\nid: 001.001-T\ntitle: Docs task\nstatus: done\nupdated_at: '2026-04-12T00:00:00Z'\nlabels:\n  - docs\ncustom_fields:\n  harness_status: ready\n  owner_note: keep\n---\nBody content\n")

	b1, p1, err := FrontmatterFingerprints("001.001-T.md", doc1)
	if err != nil {
		t.Fatalf("FrontmatterFingerprints doc1 failed: %v", err)
	}
	b2, p2, err := FrontmatterFingerprints("001.001-T.md", doc2)
	if err != nil {
		t.Fatalf("FrontmatterFingerprints doc2 failed: %v", err)
	}
	if b1 != b2 || p1 != p2 {
		t.Fatalf("expected identical body and protected frontmatter fingerprints across mutable transitions: (%s,%s) vs (%s,%s)", b1, p1, b2, p2)
	}

	tmp := t.TempDir()
	_ = os.MkdirAll(filepath.Join(tmp, "docs", "design-docs"), 0o755)
	resOK := CheckOwnedPaths(tmp, []string{"docs/design-docs/arch.md"}, "docs", ".backlogit")
	if resOK.ExitCode() != 0 {
		t.Fatalf("expected pass for valid docs markdown path, got %+v", resOK)
	}

	resDenied := CheckOwnedPaths(tmp, []string{".github/agents/_ship.agent.md", "docs/AGENTS.md", "src/main.go"}, "docs", ".backlogit")
	if resDenied.ExitCode() != 1 || len(resDenied.Violations) != 3 {
		t.Fatalf("expected 3 violations on denied paths, got %+v", resDenied)
	}
}

func TestCompletionPhaseAllowsPartAFilesAndIgnoresBaselineState(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")
	write("docs/guide.md", "# Guide\n")
	write(".gitignore", "bin/\n")
	write(".gsd/config.yaml", "docs:\n  root: docs\n")
	write(".backlogit/stash.jsonl", "{\"text\":\"a\"}\n")
	write(".backlogit/queue/010-F.md", "---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nF\n")
	write(".backlogit/queue/010.001-T.md", "---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nT\n")
	write(".backlogit/queue/010-S.md", "---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nS\n")
	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")

	// Part A files already dirty at baseline, then changed again during the task; stash.jsonl remains clean at baseline for valid DSE append.
	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	write("docs/guide.md", "# Guide\nUpdated\n")
	write(".gitignore", "bin/\n.gsd/worktree-baseline.json\n")
	write(".gsd/config.yaml", "docs:\n  root: docs\nx: 1\n")
	write(".backlogit/stash.jsonl", "{\"text\":\"a\"}\n{\"id\":\"ST-99\",\"text\":\"DEFERRED SCOPE EXPANSION: carry forward\"}\n")
	write(".gsd/worktree-baseline.json", "{}\n")

	res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 0 {
		t.Fatalf("expected Part A files and valid DSE stash append to be allowed, got %+v", res)
	}

	// Non-DSE overwrite of stash.jsonl must be rejected with BACKLOG_PATH_NOT_LIFECYCLE.
	write(".backlogit/stash.jsonl", "{\"text\":\"c\"}\n")
	res = CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 1 {
		t.Fatalf("expected violation for non-DSE stash overwrite, got %+v", res)
	}
	write(".backlogit/stash.jsonl", "{\"text\":\"a\"}\n")

	// A non-Part-A foreign file is still not owned.
	write("other.txt", "x\n")
	res = CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 1 {
		t.Fatalf("expected violation for non-owned file, got %+v", res)
	}
}

func TestCompletionPhaseRejectsFilesHiddenByGitignoreChange(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")
	write("docs/guide.md", "# Guide\n")
	write(".gitignore", "bin/\n")
	write(".backlogit/queue/010-F.md", "---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nF\n")
	write(".backlogit/queue/010.001-T.md", "---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nT\n")
	write(".backlogit/queue/010-S.md", "---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nS\n")
	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")

	write("bin/preexisting.txt", "x\n")
	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	run := func() CheckResult {
		return CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	}
	write(".gitignore", "bin/\nlogs/\n")
	if res := run(); res.ExitCode() != 0 {
		t.Fatalf("gitignore change without hidden files must pass, got %+v", res)
	}
	write("src/hidden.go", "package src\n")
	write(".gitignore", "bin/\n/src/hidden.go\n")
	res := run()
	if res.ExitCode() != 1 {
		t.Fatalf("expected violation for file hidden via .gitignore, got %+v", res)
	}
	found := false
	for _, v := range res.Violations {
		if v.Path == "src/hidden.go" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected violation on src/hidden.go, got %+v", res.Violations)
	}
}

func TestCompletionPhaseIgnoresUnchangedNestedAndGlobalExclusions(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	globalExcludes := filepath.Join(t.TempDir(), "global-ignore")
	if err := os.WriteFile(globalExcludes, []byte("*.globalcache\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")
	runCmd("git", "config", "core.excludesFile", globalExcludes)
	write("docs/guide.md", "# Guide\n")
	write(".gitignore", "bin/\n")
	write("sub/.gitignore", "generated/\n/local.tmp\n*.cache\n")
	write(".backlogit/queue/010-F.md", "---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nF\n")
	write(".backlogit/queue/010.001-T.md", "---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nT\n")
	write(".backlogit/queue/010-S.md", "---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nS\n")
	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")

	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	write("sub/generated/cache.bin", "x\n")
	write("sub/local.tmp", "x\n")
	write("sub/deep/x.cache", "x\n")
	write("notes.globalcache", "x\n")
	write(".gitignore", "bin/\nlogs/\n")
	res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 0 {
		t.Fatalf("unchanged nested/global exclusions must not be flagged, got %+v", res)
	}
}

func TestNewlyIgnoredPathsHonorsGitIgnoreSourcePrecedence(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// core.excludesFile re-includes keep.dat, but the committed .gitignore
	// (higher precedence) ignores *.dat, so keep.dat is ignored both at HEAD
	// and now. The baseline-side scan must apply .gitignore last so it wins,
	// otherwise keep.dat is falsely reported as newly ignored.
	globalExcludes := filepath.Join(t.TempDir(), "global-ignore")
	if err := os.WriteFile(globalExcludes, []byte("!keep.dat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")
	runCmd("git", "config", "core.excludesFile", globalExcludes)
	write(".gitignore", "*.dat\n")
	write("docs/guide.md", "# Guide\n")
	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")
	write("keep.dat", "x\n")

	hidden, err := newlyIgnoredPaths(tmp)
	if err != nil {
		t.Fatalf("newlyIgnoredPaths failed: %v", err)
	}
	if len(hidden) != 0 {
		t.Fatalf("expected no newly ignored paths when .gitignore already ignored them at HEAD, got %v", hidden)
	}
}

func TestCompletionPhaseAllowsDeletedPartAFiles(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	write := func(rel, body string) {
		full := filepath.Join(tmp, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(full), 0o755)
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")
	write("docs/guide.md", "# Guide\n")
	write(".gitignore", "bin/\n")
	write(".gsd/config.yaml", "docs:\n  root: docs\n")
	write(".backlogit/stash.jsonl", "{\"text\":\"a\"}\n")
	write(".backlogit/queue/010-F.md", "---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nF\n")
	write(".backlogit/queue/010.001-T.md", "---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nT\n")
	write(".backlogit/queue/010-S.md", "---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nS\n")
	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")

	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	for _, rel := range []string{".gitignore", ".gsd/config.yaml"} {
		if err := os.Remove(filepath.Join(tmp, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 0 {
		t.Fatalf("deleted Part A files (.gitignore, .gsd/config.yaml) must be allowed, got %+v", res)
	}
	if err := os.Remove(filepath.Join(tmp, ".backlogit", "stash.jsonl")); err != nil {
		t.Fatal(err)
	}
	res = CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 1 || len(res.Violations) == 0 || res.Violations[0].Rule != "BACKLOG_PATH_NOT_LIFECYCLE" {
		t.Fatalf("deleted stash.jsonl must be rejected with BACKLOG_PATH_NOT_LIFECYCLE, got %+v", res)
	}
}

func TestBaselineAndCompletionPhasesInGitRepo(t *testing.T) {
	tmp := t.TempDir()
	runCmd := func(args ...string) {
		cmd := exec.Command(args[0], args[1:]...)
		cmd.Dir = tmp
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("%v failed: %v (%s)", args, err, string(out))
		}
	}
	runCmd("git", "init")
	runCmd("git", "config", "user.email", "test@example.com")
	runCmd("git", "config", "user.name", "Test")

	_ = os.MkdirAll(filepath.Join(tmp, "docs"), 0o755)
	_ = os.MkdirAll(filepath.Join(tmp, ".backlogit", "queue"), 0o755)
	_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\nInitial\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-F.md"), []byte("---\nid: 010-F\nartifact_type: feature\nstatus: in_progress\n---\nFeature body\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md"), []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: in_progress\n---\nTask body\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-S.md"), []byte("---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nShipment body\n"), 0o644)

	runCmd("git", "add", ".")
	runCmd("git", "commit", "-m", "initial")

	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	if !VerifySelfDigest(baseRes.Record) {
		t.Fatal("VerifySelfDigest returned false on fresh baseline record")
	}

	// Edit owned doc and mutable task status
	_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\nUpdated\n"), 0o644)
	_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md"), []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: done\n---\nTask body\n"), 0o644)

	compRes := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if compRes.ExitCode() != 0 {
		t.Fatalf("expected CompletionPhase pass, got %+v", compRes)
	}
}

func TestGitlinkWorktreeFingerprintRejectsDeeplyNestedIgnoredSubmoduleAndNewlyIgnoredFiles(t *testing.T) {
	const marker = "234.010-T:TestGitlinkWorktreeFingerprintRejectsDeeplyNestedIgnoredSubmoduleAndNewlyIgnoredFiles"
	root := t.TempDir()
	git := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "protocol.file.allow=always"}, args...)...)
		cmd.Dir = dir
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v in %s: %v: %s", args, dir, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	initRepo := func(name string) string {
		dir := filepath.Join(root, name)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		git(dir, "init")
		git(dir, "config", "user.email", "test@example.com")
		git(dir, "config", "user.name", "Test")
		return dir
	}
	write := func(path, content string) {
		t.Helper()
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	deepSrc := initRepo("deep-src")
	write(filepath.Join(deepSrc, "d.txt"), "d1\n")
	git(deepSrc, "add", ".")
	git(deepSrc, "commit", "-m", "d1")
	deepFirst := git(deepSrc, "rev-parse", "HEAD")
	write(filepath.Join(deepSrc, "d.txt"), "d2\n")
	git(deepSrc, "commit", "-am", "d2")

	nestedSrc := initRepo("nested-src")
	write(filepath.Join(nestedSrc, ".gitignore"), "*.keep\n")
	git(nestedSrc, "submodule", "add", deepSrc, "deep")
	git(nestedSrc, "config", "-f", ".gitmodules", "submodule.deep.ignore", "all")
	git(nestedSrc, "add", ".")
	git(nestedSrc, "commit", "-m", "nested")

	moduleSrc := initRepo("module-src")
	write(filepath.Join(moduleSrc, ".gitignore"), "*.keep\n")
	git(moduleSrc, "submodule", "add", nestedSrc, "nested")
	git(moduleSrc, "config", "-f", ".gitmodules", "submodule.nested.ignore", "all")
	git(moduleSrc, "add", ".")
	git(moduleSrc, "commit", "-m", "module")

	repo := initRepo("repo")
	git(repo, "submodule", "add", moduleSrc, "module")
	git(repo, "commit", "-m", "outer")
	module := filepath.Join(repo, "module")
	git(module, "submodule", "update", "--init", "--recursive")

	if fp, ok := GitlinkWorktreeFingerprint(repo, "module"); !ok || !strings.HasPrefix(fp, "160000 ") {
		t.Fatalf("%s: clean 3-level submodule must fingerprint, got %q, %t", marker, fp, ok)
	}

	// 1. Untracked file in deep (depth 3) hidden by ignore=all must be rejected.
	deepUntracked := filepath.Join(module, "nested", "deep", "untracked.txt")
	write(deepUntracked, "dirty\n")
	if fp, ok := GitlinkWorktreeFingerprint(repo, "module"); ok {
		t.Fatalf("%s: dirty deep nested submodule must not fingerprint, got %q", marker, fp)
	}
	if err := os.Remove(deepUntracked); err != nil {
		t.Fatal(err)
	}

	// 2. Detached HEAD commit drift in deep (index != HEAD) hidden by ignore=all must be rejected.
	deepWork := filepath.Join(module, "nested", "deep")
	deepOrig := git(deepWork, "rev-parse", "HEAD")
	git(deepWork, "checkout", "--detach", deepFirst)
	if fp, ok := GitlinkWorktreeFingerprint(repo, "module"); ok {
		t.Fatalf("%s: detached HEAD commit drift in deep nested submodule must not fingerprint, got %q", marker, fp)
	}
	git(deepWork, "checkout", "--detach", deepOrig)

	// 3. Untracked file inside module hidden by uncommitted .gitignore + --assume-unchanged must be rejected.
	write(filepath.Join(module, ".gitignore"), "*.keep\nsecret.hidden\n")
	git(module, "update-index", "--assume-unchanged", ".gitignore")
	write(filepath.Join(module, "secret.hidden"), "hidden\n")
	if got := git(module, "status", "--porcelain=v1", "--untracked-files=all", "--no-renames", "--ignore-submodules=none"); got != "" {
		t.Fatalf("fixture must hide secret.hidden under assume-unchanged .gitignore, got %q", got)
	}
	if fp, ok := GitlinkWorktreeFingerprint(repo, "module"); ok {
		t.Fatalf("%s: newly-ignored file inside module must not fingerprint, got %q", marker, fp)
	}
	gitDir := git(module, "rev-parse", "--absolute-git-dir")
	if leftovers, _ := filepath.Glob(filepath.Join(gitDir, "*ignore*.tmp")); len(leftovers) != 0 {
		t.Fatalf("%s: temporary ignore exclude files left behind: %v", marker, leftovers)
	}
}

func TestDocsOnlyCheckRejectsSymlinkedBacklogItemsFailClosed(t *testing.T) {
	const marker = "237.005-T:TestDocsOnlyCheckRejectsSymlinkedBacklogItemsFailClosed"

	setupRepo := func(t *testing.T) string {
		t.Helper()
		tmp := t.TempDir()
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = tmp
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		run("init")
		run("config", "user.email", "test@example.com")
		run("config", "user.name", "Test")
		for _, dir := range []string{
			filepath.Join(tmp, "docs"),
			filepath.Join(tmp, ".backlogit", "queue"),
			filepath.Join(tmp, ".backlogit", "archive"),
		} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-F.md"), []byte("---\nid: 010-F\nartifact_type: feature\nstatus: active\n---\nFeature\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md"), []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: active\n---\nTask\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-S.md"), []byte("---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nShipment\n"), 0o644)
		run("add", ".")
		run("commit", "-m", "init")
		return tmp
	}

	t.Run("ReadManifestIDs rejects symlinked shipment", func(t *testing.T) {
		tmp := setupRepo(t)
		target := filepath.Join(t.TempDir(), "real-ship.md")
		_ = os.WriteFile(target, []byte("---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nShipment\n"), 0o644)
		shipPath := filepath.Join(tmp, ".backlogit", "queue", "010-S.md")
		_ = os.Remove(shipPath)
		if err := os.Symlink(target, shipPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := ReadManifestIDs(tmp, ".backlogit", "010-S"); err == nil || !strings.Contains(err.Error(), "INVALID_INPUT") {
			t.Fatalf("%s: ReadManifestIDs err=%v, want INVALID_INPUT symlink error", marker, err)
		}
	})

	t.Run("currentCopies rejects symlinked backlog item", func(t *testing.T) {
		tmp := setupRepo(t)
		target := filepath.Join(t.TempDir(), "real-task.md")
		_ = os.WriteFile(target, []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: active\n---\nTask\n"), 0o644)
		taskPath := filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md")
		_ = os.Remove(taskPath)
		if err := os.Symlink(target, taskPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := currentCopies(tmp, ".backlogit", "010.001-T"); err == nil || !strings.Contains(err.Error(), "INVALID_INPUT") {
			t.Fatalf("%s: currentCopies err=%v, want INVALID_INPUT symlink error", marker, err)
		}
	})

	t.Run("taskParent rejects symlinked task", func(t *testing.T) {
		tmp := setupRepo(t)
		target := filepath.Join(t.TempDir(), "real-task.md")
		_ = os.WriteFile(target, []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: active\n---\nTask\n"), 0o644)
		taskPath := filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md")
		_ = os.Remove(taskPath)
		if err := os.Symlink(target, taskPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		if _, err := taskParent(tmp, ".backlogit", "010.001-T"); err == nil || !strings.Contains(err.Error(), "INVALID_INPUT") {
			t.Fatalf("%s: taskParent err=%v, want INVALID_INPUT symlink error", marker, err)
		}
	})

	t.Run("CompletionPhase rejects symlinked feature with ExitCode 2 INVALID_INPUT", func(t *testing.T) {
		tmp := setupRepo(t)
		baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
		if baseRes.ExitCode() != 0 {
			t.Fatalf("baseline failed: %+v", baseRes)
		}
		target := filepath.Join(t.TempDir(), "real-feature.md")
		_ = os.WriteFile(target, []byte("---\nid: 010-F\nartifact_type: feature\nstatus: active\n---\nFeature\n"), 0o644)
		featPath := filepath.Join(tmp, ".backlogit", "queue", "010-F.md")
		_ = os.Remove(featPath)
		if err := os.Symlink(target, featPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		compRes := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
		if compRes.ExitCode() != 2 || !strings.Contains(fmt.Sprint(compRes.Record["errors"]), "INVALID_INPUT") {
			t.Fatalf("%s: CompletionPhase res=%+v, want ExitCode=2 with INVALID_INPUT", marker, compRes)
		}
	})
}

func TestCompletionPhaseEnforcesStashAppendOnlyAndSnapshotRejectsSymlinkedAncestors(t *testing.T) {
	const marker = "238.002-T:TestCompletionPhaseEnforcesStashAppendOnlyAndSnapshotRejectsSymlinkedAncestors"

	setupRepo := func(t *testing.T) string {
		t.Helper()
		tmp := t.TempDir()
		run := func(args ...string) {
			t.Helper()
			cmd := exec.Command("git", args...)
			cmd.Dir = tmp
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
		run("init")
		run("config", "user.email", "test@example.com")
		run("config", "user.name", "Test")
		for _, dir := range []string{
			filepath.Join(tmp, "docs"),
			filepath.Join(tmp, ".gsd"),
			filepath.Join(tmp, ".backlogit", "queue"),
			filepath.Join(tmp, ".backlogit", "archive"),
		} {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".gitignore"), []byte("bin/\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".gsd", "config.yaml"), []byte("docs:\n  root: docs\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "stash.jsonl"), []byte("{\"id\":\"ST-1\",\"text\":\"initial\"}\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-F.md"), []byte("---\nid: 010-F\nartifact_type: feature\nstatus: active\n---\nFeature\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010.001-T.md"), []byte("---\nid: 010.001-T\nartifact_type: task\nparent_id: 010-F\nstatus: active\n---\nTask\n"), 0o644)
		_ = os.WriteFile(filepath.Join(tmp, ".backlogit", "queue", "010-S.md"), []byte("---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nShipment\n"), 0o644)
		run("add", ".")
		run("commit", "-m", "init")
		return tmp
	}

	t.Run("stash append vs non-DSE overwrite and deletion", func(t *testing.T) {
		tmp := setupRepo(t)
		baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
		if baseRes.ExitCode() != 0 {
			t.Fatalf("%s: baseline failed: %+v", marker, baseRes)
		}
		_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\nUpdated\n"), 0o644)

		// Valid DEFERRED SCOPE EXPANSION append passes.
		stashPath := filepath.Join(tmp, ".backlogit", "stash.jsonl")
		_ = os.WriteFile(stashPath, []byte("{\"id\":\"ST-1\",\"text\":\"initial\"}\n{\"id\":\"ST-2\",\"text\":\"DEFERRED SCOPE EXPANSION: follow-up\"}\n"), 0o644)
		res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
		if res.ExitCode() != 0 {
			t.Fatalf("%s: valid DSE stash append must pass, got %+v", marker, res)
		}

		// Non-DSE append or overwrite fails with BACKLOG_PATH_NOT_LIFECYCLE.
		_ = os.WriteFile(stashPath, []byte("{\"id\":\"ST-1\",\"text\":\"tampered\"}\n"), 0o644)
		res = CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
		if res.ExitCode() != 1 || len(res.Violations) == 0 || res.Violations[0].Rule != "BACKLOG_PATH_NOT_LIFECYCLE" {
			t.Fatalf("%s: expected BACKLOG_PATH_NOT_LIFECYCLE on stash overwrite, got %+v", marker, res)
		}

		// Deleting stash.jsonl fails with BACKLOG_PATH_NOT_LIFECYCLE.
		_ = os.Remove(stashPath)
		res = CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
		if res.ExitCode() != 1 || len(res.Violations) == 0 || res.Violations[0].Rule != "BACKLOG_PATH_NOT_LIFECYCLE" {
			t.Fatalf("%s: expected BACKLOG_PATH_NOT_LIFECYCLE on stash deletion, got %+v", marker, res)
		}
	})

	t.Run("sanitizedGitEnv scrubs case-insensitive git repo/config variables", func(t *testing.T) {
		t.Setenv("git_dir", "/tmp/evil-git-dir")
		t.Setenv("GIT_COMMON_DIR", "/tmp/evil-common")
		t.Setenv("git_object_directory", "/tmp/evil-objects")
		t.Setenv("GIT_ALTERNATE_OBJECT_DIRECTORIES", "/tmp/evil-alt")
		t.Setenv("git_prefix", "subdir/")
		t.Setenv("git_config_global", "/tmp/evil-gitconfig")
		t.Setenv("GIT_CEILING_DIRECTORIES", "/tmp/ceiling")
		env := sanitizedGitEnv()
		for _, kv := range env {
			k, _, _ := strings.Cut(kv, "=")
			u := strings.ToUpper(k)
			if strings.HasPrefix(u, "GIT_CONFIG") || u == "GIT_DIR" || u == "GIT_COMMON_DIR" || u == "GIT_OBJECT_DIRECTORY" || u == "GIT_ALTERNATE_OBJECT_DIRECTORIES" || u == "GIT_PREFIX" || u == "GIT_CEILING_DIRECTORIES" {
				t.Fatalf("%s: sanitizedGitEnv leaked %q", marker, kv)
			}
		}
	})

	t.Run("Part A symlink and non-regular violations emit SYMLINK or NOT_REGULAR_FILE", func(t *testing.T) {
		tmp := setupRepo(t)
		baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
		if baseRes.ExitCode() != 0 {
			t.Fatalf("%s: baseline failed: %+v", marker, baseRes)
		}
		_ = os.WriteFile(filepath.Join(tmp, "docs", "guide.md"), []byte("# Guide\nUpdated\n"), 0o644)
		target := filepath.Join(t.TempDir(), "external-gitignore")
		_ = os.WriteFile(target, []byte("bin/\n"), 0o644)
		giPath := filepath.Join(tmp, ".gitignore")
		_ = os.Remove(giPath)
		if err := os.Symlink(target, giPath); err != nil {
			t.Skipf("symlink unavailable: %v", err)
		}
		res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
		if res.ExitCode() != 1 || len(res.Violations) == 0 || res.Violations[0].Rule != "SYMLINK" {
			t.Fatalf("%s: expected SYMLINK violation for symlinked .gitignore, got %+v", marker, res)
		}
	})

	t.Run("ancestor-directory swap before leaf Lstat fails closed", func(t *testing.T) {
		tmp := setupRepo(t)
		extDir := t.TempDir()
		_ = os.WriteFile(filepath.Join(extDir, "010-S.md"), []byte("---\nid: 010-S\nartifact_type: shipment\nstatus: active\ncustom_fields:\n  items:\n    - 010-F\n    - 010.001-T\n---\nExternal\n"), 0o644)
		queueDir := filepath.Join(tmp, ".backlogit", "queue")
		origQueue := filepath.Join(tmp, ".backlogit", "queue-orig")

		swapped := false
		prevHook := testHookBeforeWorktreeLeafLstat
		t.Cleanup(func() {
			testHookBeforeWorktreeLeafLstat = prevHook
			if swapped {
				_ = os.Remove(queueDir)
				_ = os.Rename(origQueue, queueDir)
			}
		})
		testHookBeforeWorktreeLeafLstat = func(relPath string) {
			if swapped || relPath != ".backlogit/queue/010-S.md" {
				return
			}
			if err := os.Rename(queueDir, origQueue); err != nil {
				return
			}
			if err := os.Symlink(extDir, queueDir); err != nil {
				_ = os.Rename(origQueue, queueDir)
				return
			}
			swapped = true
		}

		_, _, err := readRegularWorktreeFile(tmp, ".backlogit/queue/010-S.md")
		if !swapped {
			t.Skipf("directory symlink unavailable for swap regression")
		}
		if err == nil {
			t.Fatalf("%s: expected ancestor swap before leaf Lstat to fail closed", marker)
		}
	})

	t.Run("post-Lstat leaf replacement fails closed without hanging", func(t *testing.T) {
		tmp := setupRepo(t)
		replacement := filepath.Join(tmp, ".backlogit", "replacement.md")
		_ = os.WriteFile(replacement, []byte("---\nid: 010-S\nartifact_type: shipment\n---\nReplaced\n"), 0o644)
		target := filepath.Join(tmp, ".backlogit", "queue", "010-S.md")

		swapped := false
		prevHook := testHookAfterWorktreeLstat
		t.Cleanup(func() { testHookAfterWorktreeLstat = prevHook })
		testHookAfterWorktreeLstat = func(relPath string) {
			if swapped || relPath != ".backlogit/queue/010-S.md" {
				return
			}
			_ = os.Remove(target)
			_ = os.Rename(replacement, target)
			swapped = true
		}

		if _, _, err := readRegularWorktreeFile(tmp, ".backlogit/queue/010-S.md"); err == nil {
			t.Fatalf("%s: expected post-Lstat leaf replacement to fail closed", marker)
		}

		if runtime.GOOS != "windows" {
			if mkfifoBin, err := exec.LookPath("mkfifo"); err == nil {
				fifoSwapped := false
				_ = os.WriteFile(target, []byte("---\nid: 010-S\n---\n"), 0o644)
				testHookAfterWorktreeLstat = func(relPath string) {
					if fifoSwapped || relPath != ".backlogit/queue/010-S.md" {
						return
					}
					_ = os.Remove(target)
					_ = exec.Command(mkfifoBin, target).Run()
					fifoSwapped = true
				}
				if _, _, err := readRegularWorktreeFile(tmp, ".backlogit/queue/010-S.md"); err == nil {
					t.Fatalf("%s: expected post-Lstat FIFO swap to fail closed without blocking", marker)
				}
			}
		}
	})
}
