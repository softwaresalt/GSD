//go:build windows

package checkpoint

import (
	"fmt"
	"os"
	"syscall"
)

type directoryIdentity struct {
	key string
}

func directoryIdentityFromFile(file *os.File) (directoryIdentity, error) {
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(syscall.Handle(file.Fd()), &info); err != nil {
		return directoryIdentity{}, err
	}
	return directoryIdentity{key: fmt.Sprintf("%08x:%08x%08x",
		info.VolumeSerialNumber, info.FileIndexHigh, info.FileIndexLow)}, nil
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
	return a.key != "" && a.key == b.key
}
