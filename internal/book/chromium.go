package book

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

const ChromiumInstallHelp = "install Google Chrome, Brave, Microsoft Edge, or Chromium and ensure it is on PATH, set `cmdr config set book.browser <path>`, or pass `--browser <path>`"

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

func BuildPDF(project *Project, htmlPath, outputPath, browser string, force bool) error {
	if strings.TrimSpace(browser) != "" {
		return BuildPDFWithBrowser(project, htmlPath, outputPath, browser, "", force)
	}
	configured, err := configuredBrowser()
	if err != nil && !errors.Is(err, globalconfig.ErrKeyNotFound) {
		return fmt.Errorf("load global browser configuration: %w", err)
	}
	if errors.Is(err, globalconfig.ErrKeyNotFound) {
		configured = ""
	}
	return BuildPDFWithBrowser(project, htmlPath, outputPath, browser, configured, force)
}

func configuredBrowser() (string, error) {
	return globalconfig.Get("book.browser")
}

func BuildPDFWithBrowser(project *Project, htmlPath, outputPath, explicitBrowser, configuredBrowser string, force bool) error {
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
	if !filepath.IsAbs(outputPath) {
		outputPath, err = filepath.Abs(outputPath)
		if err != nil {
			return fmt.Errorf("resolve PDF output path: %w", err)
		}
	}
	if _, err := os.Stat(outputPath); err == nil && !force {
		return fmt.Errorf("output PDF already exists: %s (use --force to replace it)", outputPath)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("check PDF output path: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return fmt.Errorf("create PDF output directory: %w", err)
	}
	outputPath, err = filepath.Abs(outputPath)
	if err != nil {
		return fmt.Errorf("resolve PDF output path: %w", err)
	}
	inputURL := "file://" + filepath.ToSlash(htmlPath)
	if runtime.GOOS == "windows" {
		inputURL = "file:///" + filepath.ToSlash(htmlPath)
	}
	args := []string{"--headless", "--disable-gpu", "--no-first-run", "--no-pdf-header-footer", "--print-to-pdf=" + outputPath, inputURL}
	if runtime.GOOS != "windows" {
		args = append([]string{"--no-sandbox"}, args...)
	}
	command := exec.Command(executable, args...)
	output, err := command.CombinedOutput()
	if err != nil {
		message := strings.TrimSpace(string(output))
		if message != "" {
			return fmt.Errorf("chromium PDF generation failed: %w: %s", err, message)
		}
		return fmt.Errorf("chromium PDF generation failed: %w", err)
	}
	info, err := os.Stat(outputPath)
	if err != nil {
		return fmt.Errorf("chromium completed but PDF was not created at %s: %w", outputPath, err)
	}
	if info.Size() == 0 {
		return fmt.Errorf("chromium created an empty PDF: %s", outputPath)
	}
	return nil
}
