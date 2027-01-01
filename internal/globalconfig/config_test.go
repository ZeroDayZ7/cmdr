package globalconfig

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestPathUsesExistingCMDRDirectory(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	if runtime.GOOS == "windows" {
		appData := filepath.Join(t.TempDir(), "Roaming")
		t.Setenv("APPDATA", appData)
	}
	got, err := Path()
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(home, ".cmdr")
	if got != want {
		t.Fatalf("Path = %q, want %q", got, want)
	}
	bookPath, err := BookPath()
	if err != nil {
		t.Fatal(err)
	}
	if bookPath != filepath.Join(want, "book-config.yaml") {
		t.Fatalf("BookPath = %q", bookPath)
	}
}

func TestSetGetUsesSeparateBookConfigAndPreservesOtherFiles(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	configDir := filepath.Join(home, ".cmdr")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	otherPath := filepath.Join(configDir, "profiles.json")
	const otherContents = `{"preserve":true}`
	if err := os.WriteFile(otherPath, []byte(otherContents), 0o600); err != nil {
		t.Fatal(err)
	}

	path, err := Set("book.browser", `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe`)
	if err != nil {
		t.Fatal(err)
	}
	wantPath := filepath.Join(configDir, BookFileName)
	if path != wantPath {
		t.Fatalf("Set path=%q, want %q", path, wantPath)
	}
	value, err := Get("book.browser")
	if err != nil {
		t.Fatal(err)
	}
	if value != `C:\Program Files\BraveSoftware\Brave-Browser\Application\brave.exe` {
		t.Fatalf("browser config=%q", value)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "book:") || !strings.Contains(string(data), "browser:") {
		t.Fatalf("expected a module-local browser key without redundant book nesting:\n%s", data)
	}
	unchanged, err := os.ReadFile(otherPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(unchanged) != otherContents {
		t.Fatalf("other configuration was modified: %s", unchanged)
	}
	if _, err := os.Stat(filepath.Join(configDir, "config.yaml")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected shared config.yaml was created: err=%v", err)
	}
}

func TestQuickThemeUsesSingleQuickConfig(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	bookPath, err := Set("book.browser", "browser.exe")
	if err != nil {
		t.Fatal(err)
	}
	quickPath, err := Set("quick.theme", "academic")
	if err != nil {
		t.Fatal(err)
	}
	if quickPath != filepath.Join(home, ".cmdr", QuickFileName) || quickPath == bookPath {
		t.Fatalf("Quick config path=%q, Book config path=%q", quickPath, bookPath)
	}
	if got, err := Get("quick.theme"); err != nil || got != "academic" {
		t.Fatalf("quick.theme=%q, err=%v", got, err)
	}
	if got, err := Get("book.browser"); err != nil || got != "browser.exe" {
		t.Fatalf("book.browser=%q, err=%v", got, err)
	}
	if _, err := Get("pdf.theme"); err == nil {
		t.Fatal("legacy pdf.theme configuration is still supported")
	}
}

func TestGetMissingKey(t *testing.T) {
	setHome(t, t.TempDir())
	if _, err := Get("book.browser"); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("Get missing key error=%v, want ErrKeyNotFound", err)
	}
}

func TestRejectInvalidOrUnroutedKeys(t *testing.T) {
	setHome(t, t.TempDir())
	if _, err := Set("book..browser", "path"); err == nil {
		t.Fatal("expected invalid key error")
	}
	if _, err := Set("other.enabled", "true"); err == nil || !strings.Contains(err.Error(), "supported key patterns are book.* and quick.*") {
		t.Fatalf("expected unrelated key routing error, got %v", err)
	}
}

func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestLoadQuickConfigDefaultsAndPreservesUserFiles(t *testing.T) {
	setHome(t, t.TempDir())
	configPath, err := QuickPath()
	if err != nil {
		t.Fatal(err)
	}
	config, err := LoadQuickConfig("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(configPath) != QuickFileName {
		t.Fatalf("Quick config path=%q", configPath)
	}
	if config.Theme != "quick" || config.CSSPath != filepath.Join(filepath.Dir(configPath), "quick", "quick.css") {
		t.Fatalf("Quick config=%+v", config)
	}
	if data, err := os.ReadFile(config.CSSPath); err != nil || string(data) != "body { color: red; }" {
		t.Fatalf("default Quick CSS=%q err=%v", data, err)
	}
	if err := os.WriteFile(config.CSSPath, []byte("body { color: green; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err = LoadQuickConfig("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if string(config.CSS) != "body { color: green; }" {
		t.Fatalf("loaded Quick CSS=%q, want user stylesheet", config.CSS)
	}
	if data, err := os.ReadFile(config.CSSPath); err != nil || string(data) != "body { color: green; }" {
		t.Fatalf("existing Quick CSS was overwritten: %q err=%v", data, err)
	}
	customCSS := filepath.Join(filepath.Dir(configPath), "custom.css")
	if err := os.WriteFile(customCSS, []byte("body { color: blue; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Set("quick.css.path", "custom.css"); err != nil {
		t.Fatal(err)
	}
	config, err = LoadQuickConfig("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if config.CSSPath != customCSS || string(config.CSS) != "body { color: blue; }" {
		t.Fatalf("custom Quick config=%+v", config)
	}
	if _, err := Set("quick.css.path", "missing/custom.css"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadQuickConfig("body { color: red; }"); err == nil || !strings.Contains(err.Error(), "configured Quick PDF CSS does not exist") {
		t.Fatalf("missing custom stylesheet error=%v", err)
	}
}

func TestLoadQuickConfigReadsOptionalBrowser(t *testing.T) {
	setHome(t, t.TempDir())
	path, err := QuickPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("theme: quick\nbrowser: /custom/chromium\ncss:\n  path: quick/quick.css\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	config, err := LoadQuickConfig("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if config.Browser != "/custom/chromium" {
		t.Fatalf("QuickConfig.Browser = %q, want /custom/chromium", config.Browser)
	}
	loadedBrowser, err := LoadQuickBrowser()
	if err != nil || loadedBrowser != config.Browser {
		t.Fatalf("LoadQuickBrowser() = %q, %v; want %q", loadedBrowser, err, config.Browser)
	}
	browser, err := Get("quick.browser")
	if err != nil || browser != "/custom/chromium" {
		t.Fatalf("Quick browser = %q, %v", browser, err)
	}
}

func TestLoadQuickBrowserReportsMissingSetting(t *testing.T) {
	setHome(t, t.TempDir())
	if _, err := LoadQuickBrowser(); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("missing Quick browser error = %v, want ErrKeyNotFound", err)
	}
	if _, err := LoadQuickConfig("body { color: red; }"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadQuickBrowser(); !errors.Is(err, ErrKeyNotFound) {
		t.Fatalf("unset Quick browser error = %v, want ErrKeyNotFound", err)
	}
}

func TestLoadQuickConfigRejectsInvalidConfiguration(t *testing.T) {
	for _, content := range []string{
		"theme: unknown\ncss:\n  path: quick/quick.css\n",
		"theme: quick\ncss:\n  path: ''\n",
		"theme: quick\ncss:\n  path: quick/quick.css\nunknown: true\n",
		"theme: [broken\n",
	} {
		home := t.TempDir()
		setHome(t, home)
		path, err := QuickPath()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, err := LoadQuickConfig("body { color: red; }"); err == nil {
			t.Errorf("invalid config was accepted: %q", content)
		}
	}
}
