//go:build !go1.25 && unix

package session

import (
	"os"

	"golang.org/x/sys/unix"
)

func rootedRename(root *os.Root, oldname, newname string) error {
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { _ = dir.Close() }()
	fd := int(dir.Fd())
	return unix.Renameat(fd, oldname, fd, newname)
}
