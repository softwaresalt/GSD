//go:build !windows

package ops

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const lockOpenAttempts = 8

// acquireOSLockFile takes a non-blocking exclusive flock on lockAbs. The leaf is
// opened with O_NOFOLLOW so a planted symlink is never followed, and the held
// inode is re-verified against the path because a previous holder unlinks the
// file (while still holding the lock) on release.
func acquireOSLockFile(lockAbs string) (func(), error) {
	for attempt := 0; attempt < lockOpenAttempts; attempt++ {
		if err := rejectUnsafeLockLeaf(lockAbs); err != nil {
			return nil, err
		}
		f, err := os.OpenFile(lockAbs, os.O_CREATE|os.O_RDWR|syscall.O_NOFOLLOW, 0o600)
		if err != nil {
			if errors.Is(err, syscall.ELOOP) || errors.Is(err, syscall.EMLINK) {
				return nil, fmt.Errorf("%w: review lock file is a symlink", ErrPathEscape)
			}
			return nil, fmt.Errorf("record review: open lock file: %w", err)
		}
		fdStat, err := f.Stat()
		if err != nil {
			_ = f.Close()
			return nil, fmt.Errorf("record review: stat lock file: %w", err)
		}
		if !fdStat.Mode().IsRegular() {
			_ = f.Close()
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}
		if multiplyLinked(fdStat) {
			_ = f.Close()
			return nil, errLockLeafMultiplyLinked
		}
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
			_ = f.Close()
			if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
				return nil, ErrRecordingActive
			}
			return nil, fmt.Errorf("record review: lock file: %w", err)
		}
		pathStat, err := os.Lstat(lockAbs)
		if errors.Is(err, fs.ErrNotExist) || (err == nil && !os.SameFile(fdStat, pathStat)) {
			// A prior holder unlinked this inode before we locked it; retry on the current one.
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			continue
		}
		if err != nil || pathStat.Mode()&os.ModeSymlink != 0 || !pathStat.Mode().IsRegular() {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			if err != nil {
				return nil, fmt.Errorf("record review: stat lock file: %w", err)
			}
			return nil, fmt.Errorf("%w: review lock file is not a regular file", ErrPathEscape)
		}
		if multiplyLinked(fdStat) || multiplyLinked(pathStat) {
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
			return nil, errLockLeafMultiplyLinked
		}

		release := func() {
			// Never unlink a leaf that gained another link while it was held.
			if cur, lerr := os.Lstat(lockAbs); lerr == nil && os.SameFile(fdStat, cur) && !multiplyLinked(cur) {
				_ = os.Remove(lockAbs)
			}
			_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
			_ = f.Close()
		}
		if err := stampLockOwner(f, release); err != nil {
			return nil, err
		}
		return release, nil
	}
	return nil, fmt.Errorf("record review: lock file kept changing identity: %w", ErrRecordingActive)
}

var errLockLeafMultiplyLinked = fmt.Errorf("%w: review lock file is multiply linked (nlink > 1)", ErrPathEscape)

func multiplyLinked(info os.FileInfo) bool {
	st, ok := info.Sys().(*syscall.Stat_t)
	return ok && st.Nlink > 1
}

func inspectRegularSingleLinkFile(f *os.File) error {
	fdStat, err := f.Stat()
	if err != nil {
		return fmt.Errorf("lifecycle telemetry: stat log handle: %w", err)
	}
	if !fdStat.Mode().IsRegular() || multiplyLinked(fdStat) {
		return fmt.Errorf("%w: opened lifecycle log is not a single-linked regular file", ErrPathEscape)
	}
	return nil
}

// IsProcessAlive reports whether pid refers to a currently running non-zombie OS process.
func IsProcessAlive(pid int) bool {
	if pid <= 0 {
		return false
	}
	if err := syscall.Kill(pid, 0); err != nil && !errors.Is(err, syscall.EPERM) {
		return false
	}
	if raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat")); err == nil {
		s := string(raw)
		if idx := strings.LastIndexByte(s, ')'); idx >= 0 && idx+2 < len(s) {
			fields := strings.Fields(s[idx+2:])
			if len(fields) > 0 && fields[0] == "Z" {
				return false
			}
		}
	}
	return true
}

// FindDescendantPIDs returns live process IDs whose parent (or ancestor) is parentPID.
func FindDescendantPIDs(parentPID int) []int {
	if parentPID <= 0 {
		return nil
	}
	childrenOf := map[int][]int{}
	if entries, err := os.ReadDir("/proc"); err == nil {
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			pid, perr := strconv.Atoi(e.Name())
			if perr != nil || pid <= 0 {
				continue
			}
			raw, rerr := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
			if rerr != nil {
				continue
			}
			s := string(raw)
			idx := strings.LastIndexByte(s, ')')
			if idx < 0 || idx+2 >= len(s) {
				continue
			}
			fields := strings.Fields(s[idx+2:])
			if len(fields) < 2 || fields[0] == "Z" {
				continue
			}
			if ppid, aerr := strconv.Atoi(fields[1]); aerr == nil && pid != ppid {
				childrenOf[ppid] = append(childrenOf[ppid], pid)
			}
		}
	} else if outBytes, psErr := exec.Command("ps", "-axo", "pid=,ppid=,stat=").Output(); psErr == nil {
		for _, line := range strings.Split(string(outBytes), "\n") {
			fields := strings.Fields(line)
			if len(fields) < 2 {
				continue
			}
			if len(fields) >= 3 && strings.HasPrefix(fields[2], "Z") {
				continue
			}
			pid, err1 := strconv.Atoi(fields[0])
			ppid, err2 := strconv.Atoi(fields[1])
			if err1 == nil && err2 == nil && pid > 0 && pid != ppid {
				childrenOf[ppid] = append(childrenOf[ppid], pid)
			}
		}
	}
	var out []int
	seen := map[int]bool{parentPID: true}
	queue := append([]int(nil), childrenOf[parentPID]...)
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		if seen[cur] {
			continue
		}
		seen[cur] = true
		out = append(out, cur)
		queue = append(queue, childrenOf[cur]...)
	}
	return out
}
