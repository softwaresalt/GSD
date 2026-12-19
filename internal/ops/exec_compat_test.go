package ops

import (
	"context"
	"errors"
	"testing"

	"github.com/softwaresalt/GSD/internal/procexec"
)

func TestExecCompatFacadeSharesIdentity(t *testing.T) {
	if ErrExecNotAllowed != procexec.ErrExecNotAllowed {
		t.Fatal("ops facade sentinel differs from procexec sentinel")
	}

	takesProcexecSpec := func(spec procexec.ExecSpec) string {
		return spec.Argv[0]
	}
	takesOpsResult := func(result ExecResult) int {
		return result.ExitCode
	}
	if got := takesProcexecSpec(ExecSpec{Argv: []string{"tool"}}); got != "tool" {
		t.Fatalf("aliased ExecSpec value = %q, want tool", got)
	}
	if got := takesOpsResult(procexec.ExecResult{ExitCode: 7}); got != 7 {
		t.Fatalf("aliased ExecResult value = %d, want 7", got)
	}

	_, err := ExecFixedArgv(context.Background(), ExecSpec{
		Allowlist: []string{"allowed"},
		Argv:      []string{"blocked"},
	})
	if !errors.Is(err, procexec.ErrExecNotAllowed) {
		t.Fatalf("ExecFixedArgv error = %v, want errors.Is ErrExecNotAllowed", err)
	}
}
