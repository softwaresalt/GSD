package gates

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"gopkg.in/yaml.v3"
)

// Resolution sources: the resolution_source enum is FROZEN at exactly two members.
const (
	ResolutionExplicitContract = "explicit_contract"
	ResolutionTitleAlias       = "title_alias"
)

// Gate tokens emitted by the branch-resolution slice of the topology gate.
const (
	TokenImplementationBranchMalformed = "IMPLEMENTATION_BRANCH_MALFORMED"
	TokenBranchMismatch                = "BRANCH_MISMATCH"
	TokenShipmentRecordUnreadable      = "SHIPMENT_RECORD_UNREADABLE"
)

const maxAliasSlugLen = 48

// BranchNameError reports the first validator rule a short name violates.
type BranchNameError struct {
	Rule   string
	Detail string
}

func (e *BranchNameError) Error() string { return e.Rule + ": " + e.Detail }

func nameErr(rule, detail string) error { return &BranchNameError{Rule: rule, Detail: detail} }

// IsOptionLike reports whether name would be parsed as a command-line option.
// It is a standalone invariant, deliberately not derived from git's behavior:
// `git check-ref-format --branch` cannot unambiguously receive a leading-hyphen
// argument.
func IsOptionLike(name string) bool {
	return strings.HasPrefix(strings.TrimSpace(name), "-")
}

// ValidateBranchShortName validates a Git branch short name against rules
// V1-V11. It is a strict SUPERSET OF REJECTIONS of `git check-ref-format
// --branch`: everything it accepts git accepts, everything git rejects it
// rejects, except the enumerated divergence set D = {bare "@", resolvable
// "@{-N}"} which git accepts and V10 deliberately rejects (a reflog-relative
// revision expression is not a durable branch identity).
func ValidateBranchShortName(name string) error {
	if strings.TrimSpace(name) == "" { // V1
		return nameErr("V1", "empty or whitespace-only")
	}
	if strings.Trim(name, "-") == "" { // V3 (exactly "-" or all "-"); reported before V2
		return nameErr("V3", "consists only of '-'")
	}
	if IsOptionLike(name) { // V2
		return nameErr("V2", "begins with '-' (option-like)")
	}
	if strings.HasPrefix(name, "/") || strings.HasSuffix(name, "/") || strings.Contains(name, "//") { // V4
		return nameErr("V4", "begins/ends with '/' or contains '//'")
	}
	if strings.HasPrefix(name, ".") || strings.HasSuffix(name, ".") || strings.Contains(name, "..") { // V5
		return nameErr("V5", "begins/ends with '.' or contains '..'")
	}
	for _, r := range name { // V6
		if r <= 0x1f || r == 0x7f || r == ' ' {
			return nameErr("V6", "contains a control character or space")
		}
	}
	if strings.ContainsAny(name, "~^:?*[\\") { // V7
		return nameErr("V7", "contains one of ~ ^ : ? * [ \\")
	}
	comps := strings.Split(name, "/")
	for _, comp := range comps {
		if strings.HasSuffix(comp, ".lock") { // V8
			return nameErr("V8", "a component ends with .lock")
		}
	}
	for _, comp := range comps {
		if strings.HasPrefix(comp, ".") { // V9
			return nameErr("V9", "a component begins with '.'")
		}
	}
	if name == "@" || strings.Contains(name, "@{") { // V10
		return nameErr("V10", "is '@' or contains '@{'")
	}
	for _, comp := range comps {
		if strings.HasSuffix(comp, ".") { // V11
			return nameErr("V11", "a component ends with '.'")
		}
	}
	if name == "HEAD" { // V12: reserved; git check-ref-format --branch rejects it too
		return nameErr("V12", "is the reserved name HEAD")
	}
	return nil
}

// ShipmentBranchState is the branch-relevant projection of a shipment record.
type ShipmentBranchState struct {
	ID    string
	Title string
	// ImplementationBranch is nil when custom_fields.implementation_branch is absent.
	ImplementationBranch *string
	// RawImplementationSet is true when the field is present with a non-string value.
	RawImplementationSet bool
}

// BranchResolution is the single resolver's result.
type BranchResolution struct {
	ResolutionSource string
	SelectedBranch   string
	ExpectedBranches []string
}

var nonSlugRe = regexp.MustCompile(`[^a-z0-9]+`)

func slugifyTitle(s string) string {
	slug := strings.Trim(nonSlugRe.ReplaceAllString(strings.ToLower(s), "-"), "-")
	if len(slug) > maxAliasSlugLen {
		slug = strings.Trim(slug[:maxAliasSlugLen], "-")
	}
	return slug
}

// titleAliasBranches derives the title_alias rung's ordered expectation list.
// Every returned name is validated; the list never contains an option-like name.
func titleAliasBranches(s ShipmentBranchState) []string {
	var slugs []string
	for _, c := range []string{s.Title, s.ID} {
		sl := slugifyTitle(c)
		if sl == "" {
			continue
		}
		dup := false
		for _, e := range slugs {
			if e == sl {
				dup = true
			}
		}
		if !dup {
			slugs = append(slugs, sl)
		}
	}
	var out []string
	for _, prefix := range []string{"feat/", "chore/"} {
		for _, sl := range slugs {
			if name := prefix + sl; ValidateBranchShortName(name) == nil {
				out = append(out, name)
			}
		}
	}
	return out
}

// ResolveExpectedBranches is the single resolver. The precedence ladder has
// exactly two rungs: explicit_contract (custom_fields.implementation_branch),
// then title_alias. A present-but-malformed explicit value fails closed with
// IMPLEMENTATION_BRANCH_MALFORMED and never falls back to the title alias.
func ResolveExpectedBranches(s ShipmentBranchState) (BranchResolution, error) {
	if s.RawImplementationSet {
		return BranchResolution{ResolutionSource: ResolutionExplicitContract},
			fmt.Errorf("%s: implementation_branch is present but not a string", TokenImplementationBranchMalformed)
	}
	if s.ImplementationBranch != nil {
		v := *s.ImplementationBranch
		if err := ValidateBranchShortName(v); err != nil {
			return BranchResolution{ResolutionSource: ResolutionExplicitContract},
				fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
		}
		return BranchResolution{ResolutionSource: ResolutionExplicitContract, SelectedBranch: v, ExpectedBranches: []string{v}}, nil
	}
	aliases := titleAliasBranches(s)
	res := BranchResolution{ResolutionSource: ResolutionTitleAlias, ExpectedBranches: aliases}
	if len(aliases) > 0 {
		res.SelectedBranch = aliases[0]
	}
	// Resolver-exit invariant: nothing returned may be option-like, on any rung.
	for _, b := range append([]string{res.SelectedBranch}, res.ExpectedBranches...) {
		if b != "" && (IsOptionLike(b) || ValidateBranchShortName(b) != nil) {
			return BranchResolution{ResolutionSource: res.ResolutionSource}, errors.New("resolver exit invariant violated: unsafe branch name")
		}
	}
	return res, nil
}

var shipmentIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// LoadShipmentBranchState reads the shipment record from the workspace backlog
// (queue, then archive). found is false when no record exists or the id is not
// a plain identifier; an existing but unparseable record returns an error.
func LoadShipmentBranchState(workspace, shipmentID string) (ShipmentBranchState, bool, error) {
	if !shipmentIDRe.MatchString(shipmentID) {
		return ShipmentBranchState{}, false, nil
	}
	for _, d := range DiscoverBacklogDirs(workspace) {
		cand := filepath.Join(d, shipmentID+".md")
		info, err := os.Stat(cand)
		if err != nil || !info.Mode().IsRegular() {
			continue
		}
		raw, err := os.ReadFile(cand)
		if err != nil {
			return ShipmentBranchState{}, true, err
		}
		m := frontmatterRegex.FindSubmatch(raw)
		if m == nil {
			return ShipmentBranchState{}, true, errors.New("shipment record has no frontmatter")
		}
		var parsed map[string]any
		if err := yaml.Unmarshal(m[1], &parsed); err != nil || parsed == nil {
			return ShipmentBranchState{}, true, errors.New("shipment record frontmatter is not parseable")
		}
		st := ShipmentBranchState{ID: shipmentID}
		if t, ok := parsed["title"].(string); ok {
			st.Title = t
		}
		if cf, ok := parsed["custom_fields"].(map[string]any); ok {
			if v, present := cf["implementation_branch"]; present {
				if sv, isStr := v.(string); isStr {
					st.ImplementationBranch = &sv
				} else {
					st.RawImplementationSet = true
				}
			}
		}
		return st, true, nil
	}
	return ShipmentBranchState{}, false, nil
}

// BranchTopologyResult is the branch-resolution slice of the gate verdict.
type BranchTopologyResult struct {
	Status           string // "pass" or "block"
	Token            string
	Message          string
	ResolutionSource string
	SelectedBranch   string
	ExpectedBranches []string // never nil
}

func hasAliasOwnerPrefix(id, branch string) bool {
	sl := slugifyTitle(id)
	if sl == "" {
		return false
	}
	return strings.HasPrefix(branch, "feat/"+sl+"-") || strings.HasPrefix(branch, "chore/"+sl+"-")
}

// EvaluateBranchTopology resolves the expected branches for shipmentID through
// the single resolver and checks branch ownership of currentBranch. The three
// resolution fields are populated on both the pass and the block path in every
// phase. pre_claim never enforces ownership (the branch is created after it).
func EvaluateBranchTopology(workspace, shipmentID, phase, currentBranch string) BranchTopologyResult {
	res := BranchTopologyResult{Status: "pass", ResolutionSource: ResolutionTitleAlias, ExpectedBranches: []string{}}
	if shipmentID == "" {
		return res
	}
	state, found, err := LoadShipmentBranchState(workspace, shipmentID)
	if err != nil {
		res.Status, res.Token = "block", TokenShipmentRecordUnreadable
		res.Message = "shipment record unreadable: " + err.Error()
		return res
	}
	if !found {
		state = ShipmentBranchState{ID: shipmentID}
	}
	r, err := ResolveExpectedBranches(state)
	res.ResolutionSource = r.ResolutionSource
	if err != nil {
		res.Status, res.Token, res.Message = "block", TokenImplementationBranchMalformed, err.Error()
		return res
	}
	res.SelectedBranch = r.SelectedBranch
	if r.ExpectedBranches != nil {
		res.ExpectedBranches = r.ExpectedBranches
	}
	if !found || phase == "pre_claim" || currentBranch == "" || currentBranch == "HEAD" {
		return res
	}
	for _, e := range res.ExpectedBranches {
		if e == currentBranch {
			return res
		}
	}
	if (phase == "ambient" || phase == "lifecycle") && strings.HasPrefix(currentBranch, "post-merge/") {
		return res
	}
	if phase == "ambient" && (currentBranch == "main" || currentBranch == "master") {
		return res
	}
	if r.ResolutionSource == ResolutionTitleAlias && hasAliasOwnerPrefix(shipmentID, currentBranch) {
		return res
	}
	res.Status, res.Token = "block", TokenBranchMismatch
	res.Message = fmt.Sprintf("current branch %q is not an expected branch (resolution_source=%s)", currentBranch, res.ResolutionSource)
	return res
}
