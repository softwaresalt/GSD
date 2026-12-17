//go:build unix

package review

import (
	"errors"
	"os"
	"syscall"
)

func reviewFixRegularFileHasAmbiguousLinks(name string) (bool, error) {
	info, err := os.Stat(name)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return false, nil
		}
		return false, err
	}
	if !info.Mode().IsRegular() {
		return false, nil
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return false, errors.New("review fix path: missing Unix file metadata")
	}
	return stat.Nlink > 1, nil
}
