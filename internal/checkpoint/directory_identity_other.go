//go:build !windows

package checkpoint

import (
	"os"
)

type directoryIdentity struct {
	info os.FileInfo
}

func directoryIdentityFromFile(file *os.File) (directoryIdentity, error) {
	info, err := file.Stat()
	if err != nil {
		return directoryIdentity{}, err
	}
	return directoryIdentity{info: info}, nil
}

func directoryIdentityFromPath(path string) (directoryIdentity, error) {
	file, err := os.Open(path)
	if err != nil {
		return directoryIdentity{}, err
	}
	defer func() { _ = file.Close() }()
	return directoryIdentityFromFile(file)
}

func sameDirectoryIdentity(a, b directoryIdentity) bool {
	return a.info != nil && b.info != nil && os.SameFile(a.info, b.info)
}
