package verifyworkspace

import "strings"

// RequiredGateDrift classifies a rendered pre-push hook against the P-019
// required-gate carve-out. It returns true (DRIFT) when the hook has reverted
// the required markdownlint gate to warn-and-skip, i.e. it lacks the
// fail-on-missing required-gate branch or invokes the markdown gate through the
// skip-on-absence helper. A hook carrying the required-gate branch is
// conformant (false). The carve-out is narrow: only this branch is examined.
func RequiredGateDrift(rendered string) bool {
	hasRequiredFn := strings.Contains(rendered, "run_required_gate()") || strings.Contains(rendered, "function Invoke-RequiredGate")
	if !hasRequiredFn {
		return true
	}
	for _, line := range strings.Split(rendered, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "#") {
			continue
		}
		if strings.Contains(t, "markdownlint") && (strings.HasPrefix(t, "run_gate ") || strings.HasPrefix(t, "Invoke-Gate ")) {
			return true
		}
	}
	return !(strings.Contains(rendered, `run_required_gate "Docs"`) || strings.Contains(rendered, `Invoke-RequiredGate "Docs"`))
}
