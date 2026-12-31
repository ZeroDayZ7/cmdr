package book

import (
	"os"
	"path/filepath"
	"runtime"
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
	configuredPath := writeBrowser(t, t.TempDir(), "configured-browser", runtime.GOOS)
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

func TestFindBrowserOverridePrecedence(t *testing.T) {
	const testOS = "windows"
	dir := t.TempDir()
	explicit := writeBrowser(t, dir, "explicit", testOS)
	configured := writeBrowser(t, dir, "configured", testOS)
	env := writeBrowser(t, dir, "environment", testOS)
	pathChrome := filepath.Join(dir, browserNamesForTest(testOS)[0])
	writeBrowserAt(t, pathChrome)

	lookupEnv := func(name string) (string, bool) { return "", false }
	tests := []struct {
		name, explicit, configured, chromeBin, want string
	}{
		{"explicit beats all", explicit, configured, env, explicit},
		{"config beats environment", "", configured, env, configured},
		{"environment beats discovery", "", "", env, env},
		{"discovery fallback", "", "", "", pathChrome},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got, err := findBrowser(test.explicit, test.configured, test.chromeBin, dir, testOS, lookupEnv)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("browser=%q, want %q", got, test.want)
			}
		})
	}
}

func TestFindBrowserRejectsInvalidConfiguredBrowser(t *testing.T) {
	const testOS = "windows"
	missing := filepath.Join(t.TempDir(), "missing-browser")
	_, err := findBrowser("", missing, "", "", testOS, func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "book.browser") || !strings.Contains(err.Error(), "cmdr config set book.browser") {
		t.Fatalf("expected actionable global config error, got %v", err)
	}

	nonExecutable := filepath.Join(t.TempDir(), "not-a-browser.txt")
	if err := os.WriteFile(nonExecutable, []byte("not executable"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err = findBrowser("", nonExecutable, "", "", testOS, func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "executable extension") {
		t.Fatalf("expected non-executable path error, got %v", err)
	}
}

func TestFindBrowserDiscoveryOrder(t *testing.T) {
	const testOS = "windows"
	for _, test := range []struct {
		name  string
		names []string
		want  int
	}{
		{"Chrome before Brave", []string{"chrome", "brave", "edge", "chromium"}, 0},
		{"Brave before Edge", []string{"brave", "edge", "chromium"}, 0},
		{"Edge before Chromium", []string{"edge", "chromium"}, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			dir := t.TempDir()
			var names []string
			for _, family := range test.names {
				name := familyExecutable(testOS, family)
				names = append(names, name)
				writeBrowserAt(t, filepath.Join(dir, name))
			}
			got, err := findBrowser("", "", "", dir, testOS, func(string) (string, bool) { return "", false })
			if err != nil {
				t.Fatal(err)
			}
			want := filepath.Join(dir, names[test.want])
			if got != want {
				t.Fatalf("detected browser=%q, want %q", got, want)
			}
		})
	}
}

func TestFindBrowserInvalidExplicitDoesNotFallBack(t *testing.T) {
	const testOS = "windows"
	missing := filepath.Join(t.TempDir(), "missing-browser.exe")
	_, err := findBrowser(missing, "", "", "", testOS, func(string) (string, bool) { return "", false })
	if err == nil || !strings.Contains(err.Error(), "--browser") {
		t.Fatalf("expected explicit browser error, got %v", err)
	}
}

func browserNamesForTest(goos string) []string {
	switch goos {
	case "windows":
		return []string{"chrome.exe"}
	case "darwin":
		return []string{"Google Chrome"}
	default:
		return []string{"google-chrome"}
	}
}

func familyExecutable(goos, family string) string {
	names := map[string]map[string]string{
		"windows": {"chrome": "chrome.exe", "brave": "brave.exe", "edge": "msedge.exe", "chromium": "chromium.exe"},
		"darwin":  {"chrome": "Google Chrome", "brave": "Brave Browser", "edge": "Microsoft Edge", "chromium": "Chromium"},
		"linux":   {"chrome": "google-chrome", "brave": "brave-browser", "edge": "microsoft-edge", "chromium": "chromium"},
	}
	return names[goos][family]
}

func executableName(goos string) string {
	if goos == "windows" {
		return "browser.exe"
	}
	return "browser"
}

func writeBrowser(t *testing.T, dir, name, goos string) string {
	t.Helper()
	path := filepath.Join(dir, name, executableName(goos))
	writeBrowserAt(t, path)
	return path
}

func writeBrowserAt(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		mode = 0o644
	}
	if err := os.WriteFile(path, []byte("browser fixture"), mode); err != nil {
		t.Fatal(err)
	}
}
