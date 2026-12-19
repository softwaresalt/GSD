//go:build linux

package safefs

import "golang.org/x/sys/unix"

func setManagedWriteTimesHandlePOSIX(fd int, unixNano int64) error {
	ts := unix.NsecToTimespec(unixNano)
	return unix.UtimesNanoAt(fd, "", []unix.Timespec{ts, ts}, unix.AT_EMPTY_PATH)
}
