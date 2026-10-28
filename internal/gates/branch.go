package gates

import "errors"

// Resolution sources: the resolution_source enum is FROZEN at exactly two members.
const (
	ResolutionExplicitContract = "explicit_contract"
	ResolutionTitleAlias       = "title_alias"
)

// TokenImplementationBranchMalformed is emitted when a present explicit
// custom_fields.implementation_branch value fails validation.
const TokenImplementationBranchMalformed = "IMPLEMENTATION_BRANCH_MALFORMED"

// ErrNotImplemented marks the RED-phase structural stubs.
var ErrNotImplemented = errors.New("branch resolution: not implemented")

// BranchNameError reports the first validator rule a short name violates.
type BranchNameError struct {
	Rule   string
	Detail string
}

func (e *BranchNameError) Error() string { return e.Rule + ": " + e.Detail }

// ValidateBranchShortName validates a Git branch short name (rules V1-V11).
func ValidateBranchShortName(name string) error { return ErrNotImplemented }

// IsOptionLike reports whether name would be parsed as a command-line option.
func IsOptionLike(name string) bool { return false }

// ShipmentBranchState is the branch-relevant projection of a shipment record.
type ShipmentBranchState struct {
	ID                   string
	Title                string
	ImplementationBranch *string // nil when the field is absent
	RawImplementationSet bool    // true when the field is present with a non-string value
}

// BranchResolution is the single resolver's result.
type BranchResolution struct {
	ResolutionSource string
	SelectedBranch   string
	ExpectedBranches []string
}

// ResolveExpectedBranches is the single resolver: explicit_contract, then title_alias.
func ResolveExpectedBranches(s ShipmentBranchState) (BranchResolution, error) {
	return BranchResolution{}, ErrNotImplemented
}

// LoadShipmentBranchState reads the shipment record from the workspace backlog.
func LoadShipmentBranchState(workspace, shipmentID string) (ShipmentBranchState, bool, error) {
	return ShipmentBranchState{}, false, ErrNotImplemented
}

// BranchTopologyResult is the branch-resolution slice of the gate verdict.
type BranchTopologyResult struct {
	Status           string // "pass" or "block"
	Token            string
	Message          string
	ResolutionSource string
	SelectedBranch   string
	ExpectedBranches []string
}

// EvaluateBranchTopology resolves the expectation and checks branch ownership.
func EvaluateBranchTopology(workspace, shipmentID, phase, currentBranch string) BranchTopologyResult {
	return BranchTopologyResult{Status: "error", Message: ErrNotImplemented.Error()}
}
