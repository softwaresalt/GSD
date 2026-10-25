//go:build !windows

package backlogroot

import "os"

func isWindowsReparsePoint(_ os.FileInfo) bool {
	return false
}
