package pdf

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestFindBrowserWithConfigPriorityAndValidation(t *testing.T) {
	dir := t.TempDir()
	extension := ""
	mode := os.FileMode(0o755)
	if runtime.GOOS == "windows" {
		extension = ".exe"
		mode = 0o644
	}
	writeBrowser := func(name string) string {
		t.Helper()
		path := filepath.Join(dir, name+extension)
		if err := os.WriteFile(path, []byte("browser"), mode); err != nil {
			t.Fatal(err)
		}
		return path
	}
	explicit := writeBrowser("explicit")
	configured := writeBrowser("configured")
	env := writeBrowser("environment")
	t.Setenv("CHROME_BIN", env)
	t.Setenv("PATH", dir)

	got, err := FindBrowserWithConfig(explicit, filepath.Join(dir, "invalid-config"))
	if err != nil || got != explicit {
		t.Fatalf("explicit browser = %q, %v; want %q", got, err, explicit)
	}
	got, err = FindBrowserWithConfig("", configured)
	if err != nil || got != configured {
		t.Fatalf("configured browser = %q, %v; want %q", got, err, configured)
	}
	got, err = FindBrowserWithConfig("", "")
	if err != nil || got != env {
		t.Fatalf("environment browser = %q, %v; want %q", got, err, env)
	}

	if _, err := FindBrowserWithConfig(filepath.Join(dir, "missing"+extension), env); err == nil || !strings.Contains(err.Error(), "--browser") {
		t.Fatalf("invalid explicit browser should fail without fallback: %v", err)
	}
	invalid := filepath.Join(dir, "not-executable.txt")
	if err := os.WriteFile(invalid, []byte("not a browser"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := FindBrowserWithConfig("", invalid); err == nil || !strings.Contains(err.Error(), "not") {
		t.Fatalf("invalid configured browser should be rejected: %v", err)
	}
}

func TestLocalFileURLEscapesSpecialCharacters(t *testing.T) {
	path := filepath.Join(t.TempDir(), "book #1.html")
	if err := os.WriteFile(path, []byte("<html></html>"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := LocalFileURL(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(got, "file:") || strings.Contains(got, " ") || strings.Contains(got, "#") {
		t.Fatalf("invalid escaped file URL: %q", got)
	}
}
