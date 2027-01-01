//go:build !windows

package book

import (
	"github.com/zerodayz7/cmdr/internal/pdf"
)

func replaceFile(candidate, output string) error {
	return pdf.ReplaceFile(candidate, output)
}
