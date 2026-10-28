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
		{"explicit-equals-alias-shape", strp("feat/178-s"), ResolutionExplicitContract, "feat/178-s", false},
		{"absent-falls-to-title-alias", nil, ResolutionTitleAlias, "", false},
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
	// Historical shapes: 018-S/020-S carried title-alias workarounds; 025-S an explicit field.
	writeShipment(t, ws, "018-S", "Rollout Alpha", "")
	writeShipment(t, ws, "020-S", "Rollout Beta", "")
	writeShipment(t, ws, "025-S", "Rollout Gamma", "    implementation_branch: feat/gamma-explicit\n")
	for _, id := range []string{"018-S", "020-S"} {
		res := EvaluateBranchTopology(ws, id, "lifecycle", "feat/"+strings.ToLower(id)+"-anything")
		if res.Status != "pass" || res.ResolutionSource != ResolutionTitleAlias {
			t.Errorf("%s: no-field shipment must behave as title_alias and own its id-prefixed branch: %+v", id, res)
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
