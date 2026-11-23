//go:build windows

package ops

import (
	"context"
	"errors"
	"reflect"
	"testing"
)

func TestWindowsSleepInhibitionNestedFlagSequenceAndThreadIdentity(t *testing.T) {
	previousSet := setThreadExecutionStateForTest
	previousGetThreadID := getCurrentThreadIDForTest
	t.Cleanup(func() {
		setThreadExecutionStateForTest = previousSet
		getCurrentThreadIDForTest = previousGetThreadID
	})

	const threadID = uint32(41)
	state := esContinuous | esDisplayRequired
	calls := []uint32{}
	threadIDCalls := 0
	setThreadExecutionStateForTest = func(flags uint32) uint32 {
		previous := state
		calls = append(calls, flags)
		state = flags
		return previous
	}
	getCurrentThreadIDForTest = func() uint32 {
		threadIDCalls++
		return threadID
	}

	outer, err := WithThreadScopedIdleInhibition(context.Background(), true, func(ctx context.Context) error {
		want := esContinuous | esSystemRequired | esDisplayRequired
		if state != want {
			t.Fatalf("outer callback state=%#x, want %#x", state, want)
		}
		inner, innerErr := WithThreadScopedIdleInhibition(ctx, true, func(context.Context) error {
			if state != want {
				t.Fatalf("inner callback state=%#x, want %#x", state, want)
			}
			return nil
		})
		if innerErr != nil {
			t.Fatalf("inner inhibition: %v", innerErr)
		}
		if !inner.Acquired || !inner.Released || inner.AcquireThreadID != threadID || inner.ReleaseThreadID != threadID {
			t.Fatalf("inner inhibition result=%#v", inner)
		}
		if state != want {
			t.Fatalf("inner release state=%#x, want %#x", state, want)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !outer.Acquired || !outer.Released || outer.AcquireThreadID != threadID || outer.ReleaseThreadID != threadID {
		t.Fatalf("outer inhibition result=%#v", outer)
	}
	wantCalls := []uint32{
		esContinuous | esSystemRequired,
		esContinuous | esSystemRequired | esDisplayRequired,
		esContinuous | esSystemRequired,
		esContinuous | esSystemRequired | esDisplayRequired,
		esContinuous | esSystemRequired | esDisplayRequired,
		esContinuous | esDisplayRequired,
	}
	if !reflect.DeepEqual(calls, wantCalls) {
		t.Fatalf("SetThreadExecutionState calls=%#x, want %#x", calls, wantCalls)
	}
	if state != esContinuous|esDisplayRequired {
		t.Fatalf("final state=%#x, want %#x", state, esContinuous|esDisplayRequired)
	}
	if threadIDCalls != 4 {
		t.Fatalf("GetCurrentThreadId calls=%d, want 4", threadIDCalls)
	}
}

func TestWindowsSleepInhibitionReapplyFailureRollsBackAndRestores(t *testing.T) {
	previousSet := setThreadExecutionStateForTest
	previousGetThreadID := getCurrentThreadIDForTest
	t.Cleanup(func() {
		setThreadExecutionStateForTest = previousSet
		getCurrentThreadIDForTest = previousGetThreadID
	})

	const (
		threadID   = uint32(73)
		persistent = esDisplayRequired | esAwayModeRequired
	)
	for _, test := range []struct {
		name         string
		rollbackFail bool
	}{
		{name: "rollback succeeds"},
		{name: "rollback fails", rollbackFail: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			state := esContinuous | persistent
			calls := []uint32{}
			setThreadExecutionStateForTest = func(flags uint32) uint32 {
				call := len(calls)
				calls = append(calls, flags)
				switch call {
				case 0:
					previous := state
					state = flags
					return previous
				case 1:
					return 0
				case 2:
					if test.rollbackFail {
						return 0
					}
				}
				previous := state
				state = flags
				return previous
			}
			getCurrentThreadIDForTest = func() uint32 { return threadID }

			callbackRan := false
			result, err := WithThreadScopedIdleInhibition(context.Background(), true, func(context.Context) error {
				callbackRan = true
				return nil
			})
			if !errors.Is(err, ErrSleepInhibitionAcquireFailed) {
				t.Fatalf("error=%v, want acquire failure", err)
			}
			if errors.Is(err, ErrSleepInhibitionReleaseFailed) != test.rollbackFail {
				t.Fatalf("error=%v, rollback-failure join=%t", err, test.rollbackFail)
			}
			if callbackRan {
				t.Fatal("callback ran after reapply failure")
			}
			if !result.Acquired || !result.Released {
				t.Fatalf("result=%#v, want acquired and finally released", result)
			}
			if result.AcquireThreadID != threadID || result.ReleaseThreadID != threadID {
				t.Fatalf("thread identity=%#v, want %d", result, threadID)
			}
			wantCalls := []uint32{
				esContinuous | esSystemRequired,
				esContinuous | esSystemRequired | persistent,
				esContinuous | persistent,
				esContinuous | persistent,
			}
			if !reflect.DeepEqual(calls, wantCalls) {
				t.Fatalf("SetThreadExecutionState calls=%#x, want %#x", calls, wantCalls)
			}
			if state != esContinuous|persistent {
				t.Fatalf("final state=%#x, want %#x", state, esContinuous|persistent)
			}
		})
	}
}
