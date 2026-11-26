//go:build !go1.25 && windows

package session

import (
	"fmt"
	"os"
	"runtime"
	"strings"
	"unicode/utf16"
	"unsafe"

	"golang.org/x/sys/windows"
)

type windowsFileRenameInformation struct {
	Flags          uint32
	RootDirectory  windows.Handle
	FileNameLength uint32
	FileName       [1]uint16
}

var rootedRenameWindowsPreCommitHook func()

func rootedRename(root *os.Root, oldname, newname string) error {
	dir, err := root.Open(".")
	if err != nil {
		return fmt.Errorf("open pinned Windows rename directory: %w", err)
	}
	defer func() { _ = dir.Close() }()

	rootPathBefore, err := finalPathName(windows.Handle(dir.Fd()))
	if err != nil {
		return fmt.Errorf("resolve pinned Windows rename directory: %w", err)
	}

	oldUTF16, err := rootedRenameWindowsName(oldname)
	if err != nil {
		return err
	}
	newUTF16, err := rootedRenameWindowsName(newname)
	if err != nil {
		return err
	}

	staged, err := root.Lstat(oldname)
	if err != nil {
		return fmt.Errorf("inspect pinned Windows rename source: %w", err)
	}
	if !staged.Mode().IsRegular() {
		return fmt.Errorf("Windows rename source is not a regular file")
	}

	sourceName := windows.NTUnicodeString{
		Length:        uint16(len(oldUTF16) * 2),
		MaximumLength: uint16(len(oldUTF16) * 2),
		Buffer:        &oldUTF16[0],
	}
	attributes := windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: windows.Handle(dir.Fd()),
		ObjectName:    &sourceName,
	}
	var status windows.IO_STATUS_BLOCK
	var sourceHandle windows.Handle
	ntstatus := windows.NtCreateFile(
		&sourceHandle,
		windows.DELETE|windows.SYNCHRONIZE|windows.FILE_READ_ATTRIBUTES,
		&attributes,
		&status,
		nil,
		windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|
			windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
		0,
	)
	if ntstatus != nil {
		return fmt.Errorf("open pinned Windows rename source: %w", ntstatus)
	}
	source := os.NewFile(uintptr(sourceHandle), oldname)
	defer func() { _ = source.Close() }()

	sourceInfo, err := source.Stat()
	if err != nil || !sourceInfo.Mode().IsRegular() || !os.SameFile(staged, sourceInfo) {
		return fmt.Errorf("pinned Windows rename source identity changed")
	}

	headerBytes := int(unsafe.Offsetof(windowsFileRenameInformation{}.FileName))
	buffer := make([]byte, headerBytes+len(newUTF16)*2)
	rename := (*windowsFileRenameInformation)(unsafe.Pointer(&buffer[0]))
	rename.Flags = windows.FILE_RENAME_REPLACE_IF_EXISTS
	rename.RootDirectory = windows.Handle(dir.Fd())
	rename.FileNameLength = uint32(len(newUTF16) * 2)
	targetView := unsafe.Slice(
		(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(&buffer[0]))+uintptr(headerBytes))),
		len(newUTF16),
	)
	copy(targetView, newUTF16)

	if rootedRenameWindowsPreCommitHook != nil {
		rootedRenameWindowsPreCommitHook()
	}
	current, err := root.Lstat(oldname)
	if err != nil || !os.SameFile(sourceInfo, current) {
		return fmt.Errorf("pinned Windows rename source changed before commit")
	}
	rootPathAfter, err := finalPathName(windows.Handle(dir.Fd()))
	if err != nil {
		return fmt.Errorf("recheck pinned Windows rename directory: %w", err)
	}
	if !strings.EqualFold(rootPathBefore, rootPathAfter) {
		return fmt.Errorf("pinned Windows rename directory changed before commit")
	}

	ntstatus = windows.NtSetInformationFile(
		sourceHandle,
		&status,
		&buffer[0],
		uint32(len(buffer)),
		windows.FileRenameInformation,
	)
	runtime.KeepAlive(root)
	runtime.KeepAlive(dir)
	runtime.KeepAlive(source)
	if ntstatus != nil {
		return fmt.Errorf("handle-relative Windows rename: %w", ntstatus)
	}
	return nil
}

func rootedRenameWindowsName(value string) ([]uint16, error) {
	if value == "" || value == "." || value == ".." || strings.ContainsAny(value, `/\`) {
		return nil, fmt.Errorf("invalid Windows rooted rename component %q", value)
	}
	encoded := utf16.Encode([]rune(value))
	if len(encoded) == 0 || len(encoded) > int(^uint16(0))/2 {
		return nil, fmt.Errorf("Windows rooted rename component is too long")
	}
	for _, unit := range encoded {
		if unit == 0 {
			return nil, fmt.Errorf("NUL in Windows rooted rename component")
		}
	}
	return encoded, nil
}

func finalPathName(handle windows.Handle) (string, error) {
	size := uint32(260)
	for {
		buf := make([]uint16, size)
		n, err := windows.GetFinalPathNameByHandle(handle, &buf[0], size, 0)
		if err != nil {
			return "", err
		}
		if n < size {
			return windows.UTF16ToString(buf[:n]), nil
		}
		size = n + 1
	}
}
