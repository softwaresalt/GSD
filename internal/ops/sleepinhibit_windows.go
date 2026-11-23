//go:build windows

package ops

import (
	"errors"
	"fmt"
	"syscall"
)

const (
	esContinuous       uint32 = 0x80000000
	esSystemRequired   uint32 = 0x00000001
	esDisplayRequired  uint32 = 0x00000002
	esAwayModeRequired uint32 = 0x00000040
	esPersistentMask   uint32 = esSystemRequired | esDisplayRequired | esAwayModeRequired
)

var (
	windowsSetThreadExecutionState = syscall.NewLazyDLL("kernel32.dll").NewProc("SetThreadExecutionState")
	windowsGetCurrentThreadID      = syscall.NewLazyDLL("kernel32.dll").NewProc("GetCurrentThreadId")
	setThreadExecutionStateForTest = realSetThreadExecutionState
	getCurrentThreadIDForTest      = realGetCurrentThreadID
)

func init() {
	platformAcquireIdleInhibition = windowsAcquireIdleInhibition
	platformReleaseIdleInhibition = windowsReleaseIdleInhibition
}

func windowsAcquireIdleInhibition() (InhibitionAdapterMode, uint32, uint32, bool, error) {
	threadID := getCurrentThreadIDForTest()
	previous := setThreadExecutionStateForTest(esContinuous | esSystemRequired)
	if previous == 0 {
		return InhibitionWindowsThread, 0, threadID, false, ErrSleepInhibitionAcquireFailed
	}
	persistent := previous & esPersistentMask
	if persistent&^esSystemRequired != 0 {
		reapplied := setThreadExecutionStateForTest((persistent) | esContinuous | esSystemRequired)
		if reapplied == 0 {
			acquireErr := fmt.Errorf("%w: failed to preserve prior persistent state", ErrSleepInhibitionAcquireFailed)
			rollbackErr := error(nil)
			rollback := setThreadExecutionStateForTest(persistent | esContinuous)
			if rollback == 0 {
				rollbackErr = fmt.Errorf("%w: rollback on thread %d", ErrSleepInhibitionReleaseFailed, threadID)
			}
			acquireErr = errors.Join(acquireErr, rollbackErr)
			return InhibitionWindowsThread, persistent, threadID, true, acquireErr
		}
	}
	return InhibitionWindowsThread, persistent, threadID, true, nil
}

func windowsReleaseIdleInhibition(previousState uint32) (uint32, error) {
	threadID := getCurrentThreadIDForTest()
	restored := setThreadExecutionStateForTest((previousState & esPersistentMask) | esContinuous)
	if restored == 0 {
		return threadID, fmt.Errorf("%w: thread %d", ErrSleepInhibitionReleaseFailed, threadID)
	}
	return threadID, nil
}

func realSetThreadExecutionState(flags uint32) uint32 {
	value, _, _ := windowsSetThreadExecutionState.Call(uintptr(flags))
	return uint32(value)
}

func realGetCurrentThreadID() uint32 {
	value, _, _ := windowsGetCurrentThreadID.Call()
	return uint32(value)
}
