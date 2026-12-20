package gates

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/safefs"
)

func TestFaultClassifierSixCategoriesAndExternalCounterTokenAuthority(t *testing.T) {
	const marker = "238.010-T:TestFaultClassifierSixCategoriesAndExternalCounterTokenAuthority"
	const validHead = "0123456789abcdef0123456789abcdef01234567"

	t.Run("classifies all 6 canonical R19 categories accurately", func(t *testing.T) {
		cases := []struct {
			name        string
			sig         FaultSignal
			wantCat     FaultCategory
			wantConsume bool
			wantHalt    bool
		}{
			{
				name:        "business_logic_red",
				sig:         FaultSignal{ReasonCode: "TEST_ASSERTION_FAILED", Message: "FAIL TestFoo", ExitCode: 1},
				wantCat:     FaultBusinessLogicRed,
				wantConsume: true,
				wantHalt:    false,
			},
			{
				name:        "harness_defect",
				sig:         FaultSignal{ReasonCode: "VACUOUS_TEST_RUN_REFUSED", Message: "[no tests to run]"},
				wantCat:     FaultHarnessDefect,
				wantConsume: false,
				wantHalt:    false,
			},
			{
				name:        "env_prelaunch_fault",
				sig:         FaultSignal{ReasonCode: "LINE_ENDING_PREFLIGHT_FAILED", LineEndingPreflightFailed: true},
				wantCat:     FaultEnvPrelaunchFault,
				wantConsume: false,
				wantHalt:    false,
			},
			{
				name:        "lock_or_permission_conflict",
				sig:         FaultSignal{ReasonCode: "ERROR_SHARING_VIOLATION", Message: "sharing violation"},
				wantCat:     FaultLockOrPermissionConflict,
				wantConsume: false,
				wantHalt:    false,
			},
			{
				name:        "state_ownership_violation",
				sig:         FaultSignal{ReasonCode: "FOREIGN_FILE_OVERLAP", ScopeExpanding: true},
				wantCat:     FaultStateOwnershipViolation,
				wantConsume: false,
				wantHalt:    true,
			},
			{
				name:        "policy_or_cadence_block",
				sig:         FaultSignal{ReasonCode: "P-014_GATE_FAILED", Message: "cadence block"},
				wantCat:     FaultPolicyOrCadenceBlock,
				wantConsume: false,
				wantHalt:    true,
			},
		}
		for _, tc := range cases {
			cls, err := ClassifyExecutionFault(tc.sig)
			if err != nil {
				t.Fatalf("%s (%s): ClassifyExecutionFault failed: %v", marker, tc.name, err)
			}
			if cls.Category != tc.wantCat || cls.ConsumesFullSuiteBudget != tc.wantConsume || cls.RequiresOperatorHalt != tc.wantHalt {
				t.Fatalf("%s (%s): got %+v, want cat=%s consume=%v halt=%v", marker, tc.name, cls, tc.wantCat, tc.wantConsume, tc.wantHalt)
			}
		}
	})

	t.Run("external token authority enforces monotonic ordinals, non-consuming prelaunch, raw token digest, and 3-fault circuit breaker", func(t *testing.T) {
		ws := t.TempDir()
		ctx := context.Background()
		scope := "245-S/238.010-T"

		// 1. Issue ticket 1 and refuse overwriting outstanding active token.
		t1, err := IssueVerificationToken(ctx, ws, scope, validHead, 2)
		if err != nil {
			t.Fatalf("%s: IssueVerificationToken 1 failed: %v", marker, err)
		}
		if t1.AttemptOrdinal != 1 {
			t.Fatalf("%s: expected AttemptOrdinal=1, got %d", marker, t1.AttemptOrdinal)
		}
		if _, err := IssueVerificationToken(ctx, ws, scope, validHead, 2); !errors.Is(err, ErrVerificationTokenOutstanding) {
			t.Fatalf("%s: expected ErrVerificationTokenOutstanding, got %v", marker, err)
		}

		// Forged raw token (even with real digest copied) must be rejected.
		forged := t1
		forged.Token = strings.Repeat("a", 64)
		if _, err := RecordVerificationOutcome(ctx, ws, forged, nil); !errors.Is(err, ErrVerificationTokenInvalid) {
			t.Fatalf("%s: expected ErrVerificationTokenInvalid on forged token, got %v", marker, err)
		}

		// HeadSHA / Scope mismatch must be rejected.
		badHead := t1
		badHead.HeadSHA = strings.Repeat("f", 40)
		if _, err := RecordVerificationOutcome(ctx, ws, badHead, nil); !errors.Is(err, ErrVerificationHeadMismatch) {
			t.Fatalf("%s: expected ErrVerificationHeadMismatch, got %v", marker, err)
		}
		badScope := t1
		badScope.Scope = "other-scope"
		if _, err := RecordVerificationOutcome(ctx, ws, badScope, nil); !errors.Is(err, ErrVerificationScopeMismatch) {
			t.Fatalf("%s: expected ErrVerificationScopeMismatch, got %v", marker, err)
		}

		// Record prelaunch LF failure -> FullSuiteAttempts must stay 0!
		st1, err := RecordVerificationOutcome(ctx, ws, t1, &FaultSignal{
			ReasonCode:                "LINE_ENDING_PREFLIGHT_FAILED",
			LineEndingPreflightFailed: true,
			ErrorFingerprint:          "lf-preflight-1",
		})
		if err != nil {
			t.Fatalf("%s: RecordVerificationOutcome 1 failed: %v", marker, err)
		}
		if st1.FullSuiteAttempts != 0 || st1.PrelaunchOrEnvFaultCount != 1 || st1.ConsecutiveSameFaultCount != 1 {
			t.Fatalf("%s: unexpected state after prelaunch fault: %+v", marker, st1)
		}

		// Replay of t1 must fail closed.
		if _, err := RecordVerificationOutcome(ctx, ws, t1, nil); !errors.Is(err, ErrVerificationTokenReplayed) {
			t.Fatalf("%s: expected ErrVerificationTokenReplayed, got %v", marker, err)
		}

		// Fault 2 & 3 with same fingerprint hit ConsecutiveSameFaultCount=3, blocking 4th attempt before issuance.
		for attempt := 2; attempt <= 3; attempt++ {
			tk, err := IssueVerificationToken(ctx, ws, scope, validHead, 2)
			if err != nil {
				t.Fatalf("%s: IssueVerificationToken %d failed: %v", marker, attempt, err)
			}
			if tk.AttemptOrdinal != attempt {
				t.Fatalf("%s: expected AttemptOrdinal=%d, got %d", marker, attempt, tk.AttemptOrdinal)
			}
			_, err = RecordVerificationOutcome(ctx, ws, tk, &FaultSignal{
				ReasonCode:                "LINE_ENDING_PREFLIGHT_FAILED",
				LineEndingPreflightFailed: true,
				ErrorFingerprint:          "lf-preflight-1",
			})
			if err != nil {
				t.Fatalf("%s: RecordVerificationOutcome %d failed: %v", marker, attempt, err)
			}
		}
		if _, err := IssueVerificationToken(ctx, ws, scope, validHead, 2); !errors.Is(err, ErrConsecutiveFaultCircuitBreaker) {
			t.Fatalf("%s: expected ErrConsecutiveFaultCircuitBreaker before 4th attempt, got %v", marker, err)
		}

		// Business-logic RED allowance exhaustion across a fresh scope.
		scope2 := "245-S/allowance"
		tkA, err := IssueVerificationToken(ctx, ws, scope2, validHead, 1)
		if err != nil {
			t.Fatal(err)
		}
		stA, err := RecordVerificationOutcome(ctx, ws, tkA, &FaultSignal{ReasonCode: "TEST_ASSERTION_FAILED", Message: "red"})
		if err != nil || stA.FullSuiteAttempts != 1 {
			t.Fatalf("%s: expected FullSuiteAttempts=1, got st=%+v err=%v", marker, stA, err)
		}
		if _, err := IssueVerificationToken(ctx, ws, scope2, validHead, 1); !errors.Is(err, ErrFullSuiteAllowanceExhausted) {
			t.Fatalf("%s: expected ErrFullSuiteAllowanceExhausted, got %v", marker, err)
		}
	})

	t.Run("crash after persisting pending token digest recovers cleanly via RecoverInterruptedVerificationAttempt", func(t *testing.T) {
		ws := t.TempDir()
		ctx := context.Background()
		scope := "245-S/crash-recovery"

		var lostTicket VerificationTicket
		prevHook := testHookAfterIssuePersistBeforeReturn
		t.Cleanup(func() { testHookAfterIssuePersistBeforeReturn = prevHook })
		testHookAfterIssuePersistBeforeReturn = func(tk VerificationTicket) {
			lostTicket = tk
			panic("simulated crash after persisting ActiveTokenDigest before returning raw token")
		}

		func() {
			defer func() { _ = recover() }()
			_, _ = IssueVerificationToken(ctx, ws, scope, validHead, 3)
		}()
		testHookAfterIssuePersistBeforeReturn = prevHook

		// Next IssueVerificationToken is blocked by the outstanding pending token digest.
		if _, err := IssueVerificationToken(ctx, ws, scope, validHead, 3); !errors.Is(err, ErrVerificationTokenOutstanding) {
			t.Fatalf("%s: expected ErrVerificationTokenOutstanding after crash, got %v", marker, err)
		}

		// Recovery requires non-empty operatorReason and matching headSHA/scope.
		if _, err := RecoverInterruptedVerificationAttempt(ctx, ws, scope, validHead, "   "); !errors.Is(err, ErrInvalidRecoveryReason) {
			t.Fatalf("%s: expected ErrInvalidRecoveryReason, got %v", marker, err)
		}
		if _, err := RecoverInterruptedVerificationAttempt(ctx, ws, scope, strings.Repeat("e", 40), "operator cleared crash"); !errors.Is(err, ErrVerificationHeadMismatch) {
			t.Fatalf("%s: expected ErrVerificationHeadMismatch, got %v", marker, err)
		}

		recState, err := RecoverInterruptedVerificationAttempt(ctx, ws, scope, validHead, "operator cleared interrupted process crash")
		if err != nil {
			t.Fatalf("%s: RecoverInterruptedVerificationAttempt failed: %v", marker, err)
		}
		if recState.ActiveTokenDigest != "" || recState.AttemptOrdinal != 1 || len(recState.RecoveryAuditLog) != 1 {
			t.Fatalf("%s: unexpected recovered state: %+v", marker, recState)
		}

		// Lost ticket cannot be replayed if later found.
		if _, err := RecordVerificationOutcome(ctx, ws, lostTicket, nil); !errors.Is(err, ErrVerificationTokenReplayed) {
			t.Fatalf("%s: expected retired lost ticket to fail as ErrVerificationTokenReplayed, got %v", marker, err)
		}

		// Next issuance succeeds and preserves AttemptOrdinal monotonically (== 2).
		nextTicket, err := IssueVerificationToken(ctx, ws, scope, validHead, 3)
		if err != nil {
			t.Fatalf("%s: IssueVerificationToken after recovery failed: %v", marker, err)
		}
		if nextTicket.AttemptOrdinal != 2 {
			t.Fatalf("%s: expected monotonic AttemptOrdinal=2 after recovery, got %d", marker, nextTicket.AttemptOrdinal)
		}
	})

	t.Run("ancestor swap of .gsd to external symlink fails closed without creating runtime in external target", func(t *testing.T) {
		ws := t.TempDir()
		extTarget := t.TempDir()
		gsdDir := filepath.Join(ws, ".gsd")
		origGsd := filepath.Join(ws, ".gsd-orig")
		if err := os.MkdirAll(gsdDir, 0o755); err != nil {
			t.Fatal(err)
		}

		swapped := false
		prev := testHookBeforeCounterDirWalk
		t.Cleanup(func() {
			testHookBeforeCounterDirWalk = prev
			if swapped {
				_ = os.Remove(gsdDir)
				_ = os.Rename(origGsd, gsdDir)
			}
		})
		testHookBeforeCounterDirWalk = func(wsAbs, relParent string) {
			if swapped || !strings.Contains(relParent, ".gsd") {
				return
			}
			if err := os.Rename(gsdDir, origGsd); err != nil {
				return
			}
			if err := os.Symlink(extTarget, gsdDir); err != nil {
				_ = os.Rename(origGsd, gsdDir)
				return
			}
			swapped = true
		}

		_, err := IssueVerificationToken(context.Background(), ws, "245-S/swap", validHead, 2)
		if !swapped {
			t.Skipf("directory symlink unavailable for ancestor-swap regression")
		}
		if !errors.Is(err, safefs.ErrPathEscape) {
			t.Fatalf("%s: expected ErrPathEscape on .gsd ancestor swap, got %v", marker, err)
		}
		if _, statErr := os.Stat(filepath.Join(extTarget, "runtime")); statErr == nil {
			t.Fatalf("%s: external target directory was mutated: runtime/ created inside %s", marker, extTarget)
		}
	})
}
