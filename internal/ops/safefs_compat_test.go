package ops

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

// TestSafefsCompatFacadeSharesIdentity verifies the facade delegates to the one
// safefs implementation: sentinel errors are the same values (so errors.Is and
// errors.As keep working across both import paths) and types are aliases.
func TestSafefsCompatFacadeSharesIdentity(t *testing.T) {
	for name, pair := range map[string][2]error{
		"ErrPathEscape":             {ErrPathEscape, safefs.ErrPathEscape},
		"ErrRecordingActive":        {ErrRecordingActive, safefs.ErrRecordingActive},
		"ErrCASConflict":            {ErrCASConflict, safefs.ErrCASConflict},
		"ErrCASNoop":                {ErrCASNoop, safefs.ErrCASNoop},
		"ErrCASContentionExhausted": {ErrCASContentionExhausted, safefs.ErrCASContentionExhausted},
		"ErrAtomicWriteParentSync":  {ErrAtomicWriteParentSync, safefs.ErrAtomicWriteParentSync},
		"ErrLeafReplaced":           {ErrLeafReplaced, safefs.ErrLeafReplaced},
		"ErrReadContainedOversized": {ErrReadContainedOversized, safefs.ErrReadContainedOversized},
	} {
		if pair[0] != pair[1] {
			t.Errorf("%s: ops facade value differs from safefs value", name)
		}
	}

	takesSafefsLimits := func(l safefs.BoundedLimits) int64 { return l.MaxBytes }
	takesOpsPreState := func(p FilePreState) bool { return p.Exists }
	if takesSafefsLimits(BoundedLimits{MaxBytes: 1}) != 1 || !takesOpsPreState(safefs.FilePreState{Exists: true}) {
		t.Fatal("facade type aliases must be interchangeable with safefs types")
	}

	root := t.TempDir()
	outside := filepath.Join(filepath.Dir(root), "outside-"+filepath.Base(root))
	if err := os.WriteFile(outside, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(outside) })
	if _, err := ResolveContainedPath(root, outside); !errors.Is(err, safefs.ErrPathEscape) {
		t.Fatalf("facade containment error = %v, want errors.Is safefs.ErrPathEscape", err)
	}
}
