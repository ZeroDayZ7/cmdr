package book

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

func TestBuildReadsGlobalBrowserSetting(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CHROME_BIN", "")
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "AppData", "Roaming"))
	configuredPath := filepath.Join(t.TempDir(), "configured-browser")
	if _, err := globalconfig.Set("book.browser", configuredPath); err != nil {
		t.Fatal(err)
	}
	got, err := configuredBrowser()
	if err != nil {
		t.Fatal(err)
	}
	if got != configuredPath {
		t.Fatalf("global browser setting=%q, want %q", got, configuredPath)
	}
	if _, err := os.Stat(filepath.Join(home, ".cmdr", "book-config.yaml")); err != nil {
		t.Fatalf("Book config was not written under .cmdr: %v", err)
	}
	if _, err := os.Stat(filepath.Join(os.Getenv("APPDATA"), "cmdr", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("unexpected legacy config was created under APPDATA: %v", err)
	}
}

func TestBuildPDFUsesGlobalBrowserWithoutFlag(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CHROME_BIN", "")
	t.Setenv("APPDATA", filepath.Join(t.TempDir(), "AppData", "Roaming"))
	browser, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := globalconfig.Set("book.browser", browser); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "input.html")
	if err := os.WriteFile(htmlPath, []byte("<html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = BuildPDF(nil, htmlPath, filepath.Join(t.TempDir(), "out.pdf"), "", false)
	if err == nil || !strings.Contains(err.Error(), "chromium PDF generation failed") {
		t.Fatalf("BuildPDF did not use the global browser with an empty flag: %v", err)
	}
}

func TestBuildPDFExplicitBrowserBypassesBookConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("CHROME_BIN", "")
	if err := os.MkdirAll(filepath.Join(home, ".cmdr"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".cmdr", globalconfig.BookFileName), []byte("invalid: [yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	explicitBrowser, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(t.TempDir(), "input.html")
	if err := os.WriteFile(htmlPath, []byte("<html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	err = BuildPDF(nil, htmlPath, filepath.Join(t.TempDir(), "out.pdf"), explicitBrowser, false)
	if err == nil || !strings.Contains(err.Error(), "chromium PDF generation failed") {
		t.Fatalf("explicit browser did not take precedence over invalid Book config: %v", err)
	}
}
