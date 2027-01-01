//go:build windows

package book

import pdfengine "github.com/zerodayz7/cmdr/internal/pdf"

func replaceFile(candidate, output string) error {
	return pdfengine.ReplaceFile(candidate, output)
}
