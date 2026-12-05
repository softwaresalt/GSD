//go:build !windows && !linux

package ops

import "golang.org/x/sys/unix"

func setManagedWriteTimesHandlePOSIX(fd int, unixNano int64) error {
	tv := unix.NsecToTimeval(unixNano)
	return unix.Futimes(fd, []unix.Timeval{tv, tv})
}
