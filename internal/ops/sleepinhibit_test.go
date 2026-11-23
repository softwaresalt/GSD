package ops

import (
	"context"
	"errors"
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
		continuous   = uint32(0x80000000)
		system       = uint32(0x00000001)
		display      = uint32(0x00000002)
		persistent   = uint32(system | display)
		threadID     = uint32(17)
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
