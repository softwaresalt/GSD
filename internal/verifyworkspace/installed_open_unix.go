//go:build unix

package verifyworkspace

import (
	"os"
	"syscall"
)

func openInstalledArtifact(root *os.Root, name string) (*os.File, error) {
	// Nonblocking open prevents a swapped FIFO from stalling descriptor checks.
	// Root may resolve links itself, so the caller also rechecks the leaf.
	return root.OpenFile(name, os.O_RDONLY|syscall.O_NONBLOCK|syscall.O_NOFOLLOW, 0)
}
