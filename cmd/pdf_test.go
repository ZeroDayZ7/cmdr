package cmd

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

func TestPDFCommandSupportsOutputAndTheme(t *testing.T) {
	cmd := NewPDFCmd()
	if cmd.Flags().Lookup("mode") != nil {
		t.Fatal("standalone PDF should not expose Book pipeline modes")
	}
	if err := cmd.Flags().Set("output", "docs/result.pdf"); err != nil {
		t.Fatal(err)
	}
	got, err := cmd.Flags().GetString("output")
	if err != nil {
		t.Fatal(err)
	}
	if got != "docs/result.pdf" {
		t.Fatalf("-o output=%q", got)
	}
	if err := cmd.Flags().Set("theme", "academic"); err != nil {
		t.Fatal(err)
	}
	if got, err := cmd.Flags().GetString("theme"); err != nil || got != "academic" {
		t.Fatalf("--theme=%q, err=%v", got, err)
	}
}

func TestPDFCommandSupportsImageFit(t *testing.T) {
	cmd := NewPDFCmd()
	for _, fit := range []string{"cover", "contain"} {
		if err := cmd.Flags().Set("image-fit", fit); err != nil {
			t.Fatal(err)
		}
		got, err := cmd.Flags().GetString("image-fit")
		if err != nil || got != fit {
			t.Fatalf("--image-fit=%q, err=%v", got, err)
		}
	}
	if cmd.Flags().Lookup("browser") == nil || cmd.Flags().Lookup("force") == nil {
		t.Fatal("existing browser or force flag was removed")
	}
}

func TestPDFCommandSupportsMargin(t *testing.T) {
	cmd := NewPDFCmd()
	for _, value := range []string{"10", "15", "0"} {
		if err := cmd.Flags().Set("margin", value); err != nil {
			t.Fatal(err)
		}
		got, err := cmd.Flags().GetFloat64("margin")
		if err != nil {
			t.Fatal(err)
		}
		want := map[string]float64{"10": 10, "15": 15, "0": 0}[value]
		if got != want {
			t.Fatalf("--margin %s=%g, want %g", value, got, want)
		}
	}
	if cmd.Flags().ShorthandLookup("m") != cmd.Flags().Lookup("margin") {
		t.Fatal("-m is not the shorthand for --margin")
	}
}

func TestPDFCommandRejectsInvalidImageFit(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "input.md")
	if err := os.WriteFile(md, []byte("# Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cmd := NewPDFCmd()
	cmd.SetArgs([]string{md, "--image-fit", "fill"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), "cover or contain") {
		t.Fatalf("invalid --image-fit error=%v", err)
	}
}

func TestPDFCommandRejectsInvalidMargin(t *testing.T) {
	dir := t.TempDir()
	md := filepath.Join(dir, "input.md")
	if err := os.WriteFile(md, []byte("# Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"-m", "-1"}, {"--margin", "tekst"}, {"--margin", "101"}} {
		cmd := NewPDFCmd()
		cmd.SetArgs(append([]string{md}, args...))
		if err := cmd.Execute(); err == nil {
			t.Fatalf("invalid margin %v was accepted", args)
		}
	}
}

func TestPDFExplicitBrowserBypassesMalformedBookConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("APPDATA", filepath.Join(home, "AppData", "Roaming"))
	t.Setenv("CHROME_BIN", "")
	configDir := filepath.Join(home, ".cmdr")
	if err := os.MkdirAll(configDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(configDir, "book-config.yaml"), []byte("invalid: [yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	input := filepath.Join(t.TempDir(), "document.md")
	if err := os.WriteFile(input, []byte("# Test\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	explicitBrowser, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := NewPDFCmd()
	cmd.SetArgs([]string{input, "--browser", explicitBrowser})
	var out, stderr bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&stderr)
	err = cmd.Execute()
	if err == nil || !strings.Contains(err.Error(), "chromium PDF generation failed") {
		t.Fatalf("explicit browser did not bypass Book config; err=%v stderr=%q", err, stderr.String())
	}
}

func TestQuickBrowserConfigurationPrecedence(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	if _, err := globalconfig.Set("book.browser", "legacy-book-browser"); err != nil {
		t.Fatal(err)
	}
	configured, err := configuredQuickBrowser("")
	if err != nil || configured != "legacy-book-browser" {
		t.Fatalf("legacy Quick browser fallback = %q, %v", configured, err)
	}
	if _, err := globalconfig.Set("quick.browser", "quick-browser"); err != nil {
		t.Fatal(err)
	}
	configured, err = configuredQuickBrowser("")
	if err != nil || configured != "quick-browser" {
		t.Fatalf("Quick browser config = %q, %v", configured, err)
	}
	configured, err = configuredQuickBrowser("explicit-browser")
	if err != nil || configured != "" {
		t.Fatalf("explicit browser should bypass config lookup: %q, %v", configured, err)
	}

	configPath, err := globalconfig.QuickPath()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(configPath, []byte("broken: [yaml"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := configuredQuickBrowser("explicit-browser"); err != nil {
		t.Fatalf("explicit override read malformed Quick config: %v", err)
	}
	if _, err := configuredQuickBrowser(""); err == nil || errors.Is(err, globalconfig.ErrKeyNotFound) {
		t.Fatalf("malformed config should fail without explicit override: %v", err)
	}
}

func TestStandaloneBuildCommandIsNotRegistered(t *testing.T) {
	if build, _, err := rootCmd.Find([]string{"build"}); err == nil && build != nil {
		t.Fatalf("standalone build command is still registered: %v", build.CommandPath())
	}
	if pdf, _, err := rootCmd.Find([]string{"pdf"}); err != nil || pdf == nil {
		t.Fatalf("top-level pdf command is not registered: %v", err)
	}
}
