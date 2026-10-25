//go:build !windows

package gates

import "os"

func isReparsePoint(os.FileInfo) bool { return false }
