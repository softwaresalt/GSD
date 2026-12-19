//go:build !windows && !linux

package safefs

import (
	"fmt"
	"os"
	"runtime"

	"golang.org/x/sys/unix"
)

func setManagedWriteTimesHandlePOSIX(fd int, unixNano int64) error {
	var fdPath string
	switch runtime.GOOS {
	case "darwin", "dragonfly", "freebsd", "netbsd", "openbsd":
		fdPath = fmt.Sprintf("/dev/fd/%d", fd)
	case "aix":
		fdPath = fmt.Sprintf("/proc/%d/fd/%d", os.Getpid(), fd)
	default:
		fdPath = fmt.Sprintf("/proc/self/fd/%d", fd)
	}
	ts := unix.NsecToTimespec(unixNano)
	return unix.UtimesNano(fdPath, []unix.Timespec{ts, ts})
}
