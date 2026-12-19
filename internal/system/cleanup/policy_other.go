//go:build !windows

package cleanup

import (
	"context"
	"fmt"
	"os"
)

func checkTargetCondition(context.Context, Target) error {
	return ErrWindowsOnly
}

func captureFileIdentity(path string) (FileIdentity, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return FileIdentity{}, err
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
		return FileIdentity{}, fmt.Errorf("candidate is not a regular file")
	}
	return FileIdentity{Size: info.Size(), ModifiedAt: info.ModTime()}, nil
}

func deleteFileByIdentity(context.Context, string, FileCandidate) error {
	return ErrWindowsOnly
}
