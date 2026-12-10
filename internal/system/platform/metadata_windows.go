//go:build windows

package platform

import (
	"io/fs"
	"os"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

type NativeMetadata struct {
	CreatedAt  *time.Time
	Attributes *NativeFileAttributes
}

type NativeFileAttributes struct {
	Hidden    bool
	System    bool
	ReadOnly  bool
	Archive   bool
	Temporary bool
}

func GetNativeMetadata(path string, info fs.FileInfo) NativeMetadata {
	if info.Mode()&os.ModeSymlink != 0 {
		return NativeMetadata{}
	}

	pathPtr, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return NativeMetadata{}
	}

	var data windows.Win32FileAttributeData
	if err := windows.GetFileAttributesEx(pathPtr, windows.GetFileExInfoStandard, (*byte)(unsafe.Pointer(&data))); err != nil {
		return NativeMetadata{}
	}

	metadata := NativeMetadata{Attributes: &NativeFileAttributes{
		Hidden:    data.FileAttributes&windows.FILE_ATTRIBUTE_HIDDEN != 0,
		System:    data.FileAttributes&windows.FILE_ATTRIBUTE_SYSTEM != 0,
		ReadOnly:  data.FileAttributes&windows.FILE_ATTRIBUTE_READONLY != 0,
		Archive:   data.FileAttributes&windows.FILE_ATTRIBUTE_ARCHIVE != 0,
		Temporary: data.FileAttributes&windows.FILE_ATTRIBUTE_TEMPORARY != 0,
	}}

	if nsec := data.CreationTime.Nanoseconds(); nsec > 0 {
		created := time.Unix(0, nsec).UTC()
		metadata.CreatedAt = &created
	}
	return metadata
}
