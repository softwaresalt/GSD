//go:build go1.25

package session

import "os"

func rootedRename(root *os.Root, oldname, newname string) error {
	return root.Rename(oldname, newname)
}
