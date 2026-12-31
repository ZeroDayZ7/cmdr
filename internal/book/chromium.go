package book

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const ChromiumInstallHelp = "install Google Chrome or Chromium and ensure it is on PATH, or pass --browser <path> (Windows: install Google Chrome/Edge; Debian/Ubuntu: sudo apt install chromium; Fedora: sudo dnf install chromium)"

func FindBrowser(explicit string) (string, error) {
	if explicit != "" {
		path, err := exec.LookPath(explicit)
		if err == nil {
			return path, nil
		}
		if info, statErr := os.Stat(explicit); statErr == nil && !info.IsDir() {
			return explicit, nil
		}
		return "", fmt.Errorf("browser executable not found at %q; %s", explicit, ChromiumInstallHelp)
	}
	if envPath := os.Getenv("CHROME_BIN"); envPath != "" {
		if path, err := exec.LookPath(envPath); err == nil {
			return path, nil
		}
		if info, err := os.Stat(envPath); err == nil && !info.IsDir() {
			return envPath, nil
		}
	}
	candidates := []string{"chrome", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "msedge"}
	if runtime.GOOS == "windows" {
		candidates = []string{"chrome.exe", "msedge.exe", "chromium.exe"}
		for _, base := range []string{os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)"), os.Getenv("LOCALAPPDATA")} {
			if base == "" {
				continue
			}
			candidates = append(candidates,
				filepath.Join(base, "Google", "Chrome", "Application", "chrome.exe"),
				filepath.Join(base, "Microsoft", "Edge", "Application", "msedge.exe"),
			)
		}
	} else if runtime.GOOS == "linux" {
		candidates = append(candidates, "/usr/bin/chromium", "/usr/bin/chromium-browser", "/usr/bin/google-chrome", "/snap/bin/chromium")
	}
	for _, candidate := range candidates {
		if path, err := exec.LookPath(candidate); err == nil {
			return path, nil
		}
		if filepath.IsAbs(candidate) {
			if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
				return candidate, nil
			}
		}
	}
	return "", errors.New("google Chrome or Chromium was not found; " + ChromiumInstallHelp)
}

func BuildPDF(project *Project, htmlPath, outputPath, browser string, force bool) error {
	executable, err := FindBrowser(browser)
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
