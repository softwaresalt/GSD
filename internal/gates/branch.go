package gates

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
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
	TokenBranchContainsBacklogID       = "BRANCH_CONTAINS_BACKLOG_ID"
	TokenBranchMismatch                = "BRANCH_MISMATCH"
	TokenBranchBindingConflict         = "BRANCH_BINDING_CONFLICT"
	TokenShipmentRecordUnreadable      = "SHIPMENT_RECORD_UNREADABLE"
)

var (
	// backlogArtifactSlugRe matches WIT/backlogit artifact identifiers embedded across /, _, ., or -
	// delimiters (hierarchical IDs like 9.001-t or 240_001-t, >=2-digit WIT IDs like 022-f or 247-s,
	// and single-digit shipment/subtask/spike/deliberation IDs like 9-s or 2-dl) without falsely
	// rejecting customer semantic phrases like 2-d-printing, 1-b-tree, or http-2-c-upgrade.
	backlogArtifactSlugRe  = regexp.MustCompile(`(?i)(?:^|[/_.-])(?:\d{1,5}[._-]\d{1,5}(?:[._-]\d{1,5})*-(?:s|f|t|st|c|b|e|sp|d|dl)|\d{2,5}-(?:s|f|t|st|c|b|e|sp|d|dl)|\d-(?:s|st|sp|dl))(?:$|[/_.-])`)
	legacyStageSlugRe      = regexp.MustCompile(`(?i)^(?:chore|plan)/stage-\d+(?:$|[/_.-])|^post-merge/\d{2,5}(?:$|[/_.-])`)
	titleArtifactStripExpr = regexp.MustCompile(`(?i)\b(?:\d{1,5}(?:[._-]\d{1,5})+-(?:s|f|t|st|c|b|e|sp|d|dl)|\d{2,5}-(?:s|f|t|st|c|b|e|sp|d|dl)|\d-(?:s|st|sp|dl))\b`)
)

// ValidateSemanticBranchSlug validates that name is both a valid Git branch short name (V1-V12)
// and free of backlogit/WIT artifact identifiers (Rule V13: BRANCH_CONTAINS_BACKLOG_ID).
func ValidateSemanticBranchSlug(name string) error {
	if err := ValidateBranchShortName(name); err != nil {
		return err
	}
	if backlogArtifactSlugRe.MatchString(name) || legacyStageSlugRe.MatchString(name) {
		return nameErr("V13", TokenBranchContainsBacklogID+": branch slug must use customer-meaningful semantic naming without backlogit artifact IDs")
	}
	return nil
}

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
	// BoundBranch is the branch recorded in the GSD-owned binding record, nil when none exists.
	BoundBranch *string
	// BindingErr is set when a GSD binding record exists but cannot be trusted.
	BindingErr error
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
// Inline backlogit artifact tokens are stripped so derived branch names are always
// clean semantic capability slugs; every returned name satisfies V1-V13.
func titleAliasBranches(s ShipmentBranchState) []string {
	cleanedTitle := titleArtifactStripExpr.ReplaceAllString(s.Title, " ")
	sl := slugifyTitle(cleanedTitle)
	if sl == "" || ValidateSemanticBranchSlug("feat/"+sl) != nil {
		sl = "changes"
	}
	var out []string
	for _, prefix := range []string{"feat/", "chore/"} {
		name := prefix + sl
		if ValidateSemanticBranchSlug(name) == nil {
			out = append(out, name)
		}
	}
	return out
}

// ResolveExpectedBranches is the single resolver. The precedence ladder has
// exactly two rungs: explicit_contract (custom_fields.implementation_branch or
// the GSD-owned binding record for the shipment), then title_alias. A
// present-but-malformed explicit value fails closed with
// IMPLEMENTATION_BRANCH_MALFORMED (or BRANCH_CONTAINS_BACKLOG_ID when it embeds
// a backlogit artifact identifier) and never falls back to the title alias. A
// binding that differs from the field fails closed with BRANCH_BINDING_CONFLICT.
func ResolveExpectedBranches(s ShipmentBranchState) (BranchResolution, error) {
	if s.RawImplementationSet {
		return BranchResolution{ResolutionSource: ResolutionExplicitContract},
			fmt.Errorf("%s: implementation_branch is present but not a string", TokenImplementationBranchMalformed)
	}
	if s.BindingErr != nil {
		return BranchResolution{ResolutionSource: ResolutionExplicitContract},
			fmt.Errorf("%s: GSD branch binding record is invalid: %w", TokenImplementationBranchMalformed, s.BindingErr)
	}
	explicit := s.ImplementationBranch
	if s.BoundBranch != nil {
		if explicit != nil && *explicit != *s.BoundBranch {
			return BranchResolution{ResolutionSource: ResolutionExplicitContract},
				fmt.Errorf("%s: GSD branch binding %q conflicts with implementation_branch %q", TokenBranchBindingConflict, *s.BoundBranch, *explicit)
		}
		explicit = s.BoundBranch
	}
	if explicit != nil {
		v := *explicit
		if err := ValidateBranchShortName(v); err != nil {
			return BranchResolution{ResolutionSource: ResolutionExplicitContract},
				fmt.Errorf("%s: %w", TokenImplementationBranchMalformed, err)
		}
		if err := ValidateSemanticBranchSlug(v); err != nil {
			return BranchResolution{ResolutionSource: ResolutionExplicitContract},
				fmt.Errorf("%s: %w", TokenBranchContainsBacklogID, err)
		}
		return BranchResolution{ResolutionSource: ResolutionExplicitContract, SelectedBranch: v, ExpectedBranches: []string{v}}, nil
	}
	aliases := titleAliasBranches(s)
	res := BranchResolution{ResolutionSource: ResolutionTitleAlias, ExpectedBranches: aliases}
	if len(aliases) > 0 {
		res.SelectedBranch = aliases[0]
	}
	// Resolver-exit invariant: nothing returned may be option-like or violate V1-V13.
	for _, b := range append([]string{res.SelectedBranch}, res.ExpectedBranches...) {
		if b != "" && (IsOptionLike(b) || ValidateSemanticBranchSlug(b) != nil) {
			return BranchResolution{ResolutionSource: res.ResolutionSource}, errors.New("resolver exit invariant violated: unsafe branch name")
		}
	}
	return res, nil
}

var shipmentIDRe = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]*$`)

// Additional gate tokens.
const (
	TokenShipmentNotFound = "SHIPMENT_NOT_FOUND"
	TokenBranchUnknown    = "BRANCH_UNKNOWN"
)

// SanitizedGitEnv returns the process environment without variables that
// redirect git to a different repository, work tree, index or object store.
func SanitizedGitEnv() []string {
	drop := map[string]bool{
		"GIT_DIR": true, "GIT_WORK_TREE": true, "GIT_INDEX_FILE": true, "GIT_COMMON_DIR": true,
		"GIT_NAMESPACE": true, "GIT_OBJECT_DIRECTORY": true, "GIT_ALTERNATE_OBJECT_DIRECTORIES": true,
		"GIT_CEILING_DIRECTORIES": true, "GIT_DISCOVERY_ACROSS_FILESYSTEM": true, "GIT_PREFIX": true,
	}
	var out []string
	for _, kv := range os.Environ() {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if !drop[strings.ToUpper(name)] {
			out = append(out, kv)
		}
	}
	return out
}

// containedRegularFile reads cand only when it is a regular file (never a
// link) whose fully resolved path stays inside base after resolving symlinks,
// junctions and reparse points in every parent component.
func containedRegularFile(base, cand string) ([]byte, error) {
	li, err := os.Lstat(cand)
	if err != nil {
		return nil, err
	}
	if !li.Mode().IsRegular() {
		return nil, errors.New("shipment record is not a regular file (links are rejected)")
	}
	realBase, err := filepath.EvalSymlinks(base)
	if err != nil {
		return nil, err
	}
	realCand, err := filepath.EvalSymlinks(cand)
	if err != nil {
		return nil, err
	}
	rel, err := filepath.Rel(realBase, realCand)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return nil, errors.New("shipment record resolves outside the backlog root")
	}
	return os.ReadFile(realCand)
}

// LoadShipmentBranchState reads the shipment record from the workspace backlog
// (queue, then archive). found is false when no record exists or the id is not
// a plain identifier; an existing record that is a link, escapes its root, is
// not a shipment, carries a different id, or is unparseable returns an error.
func LoadShipmentBranchState(workspace, shipmentID string) (ShipmentBranchState, bool, error) {
	if !shipmentIDRe.MatchString(shipmentID) {
		return ShipmentBranchState{}, false, nil
	}
	for _, d := range DiscoverBacklogDirs(workspace) {
		cand := filepath.Join(d, shipmentID+".md")
		if _, err := os.Lstat(cand); err != nil {
			continue
		}
		base := workspace
		if os.Getenv("BACKLOGIT_WORKSPACE_DIR") != "" {
			base = filepath.Dir(d) // operator-designated backlog root override
		}
		raw, err := containedRegularFile(base, cand)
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
		if at, _ := parsed["artifact_type"].(string); at != "shipment" {
			return ShipmentBranchState{}, true, errors.New("record is not a shipment artifact")
		}
		if id := strings.TrimSpace(fmt.Sprint(parsed["id"])); id != shipmentID {
			return ShipmentBranchState{}, true, errors.New("shipment record id does not match the requested identifier")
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
		st.BoundBranch, st.BindingErr = loadShipmentBranchBinding(workspace, shipmentID)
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

// workspaceDefaultBranches returns the workspace's actual default branch
// (origin/HEAD). When it cannot be determined, the fallback includes only
// conventional names backed by an existing local or remote-tracking ref.
func workspaceDefaultBranches(workspace string) []string {
	cmd := exec.Command("git", "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	cmd.Dir = workspace
	cmd.Env = SanitizedGitEnv()
	if out, err := cmd.Output(); err == nil {
		if name := strings.TrimPrefix(strings.TrimSpace(string(out)), "origin/"); name != "" {
			return []string{name}
		}
	}
	cmd = exec.Command("git", "for-each-ref", "--format=%(refname)", "refs/heads", "refs/remotes")
	cmd.Dir = workspace
	cmd.Env = SanitizedGitEnv()
	out, err := cmd.Output()
	if err != nil {
		return []string{}
	}
	refs := strings.Fields(string(out))
	defaults := []string{}
	for _, name := range []string{"main", "master"} {
		exists := false
		for _, ref := range refs {
			if ref == "refs/heads/"+name {
				exists = true
				break
			}
			if strings.HasPrefix(ref, "refs/remotes/") {
				remoteBranch := strings.TrimPrefix(ref, "refs/remotes/")
				if slash := strings.IndexByte(remoteBranch, '/'); slash >= 0 && remoteBranch[slash+1:] == name {
					exists = true
					break
				}
			}
		}
		if exists {
			defaults = append(defaults, name)
		}
	}
	return defaults
}

// EvaluateBranchTopology resolves the expected branches for shipmentID through
// the single resolver and checks branch ownership of currentBranch. The three
// resolution fields are populated on both the pass and the block path in every
// phase. pre_claim never enforces ownership (the branch is created after it).
// Under title_alias an already-owned branch (an expected alias or an id-prefixed
// branch) is preserved as selected_branch so a supported resumption is not
// halted; an explicit contract is always exact.
func EvaluateBranchTopology(workspace, shipmentID, phase, currentBranch string) BranchTopologyResult {
	res := BranchTopologyResult{Status: "pass", ResolutionSource: ResolutionTitleAlias, ExpectedBranches: []string{}}
	block := func(token, msg string) BranchTopologyResult {
		res.Status, res.Token, res.Message = "block", token, msg
		return res
	}
	if shipmentID == "" {
		if currentBranch != "" && currentBranch != "HEAD" {
			isDefault := false
			for _, d := range workspaceDefaultBranches(workspace) {
				if currentBranch == d {
					isDefault = true
					break
				}
			}
			if !isDefault {
				if semErr := ValidateSemanticBranchSlug(currentBranch); semErr != nil && strings.Contains(semErr.Error(), TokenBranchContainsBacklogID) {
					return block(TokenBranchContainsBacklogID, semErr.Error())
				}
			}
		}
		return res
	}
	state, found, err := LoadShipmentBranchState(workspace, shipmentID)
	if err != nil {
		return block(TokenShipmentRecordUnreadable, "shipment record unreadable: "+err.Error())
	}
	if !found {
		return block(TokenShipmentNotFound, "no shipment record could be resolved for the supplied shipment")
	}
	r, err := ResolveExpectedBranches(state)
	res.ResolutionSource = r.ResolutionSource
	if err != nil {
		return block(BranchResolutionToken(err), err.Error())
	}
	res.SelectedBranch = r.SelectedBranch
	if r.ExpectedBranches != nil {
		res.ExpectedBranches = r.ExpectedBranches
	}
	owned := false
	for _, e := range res.ExpectedBranches {
		if e == currentBranch && currentBranch != "" {
			owned = true
		}
	}
	if owned && r.ResolutionSource == ResolutionTitleAlias {
		res.SelectedBranch = currentBranch
	}
	if phase == "pre_claim" {
		return res
	}
	if currentBranch == "" {
		return block(TokenBranchUnknown, "the current branch could not be determined; ownership cannot be verified")
	}
	if currentBranch == "HEAD" { // deliberate detached-HEAD exemption (CI checkouts)
		return res
	}
	if phase == "ambient" {
		for _, d := range workspaceDefaultBranches(workspace) {
			if currentBranch == d {
				return res
			}
		}
	}
	if semErr := ValidateSemanticBranchSlug(currentBranch); semErr != nil {
		if strings.Contains(semErr.Error(), TokenBranchContainsBacklogID) {
			return block(TokenBranchContainsBacklogID, semErr.Error())
		}
	}
	if owned {
		return res
	}
	if (phase == "ambient" || phase == "lifecycle") && strings.HasPrefix(currentBranch, "post-merge/") {
		return res
	}
	return block(TokenBranchMismatch, fmt.Sprintf("current branch %q is not an expected branch (resolution_source=%s)", currentBranch, res.ResolutionSource))
}
