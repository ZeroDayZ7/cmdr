package crypto

import "testing"

func TestZipResourceConstantsArePositive(t *testing.T) {
	if maxZipEntries <= 0 || maxZipFileBytes <= 0 || maxZipTotalBytes <= 0 {
		t.Fatal("ZIP limits must be positive")
	}
}
