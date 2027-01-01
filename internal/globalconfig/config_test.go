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

func TestPDFThemeUsesSeparateModuleConfig(t *testing.T) {
	home := t.TempDir()
	setHome(t, home)
	bookPath, err := Set("book.browser", "browser.exe")
	if err != nil {
		t.Fatal(err)
	}
	pdfPath, err := Set("pdf.theme", "academic")
	if err != nil {
		t.Fatal(err)
	}
	if pdfPath != filepath.Join(home, ".cmdr", PDFFileName) || pdfPath == bookPath {
		t.Fatalf("PDF config path=%q, Book config path=%q", pdfPath, bookPath)
	}
	if got, err := Get("pdf.theme"); err != nil || got != "academic" {
		t.Fatalf("pdf.theme=%q, err=%v", got, err)
	}
	if got, err := Get("book.browser"); err != nil || got != "browser.exe" {
		t.Fatalf("book.browser=%q, err=%v", got, err)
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
	if _, err := Set("other.enabled", "true"); err == nil || !strings.Contains(err.Error(), "supported key patterns are book.*, pdf.*, and quick.*") {
		t.Fatalf("expected unrelated key routing error, got %v", err)
	}
}

func setHome(t *testing.T, home string) {
	t.Helper()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
}

func TestEnsureQuickDefaults(t *testing.T) {
	setHome(t, t.TempDir())
	configPath, cssPath, err := EnsureQuickDefaults("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(configPath) != QuickFileName {
		t.Fatalf("Quick config path=%q", configPath)
	}
	if cssPath != filepath.Join(filepath.Dir(configPath), "quick", "quick.css") {
		t.Fatalf("Quick CSS path=%q", cssPath)
	}
	if data, err := os.ReadFile(cssPath); err != nil || string(data) != "body { color: red; }" {
		t.Fatalf("default Quick CSS=%q err=%v", data, err)
	}
	if err := os.WriteFile(cssPath, []byte("body { color: green; }"), 0o600); err != nil {
		t.Fatal(err)
	}
	_, cssPath, err = EnsureQuickDefaults("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if data, err := os.ReadFile(cssPath); err != nil || string(data) != "body { color: green; }" {
		t.Fatalf("existing Quick CSS was overwritten: %q err=%v", data, err)
	}
	if _, err := Set("quick.css.path", "custom.css"); err != nil {
		t.Fatal(err)
	}
	_, cssPath, err = EnsureQuickDefaults("body { color: red; }")
	if err != nil {
		t.Fatal(err)
	}
	if cssPath != filepath.Join(filepath.Dir(configPath), "custom.css") {
		t.Fatalf("custom CSS path=%q", cssPath)
	}
}
