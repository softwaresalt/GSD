//go:build !unix

package verifyworkspace

import "os"

func openInstalledArtifact(root *os.Root, name string) (*os.File, error) {
	// Non-Unix roots do not support Unix open flags; retain rooted containment
	// and the caller's descriptor identity and regular-file checks.
	return root.Open(name)
}
