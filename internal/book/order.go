package book

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// sortMarkdownNames orders numbered filenames by their numeric components (1.2 before 1.10).
// Explicit `files` lists in book.yaml are the escape hatch for non-numbered naming schemes.
func sortMarkdownNames(names []string) error {
	for _, name := range names {
		base := filepath.Base(name)
		stem := strings.TrimSuffix(base, filepath.Ext(base))
		if stem == "" || !isASCIIDigit(stem[0]) {
			return fmt.Errorf("cannot determine order for %q: prefix the filename with numeric components or list it explicitly under chapter.files", name)
		}
	}
	sort.SliceStable(names, func(i, j int) bool {
		return naturalLess(strings.ToLower(filepath.ToSlash(names[i])), strings.ToLower(filepath.ToSlash(names[j])))
	})
	return nil
}

func naturalLess(a, b string) bool {
	for i, j := 0, 0; i < len(a) && j < len(b); {
		if isASCIIDigit(a[i]) && isASCIIDigit(b[j]) {
			iEnd, jEnd := i, j
			for iEnd < len(a) && isASCIIDigit(a[iEnd]) {
				iEnd++
			}
			for jEnd < len(b) && isASCIIDigit(b[jEnd]) {
				jEnd++
			}
			aNum, bNum := strings.TrimLeft(a[i:iEnd], "0"), strings.TrimLeft(b[j:jEnd], "0")
			if len(aNum) != len(bNum) {
				return len(aNum) < len(bNum)
			}
			if aNum != bNum {
				return aNum < bNum
			}
			i, j = iEnd, jEnd
			continue
		}
		if a[i] != b[j] {
			return a[i] < b[j]
		}
		i++
		j++
	}
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

func isASCIIDigit(value byte) bool { return value >= '0' && value <= '9' }
