//go:build !windows

package platform

import (
	"io/fs"
	"time"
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

func GetNativeMetadata(_ string, _ fs.FileInfo) NativeMetadata {
	return NativeMetadata{}
}
