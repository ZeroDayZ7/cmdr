package book

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

type BuildMode string

const (
	BuildModeFull BuildMode = "full"
	BuildModeFast BuildMode = "fast"

	ChromiumInstallHelp = "install Google Chrome, Brave, Microsoft Edge, or Chromium and ensure it is on PATH, set `cmdr config set book.browser <path>`, or pass `--browser <path>`"
	// This deadline covers three full-document Chromium prints and PDF post-processing.
	chromiumBuildTimeout = 4 * time.Minute
)

// FindBrowser searches for a browser executable in the following order:
// 1. The explicit path provided by the user.
// 2. The browser path configured in cmdr.
// 3. The CHROME_BIN environment variable.
// 4. The system PATH, searched for common browser executable names and locations.
func FindBrowser(explicit string) (string, error) {
	return FindBrowserWithConfig(explicit, "")
}

// FindBrowserWithConfig applies CLI, global setting, environment, then browser-family discovery precedence.
func FindBrowserWithConfig(explicit, configured string) (string, error) {
	return findBrowser(explicit, configured, os.Getenv("CHROME_BIN"), os.Getenv("PATH"), runtime.GOOS, os.LookupEnv)
}

func findBrowser(explicit, configured, chromeBin, pathValue, goos string, getenv func(string) (string, bool)) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return validateOverride(explicit, "--browser", "pass a valid executable path", goos, pathValue)
	}
	if strings.TrimSpace(configured) != "" {
		return validateOverride(configured, "book.browser", "run `cmdr config set book.browser <path>`", goos, pathValue)
	}
	if strings.TrimSpace(chromeBin) != "" {
		return validateOverride(chromeBin, "CHROME_BIN", "set CHROME_BIN to a valid executable path or unset it", goos, pathValue)
	}
	for _, family := range browserFamilies(goos, getenv) {
		for _, name := range family.names {
			if path, err := lookPath(name, pathValue, goos); err == nil {
				if path, err = validateExecutable(path, goos); err == nil {
					return path, nil
				}
			}
		}
		for _, path := range family.paths {
			if path, err := validateExecutable(path, goos); err == nil {
				return path, nil
			}
		}
	}
	return "", errors.New("no supported browser was found; " + ChromiumInstallHelp)
}

type browserFamily struct {
	names []string
	paths []string
}

func browserFamilies(goos string, getenv func(string) (string, bool)) []browserFamily {
	var chromeNames, braveNames, edgeNames, chromiumNames []string
	switch goos {
	case "windows":
		chromeNames = []string{"chrome.exe"}
		braveNames = []string{"brave.exe"}
		edgeNames = []string{"msedge.exe"}
		chromiumNames = []string{"chromium.exe"}
	case "darwin":
		chromeNames = []string{"Google Chrome", "google-chrome"}
		braveNames = []string{"Brave Browser", "brave-browser"}
		edgeNames = []string{"Microsoft Edge", "microsoft-edge"}
		chromiumNames = []string{"Chromium", "chromium"}
	default:
		chromeNames = []string{"google-chrome", "google-chrome-stable", "chrome"}
		braveNames = []string{"brave-browser", "brave-browser-stable", "brave"}
		edgeNames = []string{"microsoft-edge", "microsoft-edge-stable", "msedge"}
		chromiumNames = []string{"chromium", "chromium-browser"}
	}
	families := []browserFamily{{names: chromeNames}, {names: braveNames}, {names: edgeNames}, {names: chromiumNames}}
	switch goos {
	case "windows":
		for _, variable := range []string{"ProgramFiles", "ProgramFiles(x86)", "LOCALAPPDATA", "APPDATA"} {
			root, ok := getenv(variable)
			if !ok || root == "" {
				continue
			}
			families[0].paths = append(families[0].paths, filepath.Join(root, "Google", "Chrome", "Application", "chrome.exe"))
			families[1].paths = append(families[1].paths, filepath.Join(root, "BraveSoftware", "Brave-Browser", "Application", "brave.exe"))
			families[2].paths = append(families[2].paths, filepath.Join(root, "Microsoft", "Edge", "Application", "msedge.exe"))
			families[3].paths = append(families[3].paths, filepath.Join(root, "Chromium", "Application", "chrome.exe"))
		}
	case "darwin":
		home, _ := getenv("HOME")
		for _, base := range []string{"/Applications", filepath.Join(home, "Applications")} {
			if home == "" && base != "/Applications" {
				continue
			}
			families[0].paths = append(families[0].paths, filepath.Join(base, "Google Chrome.app", "Contents", "MacOS", "Google Chrome"))
			families[1].paths = append(families[1].paths, filepath.Join(base, "Brave Browser.app", "Contents", "MacOS", "Brave Browser"))
			families[2].paths = append(families[2].paths, filepath.Join(base, "Microsoft Edge.app", "Contents", "MacOS", "Microsoft Edge"))
			families[3].paths = append(families[3].paths, filepath.Join(base, "Chromium.app", "Contents", "MacOS", "Chromium"))
		}
	case "linux":
		for _, dir := range []string{"/usr/bin", "/usr/local/bin", "/snap/bin", "/var/lib/flatpak/exports/bin"} {
			families[0].paths = append(families[0].paths, filepath.Join(dir, "google-chrome"), filepath.Join(dir, "google-chrome-stable"))
			families[1].paths = append(families[1].paths, filepath.Join(dir, "brave-browser"), filepath.Join(dir, "brave-browser-stable"))
			families[2].paths = append(families[2].paths, filepath.Join(dir, "microsoft-edge"), filepath.Join(dir, "microsoft-edge-stable"))
			families[3].paths = append(families[3].paths, filepath.Join(dir, "chromium"), filepath.Join(dir, "chromium-browser"))
		}
	}
	return families
}

func validateOverride(value, source, fix, goos, pathValue string) (string, error) {
	path, err := resolveExecutable(strings.TrimSpace(value), goos, pathValue)
	if err != nil {
		return "", fmt.Errorf("invalid browser from %s (%q): %w; %s", source, value, err, fix)
	}
	return path, nil
}

func resolveExecutable(value, goos, pathValue string) (string, error) {
	if value == "" {
		return "", errors.New("path is empty")
	}
	if !filepath.IsAbs(value) && !strings.ContainsAny(value, `/\\`) {
		if resolved, err := lookPath(value, pathValue, goos); err == nil {
			return validateExecutable(resolved, goos)
		}
	}
	return validateExecutable(value, goos)
}

func validateExecutable(path, goos string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", errors.New("path is not a regular file")
	}
	if goos == "windows" {
		switch strings.ToLower(filepath.Ext(path)) {
		case ".exe", ".com":
		default:
			return "", errors.New("file does not have a Windows executable extension")
		}
	} else if info.Mode().Perm()&0o111 == 0 {
		return "", errors.New("file is not executable")
	}
	return path, nil
}

func lookPath(name, pathValue, goos string) (string, error) {
	for _, directory := range filepath.SplitList(pathValue) {
		if directory == "" {
			directory = "."
		}
		candidate := filepath.Join(directory, name)
		if info, err := os.Stat(candidate); err == nil && info.Mode().IsRegular() {
			if goos == "windows" || info.Mode().Perm()&0o111 != 0 {
				return candidate, nil
			}
		}
	}
	return "", fmt.Errorf("%s was not found on PATH", name)
}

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
	if strings.TrimSpace(browser) != "" {
		return BuildPDFWithBrowserModeContext(ctx, project, htmlPath, outputPath, browser, "", force, mode)
	}
	configured, err := configuredBrowser()
	if err != nil && !errors.Is(err, globalconfig.ErrKeyNotFound) {
		return fmt.Errorf("load global browser configuration: %w", err)
	}
	if errors.Is(err, globalconfig.ErrKeyNotFound) {
		configured = ""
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
	executable, err := FindBrowserWithConfig(explicitBrowser, configuredBrowser)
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

	inputURL, err := localFileURL(htmlPath)
	if err != nil {
		return fmt.Errorf("construct preview HTML URL: %w", err)
	}
	args := []string{"--headless", "--disable-gpu", "--no-first-run", "--no-pdf-header-footer", "--print-to-pdf=" + candidatePath, inputURL}
	if err := runChromium(ctx, executable, args); err != nil {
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
		if err := rewriteTOCPageNumbers(project, htmlPath, candidatePath); err != nil {
			return fmt.Errorf("pagination TOC pass: %w", err)
		}
	}
	if err := os.Remove(candidatePath); err != nil {
		return fmt.Errorf("prepare final pagination pass: %w", err)
	}
	if err := runChromium(ctx, executable, args); err != nil {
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
	if err := runChromium(ctx, executable, args); err != nil {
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
	if err := applyPageNumberOverlay(project, candidatePath, overlaidPath); err != nil {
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

func localFileURL(path string) (string, error) {
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	slash := filepath.ToSlash(resolved)
	if runtime.GOOS == "windows" && len(slash) >= 2 && slash[1] == ':' {
		slash = "/" + slash
	}
	parsed := url.URL{Scheme: "file", Path: slash}
	return parsed.String(), nil
}

func validatePDF(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("PDF was not created at %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("PDF is not a regular file: %s", path)
	}
	if info.Size() < 5 {
		return fmt.Errorf("PDF is too small: %d bytes", info.Size())
	}
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	header := make([]byte, 5)
	if _, err := file.Read(header); err != nil {
		return fmt.Errorf("read PDF header: %w", err)
	}
	if string(header) != "%PDF-" {
		return fmt.Errorf("missing %%PDF- header")
	}
	footerSize := int64(1024)
	if info.Size() < footerSize {
		footerSize = info.Size()
	}
	footer := make([]byte, footerSize)
	if _, err := file.ReadAt(footer, info.Size()-footerSize); err != nil {
		return fmt.Errorf("read PDF footer: %w", err)
	}
	if !strings.Contains(string(footer), "%%EOF") {
		return fmt.Errorf("missing PDF EOF marker")
	}
	return nil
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
	command := exec.CommandContext(ctx, executable, args...)
	prepareChromiumProcess(command)
	command.WaitDelay = 5 * time.Second
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("chromium PDF generation timed out after %s", chromiumBuildTimeout)
		}
		if ctx.Err() == context.Canceled {
			return errors.New("chromium PDF generation canceled")
		}
		if message != "" {
			return fmt.Errorf("chromium PDF generation failed: %w: %s", err, message)
		}
		return fmt.Errorf("chromium PDF generation failed: %w", err)
	}
	return nil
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
