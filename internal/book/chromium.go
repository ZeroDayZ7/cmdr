package book

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
	cmdrmath "github.com/zerodayz7/cmdr/internal/math"
	pdfengine "github.com/zerodayz7/cmdr/internal/pdf"
)

type BuildMode string

const (
	BuildModeFull BuildMode = "full"
	BuildModeFast BuildMode = "fast"

	ChromiumInstallHelp = pdfengine.ChromiumInstallHelp
	// This deadline covers three full-document Chromium prints and PDF post-processing.
	chromiumBuildTimeout = pdfengine.BuildTimeout
)

// BuildPDF generates a PDF from the provided HTML file using the specified browser.
// It first searches for the browser executable, then validates and resolves the HTML and output paths.
// If the output PDF already exists, it will return an error unless the force flag is set.
// The function also ensures that the output directory exists.
func BuildPDF(project *Project, htmlPath, outputPath, browser string, force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), chromiumBuildTimeout)
	defer cancel()
	return BuildPDFContext(ctx, project, htmlPath, outputPath, browser, force)
}

// BuildPDFContext is similar to BuildPDF but accepts a context.Context parameter.
// This allows the caller to control the cancellation and timeout of the PDF generation process.
func BuildPDFContext(ctx context.Context, project *Project, htmlPath, outputPath, browser string, force bool) error {
	return BuildPDFModeContext(ctx, project, htmlPath, outputPath, browser, force, BuildModeFull)
}

func BuildPDFModeContext(ctx context.Context, project *Project, htmlPath, outputPath, browser string, force bool, mode BuildMode) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, chromiumBuildTimeout)
		defer cancel()
	}
	if mode != BuildModeFull && mode != BuildModeFast {
		return fmt.Errorf("unsupported build mode %q", mode)
	}
	configured := ""
	if strings.TrimSpace(browser) == "" {
		var err error
		configured, err = configuredBrowser()
		if err != nil && !errors.Is(err, globalconfig.ErrKeyNotFound) {
			return fmt.Errorf("load global browser configuration: %w", err)
		}
		if errors.Is(err, globalconfig.ErrKeyNotFound) {
			configured = ""
		}
	}
	return BuildPDFWithBrowserModeContext(ctx, project, htmlPath, outputPath, browser, configured, force, mode)
}

func configuredBrowser() (string, error) {
	return globalconfig.Get("book.browser")
}

// BuildPDFWithBrowser generates a PDF using the specified browser, either explicitly provided or configured globally.
// It validates the project, HTML, and output paths, ensuring they are within the project directory and exist on the filesystem.
// A temporary candidate PDF file is created and validated before being atomically renamed to the final output path.
func BuildPDFWithBrowser(project *Project, htmlPath, outputPath, explicitBrowser, configuredBrowser string, force bool) error {
	ctx, cancel := context.WithTimeout(context.Background(), chromiumBuildTimeout)
	defer cancel()
	return BuildPDFWithBrowserContext(ctx, project, htmlPath, outputPath, explicitBrowser, configuredBrowser, force)
}

// BuildPDFWithBrowserContext is similar to BuildPDFWithBrowser but accepts a context.Context parameter.
// This allows the caller to control the cancellation and timeout of the PDF generation process.
func BuildPDFWithBrowserContext(ctx context.Context, project *Project, htmlPath, outputPath, explicitBrowser, configuredBrowser string, force bool) error {
	return BuildPDFWithBrowserModeContext(ctx, project, htmlPath, outputPath, explicitBrowser, configuredBrowser, force, BuildModeFull)
}

func BuildPDFWithBrowserModeContext(ctx context.Context, project *Project, htmlPath, outputPath, explicitBrowser, configuredBrowser string, force bool, mode BuildMode) error {
	if ctx == nil {
		ctx = context.Background()
	}
	executable, err := pdfengine.FindBrowserWithConfig(explicitBrowser, configuredBrowser)
	if err != nil {
		return err
	}
	if !filepath.IsAbs(htmlPath) {
		htmlPath, err = filepath.Abs(htmlPath)
		if err != nil {
			return fmt.Errorf("resolve preview HTML path: %w", err)
		}
	}
	if project != nil {
		relHTML, err := filepath.Rel(project.Root, htmlPath)
		if err != nil || relHTML == ".." || strings.HasPrefix(relHTML, ".."+string(filepath.Separator)) {
			return fmt.Errorf("HTML preview is outside the book directory: %s", htmlPath)
		}
		if _, err := ValidateProjectPath(project.Root, filepath.ToSlash(relHTML)); err != nil {
			return fmt.Errorf("invalid preview HTML path: %w", err)
		}
	}
	htmlInfo, err := os.Stat(htmlPath)
	if err != nil {
		return fmt.Errorf("access preview HTML: %w", err)
	}
	if !htmlInfo.Mode().IsRegular() {
		return fmt.Errorf("preview HTML is not a regular file: %s", htmlPath)
	}
	resolvedHTML, err := filepath.EvalSymlinks(htmlPath)
	if err != nil {
		return fmt.Errorf("resolve preview HTML symlinks: %w", err)
	}
	htmlPath = resolvedHTML

	if !filepath.IsAbs(outputPath) {
		outputPath, err = filepath.Abs(outputPath)
		if err != nil {
			return fmt.Errorf("resolve PDF output path: %w", err)
		}
	}
	if project != nil {
		relOutput, err := filepath.Rel(project.Root, outputPath)
		if err != nil || relOutput == ".." || strings.HasPrefix(relOutput, ".."+string(filepath.Separator)) {
			return fmt.Errorf("PDF output is outside the book directory: %s", outputPath)
		}
		validatedOutput, err := ValidateProjectPath(project.Root, filepath.ToSlash(relOutput))
		if err != nil {
			return fmt.Errorf("invalid PDF output path: %w", err)
		}
		outputPath = validatedOutput
	}
	if _, err := os.Lstat(outputPath); err == nil {
		if !force {
			return fmt.Errorf("output PDF already exists: %s (use --force to replace it)", outputPath)
		}
		outputInfo, err := os.Stat(outputPath)
		if err != nil {
			return fmt.Errorf("check existing PDF output: %w", err)
		}
		if !outputInfo.Mode().IsRegular() {
			return fmt.Errorf("existing PDF output is not a regular file: %s", outputPath)
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check PDF output path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create PDF output directory: %w", err)
	}
	outputPath, err = filepath.Abs(outputPath)
	if err != nil {
		return fmt.Errorf("resolve PDF output path: %w", err)
	}

	candidate, err := os.CreateTemp(filepath.Dir(outputPath), ".cmdr-candidate-*.pdf")
	if err != nil {
		return fmt.Errorf("create candidate PDF: %w", err)
	}
	candidatePath := candidate.Name()
	if err := candidate.Close(); err != nil {
		_ = os.Remove(candidatePath)
		return fmt.Errorf("close candidate PDF: %w", err)
	}
	if err := os.Remove(candidatePath); err != nil {
		return fmt.Errorf("prepare candidate PDF path: %w", err)
	}
	defer func() { _ = os.Remove(candidatePath) }()

	diagnostics, err := runChromiumHTML(ctx, executable, htmlPath, candidatePath)
	reportMathDiagnostics(diagnostics)
	if err != nil {
		return err
	}
	if err := validatePDF(candidatePath); err != nil {
		return fmt.Errorf("chromium produced an invalid PDF on pass 1: %w", err)
	}
	if mode == BuildModeFast {
		if project != nil && boolValue(project.Manifest.Pagination.Enabled, true) {
			overlaid, err := os.CreateTemp(filepath.Dir(outputPath), ".cmdr-fast-overlay-*.pdf")
			if err != nil {
				return fmt.Errorf("create fast page-number overlay PDF: %w", err)
			}
			overlaidPath := overlaid.Name()
			if err := overlaid.Close(); err != nil {
				_ = os.Remove(overlaidPath)
				return fmt.Errorf("close fast page-number overlay PDF: %w", err)
			}
			if err := os.Remove(overlaidPath); err != nil {
				return fmt.Errorf("prepare fast page-number overlay path: %w", err)
			}
			defer func() { _ = os.Remove(overlaidPath) }()
			if err := applySimplePageNumberOverlay(project, candidatePath, overlaidPath); err != nil {
				return fmt.Errorf("apply fast page numbers: %w", err)
			}
			if err := validatePDF(overlaidPath); err != nil {
				return fmt.Errorf("invalid fast page-number PDF: %w", err)
			}
			if err := replaceFile(overlaidPath, outputPath); err != nil {
				return fmt.Errorf("atomically install fast PDF: %w", err)
			}
			return nil
		}
		if err := replaceFile(candidatePath, outputPath); err != nil {
			return fmt.Errorf("atomically install PDF: %w", err)
		}
		return nil
	}
	firstPageCount, err := countPDFPages(candidatePath)
	if err != nil {
		return fmt.Errorf("count PDF pages on pass 1: %w", err)
	}
	if project != nil && !boolValue(project.Manifest.Pagination.Enabled, true) {
		if err := replaceFile(candidatePath, outputPath); err != nil {
			return fmt.Errorf("atomically install PDF without page numbers: %w", err)
		}
		return nil
	}
	if project != nil && boolValue(project.Manifest.TOC.Enabled, true) && boolValue(project.Manifest.TOC.PageNumbers, true) {
		if err := rewriteTOCPageNumbers(ctx, project, htmlPath, candidatePath); err != nil {
			return fmt.Errorf("pagination TOC pass: %w", err)
		}
	}
	if err := os.Remove(candidatePath); err != nil {
		return fmt.Errorf("prepare final pagination pass: %w", err)
	}
	if _, err := runChromiumHTML(ctx, executable, htmlPath, candidatePath); err != nil {
		return fmt.Errorf("final pagination pass: %w", err)
	}
	if err := validatePDF(candidatePath); err != nil {
		return fmt.Errorf("chromium produced an invalid PDF on final pass: %w", err)
	}
	secondPageCount, err := countPDFPages(candidatePath)
	if err != nil {
		return fmt.Errorf("count PDF pages on final pass: %w", err)
	}
	if err := os.Remove(candidatePath); err != nil {
		return fmt.Errorf("prepare pagination stability pass: %w", err)
	}
	if _, err := runChromiumHTML(ctx, executable, htmlPath, candidatePath); err != nil {
		return fmt.Errorf("pagination stability pass: %w", err)
	}
	if err := validatePDF(candidatePath); err != nil {
		return fmt.Errorf("chromium produced an invalid PDF on stability pass: %w", err)
	}
	thirdPageCount, err := countPDFPages(candidatePath)
	if err != nil {
		return fmt.Errorf("count PDF pages on stability pass: %w", err)
	}
	if firstPageCount != secondPageCount || secondPageCount != thirdPageCount {
		return fmt.Errorf("unstable pagination: discovery/final/stability pass produced %d/%d/%d pages", firstPageCount, secondPageCount, thirdPageCount)
	}
	if project == nil {
		if err := replaceFile(candidatePath, outputPath); err != nil {
			return fmt.Errorf("atomically install PDF: %w", err)
		}
		return nil
	}
	overlaid, err := os.CreateTemp(filepath.Dir(candidatePath), ".cmdr-overlay-*.pdf")
	if err != nil {
		return fmt.Errorf("create page-number overlay PDF: %w", err)
	}
	overlaidPath := overlaid.Name()
	if err := overlaid.Close(); err != nil {
		_ = os.Remove(overlaidPath)
		return fmt.Errorf("close page-number overlay PDF: %w", err)
	}
	if err := os.Remove(overlaidPath); err != nil {
		return fmt.Errorf("prepare page-number overlay path: %w", err)
	}
	defer func() { _ = os.Remove(overlaidPath) }()
	if err := applyPageNumberOverlay(ctx, project, candidatePath, overlaidPath); err != nil {
		return fmt.Errorf("apply visible page numbers: %w", err)
	}
	if err := validatePDF(overlaidPath); err != nil {
		return fmt.Errorf("invalid page-number overlaid PDF: %w", err)
	}
	if err := replaceFile(overlaidPath, outputPath); err != nil {
		return fmt.Errorf("atomically install PDF: %w", err)
	}
	return nil
}

func validatePDF(path string) error {
	return pdfengine.ValidateFile(path)
}

var pdfCountPattern = regexp.MustCompile(`/Count\s+([0-9]+)`)

func countPDFPages(path string) (int, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0, err
	}
	matches := pdfCountPattern.FindAllSubmatch(data, -1)
	if len(matches) == 0 {
		return 0, fmt.Errorf("PDF catalog page count not found")
	}
	count := 0
	for _, match := range matches {
		parsed, err := strconv.Atoi(string(match[1]))
		if err == nil && parsed > count {
			count = parsed
		}
	}
	if count < 1 {
		return 0, fmt.Errorf("PDF page count is invalid")
	}
	return count, nil
}

func runChromium(ctx context.Context, executable string, args []string) error {
	return pdfengine.RunChromium(ctx, executable, args)
}

func runChromiumHTML(ctx context.Context, executable, htmlPath, outputPath string) ([]cmdrmath.Diagnostic, error) {
	return pdfengine.PrintHTMLWithMath(ctx, htmlPath, outputPath, executable)
}

func reportMathDiagnostics(diagnostics []cmdrmath.Diagnostic) {
	for _, diagnostic := range diagnostics {
		fmt.Fprintf(os.Stderr, "warning: KaTeX error at Markdown line %d: %s\n", diagnostic.Line, diagnostic.Message)
	}
}

type BuildPlan struct {
	ChromiumPasses int
	TextAnalysis   bool
	TOCPageNumbers bool
}

func PlanBuild(project *Project, mode BuildMode) BuildPlan {
	if mode == BuildModeFast {
		return BuildPlan{ChromiumPasses: 1, TextAnalysis: false, TOCPageNumbers: false}
	}
	if project == nil {
		return BuildPlan{ChromiumPasses: 1, TextAnalysis: false, TOCPageNumbers: false}
	}
	pageNumbersEnabled := boolValue(project.Manifest.Pagination.Enabled, true)
	if !pageNumbersEnabled {
		return BuildPlan{ChromiumPasses: 1, TextAnalysis: false, TOCPageNumbers: false}
	}
	return BuildPlan{
		ChromiumPasses: 3,
		TextAnalysis:   true,
		TOCPageNumbers: boolValue(project.Manifest.TOC.PageNumbers, true),
	}
}

func ParseBuildMode(value string) (BuildMode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "full":
		return BuildModeFull, nil
	case "fast":
		return BuildModeFast, nil
	default:
		return "", fmt.Errorf("unsupported build mode %q (supported: full, fast)", value)
	}
}
