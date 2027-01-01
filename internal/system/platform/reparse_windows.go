//go:build windows

package platform

import (
	"io/fs"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

type reparseDataHeader struct {
	ReparseTag uint32
	DataLength uint16
	Reserved   uint16
}

func DetectReparsePoint(path string, info fs.FileInfo) (bool, string) {
	if info.Mode()&os.ModeSymlink != 0 {
		return true, "symlink"
	}

	ptr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return true, "unknown_reparse_point"
	}
	attributes, err := windows.GetFileAttributes(ptr)
	if err != nil {
		// Attribute lookup failure is unsafe to ignore: report an unknown reparse
		// point and let the caller skip traversal rather than following it.
		return true, "unknown_reparse_point"
	}
	if attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT == 0 {
		return false, ""
	}

	handle, err := windows.CreateFile(ptr, windows.GENERIC_READ, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE, nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return true, "unknown_reparse_point"
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	buffer := make([]byte, windows.MAXIMUM_REPARSE_DATA_BUFFER_SIZE)
	var bytesReturned uint32
	if err := windows.DeviceIoControl(handle, windows.FSCTL_GET_REPARSE_POINT, nil, 0, &buffer[0], uint32(len(buffer)), &bytesReturned, nil); err != nil {
		return true, "unknown_reparse_point"
	}
	if bytesReturned < uint32(unsafe.Sizeof(reparseDataHeader{})) {
		return true, "unknown_reparse_point"
	}
	header := (*reparseDataHeader)(unsafe.Pointer(&buffer[0]))

	switch header.ReparseTag {
	case windows.IO_REPARSE_TAG_SYMLINK:
		return true, "symlink"
	case windows.IO_REPARSE_TAG_MOUNT_POINT:
		return true, "directory_junction"
	default:
		return true, "unknown_reparse_point"
	}
}
