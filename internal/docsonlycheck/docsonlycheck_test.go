package docsonlycheck

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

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

	// Part A files already dirty at baseline, then changed again (non-append) during the task.
	write(".backlogit/stash.jsonl", "{\"text\":\"b\"}\n")
	baseRes := BaselinePhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit")
	if baseRes.ExitCode() != 0 {
		t.Fatalf("BaselinePhase failed: %+v", baseRes)
	}
	write("docs/guide.md", "# Guide\nUpdated\n")
	write(".gitignore", "bin/\n.gsd/worktree-baseline.json\n")
	write(".gsd/config.yaml", "docs:\n  root: docs\nx: 1\n")
	write(".backlogit/stash.jsonl", "{\"text\":\"c\"}\n")
	write(".gsd/worktree-baseline.json", "{}\n")

	res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 0 {
		t.Fatalf("expected Part A files and baseline state to be allowed, got %+v", res)
	}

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
	for _, rel := range []string{".gitignore", ".gsd/config.yaml", ".backlogit/stash.jsonl"} {
		if err := os.Remove(filepath.Join(tmp, filepath.FromSlash(rel))); err != nil {
			t.Fatal(err)
		}
	}
	res := CompletionPhase(tmp, []string{"docs/guide.md"}, "docs", ".backlogit", baseRes.Record, "010.001-T", "010-F", "010-S", []string{"010-F", "010.001-T"})
	if res.ExitCode() != 0 {
		t.Fatalf("deleted Part A files must be allowed, got %+v", res)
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
