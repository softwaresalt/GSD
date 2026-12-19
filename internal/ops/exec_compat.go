package ops

// This file is the compatibility facade for the fixed-argv process executor
// that now lives in internal/procexec. Every declaration here delegates to, or
// aliases, the single procexec implementation: error values are the same values
// (errors.Is/As identities are unchanged), and types are aliases. New code
// should import procexec directly; this facade exists so existing ops.X callers
// keep compiling without a call-site sweep.

import (
	"context"

	"github.com/softwaresalt/GSD/internal/procexec"
)

type ExecSpec = procexec.ExecSpec
type ExecResult = procexec.ExecResult

const DefaultMaxExecOutputBytes = procexec.DefaultMaxExecOutputBytes

var ErrExecNotAllowed = procexec.ErrExecNotAllowed

func ExecFixedArgv(ctx context.Context, spec ExecSpec) (ExecResult, error) {
	return procexec.ExecFixedArgv(ctx, spec)
}
