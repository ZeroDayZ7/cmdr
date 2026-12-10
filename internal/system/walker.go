package system

import (
	"io/fs"
	"os"
	"path/filepath"

	"github.com/zerodayz7/cmdr/internal/system/platform"
)

func platformReparse(path string, info fs.FileInfo) (bool, string) {
	return platform.DetectReparsePoint(path, info)
}

func EntryFromInfo(root, path string, info fs.FileInfo) Entry {
	entry := baseEntry(root, path, info)
	if info.Mode()&os.ModeSymlink != 0 {
		entry.Type = EntrySymlink
	} else if info.IsDir() {
		entry.Type = EntryDirectory
	} else if info.Mode().IsRegular() {
		entry.Type = EntryFile
	} else {
		entry.Type = EntryUnknown
	}
	return entry
}

func baseEntry(root, path string, info fs.FileInfo) Entry {
	entry := baseUnknownEntry(root, path)
	modified := info.ModTime()
	if !modified.IsZero() {
		entry.ModifiedAt = &modified
	}
	entry.Mode = info.Mode().String()
	if info.Mode().IsRegular() {
		entry.Size = info.Size()
	}
	return entry
}

func baseUnknownEntry(root, path string) Entry {
	relative, err := filepath.Rel(root, path)
	if err != nil {
		relative = path
	}
	if relative == "" {
		relative = "."
	}
	return Entry{
		Path:         filepath.Clean(path),
		RelativePath: filepath.ToSlash(relative),
		Name:         filepath.Base(path),
		Type:         EntryUnknown,
	}
}

func platformNativeMetadata(path string, info fs.FileInfo) platform.NativeMetadata {
	return platform.GetNativeMetadata(path, info)
}

func applyNativeMetadata(entry Entry, metadata platform.NativeMetadata) Entry {
	entry.CreatedAt = metadata.CreatedAt
	if metadata.Attributes != nil {
		entry.Attributes = &FileAttributes{
			Hidden:    boolPointer(metadata.Attributes.Hidden),
			System:    boolPointer(metadata.Attributes.System),
			ReadOnly:  boolPointer(metadata.Attributes.ReadOnly),
			Archive:   boolPointer(metadata.Attributes.Archive),
			Temporary: boolPointer(metadata.Attributes.Temporary),
		}
	}
	return entry
}

func boolPointer(value bool) *bool {
	return &value
}
