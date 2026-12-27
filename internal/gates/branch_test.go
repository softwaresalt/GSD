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

// ---- hermetic git helpers --------------------------------------------------

func hermeticGit(t *testing.T, dir string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_SYSTEM="+os.DevNull,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else {
			t.Fatalf("git %v: %v", args, err)
		}
	}
	return strings.TrimSpace(string(out)), code
}

func gitAvailable() bool { _, err := exec.LookPath("git"); return err == nil }

// hermeticRepo builds a repo with scripted checkout history main -> a -> b -> c,
// so @{-1} and @{-2} are known-resolvable and @{-9} is not.
func hermeticRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	hermeticGit(t, dir, "init", "-b", "main")
	hermeticGit(t, dir, "commit", "--allow-empty", "-m", "init")
	for _, b := range []string{"a", "b", "c"} {
		if out, code := hermeticGit(t, dir, "switch", "--create", b); code != 0 {
			t.Fatalf("switch %s: %s", b, out)
		}
	}
	return dir
}

// writeShipment writes a minimal shipment record into a fixture workspace.
func writeShipment(t *testing.T, ws, id, title string, customFields string) {
	t.Helper()
	q := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(q, 0o755); err != nil {
		t.Fatal(err)
	}
	body := "---\nartifact_type: shipment\nid: " + id + "\nstatus: active\ntitle: " + title + "\n"
	if customFields != "" {
		body += "custom_fields:\n" + customFields
	}
	body += "---\n\nbody\n"
	if err := os.WriteFile(filepath.Join(q, id+".md"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ---- validator V1-V11 + option-like ---------------------------------------

func TestValidateBranchShortNameRules(t *testing.T) {
	cases := []struct {
		name, rule string
	}{
		{"", "V1"}, {"   ", "V1"}, {"\t", "V1"},
		{"-foo", "V2"}, {"--force", "V2"}, {"-", "V3"}, {"---", "V3"},
		{"/foo", "V4"}, {"foo/", "V4"}, {"a//b", "V4"},
		{".foo", "V5"}, {"foo.", "V5"}, {"a..b", "V5"},
		{"a b", "V6"}, {"a\x01b", "V6"}, {"a\x7fb", "V6"}, {"a\tb", "V6"},
		{"a~b", "V7"}, {"a^b", "V7"}, {"a:b", "V7"}, {"a?b", "V7"}, {"a*b", "V7"}, {"a[b", "V7"}, {"a\\b", "V7"},
		{"foo.lock", "V8"}, {"a/foo.lock", "V8"}, {"a.lock/b", "V8"},
		{"a/.hidden", "V9"},
		{"@", "V10"}, {"a@{b", "V10"}, {"@{-1}", "V10"}, {"foo@{1}", "V10"},
		{"a./b", "V11"}, {"HEAD", "V12"},
	}
	for _, c := range cases {
		err := ValidateBranchShortName(c.name)
		be, ok := err.(*BranchNameError)
		if !ok {
			t.Errorf("%q: want *BranchNameError rule %s, got %v", c.name, c.rule, err)
			continue
		}
		if be.Rule != c.rule {
			// V11 (trailing '.') and V5 overlap; accept either for trailing dot only.
			t.Errorf("%q: rule = %s, want %s", c.name, be.Rule, c.rule)
		}
	}
	for _, ok := range []string{"feat/178-s-branch-resolution", "a", "release/1.0", "chore/x_y", "foo@bar", "UPPER/case"} {
		if err := ValidateBranchShortName(ok); err != nil {
			t.Errorf("%q should be valid, got %v", ok, err)
		}
	}
}

func TestIsOptionLikeIsAStandaloneInvariant(t *testing.T) {
	for _, n := range []string{"-", "--", "-x", "--upload-pack=evil", "-b"} {
		if !IsOptionLike(n) {
			t.Errorf("%q must be option-like", n)
		}
		if err := ValidateBranchShortName(n); err == nil {
			t.Errorf("%q must be rejected by the validator", n)
		}
	}
	for _, n := range []string{"feat/x", "a-b", "x-"} {
		if IsOptionLike(n) {
			t.Errorf("%q must not be option-like", n)
		}
	}
}

// ---- check-ref-format superset corpus + divergence set D -------------------

func TestCheckRefFormatSupersetCorpusAndDivergenceSet(t *testing.T) {
	corpus := []string{
		"feat/x", "a", "a/b/c", "a-b", "a_b", "release/1.0", "foo@bar", "UPPER",
		"", " ", "a b", "a//b", "/a", "a/", ".a", "a.", "a..b", "a~b", "a^b", "a:b", "a?b", "a*b", "a[b", "a\\b",
		"a.lock", "x/a.lock", "a.lock/x", "x/.a", "@", "a@{b", "foo@{1}", "main@{0}", "a@{b}", "@{u}", "@{upstream}",
		"foo@{upstream}", "@{-0}", "@{-1}", "@{-2}", "@{-9}", "a\x01b", "HEAD",
	}
	if !gitAvailable() {
		t.Skip("git binary unavailable: corpus skipped loudly; frozen validator corpus still asserted by TestValidateBranchShortNameRules")
	}
	repo := hermeticRepo(t)
	var diverged []string
	for _, name := range corpus {
		if strings.ContainsRune(name, 0) {
			continue
		}
		_, code := hermeticGit(t, repo, "check-ref-format", "--branch", name)
		gitAccepts := code == 0
		valAccepts := ValidateBranchShortName(name) == nil
		if valAccepts && !gitAccepts {
			t.Errorf("(i) validator accepts %q but git rejects it", name)
		}
		if gitAccepts && !valAccepts {
			diverged = append(diverged, name)
		}
	}
	sort.Strings(diverged)
	want := []string{"@", "@{-1}", "@{-2}"}
	if !reflect.DeepEqual(diverged, want) {
		t.Errorf("divergence set D = %q, want exactly %q", diverged, want)
	}
	// @{-9} is unresolvable in the hermetic repo: shared rejection, not divergence.
	if _, code := hermeticGit(t, repo, "check-ref-format", "--branch", "@{-9}"); code == 0 {
		t.Errorf("@{-9} must be unresolvable in the hermetic fixture")
	}
}

// ---- two-rung resolver ------------------------------------------------------

func strp(s string) *string { return &s }

func TestResolveExpectedBranchesTwoRungs(t *testing.T) {
	r, err := ResolveExpectedBranches(ShipmentBranchState{ID: "178-S", Title: "Some Title", ImplementationBranch: strp("feat/explicit-name")})
	if err != nil {
		t.Fatal(err)
	}
	if r.ResolutionSource != ResolutionExplicitContract || r.SelectedBranch != "feat/explicit-name" ||
		!reflect.DeepEqual(r.ExpectedBranches, []string{"feat/explicit-name"}) {
		t.Errorf("explicit rung: %+v", r)
	}
	r, err = ResolveExpectedBranches(ShipmentBranchState{ID: "178-S", Title: "Some Title"})
	if err != nil {
		t.Fatal(err)
	}
	if r.ResolutionSource != ResolutionTitleAlias || r.SelectedBranch == "" || len(r.ExpectedBranches) == 0 ||
		r.ExpectedBranches[0] != r.SelectedBranch {
		t.Errorf("title_alias rung: %+v", r)
	}
	if ResolutionExplicitContract != "explicit_contract" || ResolutionTitleAlias != "title_alias" {
		t.Errorf("resolution_source enum frozen at exactly two members")
	}
}

func TestResolveMalformedExplicitFailsClosedWithoutFallback(t *testing.T) {
	for _, bad := range []string{"", "  ", "-x", "a..b", "@", "feat/a b"} {
		r, err := ResolveExpectedBranches(ShipmentBranchState{ID: "1-S", Title: "Title", ImplementationBranch: strp(bad)})
		if err == nil {
			t.Errorf("%q must fail closed, got %+v", bad, r)
			continue
		}
		if !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
			t.Errorf("%q: error lacks token: %v", bad, err)
		}
		if r.SelectedBranch != "" || len(r.ExpectedBranches) != 0 {
			t.Errorf("%q: title_alias rung must NOT be consulted: %+v", bad, r)
		}
	}
	_, err := ResolveExpectedBranches(ShipmentBranchState{ID: "1-S", Title: "T", RawImplementationSet: true})
	if err == nil || !strings.Contains(err.Error(), TokenImplementationBranchMalformed) {
		t.Errorf("non-string implementation_branch must be malformed: %v", err)
	}
}

func TestResolverExitNeverLeadingHyphen(t *testing.T) {
	for _, title := range []string{"-rf evil", "--upload-pack=x", "---", "", "  - leading"} {
		r, err := ResolveExpectedBranches(ShipmentBranchState{ID: "9-S", Title: title})
		if err != nil {
			t.Fatalf("title %q: %v", title, err)
		}
		for _, b := range append([]string{r.SelectedBranch}, r.ExpectedBranches...) {
			if strings.HasPrefix(b, "-") || ValidateBranchShortName(b) != nil {
				t.Errorf("title %q produced unsafe branch %q", title, b)
			}
		}
	}
}

// ---- seven-row regression matrix (stash 14F4D6F3) --------------------------

func TestSevenRowRegressionMatrix(t *testing.T) {
	type row struct {
		name    string
		impl    *string
		wantSrc string
		wantSel string // "" means title-derived, only non-empty asserted
		wantErr bool
	}
	rows := []row{
		{"explicit-differs-from-alias", strp("feat/totally-different"), ResolutionExplicitContract, "feat/totally-different", false},
		{"explicit-equals-alias-shape", strp("feat/branch-resolution"), ResolutionExplicitContract, "feat/branch-resolution", false},
		{"explicit-backlog-id-rejected", strp("feat/178-s"), ResolutionExplicitContract, "", true},
		{"absent-falls-to-title-alias", nil, ResolutionTitleAlias, "feat/branch-resolution", false},
		{"malformed-leading-hyphen", strp("-bad"), ResolutionExplicitContract, "", true},
		{"malformed-dotdot", strp("a..b"), ResolutionExplicitContract, "", true},
		{"explicit-chore-prefix", strp("chore/x"), ResolutionExplicitContract, "chore/x", false},
		{"explicit-nested", strp("feat/a/b"), ResolutionExplicitContract, "feat/a/b", false},
	}
	for _, r := range rows {
		res, err := ResolveExpectedBranches(ShipmentBranchState{ID: "178-S", Title: "Branch Resolution", ImplementationBranch: r.impl})
		if (err != nil) != r.wantErr {
			t.Errorf("%s: err=%v wantErr=%v", r.name, err, r.wantErr)
			continue
		}
		if r.wantErr {
			if len(res.ExpectedBranches) != 0 {
				t.Errorf("%s: title_alias consulted on malformed value", r.name)
			}
			continue
		}
		if res.ResolutionSource != r.wantSrc {
			t.Errorf("%s: source %s want %s", r.name, res.ResolutionSource, r.wantSrc)
		}
		if r.wantSel != "" && res.SelectedBranch != r.wantSel {
			t.Errorf("%s: selected %s want %s", r.name, res.SelectedBranch, r.wantSel)
		}
	}
}

// ---- loader + gate JSON fields across the four phases ----------------------

func TestLoadShipmentBranchState(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "5-S", "Five", "    implementation_branch: feat/five\n")
	st, found, err := LoadShipmentBranchState(ws, "5-S")
	if err != nil || !found || st.ImplementationBranch == nil || *st.ImplementationBranch != "feat/five" || st.Title != "Five" {
		t.Fatalf("explicit: %+v found=%v err=%v", st, found, err)
	}
	writeShipment(t, ws, "6-S", "Six", "")
	st, found, err = LoadShipmentBranchState(ws, "6-S")
	if err != nil || !found || st.ImplementationBranch != nil {
		t.Fatalf("no-field compatibility invariant: %+v found=%v err=%v", st, found, err)
	}
	if _, found, _ = LoadShipmentBranchState(ws, "99-S"); found {
		t.Fatal("unknown shipment must report found=false")
	}
}

func TestGateJSONFieldsAllPhasesPassAndBlock(t *testing.T) {
	ws := t.TempDir()
	writeShipment(t, ws, "7-S", "Seven", "    implementation_branch: feat/seven-explicit\n")
	writeShipment(t, ws, "8-S", "Eight", "    implementation_branch: -evil\n")
	for _, phase := range []string{"pre_claim", "post_claim", "lifecycle", "ambient"} {
		pass := EvaluateBranchTopology(ws, "7-S", phase, "feat/seven-explicit")
		if pass.Status != "pass" || pass.ResolutionSource != ResolutionExplicitContract ||
			pass.SelectedBranch != "feat/seven-explicit" || !reflect.DeepEqual(pass.ExpectedBranches, []string{"feat/seven-explicit"}) {
			t.Errorf("%s pass path: %+v", phase, pass)
		}
		malformed := EvaluateBranchTopology(ws, "8-S", phase, "feat/anything")
		if malformed.Status != "block" || malformed.Token != TokenImplementationBranchMalformed ||
			malformed.ResolutionSource != ResolutionExplicitContract || malformed.ExpectedBranches == nil {
			t.Errorf("%s malformed block path: %+v", phase, malformed)
		}
		if phase == "pre_claim" {
			continue // the branch is created after pre_claim; ownership is not enforced there
		}
		blk := EvaluateBranchTopology(ws, "7-S", phase, "feat/other")
		if blk.Status != "block" || blk.Token != "BRANCH_MISMATCH" || blk.ResolutionSource != ResolutionExplicitContract ||
			blk.SelectedBranch != "feat/seven-explicit" || len(blk.ExpectedBranches) != 1 {
			t.Errorf("%s mismatch block path: %+v", phase, blk)
		}
	}
	amb := EvaluateBranchTopology(ws, "", "ambient", "main")
	if amb.Status != "pass" || amb.ResolutionSource != ResolutionTitleAlias || amb.ExpectedBranches == nil {
		t.Errorf("ambient no-shipment compatibility: %+v", amb)
	}
}

func TestFixtureRegressions018_020_025AndNoFieldCompatibility(t *testing.T) {
	ws := t.TempDir()
	// 018-S/020-S resolve clean semantic title_alias slugs and reject legacy id-prefixed branches; 025-S uses an explicit field.
	writeShipment(t, ws, "018-S", "Rollout Alpha", "")
	writeShipment(t, ws, "020-S", "Rollout Beta", "")
	writeShipment(t, ws, "025-S", "Rollout Gamma", "    implementation_branch: feat/gamma-explicit\n")
	for id, slug := range map[string]string{"018-S": "feat/rollout-alpha", "020-S": "feat/rollout-beta"} {
		res := EvaluateBranchTopology(ws, id, "lifecycle", slug)
		if res.Status != "pass" || res.ResolutionSource != ResolutionTitleAlias {
			t.Errorf("%s: no-field shipment must resolve semantic title_alias %s: %+v", id, slug, res)
		}
		legacy := EvaluateBranchTopology(ws, id, "lifecycle", "feat/"+strings.ToLower(id)+"-anything")
		if legacy.Status != "block" || legacy.Token != TokenBranchContainsBacklogID {
			t.Errorf("%s: legacy id-prefixed branch must fail closed with %s: %+v", id, TokenBranchContainsBacklogID, legacy)
		}
	}
	res := EvaluateBranchTopology(ws, "025-S", "lifecycle", "feat/rollout-gamma")
	if res.Status != "block" || res.SelectedBranch != "feat/gamma-explicit" {
		t.Errorf("025-S: explicit contract must govern over the title alias: %+v", res)
	}
}

func TestSingleResolverCallSite(t *testing.T) {
	// Structural test (plan risk R2): outside tests and branch.go, nothing may
	// derive branch aliases; every caller goes through ResolveExpectedBranches.
	root := filepath.Join("..", "..")
	var offenders []string
	_ = filepath.Walk(filepath.Join(root, "internal"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") ||
			filepath.Base(p) == "branch.go" {
			return nil
		}
		b, _ := os.ReadFile(p)
		if strings.Contains(string(b), "titleAliasBranches(") || strings.Contains(string(b), "slugifyTitle(") {
			offenders = append(offenders, p)
		}
		return nil
	})
	if len(offenders) != 0 {
		t.Errorf("alias derivation leaked outside branch.go: %v", offenders)
	}
	b, err := os.ReadFile("branch.go")
	if err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(string(b), "titleAliasBranches("); n < 2 {
		t.Errorf("titleAliasBranches must be defined and called exactly once inside the resolver (found %d mentions)", n)
	}
	// Scoped absence of the withdrawn third rung.
	if strings.Contains(string(b), "workspace_convention") {
		t.Errorf("third precedence rung must not exist in branch.go")
	}
}

func TestBranchRejectsBacklogArtifactIDs(t *testing.T) {
	// 1. ValidateSemanticBranchSlug rejects any WIT/backlogit artifact identifier in branch slugs.
	for _, bad := range []string{
		"feat/9-s",
		"feat/178-s",
		"feat/178-s-branch-resolution",
		"feat/247-s-240-f-toon-codec",
		"feat/repair.247-s",
		"feat/247-s.repair",
		"chore/stage-247-s",
		"chore/stage-12",
		"fix/240.001-t-null-check",
		"fix/240-001-t-null-check",
		"plan/040-dl-routing",
		"post-merge/022-stash-filter",
		"post-merge/228-s-221-f-closure",
	} {
		if err := ValidateSemanticBranchSlug(bad); err == nil {
			t.Errorf("expected ValidateSemanticBranchSlug(%q) to fail with BRANCH_CONTAINS_BACKLOG_ID", bad)
		}
	}

	// 2. Clean semantic customer-meaningful slugs pass (including 2-d, 1-b-tree, 2-c).
	for _, good := range []string{
		"feat/agent-workflow-refactor",
		"feat/toon-serialization-and-shaper",
		"feat/add-2-d-printing",
		"feat/phase-1-b-tree",
		"feat/http-2-c-upgrade",
		"plan/stage-ship-workflow-refactor",
		"chore/ste-prompt-diet",
		"fix/oauth-v2-refresh",
		"post-merge/agent-workflow-refactor",
		"post-merge/stash-filter",
		"release/1.7.0",
	} {
		if err := ValidateSemanticBranchSlug(good); err != nil {
			t.Errorf("expected clean semantic branch %q to pass, got %v", good, err)
		}
	}

	// 2b. Adjacent artifact IDs separated by a single delimiter strip cleanly without collapsing to feat/changes.
	rAdj, adjErr := ResolveExpectedBranches(ShipmentBranchState{
		ID:    "247-S",
		Title: "247-S/240-F: Workflow Streamlining",
	})
	if adjErr != nil || rAdj.SelectedBranch != "feat/workflow-streamlining" {
		t.Fatalf("expected adjacent-ID title to strip to feat/workflow-streamlining, got %+v err=%v", rAdj, adjErr)
	}

	// 2c. Ambient mode without shipmentID still enforces V13 on non-default branches.
	ambBad := EvaluateBranchTopology(t.TempDir(), "", "ambient", "feat/247-s-toon-codec")
	if ambBad.Status != "block" || ambBad.Token != TokenBranchContainsBacklogID {
		t.Fatalf("expected ambient mode without shipmentID to block V13 branch, got %+v", ambBad)
	}

	// 3. ResolveExpectedBranches strips inline artifact IDs from shipment titles and rejects artifact IDs in explicit implementation_branch.
	rTitle, err := ResolveExpectedBranches(ShipmentBranchState{
		ID:    "247-S",
		Title: "Wave 2 (247-S / 240-F): TOON Codec & Output Shaper",
	})
	if err != nil {
		t.Fatalf("unexpected error resolving title_alias: %v", err)
	}
	if rTitle.SelectedBranch != "feat/wave-2-toon-codec-output-shaper" {
		t.Fatalf("expected stripped semantic slug feat/wave-2-toon-codec-output-shaper, got %q (all=%v)", rTitle.SelectedBranch, rTitle.ExpectedBranches)
	}
	for _, cand := range rTitle.ExpectedBranches {
		if err := ValidateSemanticBranchSlug(cand); err != nil {
			t.Errorf("titleAliasBranches emitted non-semantic branch %q: %v", cand, err)
		}
	}

	// Underscore-separated artifact tokens in titles must also be stripped and never produce empty aliases.
	rUnderscore, uErr := ResolveExpectedBranches(ShipmentBranchState{
		ID:    "240-S",
		Title: "Phase 240_001-T",
	})
	if uErr != nil || len(rUnderscore.ExpectedBranches) == 0 {
		t.Fatalf("expected non-empty semantic aliases for underscore artifact title, got %+v err=%v", rUnderscore, uErr)
	}
	for _, cand := range rUnderscore.ExpectedBranches {
		if err := ValidateSemanticBranchSlug(cand); err != nil {
			t.Errorf("underscore title alias emitted non-semantic branch %q: %v", cand, err)
		}
	}

	if _, err := ResolveExpectedBranches(ShipmentBranchState{
		ID:                   "247-S",
		Title:                "TOON Codec",
		ImplementationBranch: strp("feat/247-s-toon-codec"),
	}); err == nil || !strings.Contains(err.Error(), TokenBranchContainsBacklogID) {
		t.Fatalf("expected explicit implementation_branch with backlog ID to fail with %s, got %v", TokenBranchContainsBacklogID, err)
	}

	// 4. EvaluateBranchTopology blocks active/lifecycle branches carrying backlog artifact IDs.
	ws := t.TempDir()
	writeShipment(t, ws, "247-S", "TOON Codec", "")
	blk := EvaluateBranchTopology(ws, "247-S", "lifecycle", "feat/247-s-toon-codec")
	if blk.Status != "block" || blk.Token != TokenBranchContainsBacklogID {
		t.Fatalf("expected EvaluateBranchTopology to block feat/247-s-toon-codec with %s, got %+v", TokenBranchContainsBacklogID, blk)
	}
}

func TestWorkflowPRModeSplitAndCombined(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	writeShipment(t, ws, "250-S", "Workflow Streamlining", "    implementation_branch: feat/workflow-streamlining\n")
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}

	// Commit baseline main WITHOUT shipment 250-S, then create feat/workflow-streamlining and commit 250-S on the feature branch (combined mode).
	_ = os.Remove(filepath.Join(ws, ".backlogit", "queue", "250-S.md"))
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "initial main")
	hermeticGit(t, ws, "switch", "-c", "feat/workflow-streamlining")
	writeShipment(t, ws, "250-S", "Workflow Streamlining", "    implementation_branch: feat/workflow-streamlining\n")
	hermeticGit(t, ws, "add", ".backlogit/queue/250-S.md")
	hermeticGit(t, ws, "commit", "-m", "chore: stage shipment on combined branch")

	// Combined mode (default): pre_claim passes when shipment is cleanly committed on feat/workflow-streamlining.
	mode, err := ResolveWorkflowPRMode(ws, "")
	if err != nil || mode != "combined" {
		t.Fatalf("expected default pr_mode=combined, got %q err=%v", mode, err)
	}
	combCheck := EvaluatePRModeStagingAdmission(ws, "250-S", "pre_claim", "combined")
	if combCheck.Status != "pass" {
		t.Fatalf("expected combined mode pre_claim to pass on feature branch, got %+v", combCheck)
	}

	// Split mode: pre_claim and lifecycle both block with STAGING_MANIFEST_NOT_ON_MAIN because 250-S.md is not yet merged to main.
	for _, ph := range []string{"pre_claim", "lifecycle"} {
		splitCheck := EvaluatePRModeStagingAdmission(ws, "250-S", ph, "split")
		if splitCheck.Status != "blocked" || splitCheck.Token != TokenStagingManifestNotOnMain {
			t.Fatalf("expected split mode %s to block with %s when manifest not on main, got %+v", ph, TokenStagingManifestNotOnMain, splitCheck)
		}
	}

	// Combined mode on default branch main:
	// - passes pre_claim when feat/workflow-streamlining already has 250-S.md committed (Orchestrator default-branch probe!),
	// - blocks lifecycle on main,
	// - blocks pre_claim on main when expected branch does NOT have the manifest committed.
	hermeticGit(t, ws, "switch", "main")
	writeShipment(t, ws, "250-S", "Workflow Streamlining", "    implementation_branch: feat/workflow-streamlining\n")
	mainProbeComb := EvaluatePRModeStagingAdmission(ws, "250-S", "pre_claim", "combined")
	if mainProbeComb.Status != "pass" {
		t.Fatalf("expected Orchestrator default-branch combined pre_claim probe to pass when feature branch has committed manifest, got %+v", mainProbeComb)
	}
	mainLifeComb := EvaluatePRModeStagingAdmission(ws, "250-S", "lifecycle", "combined")
	if mainLifeComb.Status != "blocked" {
		t.Fatalf("expected combined mode lifecycle on main to block, got %+v", mainLifeComb)
	}
	writeShipment(t, ws, "251-S", "Uncommitted Feature", "    implementation_branch: feat/uncommitted-feature\n")
	mainUncommittedComb := EvaluatePRModeStagingAdmission(ws, "251-S", "pre_claim", "combined")
	if mainUncommittedComb.Status != "blocked" {
		t.Fatalf("expected combined mode pre_claim on main to block when feature branch lacks committed manifest, got %+v", mainUncommittedComb)
	}

	// Explicit null, empty, or uppercase workflow.pr_mode fails closed with WORKFLOW_PR_MODE_INVALID.
	for _, badYAML := range []string{
		"schema_version: \"1.5.0\"\nworkflow:\n  pr_mode: \"\"\n",
		"schema_version: \"1.5.0\"\nworkflow:\n  pr_mode: null\n",
		"schema_version: \"1.5.0\"\nworkflow:\n  pr_mode: \"Split\"\n",
		"schema_version: \"1.4.0\"\nworkflow:\n  pr_mode: \"split\"\n",
	} {
		if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte(badYAML), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, mErr := ResolveWorkflowPRMode(ws, ""); mErr == nil || !strings.Contains(mErr.Error(), TokenWorkflowPRModeInvalid) {
			t.Fatalf("expected bad config %q to fail with %s, got %v", badYAML, TokenWorkflowPRModeInvalid, mErr)
		}
	}
}

func TestWorkflowPRModeLegacySessionOnlyConfigHasNoMode(t *testing.T) {
	ws := t.TempDir()
	if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte("workflow:\n  enforce_session_per_shipment: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	mode, err := ResolveWorkflowPRMode(ws, "")
	if err != nil || mode != "combined" || !HasConfiguredWorkflowPRMode(ws) {
		t.Fatalf("legacy session-only config declared a PR mode: %q %v configured=%t", mode, err, HasConfiguredWorkflowPRMode(ws))
	}
	if err := os.WriteFile(filepath.Join(ws, ".gsd", "config.yaml"), []byte("schema_version: '1.4.0'\nworkflow:\n  enforce_session_per_shipment: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ResolveWorkflowPRMode(ws, ""); err == nil || !strings.Contains(err.Error(), TokenWorkflowPRModeInvalid) {
		t.Fatalf("explicit unsupported schema was treated as legacy: %v", err)
	}
}

func TestWorkflowPRModePreDispatchUsesVerifiedCreationSource(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	writeShipment(t, ws, "250-S", "Queued dispatch", "    implementation_branch: feat/queued-dispatch\n")
	hermeticGit(t, ws, "add", ".backlogit/queue/250-S.md")
	hermeticGit(t, ws, "commit", "-m", "publish verified creation source")
	if got := EvaluatePRModeStagingAdmission(ws, "250-S", "pre_claim", "combined"); got.Status != "blocked" {
		t.Fatalf("Ship full pre_claim must still require implementation branch: %+v", got)
	}
	got := EvaluatePRModeStagingAdmissionForDispatch(ws, "250-S", "pre_claim", "combined")
	if got.Status != "pass" || got.Details["creation_source"] != "refs/heads/main" || got.Details["creation_source_sha"] == "" {
		t.Fatalf("dispatch did not verify creation source: %+v", got)
	}
	hermeticGit(t, ws, "switch", "-c", "feat/queued-dispatch")
	if err := os.Remove(filepath.Join(ws, ".backlogit", "queue", "250-S.md")); err != nil {
		t.Fatal(err)
	}
	hermeticGit(t, ws, "add", "-A")
	hermeticGit(t, ws, "commit", "-m", "remove manifest from selected branch")
	hermeticGit(t, ws, "switch", "main")
	if got := EvaluatePRModeStagingAdmissionForDispatch(ws, "250-S", "pre_claim", "combined"); got.Status != "blocked" {
		t.Fatalf("dispatch fell back despite existing selected branch: %+v", got)
	}
}

func TestWorkflowPRModePreDispatchIgnoresUnselectedAlias(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	writeShipment(t, ws, "250-S", "Queued dispatch", "")
	hermeticGit(t, ws, "add", ".backlogit/queue/250-S.md")
	hermeticGit(t, ws, "commit", "-m", "publish verified default source")
	hermeticGit(t, ws, "switch", "-c", "chore/queued-dispatch")
	if err := os.Remove(filepath.Join(ws, ".backlogit", "queue", "250-S.md")); err != nil {
		t.Fatal(err)
	}
	hermeticGit(t, ws, "add", "-A")
	hermeticGit(t, ws, "commit", "-m", "unselected alias has no manifest")
	hermeticGit(t, ws, "switch", "main")
	got := EvaluatePRModeStagingAdmissionForDispatch(ws, "250-S", "pre_claim", "combined")
	if got.Status != "pass" || got.Details["creation_source"] != "refs/heads/main" {
		t.Fatalf("unselected alias blocked dispatch: %+v", got)
	}
}

func TestWorkflowPRModeDispatchManifestUsesQualifiedBranchRef(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	hermeticGit(t, ws, "commit", "--allow-empty", "-m", "initial")
	hermeticGit(t, ws, "switch", "-c", "feat/queued-dispatch")
	writeShipment(t, ws, "250-S", "Queued dispatch", "    implementation_branch: feat/queued-dispatch\n")
	hermeticGit(t, ws, "add", ".backlogit/queue/250-S.md")
	hermeticGit(t, ws, "commit", "-m", "publish selected branch")
	hermeticGit(t, ws, "tag", "feat/queued-dispatch", "main")
	hermeticGit(t, ws, "switch", "main")
	writeShipment(t, ws, "250-S", "Queued dispatch", "    implementation_branch: feat/queued-dispatch\n")
	got := EvaluatePRModeStagingAdmissionForDispatch(ws, "250-S", "pre_claim", "combined")
	if got.Status != "pass" || got.Details["probed_branch"] != "feat/queued-dispatch" {
		t.Fatalf("same-named tag shadowed selected branch manifest: %+v", got)
	}
}

func TestWorkflowPRModeDispatchDoesNotTreatRemoteBranchAsNew(t *testing.T) {
	if !gitAvailable() {
		t.Skip("git unavailable")
	}
	ws := t.TempDir()
	hermeticGit(t, ws, "init", "-b", "main")
	writeShipment(t, ws, "250-S", "Queued dispatch", "    implementation_branch: feat/queued-dispatch\n")
	hermeticGit(t, ws, "add", ".backlogit/queue/250-S.md")
	hermeticGit(t, ws, "commit", "-m", "default source")
	sha, _ := hermeticGit(t, ws, "rev-parse", "HEAD")
	hermeticGit(t, ws, "update-ref", "refs/remotes/origin/feat/queued-dispatch", sha)
	got := EvaluatePRModeStagingAdmissionForDispatch(ws, "250-S", "pre_claim", "combined")
	if got.Status != "blocked" || !strings.Contains(got.Message, "remote") {
		t.Fatalf("remote branch was treated as new: %+v", got)
	}
}

func TestMechanicalHomogeneousBatchSizing(t *testing.T) {
	// 18 mechanical files in 1 subsystem at low complexity -> Size M (SplitRequired=false).
	est, err := EstimateTaskSizeWithHomogeneity(18, 600, 1, 1, "L", "low", "mechanical")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if est.Size != SizeM || est.SplitRequired {
		t.Fatalf("expected Size M (SplitRequired=false) for 18-file mechanical low-complexity batch, got %+v", est)
	}

	// Unspecified ("") complexity does NOT receive mechanical expansion (must be explicitly low or trivial).
	unspec, err := EstimateTaskSizeWithHomogeneity(18, 600, 1, 1, "L", "", "mechanical")
	if err != nil || !unspec.SplitRequired {
		t.Fatalf("expected unspecified complexity mechanical batch to fail closed to standard bounds, got %+v err=%v", unspec, err)
	}

	// Same 18 files at medium behavioral complexity -> Size XL (SplitRequired=true).
	beh, err := EstimateTaskSizeWithHomogeneity(18, 600, 1, 1, "L", "medium", "mechanical")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if beh.Size != SizeXL || !beh.SplitRequired {
		t.Fatalf("expected behavioral medium-complexity 18-file task to remain XL SplitRequired, got %+v", beh)
	}

	// > 25 files even when mechanical -> Size XL (SplitRequired=true).
	over, err := EstimateTaskSizeWithHomogeneity(26, 600, 1, 1, "L", "trivial", "mechanical")
	if err != nil || !over.SplitRequired {
		t.Fatalf("expected >25 files mechanical batch to require split, got %+v err=%v", over, err)
	}
}
