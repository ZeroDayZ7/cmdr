package utils

import (
	"os"
	"path/filepath"
	"strings"
)

func SameFilePath(pathA, pathB string) (bool, error) {
	baseA, err := filepath.Abs(pathA)
	if err != nil {
		return false, err
	}
	baseB, err := filepath.Abs(pathB)
	if err != nil {
		return false, err
	}

	if resolvedA, err := filepath.EvalSymlinks(baseA); err == nil {
		baseA = resolvedA
	} else if !os.IsNotExist(err) {
		return false, err
	}
	if resolvedB, err := filepath.EvalSymlinks(baseB); err == nil {
		baseB = resolvedB
	} else if !os.IsNotExist(err) {
		return false, err
	}

	if strings.EqualFold(filepath.Clean(baseA), filepath.Clean(baseB)) {
		return true, nil
	}

	infoA, errA := os.Stat(baseA)
	if errA != nil && !os.IsNotExist(errA) {
		return false, errA
	}
	infoB, errB := os.Stat(baseB)
	if errB != nil && !os.IsNotExist(errB) {
		return false, errB
	}
	if errA == nil && errB == nil {
		return os.SameFile(infoA, infoB), nil
	}
	return false, nil
}
