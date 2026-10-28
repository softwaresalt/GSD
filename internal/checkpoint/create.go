package checkpoint

import (
	"context"

	"github.com/softwaresalt/GSD/internal/ops"
)

// Bounds applied to the parsed create payload, each independently.
const (
	MaxSerializedBytes = 64 * 1024
	MaxNestingDepth    = 16
	MaxStringLen       = 16 * 1024
	MaxCollectionLen   = 1024
)

// Runner executes the delegated official backlogit create call with a FIXED
// argument vector. It is replaceable only so tests can observe the call.
type Runner func(ctx context.Context, workspace string, argv []string) (ops.ExecResult, error)

var activeRunner Runner

// SetRunner replaces the delegate runner and returns a restore function.
func SetRunner(r Runner) (restore func()) {
	prev := activeRunner
	activeRunner = r
	return func() { activeRunner = prev }
}

// CreateRequest carries the two mutually exclusive input options.
type CreateRequest struct {
	StateDumpFile string
	StateDumpJSON string
	HaveFile      bool
	HaveJSON      bool
}

// Create validates strictly pre-write and then performs the official create call.
func Create(ctx context.Context, workspace string, req CreateRequest) ops.OperationResult {
	panic("not implemented:Create")
}
