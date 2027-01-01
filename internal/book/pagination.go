package book

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
)

var tocPagePlaceholderPattern = regexp.MustCompile(`<span class="toc-page-number" data-target="#([^"]+)"></span>`)
var headingMarkerPattern = regexp.MustCompile(`CMDRHEADING:([A-Fa-f0-9]+)`)
var lookUpPdftotext = exec.LookPath
var pdftotextArguments = func(pdfPath string) []string { return []string{"-layout", pdfPath, "-"} }

func rewriteTOCPageNumbers(ctx context.Context, project *Project, htmlPath, pdfPath string) error {
	htmlData, err := os.ReadFile(htmlPath)
	if err != nil {
		return fmt.Errorf("read HTML for TOC pagination: %w", err)
	}
	if !tocPagePlaceholderPattern.Match(htmlData) {
		return nil
	}
	pages, err := extractHeadingMarkerPages(ctx, pdfPath)
	if err != nil {
		return err
	}
	startAt := project.Manifest.Pagination.StartAt
	if startAt == 0 {
		startAt = 1
	}
	missing := make([]string, 0)
	rewritten := tocPagePlaceholderPattern.ReplaceAllFunc(htmlData, func(match []byte) []byte {
		submatches := tocPagePlaceholderPattern.FindSubmatch(match)
		if len(submatches) != 2 {
			return match
		}
		id := string(submatches[1])
		markerKey := hex.EncodeToString([]byte(id))
		physicalPage, ok := pages[markerKey]
		if !ok {
			missing = append(missing, id)
			return match
		}
		displayedPage := physicalPage + startAt - 1
		return []byte(fmt.Sprintf(`<span class="toc-page-number" data-target="#%s">%d</span>`, id, displayedPage))
	})
	if len(missing) > 0 {
		return fmt.Errorf("could not locate PDF heading markers: %s", strings.Join(missing, ", "))
	}
	if err := os.WriteFile(htmlPath, rewritten, 0o600); err != nil {
		return fmt.Errorf("write paginated TOC HTML: %w", err)
	}
	return nil
}

func extractHeadingMarkerPages(ctx context.Context, pdfPath string) (map[string]int, error) {
	output, err := runPDFText(ctx, pdfPath, "extract PDF text for heading markers")
	if err != nil {
		return nil, err
	}
	pages := make(map[string]int)
	for pageNumber, pageText := range strings.Split(string(output), "\f") {
		for _, match := range headingMarkerPattern.FindAllStringSubmatch(pageText, -1) {
			if len(match) == 2 {
				if _, exists := pages[match[1]]; !exists {
					pages[match[1]] = pageNumber + 1
				}
			}
		}
	}
	if len(pages) == 0 {
		return nil, fmt.Errorf("no heading markers found in PDF")
	}
	return pages, nil
}

func runPDFText(ctx context.Context, pdfPath, operation string) ([]byte, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	pdftotext, err := lookUpPdftotext("pdftotext")
	if err != nil {
		return nil, fmt.Errorf("pdftotext is required to %s: %w", operation, err)
	}
	output, err := exec.CommandContext(ctx, pdftotext, pdftotextArguments(pdfPath)...).Output()
	if err == nil {
		return output, nil
	}
	if contextErr := ctx.Err(); contextErr != nil {
		if errors.Is(contextErr, context.DeadlineExceeded) {
			return nil, fmt.Errorf("%s timed out: %w", operation, contextErr)
		}
		return nil, fmt.Errorf("%s canceled: %w", operation, contextErr)
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return nil, fmt.Errorf("%s: pdftotext exited with code %d: %w", operation, exitErr.ExitCode(), err)
	}
	return nil, fmt.Errorf("%s: run pdftotext: %w", operation, err)
}
