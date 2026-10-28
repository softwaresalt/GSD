package gitops

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(out)), code
}

func fixture(t *testing.T, id, implBranch string) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	git(t, ws, "init", "-b", "main")
	git(t, ws, "commit", "--allow-empty", "-m", "init")
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nartifact_type: shipment\nid: " + id + "\nstatus: active\ntitle: Ensure Fixture\n"
	if implBranch != "" {
		body += "custom_fields:\n    implementation_branch: " + implBranch + "\n"
	}
	body += "---\n"
	if err := os.WriteFile(filepath.Join(q, id+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	// Track nothing: .backlogit is untracked, so the worktree has untracked files only.
	return ws
}

func head(t *testing.T, ws string) string {
	out, _ := git(t, ws, "rev-parse", "--abbrev-ref", "HEAD")
	return out
}

func TestEnsureBranchEnsuredCreatesAndIsIdempotent(t *testing.T) {
	ws := fixture(t, "1-S", "feat/ensure-me")
	res := EnsureBranch(context.Background(), ws, "1-S")
	if res.Outcome != OutcomeEnsured || !res.OK {
		t.Fatalf("want BRANCH_ENSURED, got %+v", res)
	}
	if got := head(t, ws); got != "feat/ensure-me" {
		t.Fatalf("postcondition: HEAD=%s", got)
	}
	git(t, ws, "switch", "main")
	res = EnsureBranch(context.Background(), ws, "1-S") // branch now exists: plain switch
	if res.Outcome != OutcomeEnsured || head(t, ws) != "feat/ensure-me" {
		t.Fatalf("second ensure: %+v head=%s", res, head(t, ws))
	}
	blob, _ := json.Marshal(res)
	if strings.Contains(string(blob), "feat/ensure-me") {
		t.Fatalf("the resolved branch name must never reach the agent: %s", blob)
	}
}

func TestEnsureBranchRefusals(t *testing.T) {
	for name, impl := range map[string]string{"option-like": "-evil", "check-ref-format": "a..b", "at-sign": "@"} {
		ws := fixture(t, "2-S", impl)
		res := EnsureBranch(context.Background(), ws, "2-S")
		if res.Outcome != OutcomeRefused || res.OK {
			t.Errorf("%s: want BRANCH_REFUSED, got %+v", name, res)
		}
		if head(t, ws) != "main" {
			t.Errorf("%s: HEAD moved to %s", name, head(t, ws))
		}
	}
	ws := fixture(t, "3-S", "feat/x")
	if res := EnsureBranch(context.Background(), ws, "99-S"); res.Outcome != OutcomeRefused {
		t.Errorf("unknown shipment must be refused: %+v", res)
	}
	if res := EnsureBranch(context.Background(), ws, "-S; rm"); res.Outcome != OutcomeRefused {
		t.Errorf("hostile shipment id must be refused: %+v", res)
	}
	if head(t, ws) != "main" {
		t.Errorf("HEAD moved")
	}
}

func TestEnsureBranchRefusesOnConflictingDirtyWorktree(t *testing.T) {
	ws := fixture(t, "4-S", "feat/dirty")
	if err := os.WriteFile(filepath.Join(ws, "f.txt"), []byte("1"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, ws, "add", "f.txt")
	git(t, ws, "commit", "-m", "f")
	git(t, ws, "switch", "--create", "feat/dirty")
	if err := os.WriteFile(filepath.Join(ws, "f.txt"), []byte("2"), 0o644); err != nil {
		t.Fatal(err)
	}
	git(t, ws, "commit", "-am", "f2")
	git(t, ws, "switch", "main")
	if err := os.WriteFile(filepath.Join(ws, "f.txt"), []byte("dirty"), 0o644); err != nil {
		t.Fatal(err)
	}
	res := EnsureBranch(context.Background(), ws, "4-S")
	if res.Outcome != OutcomeRefused {
		t.Fatalf("dirty conflicting worktree must refuse, never force: %+v", res)
	}
	if head(t, ws) != "main" {
		t.Fatalf("HEAD=%s", head(t, ws))
	}
}

func TestEnsureBranchRefusesNestedWorkspaceAndIgnoresGitDirOverride(t *testing.T) {
	ws := fixture(t, "5-S", "feat/nested")
	sub := filepath.Join(ws, "sub")
	if err := os.MkdirAll(filepath.Join(sub, ".backlogit", "queue"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(filepath.Join(ws, ".backlogit", "queue", "5-S.md"))
	if err := os.WriteFile(filepath.Join(sub, ".backlogit", "queue", "5-S.md"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	if res := EnsureBranch(context.Background(), sub, "5-S"); res.Outcome != OutcomeRefused || res.Code != "WORKSPACE_NOT_REPO_TOP" {
		t.Fatalf("nested workspace must be refused: %+v", res)
	}
	if head(t, ws) != "main" {
		t.Fatalf("ancestor repository was modified: %s", head(t, ws))
	}
	other := fixture(t, "6-S", "feat/other")
	t.Setenv("GIT_DIR", filepath.Join(other, ".git"))
	t.Setenv("GIT_WORK_TREE", other)
	if res := EnsureBranch(context.Background(), ws, "5-S"); res.Outcome == OutcomeEnsured && head(t, other) != "main" {
		t.Fatalf("GIT_DIR must not redirect the operation: other=%s", head(t, other))
	}
	t.Setenv("GIT_DIR", "")
	t.Setenv("GIT_WORK_TREE", "")
}

func TestSpecShape(t *testing.T) {
	s := Spec()
	if s.Namespace != "git" || s.Name != "ensure-branch" || s.MCP || s.Handler == nil {
		t.Fatalf("spec: %+v", s)
	}
	if len(s.Params) != 1 || s.Params[0].Name != "shipment" || !s.Params[0].Required {
		t.Fatalf("params: %+v", s.Params)
	}
}

func TestEnsureBranchWithTagSharingBranchName(t *testing.T) {
	ws := fixture(t, "2-S", "feat/shared-name")
	git(t, ws, "tag", "feat/shared-name")
	res := EnsureBranch(context.Background(), ws, "2-S")
	if res.Outcome != OutcomeEnsured || !res.OK {
		t.Fatalf("a tag sharing the branch name must not break the postcondition: %+v", res)
	}
}

func TestEnsureBranchComparesNonASCIIBranchVerbatim(t *testing.T) {
	ws := fixture(t, "3-S", "feat/nbsp\u00a0")
	res := EnsureBranch(context.Background(), ws, "3-S")
	if res.Outcome != OutcomeEnsured || !res.OK {
		t.Fatalf("a trailing U+00A0 in the branch name must be compared verbatim: %+v", res)
	}
}
