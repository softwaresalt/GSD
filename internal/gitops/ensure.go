// Package gitops implements the registered `git` safe operations.
package gitops

import (
	"context"

	"github.com/softwaresalt/GSD/internal/ops"
)

// Outcome tokens.
const (
	OutcomeEnsured = "BRANCH_ENSURED"
	OutcomeRefused = "BRANCH_REFUSED"
)

// EnsureBranch resolves the shipment's branch inside Go and switches to it.
func EnsureBranch(ctx context.Context, workspace, shipmentID string) ops.OperationResult {
	return ops.OperationResult{Outcome: OutcomeRefused, Code: "NOT_IMPLEMENTED"}
}

// Spec returns the registered operation spec for `git ensure-branch`.
func Spec() ops.OperationSpec { return ops.OperationSpec{} }
