//go:build windows

package safefs

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"time"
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

func init() {
	managedWriteRenameWindows = renameManagedTextWindows
	managedWriteTransientRenameError = isTransientManagedWriteRenameError
	managedWriteSetTimes = restoreManagedWriteTimesWindows
	managedWriteSyncParent = syncManagedWriteParentWindows
}

func restoreManagedWriteTimesWindows(pin *managedWritePin, expected os.FileInfo, timestamp time.Time) error {
	if pin == nil || pin.parent == nil {
		return fmt.Errorf("%w: missing pinned Windows destination parent", ErrPathEscape)
	}
	f, err := pin.parent.OpenFile(pin.leafName, os.O_RDWR, 0)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	opened, err := f.Stat()
	if err != nil {
		return err
	}
	live, err := pin.parent.Lstat(pin.leafName)
	if err != nil || expected == nil || !os.SameFile(expected, opened) ||
		!os.SameFile(opened, live) {
		return fmt.Errorf("%w: restored destination identity changed", ErrPathEscape)
	}
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return err
	}
	ft := windows.NsecToFiletime(timestamp.UnixNano())
	if err := windows.SetFileTime(windows.Handle(f.Fd()), &ft, &ft, &ft); err != nil {
		return err
	}
	if err := InspectRegularSingleLinkFile(f); err != nil {
		return err
	}
	live, err = pin.parent.Lstat(pin.leafName)
	if err != nil || !os.SameFile(opened, live) {
		return fmt.Errorf("%w: restored destination changed while setting timestamps", ErrPathEscape)
	}
	return nil
}

func syncManagedWriteParentWindows(pin *managedWritePin) error {
	if pin == nil || pin.parentHandlePin == nil {
		return fmt.Errorf("%w: missing pinned Windows parent", ErrPathEscape)
	}
	// FlushFileBuffers is not supported for the read-open directory handles
	// provided by os.Root on Windows. Keep the pin open and use the existing
	// Windows directory-sync adapter, then re-verify the pinned ancestry.
	return syncDirDurable(filepath.Dir(pin.destinationPath))
}

func renameManagedTextWindows(pin *managedWritePin, tmpLeaf string, tmpStat os.FileInfo, beforeRename func() error) error {
	if pin == nil || pin.parent == nil || pin.parentHandlePin == nil {
		return fmt.Errorf("%w: missing pinned Windows destination parent", ErrPathEscape)
	}
	parent := pin.parentHandlePin

	name, err := windowsRelativeUTF16(tmpLeaf)
	if err != nil {
		return err
	}
	target, err := windowsRelativeUTF16(pin.leafName)
	if err != nil {
		return err
	}
	sourceName := windows.NTUnicodeString{
		Length:        uint16(len(name) * 2),
		MaximumLength: uint16(len(name) * 2),
		Buffer:        &name[0],
	}
	attributes := windows.OBJECT_ATTRIBUTES{
		Length:        uint32(unsafe.Sizeof(windows.OBJECT_ATTRIBUTES{})),
		RootDirectory: windows.Handle(parent.Fd()),
		ObjectName:    &sourceName,
	}
	var status windows.IO_STATUS_BLOCK
	var sourceHandle windows.Handle
	if managedWritePreRenameHook != nil {
		managedWritePreRenameHook(pin.destinationPath, tmpLeaf)
	}
	if beforeRename != nil {
		if err := beforeRename(); err != nil {
			return err
		}
	}
	staged, err := pin.parent.Lstat(tmpLeaf)
	if err != nil || !staged.Mode().IsRegular() || !os.SameFile(tmpStat, staged) {
		return fmt.Errorf("%w: Windows temporary path identity changed before rename", ErrPathEscape)
	}
	ntstatus := windows.NtCreateFile(
		&sourceHandle,
		windows.DELETE|windows.SYNCHRONIZE|windows.FILE_READ_ATTRIBUTES,
		&attributes,
		&status,
		nil,
		windows.FILE_ATTRIBUTE_NORMAL,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE,
		windows.FILE_OPEN,
		windows.FILE_NON_DIRECTORY_FILE|windows.FILE_OPEN_REPARSE_POINT|
			windows.FILE_SYNCHRONOUS_IO_NONALERT,
		0,
		0,
	)
	if ntstatus != nil {
		return fmt.Errorf("managed write: open Windows rename handle: %w", ntstatus)
	}
	source := os.NewFile(uintptr(sourceHandle), tmpLeaf)
	defer func() { _ = source.Close() }()
	sourceInfo, err := source.Stat()
	if err != nil || !sourceInfo.Mode().IsRegular() {
		return fmt.Errorf("%w: Windows temporary handle is invalid before rename", ErrPathEscape)
	}
	if !os.SameFile(sourceInfo, staged) {
		return fmt.Errorf("%w: Windows temporary handle identity changed before rename", ErrPathEscape)
	}
	if err := pin.verifyAncestors(); err != nil {
		return err
	}
	current, err := pin.inspectLeaf()
	if err != nil {
		return err
	}
	if pin.leafStat == nil && current != nil ||
		pin.leafStat != nil && (current == nil || !os.SameFile(pin.leafStat, current)) {
		return fmt.Errorf("%w: destination changed immediately before Windows rename", ErrPathEscape)
	}

	headerBytes := int(unsafe.Offsetof(windowsFileRenameInformation{}.FileName))
	buffer := make([]byte, headerBytes+len(target)*2)
	rename := (*windowsFileRenameInformation)(unsafe.Pointer(&buffer[0]))
	rename.Flags = windows.FILE_RENAME_REPLACE_IF_EXISTS
	rename.RootDirectory = windows.Handle(parent.Fd())
	rename.FileNameLength = uint32(len(target) * 2)
	targetView := unsafe.Slice(
		(*uint16)(unsafe.Pointer(uintptr(unsafe.Pointer(&buffer[0]))+uintptr(headerBytes))),
		len(target),
	)
	copy(targetView, target)
	ntstatus = windows.NtSetInformationFile(
		sourceHandle,
		&status,
		&buffer[0],
		uint32(len(buffer)),
		windows.FileRenameInformation,
	)
	runtime.KeepAlive(parent)
	runtime.KeepAlive(source)
	if ntstatus != nil {
		return fmt.Errorf("managed write: handle-bound Windows rename: %w", ntstatus)
	}
	return nil
}

func isTransientManagedWriteRenameError(err error) bool {
	if isTransientRenameError(err) {
		return true
	}
	var status windows.NTStatus
	if !errors.As(err, &status) {
		return false
	}
	switch uint32(status) {
	case 0xc0000022, // STATUS_ACCESS_DENIED
		0xc0000043, // STATUS_SHARING_VIOLATION
		0xc0000055, // STATUS_LOCK_NOT_GRANTED
		0xc0000056, // STATUS_DELETE_PENDING
		0xc0000121: // STATUS_CANNOT_DELETE
		return true
	default:
		return false
	}
}

func windowsRelativeUTF16(value string) ([]uint16, error) {
	if value == "" {
		return nil, fmt.Errorf("%w: empty Windows rename component", ErrPathEscape)
	}
	encoded := utf16.Encode([]rune(value))
	for _, unit := range encoded {
		if unit == 0 {
			return nil, fmt.Errorf("%w: NUL in Windows rename component", ErrPathEscape)
		}
	}
	return encoded, nil
}
