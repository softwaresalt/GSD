package ops

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"sort"
	"time"
)

// InhibitionAdapterMode identifies how host idle-sleep policy was bounded.
type InhibitionAdapterMode string

// Supported inhibition adapter modes.
const (
	InhibitionDisabled        InhibitionAdapterMode = "disabled"
	InhibitionWindowsThread   InhibitionAdapterMode = "windows_thread_execution_state"
	InhibitionNoopUnsupported InhibitionAdapterMode = "noop_unsupported"
)

// InhibitionRunResult records thread-local acquire/release evidence.
type InhibitionRunResult struct {
	AdapterMode              InhibitionAdapterMode `json:"adapter_mode"`
	Acquired                 bool                  `json:"acquired"`
	Released                 bool                  `json:"released"`
	AcquireThreadID          uint32                `json:"acquire_thread_id,omitempty"`
	ReleaseThreadID          uint32                `json:"release_thread_id,omitempty"`
	ManualOrS4SleepPrevented bool                  `json:"manual_or_s4_sleep_prevented"`
}

// PowerInterval is one wall-clock power-event interval.
type PowerInterval struct {
	StartUTC          time.Time `json:"start_utc"`
	EndUTC            time.Time `json:"end_utc"`
	OSVerifiedSuspend bool      `json:"os_verified_suspend"`
	Source            string    `json:"source,omitempty"`
}

// SuspensionAccountingResult separates verified suspension from unverified
// polling gaps when charging an active execution budget.
type SuspensionAccountingResult struct {
	WallClockMs           int64 `json:"wall_clock_ms"`
	VerifiedSuspendedMs   int64 `json:"verified_suspended_ms"`
	UnverifiedGapMs       int64 `json:"unverified_gap_ms"`
	ActiveBudgetChargedMs int64 `json:"active_budget_charged_ms"`
	BudgetExceeded        bool  `json:"budget_exceeded"`
}

// Sleep-inhibition refusal errors.
var (
	ErrSleepInhibitionAcquireFailed = errors.New("sleep inhibition acquire failed")
	ErrSleepInhibitionReleaseFailed = errors.New("sleep inhibition release failed")
)

var platformAcquireIdleInhibition = func() (InhibitionAdapterMode, uint32, uint32, bool, error) {
	return InhibitionNoopUnsupported, 0, 0, false, nil
}

var platformReleaseIdleInhibition = func(uint32) (uint32, error) {
	return 0, nil
}

// WithThreadScopedIdleInhibition executes fn while the currently pinned OS
// thread temporarily requests that host idle-sleep be inhibited.
func WithThreadScopedIdleInhibition(ctx context.Context, enabled bool, fn func(context.Context) error) (res InhibitionRunResult, err error) {
	if fn == nil {
		return res, errors.New("sleep inhibition: callback is required")
	}
	res.ManualOrS4SleepPrevented = false
	if !enabled {
		res.AdapterMode = InhibitionDisabled
		err = fn(ctx)
		return res, err
	}

	runtime.LockOSThread()
	var (
		acquired  bool
		prevState uint32
	)
	defer func() {
		recovered := recover()
		if acquired {
			releaseThreadID, releaseErr := platformReleaseIdleInhibition(prevState)
			res.ReleaseThreadID = releaseThreadID
			if releaseErr == nil && releaseThreadID == res.AcquireThreadID {
				res.Released = true
			} else if releaseErr == nil {
				releaseErr = fmt.Errorf("%w: acquire thread %d, release thread %d", ErrSleepInhibitionReleaseFailed, res.AcquireThreadID, releaseThreadID)
			}
			err = errors.Join(err, releaseErr)
		}
		runtime.UnlockOSThread()
		if recovered != nil {
			panic(recovered)
		}
	}()

	mode, state, threadID, platformAcquired, acquireErr := platformAcquireIdleInhibition()
	res.AdapterMode = mode
	res.AcquireThreadID = threadID
	res.Acquired = platformAcquired
	prevState = state
	acquired = platformAcquired
	if acquireErr != nil {
		err = acquireErr
		return res, err
	}
	err = fn(ctx)
	return res, err
}

// ComputeSuspensionAdjustedDuration clamps and merges OS-verified suspension
// intervals independently from unverified poll gaps.
func ComputeSuspensionAdjustedDuration(wallStartUTC, wallEndUTC time.Time, budgetMs int64, intervals []PowerInterval) (SuspensionAccountingResult, error) {
	if wallEndUTC.Before(wallStartUTC) {
		return SuspensionAccountingResult{}, errors.New("suspension accounting: wall end precedes start")
	}
	if budgetMs < 0 {
		return SuspensionAccountingResult{}, errors.New("suspension accounting: budget must be non-negative")
	}
	result := SuspensionAccountingResult{
		WallClockMs: wallEndUTC.Sub(wallStartUTC).Milliseconds(),
	}
	verified := make([]timeRange, 0, len(intervals))
	unverified := make([]timeRange, 0, len(intervals))
	for index, interval := range intervals {
		if interval.EndUTC.Before(interval.StartUTC) {
			return SuspensionAccountingResult{}, fmt.Errorf("suspension accounting: interval %d ends before it starts", index)
		}
		start, end := interval.StartUTC, interval.EndUTC
		if start.Before(wallStartUTC) {
			start = wallStartUTC
		}
		if end.After(wallEndUTC) {
			end = wallEndUTC
		}
		if !end.After(start) {
			continue
		}
		target := &unverified
		if interval.OSVerifiedSuspend {
			target = &verified
		}
		*target = append(*target, timeRange{start: start, end: end})
	}
	result.VerifiedSuspendedMs = mergedRangeMilliseconds(verified)
	result.UnverifiedGapMs = mergedRangeMilliseconds(unverified)
	result.ActiveBudgetChargedMs = result.WallClockMs - result.VerifiedSuspendedMs
	if result.ActiveBudgetChargedMs < 0 {
		result.ActiveBudgetChargedMs = 0
	}
	result.BudgetExceeded = result.ActiveBudgetChargedMs > budgetMs
	return result, nil
}

type timeRange struct {
	start time.Time
	end   time.Time
}

func mergedRangeMilliseconds(ranges []timeRange) int64 {
	if len(ranges) == 0 {
		return 0
	}
	sort.Slice(ranges, func(i, j int) bool {
		if ranges[i].start.Equal(ranges[j].start) {
			return ranges[i].end.Before(ranges[j].end)
		}
		return ranges[i].start.Before(ranges[j].start)
	})
	merged := []timeRange{ranges[0]}
	for _, current := range ranges[1:] {
		last := &merged[len(merged)-1]
		if !current.start.After(last.end) {
			if current.end.After(last.end) {
				last.end = current.end
			}
			continue
		}
		merged = append(merged, current)
	}
	var milliseconds int64
	for _, value := range merged {
		milliseconds += value.end.Sub(value.start).Milliseconds()
	}
	return milliseconds
}
