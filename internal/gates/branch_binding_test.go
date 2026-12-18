package gates

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func writeBindingRecord(t *testing.T, ws, id, body string) {
	t.Helper()
	path := ShipmentBranchBindingPath(ws, id)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func bindingDirMissing(ws, id string) bool {
	_, err := os.Stat(filepath.Dir(ShipmentBranchBindingPath(ws, id)))
	return os.IsNotExist(err)
}

func TestBindShipmentBranchGovernsResolutionAsExplicitContract(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "31-S", "Bound Capability", "")
	if outcome, err := BindShipmentBranch(ws, "31-S", "feat/chosen-capability"); err != nil || outcome != BindCreated {
		t.Fatalf("bind: outcome=%q err=%v", outcome, err)
	}
	for _, phase := range []string{"post_claim", "lifecycle", "ambient"} {
		pass := EvaluateBranchTopology(ws, "31-S", phase, "feat/chosen-capability")
		if pass.Status != "pass" || pass.ResolutionSource != ResolutionExplicitContract ||
			pass.SelectedBranch != "feat/chosen-capability" ||
			!reflect.DeepEqual(pass.ExpectedBranches, []string{"feat/chosen-capability"}) {
			t.Errorf("%s bound pass: %+v", phase, pass)
		}
		blk := EvaluateBranchTopology(ws, "31-S", phase, "feat/bound-capability")
		if blk.Status != "block" || blk.Token != TokenBranchMismatch || blk.ResolutionSource != ResolutionExplicitContract {
			t.Errorf("%s title alias must not override the binding: %+v", phase, blk)
		}
	}
	if st, found, err := LoadShipmentBranchState(ws, "31-S"); err != nil || !found || st.ImplementationBranch != nil {
		t.Errorf("the Backlogit-owned field must stay absent: %+v found=%v err=%v", st, found, err)
	}
}

func TestBindShipmentBranchIsIdempotentAndRefusesRebinding(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "32-S", "Rebind", "")
	if _, err := BindShipmentBranch(ws, "32-S", "feat/first"); err != nil {
		t.Fatal(err)
	}
	if outcome, err := BindShipmentBranch(ws, "32-S", "feat/first"); err != nil || outcome != BindUnchanged {
		t.Fatalf("identical rebind: outcome=%q err=%v", outcome, err)
	}
	if _, err := BindShipmentBranch(ws, "32-S", "feat/second"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("a different branch must be refused with %s: %v", TokenBranchBindingConflict, err)
	}
	raw, err := os.ReadFile(ShipmentBranchBindingPath(ws, "32-S"))
	if err != nil || strings.TrimSpace(string(raw)) != "feat/first" {
		t.Errorf("a refused rebind must leave the record untouched: %q %v", raw, err)
	}
}

func TestBindShipmentBranchRespectsBacklogitContract(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "34-S", "Field", "    implementation_branch: feat/field-owned\n")
	if outcome, err := BindShipmentBranch(ws, "34-S", "feat/field-owned"); err != nil || outcome != BindBacklogitContract {
		t.Fatalf("same branch as the field: outcome=%q err=%v", outcome, err)
	}
	if _, err := os.Stat(ShipmentBranchBindingPath(ws, "34-S")); !os.IsNotExist(err) {
		t.Errorf("no record is needed when Backlogit already owns the branch: %v", err)
	}
	if _, err := BindShipmentBranch(ws, "34-S", "feat/other"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("a branch differing from the field must be refused: %v", err)
	}

	// An existing record that disagrees with the field blocks even a matching bind request.
	writeBindingRecord(t, ws, "34-S", "feat/different\n")
	if _, err := BindShipmentBranch(ws, "34-S", "feat/field-owned"); err == nil || !strings.Contains(err.Error(), TokenBranchBindingConflict) {
		t.Fatalf("an existing conflicting binding must not be reported as satisfied: %v", err)
	}
	if res := EvaluateBranchTopology(ws, "34-S", "lifecycle", "feat/field-owned"); res.Status != "block" || res.Token != TokenBranchBindingConflict {
		t.Errorf("resolution must report the conflict: %+v", res)
	}
}

func TestBindShipmentBranchRejectsUnusableInputsWithoutWriting(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "33-S", "Inputs", "")
	cases := []struct{ name, id, branch, token string }{
		{"leading-hyphen", "33-S", "-evil", TokenImplementationBranchMalformed},
		{"dotdot", "33-S", "a..b", TokenImplementationBranchMalformed},
		{"backlog-id", "33-S", "feat/33-s-work", TokenBranchContainsBacklogID},
		{"unknown-shipment", "99-S", "feat/valid", TokenShipmentNotFound},
		{"path-like-shipment", "..", "feat/valid", TokenShipmentNotFound},
		{"default-main", "33-S", "main", TokenImplementationBranchMalformed},
		{"default-master", "33-S", "master", TokenImplementationBranchMalformed},
		{"invalid-utf8", "33-S", "feat/bad\xff\xfename", TokenImplementationBranchMalformed},
		{"replacement-rune", "33-S", "feat/a\ufffdb", TokenImplementationBranchMalformed},
		{"component-too-long-for-lock", "33-S", "feat/" + strings.Repeat("a", 251), TokenImplementationBranchMalformed},
		{"name-too-long", "33-S", strings.TrimSuffix(strings.Repeat("feat/"+strings.Repeat("a", 45)+"/", 30), "/"), TokenImplementationBranchMalformed},
		{"windows-device-name", "33-S", "feat/NUL", TokenImplementationBranchMalformed},
		{"windows-device-with-extension", "33-S", "feat/com1.txt", TokenImplementationBranchMalformed},
		{"windows-invalid-pipe", "33-S", "feat/a|b", TokenImplementationBranchMalformed},
		{"windows-invalid-angle", "33-S", "feat/a<b", TokenImplementationBranchMalformed},
		{"windows-invalid-quote", "33-S", `feat/a"b`, TokenImplementationBranchMalformed},
		{"windows-invalid-colon", "33-S", "feat/a:b", TokenImplementationBranchMalformed},
		{"windows-superscript-device", "33-S", "feat/COM\u00b9", TokenImplementationBranchMalformed},
	}
	for _, c := range cases {
		if _, err := BindShipmentBranch(ws, c.id, c.branch); err == nil || !strings.Contains(err.Error(), c.token) {
			t.Errorf("%s: want %s, got %v", c.name, c.token, err)
		}
	}
	if !bindingDirMissing(ws, "33-S") {
		t.Error("a rejected bind must not create the binding directory")
	}
	if _, err := BindShipmentBranch(ws, "33-S", "feat/console-output"); err != nil {
		t.Errorf("a name merely containing a device name is valid: %v", err)
	}
	if got := EvaluateBranchTopology(ws, "33-S", "lifecycle", "feat/console-output"); got.Status != "pass" {
		t.Errorf("the bound name must resolve: %+v", got)
	}
}

func TestBranchResolutionTokenMatchesTheLeadingTokenOnly(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "41-S", "Token", "    implementation_branch: feat/BRANCH_CONTAINS_BACKLOG_ID\n")
	writeBindingRecord(t, ws, "41-S", "feat/different\n")
	res := EvaluateBranchTopology(ws, "41-S", "lifecycle", "feat/different")
	if res.Status != "block" || res.Token != TokenBranchBindingConflict {
		t.Errorf("a conflict naming a token-like branch must keep its own token: %+v", res)
	}
}

func TestResolutionFailsClosedOnMalformedBindingRecords(t *testing.T) {
	bad := map[string]string{
		"empty":             "",
		"newline-only":      "\n",
		"two-lines":         "feat/a\nfeat/b\n",
		"carriage-return":   "feat/a\r\n",
		"leading-hyphen":    "-evil\n",
		"backlog-id":        "feat/36-s-work\n",
		"invalid-utf8":      "feat/bad\xffname\n",
		"replacement-rune":  "feat/a\ufffdb\n",
		"default-branch":    "main\n",
		"long-component":    "feat/" + strings.Repeat("a", 251) + "\n",
		"windows-device":    "feat/NUL\n",
		"oversized-content": strings.Repeat("feat/a/", 400),
	}
	for name, body := range bad {
		ws := t.TempDir()
		writeShipment(t, ws, "36-S", "Malformed", "")
		writeBindingRecord(t, ws, "36-S", body)
		res := EvaluateBranchTopology(ws, "36-S", "lifecycle", "feat/a")
		if res.Status != "block" || (res.Token != TokenImplementationBranchMalformed && res.Token != TokenBranchContainsBacklogID) {
			t.Errorf("%s must fail closed, never fall back to the title alias: %+v", name, res)
		}
	}
}

func TestBindingNeverMakesAMissingShipmentResolvableAndRejectsLinks(t *testing.T) {
	ws := t.TempDir()
	writeBindingRecord(t, ws, "38-S", "feat/orphan\n")
	if r := EvaluateBranchTopology(ws, "38-S", "lifecycle", "feat/orphan"); r.Status != "block" || r.Token != TokenShipmentNotFound {
		t.Errorf("a binding must not make a missing shipment resolvable: %+v", r)
	}

	writeShipment(t, ws, "39-S", "Linked", "")
	target := filepath.Join(ws, "elsewhere.branch")
	if err := os.WriteFile(target, []byte("feat/escaped\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := ShipmentBranchBindingPath(ws, "39-S")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if r := EvaluateBranchTopology(ws, "39-S", "lifecycle", "feat/escaped"); r.Status != "block" {
		t.Errorf("a linked binding record must be rejected: %+v", r)
	}
}

func TestBindShipmentBranchRefusesALinkedParentBeforeCreatingAnything(t *testing.T) {
	ws := t.TempDir()
	outside := t.TempDir()
	writeShipment(t, ws, "44-S", "Escape", "")
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(ws, ".gsd", "gates")); err != nil {
		t.Skipf("symlinks unavailable: %v", err)
	}
	if _, err := BindShipmentBranch(ws, "44-S", "feat/escaped"); err == nil {
		t.Fatal("a binding directory resolving outside the workspace must be refused")
	}
	if entries, err := os.ReadDir(outside); err != nil || len(entries) != 0 {
		t.Errorf("nothing may be created outside the workspace: %v %v", entries, err)
	}
}

func TestBindShipmentBranchChecksGitIgnoreAndRefCollisions(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "init")
	writeShipment(t, ws, "46-S", "Ignore", "")

	_, err := BindShipmentBranch(ws, "46-S", "feat/ignored-binding")
	if err == nil || !strings.Contains(err.Error(), TokenBindingNotIgnored) {
		t.Fatalf("an unignored binding path must be refused with %s: %v", TokenBindingNotIgnored, err)
	}
	if _, statErr := os.Stat(ShipmentBranchBindingPath(ws, "46-S")); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be written when the path is not ignored: %v", statErr)
	}

	if err := os.WriteFile(filepath.Join(ws, ".gitignore"), []byte(".gsd/gates/\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hermeticGit(t, ws, "branch", "feat/payments/fix")
	for _, branch := range []string{"feat/payments", "feat/payments/fix/sub"} {
		if _, err := BindShipmentBranch(ws, "46-S", branch); err == nil || !strings.Contains(err.Error(), TokenBranchRefCollision) {
			t.Errorf("%s collides with an existing ref and must be refused with %s: %v", branch, TokenBranchRefCollision, err)
		}
	}
	if !bindingDirMissing(ws, "46-S") {
		t.Error("a refused collision must not create the binding directory")
	}
	// A different casing collides on case-insensitive filesystems, so it is refused everywhere.
	hermeticGit(t, ws, "branch", "feat/Casing/fix")
	if _, err := BindShipmentBranch(ws, "46-S", "feat/casing"); err == nil || !strings.Contains(err.Error(), TokenBranchRefCollision) {
		t.Errorf("a case-variant prefix must be refused with %s: %v", TokenBranchRefCollision, err)
	}
	// Remote-tracking refs live in another namespace and must not block a valid local branch.
	hermeticGit(t, ws, "update-ref", "refs/remotes/upstream/feat/remote-only/fix", "HEAD")
	if _, err := BindShipmentBranch(ws, "46-S", "feat/remote-only"); err != nil {
		t.Errorf("a remote-tracking ref must not block a local branch: %v", err)
	}
	hermeticGit(t, ws, "update-ref", "-d", "refs/remotes/upstream/feat/remote-only/fix")
	if err := os.Remove(ShipmentBranchBindingPath(ws, "46-S")); err != nil {
		t.Fatal(err)
	}
	if outcome, err := BindShipmentBranch(ws, "46-S", "feat/payments/fix"); err != nil || outcome != BindCreated {
		t.Errorf("binding an existing branch name is valid: outcome=%q err=%v", outcome, err)
	}
	if outcome, err := BindShipmentBranch(ws, "46-S", "feat/payments/fix"); err != nil || outcome != BindUnchanged {
		t.Errorf("an identical retry is idempotent: outcome=%q err=%v", outcome, err)
	}
}

func TestBindShipmentBranchPropagatesGitFailuresAndAllowsNoRepository(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	broken := t.TempDir()
	writeShipment(t, broken, "49-S", "Broken", "")
	if err := os.MkdirAll(filepath.Join(broken, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := BindShipmentBranch(broken, "49-S", "feat/unverifiable"); err == nil {
		t.Fatal("a repository git cannot verify must not be treated as ignoring the binding")
	}
	if _, statErr := os.Stat(ShipmentBranchBindingPath(broken, "49-S")); !os.IsNotExist(statErr) {
		t.Errorf("nothing may be published when the ignore rule cannot be verified: %v", statErr)
	}

	plain := t.TempDir()
	writeShipment(t, plain, "50-S", "NoGit", "")
	if outcome, err := BindShipmentBranch(plain, "50-S", "feat/no-repository"); err != nil || outcome != BindCreated {
		t.Fatalf("a workspace outside any repository has nothing to commit: outcome=%q err=%v", outcome, err)
	}
}
