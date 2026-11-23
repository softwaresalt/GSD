package ops

import (
	"context"
	"errors"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestSleepInhibitionAndSuspensionAccounting(t *testing.T) {
	const marker = "240.007-T:TestSleepInhibitionAndSuspensionAccounting"
	called := false
	result, err := WithThreadScopedIdleInhibition(context.Background(), false, func(context.Context) error {
		called = true
		return nil
	})
	if err != nil || !called || result.AdapterMode != InhibitionDisabled {
		t.Fatalf("%s: disabled path: %#v %v called=%t", marker, result, err, called)
	}
	start := time.Date(2026, 11, 22, 12, 0, 0, 0, time.UTC)
	accounted, err := ComputeSuspensionAdjustedDuration(start, start.Add(10*time.Second), 5_000, []PowerInterval{
		{StartUTC: start.Add(time.Second), EndUTC: start.Add(4 * time.Second), OSVerifiedSuspend: true, Source: "kernel S4"},
		{StartUTC: start.Add(5 * time.Second), EndUTC: start.Add(6 * time.Second), OSVerifiedSuspend: false, Source: "poll gap"},
		{StartUTC: start.Add(3 * time.Second), EndUTC: start.Add(5 * time.Second), OSVerifiedSuspend: true, Source: "kernel S3"},
	})
	if err != nil || accounted.WallClockMs != 10_000 || accounted.VerifiedSuspendedMs != 4_000 ||
		accounted.UnverifiedGapMs != 1_000 || accounted.ActiveBudgetChargedMs != 6_000 || !accounted.BudgetExceeded {
		t.Fatalf("%s: suspension accounting: %#v %v", marker, accounted, err)
	}

	previousAcquire := platformAcquireIdleInhibition
	previousRelease := platformReleaseIdleInhibition
	t.Cleanup(func() {
		platformAcquireIdleInhibition = previousAcquire
		platformReleaseIdleInhibition = previousRelease
	})
	const (
		continuous = uint32(0x80000000)
		system     = uint32(0x00000001)
		display    = uint32(0x00000002)
		persistent = uint32(system | display)
		threadID   = uint32(17)
	)
	state := continuous | display
	var stateMu sync.Mutex
	platformAcquireIdleInhibition = func() (InhibitionAdapterMode, uint32, uint32, bool, error) {
		stateMu.Lock()
		defer stateMu.Unlock()
		previous := state & persistent
		state |= system
		return InhibitionWindowsThread, previous, threadID, true, nil
	}
	platformReleaseIdleInhibition = func(previous uint32) (uint32, error) {
		stateMu.Lock()
		defer stateMu.Unlock()
		state = continuous | (previous & persistent)
		return threadID, nil
	}
	outer, err := WithThreadScopedIdleInhibition(context.Background(), true, func(ctx context.Context) error {
		if state&(display|system) != display|system {
			t.Fatalf("%s: persistent display/system state missing in outer callback: %#x", marker, state)
		}
		inner, innerErr := WithThreadScopedIdleInhibition(ctx, true, func(context.Context) error {
			if state&(display|system) != display|system {
				t.Fatalf("%s: persistent display/system state missing in inner callback: %#x", marker, state)
			}
			return nil
		})
		if innerErr != nil || !inner.Released || inner.AcquireThreadID != inner.ReleaseThreadID {
			t.Fatalf("%s: inner result=%#v err=%v", marker, inner, innerErr)
		}
		if state&(display|system) != display|system {
			t.Fatalf("%s: inner release cleared outer system requirement: %#x", marker, state)
		}
		return nil
	})
	if err != nil || !outer.Released || outer.AcquireThreadID != outer.ReleaseThreadID || state != continuous|display {
		t.Fatalf("%s: outer result=%#v err=%v state=%#x", marker, outer, err, state)
	}

	platformAcquireIdleInhibition = func() (InhibitionAdapterMode, uint32, uint32, bool, error) {
		return InhibitionWindowsThread, 0, threadID, false, ErrSleepInhibitionAcquireFailed
	}
	callbackRan := false
	failed, err := WithThreadScopedIdleInhibition(context.Background(), true, func(context.Context) error {
		callbackRan = true
		return nil
	})
	if !errors.Is(err, ErrSleepInhibitionAcquireFailed) || failed.Acquired || callbackRan {
		t.Fatalf("%s: acquire failure=%#v err=%v callback=%t", marker, failed, err, callbackRan)
	}

	platformAcquireIdleInhibition = func() (InhibitionAdapterMode, uint32, uint32, bool, error) {
		return InhibitionWindowsThread, 0, threadID, true, nil
	}
	platformReleaseIdleInhibition = func(uint32) (uint32, error) { return threadID, nil }
	released := false
	platformReleaseIdleInhibition = func(uint32) (uint32, error) { released = true; return threadID, nil }
	func() {
		defer func() {
			if recover() != "boom" {
				t.Fatalf("%s: panic was not rethrown", marker)
			}
		}()
		_, _ = WithThreadScopedIdleInhibition(context.Background(), true, func(context.Context) error {
			panic("boom")
		})
	}()
	if !released {
		t.Fatalf("%s: panic path did not release inhibition", marker)
	}
}

func TestSleepInhibitionAcquireErrorStillRestoresAcquiredState(t *testing.T) {
	const marker = "240.007-T:TestSleepInhibitionAcquireErrorStillRestoresAcquiredState"
	previousAcquire := platformAcquireIdleInhibition
	previousRelease := platformReleaseIdleInhibition
	t.Cleanup(func() {
		platformAcquireIdleInhibition = previousAcquire
		platformReleaseIdleInhibition = previousRelease
	})

	acquireErr := errors.New("failed to preserve prior state")
	releaseErr := errors.New("final restoration failed")
	callbackRan := false
	releaseCalled := false
	platformAcquireIdleInhibition = func() (InhibitionAdapterMode, uint32, uint32, bool, error) {
		return InhibitionWindowsThread, 0x00000002, 23, true, acquireErr
	}
	platformReleaseIdleInhibition = func(previous uint32) (uint32, error) {
		if previous != 0x00000002 {
			t.Fatalf("%s: release previous state=%#x", marker, previous)
		}
		releaseCalled = true
		return 23, releaseErr
	}

	result, err := WithThreadScopedIdleInhibition(context.Background(), true, func(context.Context) error {
		callbackRan = true
		return nil
	})
	if !errors.Is(err, acquireErr) || !errors.Is(err, releaseErr) {
		t.Fatalf("%s: joined errors=%v", marker, err)
	}
	if callbackRan || !releaseCalled || !result.Acquired || result.Released {
		t.Fatalf("%s: result=%#v callback=%t releaseCalled=%t", marker, result, callbackRan, releaseCalled)
	}
	if result.AcquireThreadID != 23 || result.ReleaseThreadID != 23 {
		t.Fatalf("%s: thread mismatch=%#v", marker, result)
	}
}

func TestWindowsSleepInhibitionRollbackContract(t *testing.T) {
	const marker = "240.007-T:TestWindowsSleepInhibitionRollbackContract"
	raw, err := os.ReadFile("sleepinhibit_windows.go")
	if err != nil {
		t.Fatal(err)
	}
	source := string(raw)
	for _, clause := range []string{
		"rollback := setThreadExecutionStateForTest(persistent | esContinuous)",
		"errors.Join(acquireErr, rollbackErr)",
		"return InhibitionWindowsThread, persistent, threadID, true, acquireErr",
		"ErrSleepInhibitionReleaseFailed",
	} {
		if !strings.Contains(source, clause) {
			t.Errorf("%s: missing rollback contract %q", marker, clause)
		}
	}
	if strings.Contains(source, "_ = setThreadExecutionStateForTest(persistent | esContinuous)") {
		t.Errorf("%s: rollback result is silently discarded", marker)
	}
}
