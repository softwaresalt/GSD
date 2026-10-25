package gates

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"testing"
)

const wtValidConfig = "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\ndirectories:\n  - .gsd/notes/\n"

func wtRepo(t *testing.T) string {
	t.Helper()
	dir := cfInitRepo(t)
	cfWrite(t, dir, ".backlogit/queue/001-T.md", "a\n")
	cfWrite(t, dir, ".gsd/config.yaml", "a: 1\n")
	cfWrite(t, dir, ".gsd/other.yaml", "a: 1\n")
	cfWrite(t, dir, ".gsd/notes/a.md", "a\n")
	cfWrite(t, dir, "src/main.go", "package main\n")
	cfWrite(t, dir, CarryForwardConfigPath, wtValidConfig)
	cfCommit(t, dir)
	return dir
}

func wtCheck(dir string) TopologyCheck {
	return WorktreeCleanlinessCheck(dir, &FilesystemTopologyReaders{Workspace: dir, BacklogPrefix: ".backlogit/"})
}

func wtDetailStrings(t *testing.T, c TopologyCheck, key string) []string {
	t.Helper()
	v, ok := c.Details[key].([]string)
	if !ok {
		t.Fatalf("details[%s] missing or not []string: %#v", key, c.Details[key])
	}
	return v
}

func TestWorktreeCleanlinessClean(t *testing.T) {
	c := wtCheck(wtRepo(t))
	if c.Token != TokenWorktreeClean || c.Status != "passed" {
		t.Fatalf("unexpected: %+v", c)
	}
	if c.Details["carry_forward_source"] != CarryForwardSourceHead || c.Details["carry_forward_head_sha"] == "" {
		t.Fatalf("details missing source/sha: %+v", c.Details)
	}
}

func TestWorktreeCleanlinessBacklogDirtStillCarried(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".backlogit/queue/002-T.md", "new\n")
	c := wtCheck(dir)
	if c.Token != TokenCarryForwardEligible {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestWorktreeCleanlinessConfiguredFileAndDirEligible(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gsd/config.yaml", "a: 2\n")
	cfWrite(t, dir, ".gsd/notes/new.md", "n\n")
	cfWrite(t, dir, ".gsd/notes/a.md", "changed\n")
	c := wtCheck(dir)
	if c.Token != TokenCarryForwardEligible || c.Status != "passed" {
		t.Fatalf("unexpected: %+v", c)
	}
	want := []string{".gsd/config.yaml", ".gsd/notes/a.md", ".gsd/notes/new.md"}
	if got := wtDetailStrings(t, c, "carry_forward_paths"); !reflect.DeepEqual(got, want) {
		t.Fatalf("carry_forward_paths = %v, want %v", got, want)
	}
}

func TestWorktreeCleanlinessUnconfiguredGsdFileBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gsd/other.yaml", "a: 2\n")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "blocking_paths"), []string{".gsd/other.yaml"}) {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestWorktreeCleanlinessOtherDirtBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, "src/main.go", "package main // dirty\n")
	cfWrite(t, dir, ".gsd/config.yaml", "a: 2\n")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || c.Status != "blocked" {
		t.Fatalf("unexpected: %+v", c)
	}
	if got := wtDetailStrings(t, c, "blocking_paths"); !reflect.DeepEqual(got, []string{"src/main.go"}) {
		t.Fatalf("blocking_paths = %v", got)
	}
}

func TestWorktreeCleanlinessCarryForwardFileItselfDirty(t *testing.T) {
	cases := map[string]string{
		"valid":   "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n  - .gsd/other.yaml\n",
		"invalid": "this: [is not valid",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir := wtRepo(t)
			cfWrite(t, dir, CarryForwardConfigPath, content)
			c := wtCheck(dir)
			if c.Token != TokenCarryForwardEligible {
				t.Fatalf("unexpected: %+v", c)
			}
			if c.Details["carry_forward_source"] != CarryForwardSourceHead {
				t.Fatalf("HEAD copy should still be authoritative: %+v", c.Details)
			}
		})
	}
	t.Run("missing-from-head", func(t *testing.T) {
		dir := cfInitRepo(t)
		cfWrite(t, dir, "README.md", "x\n")
		cfCommit(t, dir)
		cfWrite(t, dir, CarryForwardConfigPath, wtValidConfig)
		c := wtCheck(dir)
		if c.Token != TokenCarryForwardEligible {
			t.Fatalf("unexpected: %+v", c)
		}
		if c.Details["carry_forward_source"] != CarryForwardSourceBuiltinFallback || c.Details["carry_forward_config_warning"] == "" {
			t.Fatalf("expected builtin fallback with warning: %+v", c.Details)
		}
	})
	t.Run("deleted", func(t *testing.T) {
		dir := wtRepo(t)
		if err := os.Remove(filepath.Join(dir, ".gsd", "carry-forward.yaml")); err != nil {
			t.Fatal(err)
		}
		if c := wtCheck(dir); c.Token != TokenCarryForwardEligible {
			t.Fatalf("unexpected: %+v", c)
		}
	})
}

func TestWorktreeCleanlinessWorkingTreeWideningStillBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, CarryForwardConfigPath, "schema_version: 1.0.0\ndirectories:\n  - .gsd/notes/\nfiles:\n  - .gsd/config.yaml\n  - .gsd/other.yaml\n")
	cfWrite(t, dir, "src/main.go", "package main // dirty\n")
	cfWrite(t, dir, ".gsd/other.yaml", "a: 2\n")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty {
		t.Fatalf("working-tree-only widening must not admit dirt: %+v", c)
	}
	got := wtDetailStrings(t, c, "blocking_paths")
	if !reflect.DeepEqual(got, []string{".gsd/other.yaml", "src/main.go"}) {
		t.Fatalf("blocking_paths = %v", got)
	}
	carried := wtDetailStrings(t, c, "carry_forward_paths")
	if !reflect.DeepEqual(carried, []string{CarryForwardConfigPath}) {
		t.Fatalf("the config file itself should stay carried: %v", carried)
	}
}

func TestWorktreeCleanlinessDivergentStagedConfigBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gsd/config.yaml", "a: staged\n")
	cfRunGit(t, dir, "", "add", ".gsd/config.yaml")
	cfWrite(t, dir, ".gsd/config.yaml", "a: later\n")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "divergent_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestWorktreeCleanlinessStagedMatchingWorkingTreeIsEligible(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".gsd/config.yaml", "a: staged\n")
	cfRunGit(t, dir, "", "add", ".gsd/config.yaml")
	if c := wtCheck(dir); c.Token != TokenCarryForwardEligible {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestWorktreeCleanlinessSymlinkReplacingConfiguredFileBlocks(t *testing.T) {
	dir := wtRepo(t)
	p := filepath.Join(dir, ".gsd", "config.yaml")
	if err := os.Remove(p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "src", "main.go"), p); err != nil {
		t.Skipf("cannot create symlink: %v", err)
	}
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "blocking_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("symlink type change must block: %+v", c)
	}
}

func TestCarryForwardPathSafeJunctionParent(t *testing.T) {
	dir := wtRepo(t)
	target := filepath.Join(dir, "elsewhere")
	cfWrite(t, dir, "elsewhere/a.md", "x\n")
	notes := filepath.Join(dir, ".gsd", "notes")
	if err := os.RemoveAll(notes); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, notes); err != nil {
		if out, jerr := exec.Command("cmd", "/c", "mklink", "/J", notes, target).CombinedOutput(); jerr != nil {
			t.Skipf("cannot create symlink or junction: %v %s", err, strings.TrimSpace(string(out)))
		}
	}
	if carryForwardPathSafe(dir, ".gsd/notes/a.md") {
		t.Fatal("a symlink/junction parent must not be treated as safe")
	}
}

func TestCarryForwardPathSafeRules(t *testing.T) {
	dir := wtRepo(t)
	if !carryForwardPathSafe(dir, ".gsd/config.yaml") {
		t.Error("regular file should be safe")
	}
	if !carryForwardPathSafe(dir, ".gsd/missing/deleted.md") {
		t.Error("absent path (deletion) should be safe")
	}
	if carryForwardPathSafe(dir, ".gsd/notes") {
		t.Error("a directory in place of a file must not be safe")
	}
	if carryForwardPathSafe(dir, ".gsd/config.yaml/child") {
		t.Error("a file used as a parent must not be safe")
	}
	if !carryForwardPathSafe(dir, ".backlogit/queue/001-T.md") {
		t.Error("backlog paths keep prior behaviour")
	}
}

func TestWorktreeCleanlinessDeletedConfiguredFileEligible(t *testing.T) {
	dir := wtRepo(t)
	if err := os.Remove(filepath.Join(dir, ".gsd", "config.yaml")); err != nil {
		t.Fatal(err)
	}
	c := wtCheck(dir)
	if c.Token != TokenCarryForwardEligible || !reflect.DeepEqual(wtDetailStrings(t, c, "carry_forward_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("unexpected: %+v", c)
	}
}

func TestWorktreeCleanlinessStatusUnavailable(t *testing.T) {
	dir := t.TempDir()
	c := WorktreeCleanlinessCheck(dir, &FilesystemTopologyReaders{Workspace: dir})
	if c.Token != TokenWorktreeStatusUnavailable || c.Status != "blocked" {
		t.Fatalf("unexpected: %+v", c)
	}
}

type statusOnlyReader struct{ inner *FilesystemTopologyReaders }

func (s statusOnlyReader) WorktreeStatus() ([]WorktreeEntry, error) { return s.inner.WorktreeStatus() }

type prefixOnlyReader struct{ statusOnlyReader }

func (p prefixOnlyReader) CarryForwardPrefixes() []string { return []string{".backlogit/"} }

func TestWorktreeCleanlinessBackwardCompatibleReaders(t *testing.T) {
	dir := wtRepo(t)
	inner := &FilesystemTopologyReaders{Workspace: dir, BacklogPrefix: ".backlogit/"}
	cfWrite(t, dir, ".gsd/config.yaml", "a: 2\n")

	if c := WorktreeCleanlinessCheck(dir, struct{}{}); c.Status != "skipped" {
		t.Fatalf("reader without status must be visibly skipped: %+v", c)
	}
	if c := WorktreeCleanlinessCheck(dir, statusOnlyReader{inner}); c.Token != TokenWorktreeDirty {
		t.Fatalf("reader without prefixes keeps every path blocking: %+v", c)
	}
	legacy := prefixOnlyReader{statusOnlyReader{inner}}
	c := WorktreeCleanlinessCheck(dir, legacy)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "blocking_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("reader lacking the exact-path capability stays backlog-only: %+v", c)
	}
	if _, ok := c.Details["carry_forward_source"]; ok {
		t.Fatalf("legacy readers should not report config source: %+v", c.Details)
	}
	if err := os.WriteFile(filepath.Join(dir, ".gsd", "config.yaml"), []byte("a: 1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfWrite(t, dir, ".backlogit/queue/009-T.md", "n\n")
	if c := WorktreeCleanlinessCheck(dir, legacy); c.Token != TokenCarryForwardEligible {
		t.Fatalf("legacy backlog-prefix behaviour must be preserved: %+v", c)
	}
}

func TestWorktreeCleanlinessSubdirectoryWorkspaceUnavailable(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, "sub/x.txt", "x\n")
	cfCommit(t, dir)
	sub := filepath.Join(dir, "sub")
	c := WorktreeCleanlinessCheck(sub, &FilesystemTopologyReaders{Workspace: sub, BacklogPrefix: ".backlogit/"})
	if c.Token != TokenWorktreeStatusUnavailable || c.Status != "blocked" {
		t.Fatalf("a subdirectory workspace must yield WORKTREE_STATUS_UNAVAILABLE: %+v", c)
	}
}

func TestWorktreeCleanlinessStagedModeChangeRevertedBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfRunGit(t, dir, "", "config", "core.filemode", "true")
	cfRunGit(t, dir, "", "update-index", "--chmod=+x", ".gsd/config.yaml")
	// Add a content change so the path reports as staged (mode) + modified, then revert the content.
	cfWrite(t, dir, ".gsd/config.yaml", "a: 1\n")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "divergent_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("staged mode change that differs from the working tree must block: %+v", c)
	}
}

func TestWorktreeCleanlinessStagedDeletionPlusRecreatedBlocks(t *testing.T) {
	dir := wtRepo(t)
	cfRunGit(t, dir, "", "rm", "--cached", "-q", ".gsd/config.yaml")
	c := wtCheck(dir)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(wtDetailStrings(t, c, "divergent_paths"), []string{".gsd/config.yaml"}) {
		t.Fatalf("staged deletion plus untracked recreation must block once: %+v", c)
	}
	if got := wtDetailStrings(t, c, "carry_forward_paths"); len(got) != 0 {
		t.Fatalf("path must not be carried: %v", got)
	}
}

const wtStash = `{"id":"A1","text":"see docs/req.md for details and docs/other.md.","created_at":"x"}` + "\n" +
	`{"id":"A2","status":"archived","text":"docs/archived.md","created_at":"x"}` + "\n"

func TestWorktreeCleanlinessStashReferencedDocs(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, ".backlogit/stash.jsonl", wtStash)
	cfCommit(t, dir)
	cfWrite(t, dir, ".backlogit/stash.jsonl", wtStash+`{"id":"A3","text":"new (docs/new.md), also docs/other.md.","created_at":"x"}`+"\n")
	cfWrite(t, dir, "docs/new.md", "n\n")
	cfWrite(t, dir, "docs/other.md", "o\n")
	c := wtCheck(dir)
	if c.Token != TokenCarryForwardEligible {
		t.Fatalf("unexpected: %+v", c)
	}
	if got := wtDetailStrings(t, c, "stash_referenced_paths"); !reflect.DeepEqual(got, []string{"docs/new.md", "docs/other.md"}) {
		t.Fatalf("stash_referenced_paths = %v", got)
	}
	if got := wtDetailStrings(t, c, "carry_forward_paths"); len(got) != 3 {
		t.Fatalf("carry_forward_paths = %v", got)
	}
}

func TestWorktreeCleanlinessStashDocsNotQualifying(t *testing.T) {
	dir := wtRepo(t)
	cfWrite(t, dir, "docs/tracked.md", "t\n")
	cfWrite(t, dir, ".backlogit/stash.jsonl", `{"id":"A","text":"docs/tracked.md docs/req.md **docs/bold.md** src/x.go","created_at":"x"}`+"\n"+`{"id":"B","status":"archived","text":"docs/archived.md"}`+"\n")
	cfCommit(t, dir)
	cfWrite(t, dir, "docs/tracked.md", "changed\n")
	cfWrite(t, dir, "docs/unreferenced.md", "u\n")
	cfWrite(t, dir, "docs/archived.md", "a\n")
	cfWrite(t, dir, "docs/bold.md", "b\n")
	cfWrite(t, dir, "src/x.go", "package x\n")
	c := wtCheck(dir)
	want := []string{"docs/archived.md", "docs/bold.md", "docs/tracked.md", "docs/unreferenced.md", "src/x.go"}
	got := append([]string(nil), wtDetailStrings(t, c, "blocking_paths")...)
	sort.Strings(got)
	if c.Token != TokenWorktreeDirty || !reflect.DeepEqual(got, want) {
		t.Fatalf("blocking = %v, want %v (%+v)", got, want, c)
	}
	if len(wtDetailStrings(t, c, "stash_referenced_paths")) != 0 {
		t.Fatalf("nothing should qualify: %+v", c.Details)
	}
}

func TestWorktreeCleanlinessStashMalformedOrSymlinkedQualifiesNothing(t *testing.T) {
	cases := map[string]func(t *testing.T, dir string){
		"malformed": func(t *testing.T, dir string) {
			cfWrite(t, dir, ".backlogit/stash.jsonl", "{not json\n")
		},
		"no-text": func(t *testing.T, dir string) {
			cfWrite(t, dir, ".backlogit/stash.jsonl", `{"id":"A"}`+"\n")
		},
		"missing": func(t *testing.T, dir string) {},
		"symlink": func(t *testing.T, dir string) {
			cfWrite(t, dir, "real-stash.jsonl", `{"id":"A","text":"docs/req.md"}`+"\n")
			p := filepath.Join(dir, ".backlogit", "stash.jsonl")
			_ = os.Remove(p)
			if err := os.Symlink(filepath.Join(dir, "real-stash.jsonl"), p); err != nil {
				t.Skipf("cannot create symlink: %v", err)
			}
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			dir := wtRepo(t)
			cfWrite(t, dir, "docs/req.md", "r\n")
			setup(t, dir)
			c := wtCheck(dir)
			if name == "symlink" || name == "missing" {
				// stash.jsonl itself may be reported as dirt; the document must still block.
				if c.Token != TokenWorktreeDirty {
					t.Fatalf("unexpected: %+v", c)
				}
			}
			if c.Token != TokenWorktreeDirty || len(wtDetailStrings(t, c, "stash_referenced_paths")) != 0 {
				t.Fatalf("unexpected: %+v", c)
			}
			if c.Details["stash_reference_warning"] == nil {
				t.Fatalf("expected stash_reference_warning: %+v", c.Details)
			}
			blocking := wtDetailStrings(t, c, "blocking_paths")
			found := false
			for _, p := range blocking {
				found = found || p == "docs/req.md"
			}
			if !found {
				t.Fatalf("docs/req.md must block: %v", blocking)
			}
		})
	}
}
