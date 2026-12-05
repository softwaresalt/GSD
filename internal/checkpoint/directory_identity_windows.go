//go:build windows

package checkpoint

import (
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type directoryIdentity struct {
	volumeSerial uint64
	fileID       [16]byte
}

type windowsFileIDInfo struct {
	volumeSerial uint64
	fileID       [16]byte
}

func directoryIdentityFromFile(file *os.File) (directoryIdentity, error) {
	const fileIDInfoClass = 18
	var info windowsFileIDInfo
	buffer := (*byte)(unsafe.Pointer(&info))
	if err := windows.GetFileInformationByHandleEx(
		windows.Handle(file.Fd()),
		fileIDInfoClass,
		buffer,
		uint32(unsafe.Sizeof(info)),
	); err != nil {
		return directoryIdentity{}, err
	}
	return directoryIdentity{volumeSerial: info.volumeSerial, fileID: info.fileID}, nil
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
	zero := directoryIdentity{}
	return a != zero && a == b
}
