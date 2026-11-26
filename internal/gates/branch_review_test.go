package gates

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestUnresolvedShipmentBlocksInEveryPhase(t *testing.T) {
	ws := t.TempDir()
	for _, phase := range []string{"pre_claim", "post_claim", "lifecycle", "ambient"} {
		r := EvaluateBranchTopology(ws, "99-S", phase, "feat/whatever")
		if r.Status != "block" || r.Token != TokenShipmentNotFound || r.ExpectedBranches == nil {
			t.Errorf("%s: %+v", phase, r)
		}
	}
}

func TestUnknownCurrentBranchBlocksButDetachedHeadIsExempt(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "7-S", "Seven", "    implementation_branch: feat/seven\n")
	for _, phase := range []string{"post_claim", "lifecycle", "ambient"} {
		if r := EvaluateBranchTopology(ws, "7-S", phase, ""); r.Status != "block" || r.Token != TokenBranchUnknown {
			t.Errorf("%s unknown branch must block: %+v", phase, r)
		}
		if r := EvaluateBranchTopology(ws, "7-S", phase, "HEAD"); r.Status != "pass" {
			t.Errorf("%s detached HEAD stays exempt: %+v", phase, r)
		}
	}
	if r := EvaluateBranchTopology(ws, "7-S", "pre_claim", ""); r.Status != "pass" {
		t.Errorf("pre_claim does not enforce ownership: %+v", r)
	}
}

func TestLoaderRejectsNonShipmentAndIDMismatch(t *testing.T) {
	ws := t.TempDir()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(q, "170-F.md"), []byte("---\nartifact_type: feature\nid: 170-F\ntitle: F\n---\n"), 0o644)
	_ = os.WriteFile(filepath.Join(q, "5-S.md"), []byte("---\nartifact_type: shipment\nid: 6-S\ntitle: F\n---\n"), 0o644)
	for _, id := range []string{"170-F", "5-S"} {
		if _, found, err := LoadShipmentBranchState(ws, id); err == nil || !found {
			t.Errorf("%s: want a rejection error, got found=%v err=%v", id, found, err)
		}
		if r := EvaluateBranchTopology(ws, id, "post_claim", "main"); r.Status != "block" || r.Token != TokenShipmentRecordUnreadable {
			t.Errorf("%s: %+v", id, r)
		}
	}
}

func TestLoaderRejectsSymlinkedRecord(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(outside, "8-S.md")
	_ = os.WriteFile(target, []byte("---\nartifact_type: shipment\nid: 8-S\ntitle: X\ncustom_fields:\n    implementation_branch: feat/escaped\n---\n"), 0o644)
	if err := os.Symlink(target, filepath.Join(q, "8-S.md")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := LoadShipmentBranchState(ws, "8-S"); err == nil {
		t.Fatal("a symlinked shipment record must be rejected")
	}
}

func TestLoaderRejectsSymlinkedQueueDirectory(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".backlogit"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(outside, "9-S.md"), []byte("---\nartifact_type: shipment\nid: 9-S\ntitle: X\n---\n"), 0o644)
	if err := os.Symlink(outside, filepath.Join(ws, ".backlogit", "queue")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, _, err := LoadShipmentBranchState(ws, "9-S"); err == nil {
		t.Fatal("a record reached through a symlinked queue directory must be rejected")
	}
}

func TestTitleAliasPreservesAlreadyOwnedBranch(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "11-S", "Alias Owner", "")
	for _, cur := range []string{"feat/alias-owner", "chore/alias-owner"} {
		r := EvaluateBranchTopology(ws, "11-S", "lifecycle", cur)
		if r.Status != "pass" || r.SelectedBranch != cur {
			t.Errorf("%s: owned alias must be preserved as selected_branch: %+v", cur, r)
		}
	}
	if bad := EvaluateBranchTopology(ws, "11-S", "lifecycle", "feat/11-s-resumed-work"); bad.Status != "block" || bad.Token != TokenBranchContainsBacklogID {
		t.Errorf("id-prefixed branch must be rejected with %s: %+v", TokenBranchContainsBacklogID, bad)
	}
	r := EvaluateBranchTopology(ws, "11-S", "pre_claim", "main")
	if r.SelectedBranch != "feat/alias-owner" {
		t.Errorf("off an owned branch the first alias is selected: %+v", r)
	}
	// An explicit contract stays exact (and artifact-ID branches block).
	writeShipment(t, ws, "12-S", "Alias Owner", "    implementation_branch: feat/exact\n")
	if r := EvaluateBranchTopology(ws, "12-S", "lifecycle", "feat/other-semantic"); r.Status != "block" || r.Token != TokenBranchMismatch {
		t.Errorf("explicit contract must be exact: %+v", r)
	}
}

func TestAmbientDefaultBranchComesFromWorkspaceNotHardcoded(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := hermeticRepo(t)
	writeShipment(t, ws, "13-S", "Thirteen", "    implementation_branch: feat/thirteen\n")
	hermeticGit(t, ws, "symbolic-ref", "refs/remotes/origin/HEAD", "refs/remotes/origin/trunk")
	if r := EvaluateBranchTopology(ws, "13-S", "ambient", "main"); r.Status != "block" {
		t.Errorf("an unrelated branch named main must not be exempt when the default is trunk: %+v", r)
	}
	if r := EvaluateBranchTopology(ws, "13-S", "ambient", "trunk"); r.Status != "pass" {
		t.Errorf("the configured default branch is exempt: %+v", r)
	}
}

func TestWorkspaceDefaultBranchesFallbackRequiresExistingRefs(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	for _, tc := range []struct {
		name       string
		initial    string
		extraRefs  []string
		remoteRefs []string
		want       []string
	}{
		{name: "local master only", initial: "master", want: []string{"master"}},
		{name: "remote master only", initial: "trunk", remoteRefs: []string{"refs/remotes/origin/master"}, want: []string{"master"}},
		{name: "main and master prefer main first", initial: "main", extraRefs: []string{"refs/heads/master"}, want: []string{"main", "master"}},
		{name: "no conventional refs", initial: "trunk", want: []string{}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			hermeticGit(t, ws, "init", "-b", tc.initial)
			hermeticGit(t, ws, "commit", "--allow-empty", "-m", "init")
			head, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
			for _, ref := range tc.extraRefs {
				hermeticGit(t, ws, "update-ref", ref, head)
			}
			for _, ref := range tc.remoteRefs {
				hermeticGit(t, ws, "update-ref", ref, head)
			}
			if got := workspaceDefaultBranches(ws); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("workspaceDefaultBranches() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestAppendForceAuditPersistsRecord(t *testing.T) {
	ws := t.TempDir()
	p, err := AppendForceAudit(ws, map[string]any{"overridden_token": "BRANCH_MISMATCH"})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(p)
	if !strings.Contains(string(b), "BRANCH_MISMATCH") || !strings.Contains(string(b), "timestamp") {
		t.Errorf("audit line: %s", b)
	}
	if _, err := AppendForceAudit(ws, nil); err == nil {
		t.Error("empty record must fail closed")
	}
}

func TestAppendForceAuditRejectsSymlinkedGatesDirectoryEscape(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, ".gsd", "gates")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := AppendForceAudit(ws, map[string]any{"overridden_token": "X"}); err == nil {
		t.Fatal("a symlinked gates directory escaping the workspace must fail closed")
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("nothing may be written outside the workspace: %v", entries)
	}
}

func TestAppendForceAuditRejectsLeafSymlinkToContainedFile(t *testing.T) {
	ws := t.TempDir()
	gates := filepath.Join(ws, ".gsd", "gates")
	if err := os.MkdirAll(gates, 0o755); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(ws, "inside.txt")
	if err := os.WriteFile(target, []byte("keep\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(gates, "pipeline-topology-force.jsonl")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := AppendForceAudit(ws, map[string]any{"overridden_token": "X"}); err == nil {
		t.Fatal("an audit-file symlink must be rejected even when its target is inside the workspace")
	}
	if b, _ := os.ReadFile(target); string(b) != "keep\n" {
		t.Fatalf("symlink target was modified: %q", b)
	}
}
