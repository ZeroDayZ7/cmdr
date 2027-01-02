package pdf

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

const (
	ChromiumInstallHelp = "install Google Chrome, Brave, Microsoft Edge, or Chromium and ensure it is on PATH, configure a browser path for the calling command, or pass `--browser <path>`"
	BuildTimeout        = 4 * time.Minute
)

func FindBrowser(explicit string) (string, error) {
	return FindBrowserWithConfig(explicit, "")
}

func FindBrowserWithConfig(explicit, configured string) (string, error) {
	return findBrowser(explicit, configured, os.Getenv("CHROME_BIN"), os.Getenv("PATH"), runtime.GOOS, os.LookupEnv)
}

func findBrowser(explicit, configured, chromeBin, pathValue, goos string, getenv func(string) (string, bool)) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return validateOverride(explicit, "--browser", "pass a valid executable path", goos, pathValue)
	}
	if strings.TrimSpace(configured) != "" {
		return validateOverride(configured, "configured browser", "set a valid browser path for the calling command", goos, pathValue)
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
		if ext := strings.ToLower(filepath.Ext(path)); ext != ".exe" && ext != ".com" {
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

func LocalFileURL(path string) (string, error) {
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

func RunChromium(ctx context.Context, executable string, args []string) error {
	command := exec.CommandContext(ctx, executable, args...)
	prepareChromiumProcess(command)
	command.WaitDelay = 5 * time.Second
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if ctx.Err() == context.DeadlineExceeded {
			return fmt.Errorf("chromium PDF generation timed out after %s", BuildTimeout)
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

func ValidateFile(path string) error {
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

func PrintHTML(ctx context.Context, htmlPath, outputCandidate, explicitBrowser, configuredBrowser string) error {
	diagnostics, err := PrintHTMLWithMath(ctx, htmlPath, outputCandidate, explicitBrowser)
	for _, diagnostic := range diagnostics {
		fmt.Fprintf(os.Stderr, "warning: KaTeX error at Markdown line %d: %s\n", diagnostic.Line, diagnostic.Message)
	}
	return err
}

func printHTMLCLI(ctx context.Context, htmlPath, outputCandidate, explicitBrowser, configuredBrowser string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	executable, err := FindBrowserWithConfig(explicitBrowser, configuredBrowser)
	if err != nil {
		return err
	}
	inputURL, err := LocalFileURL(htmlPath)
	if err != nil {
		return fmt.Errorf("construct preview HTML URL: %w", err)
	}
	args := []string{"--headless", "--disable-gpu", "--no-first-run", "--no-pdf-header-footer", "--print-to-pdf=" + outputCandidate, inputURL}
	if err := RunChromium(ctx, executable, args); err != nil {
		return err
	}
	if err := ValidateFile(outputCandidate); err != nil {
		return err
	}
	return nil
}

func BuildHTMLContext(ctx context.Context, htmlPath, outputPath, explicitBrowser, configuredBrowser string, force bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, BuildTimeout)
		defer cancel()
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
	info, err := os.Stat(htmlPath)
	if err != nil {
		return fmt.Errorf("access preview HTML: %w", err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("preview HTML is not a regular file: %s", htmlPath)
	}
	htmlPath, err = filepath.EvalSymlinks(htmlPath)
	if err != nil {
		return fmt.Errorf("resolve preview HTML symlinks: %w", err)
	}
	if !filepath.IsAbs(outputPath) {
		outputPath, err = filepath.Abs(outputPath)
		if err != nil {
			return fmt.Errorf("resolve PDF output path: %w", err)
		}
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
	if err := PrintHTML(ctx, htmlPath, candidatePath, executable, ""); err != nil {
		return err
	}
	if err := ReplaceFile(candidatePath, outputPath); err != nil {
		return fmt.Errorf("atomically install PDF: %w", err)
	}
	return nil
}
