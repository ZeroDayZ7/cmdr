package system

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
)

func TestIgnoreInitDoesNotOverwrite(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)

	cmd := NewSystemIgnoreCmd()
	var out bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"init"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	configDir := filepath.Join(home, ".cmdr")
	path := filepath.Join(configDir, ".cmdr-system.ignore")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("ignore file missing: %v", err)
	}

	original := []byte("custom-rule\n")
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	cmd = NewSystemIgnoreCmd()
	cmd.SetOut(&out)
	cmd.SetArgs([]string{"init"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, original) {
		t.Fatalf("existing ignore file was overwritten: %q", got)
	}
}

func TestSystemScanJSONCommand(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "sample.txt"), []byte("ok"), 0o600); err != nil {
		t.Fatal(err)
	}

	cmd := NewSystemScanCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{root, "--format", "json"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("invalid JSON: %v\n%s", err, stdout.String())
	}
	if _, ok := report["entries"]; !ok {
		t.Fatal("JSON report missing entries")
	}
}

func TestExplicitMissingIgnoreFileFails(t *testing.T) {
	root := t.TempDir()
	cmd := NewSystemScanCmd()
	cmd.SetArgs([]string{root, "--ignore-file", filepath.Join(t.TempDir(), "missing.ignore")})
	if err := cmd.Execute(); err == nil {
		t.Fatal("missing explicit ignore file should fail")
	}
}

func TestSystemScanCommandInstancesHaveIndependentFlags(t *testing.T) {
	first := NewSystemScanCmd()
	second := NewSystemScanCmd()
	firstFormat, err := first.Flags().GetString("format")
	if err != nil {
		t.Fatal(err)
	}
	secondFormat, err := second.Flags().GetString("format")
	if err != nil {
		t.Fatal(err)
	}
	if firstFormat != "text" || secondFormat != "text" {
		t.Fatalf("formats first=%q second=%q", firstFormat, secondFormat)
	}
	if err := first.Flags().Set("format", "json"); err != nil {
		t.Fatal(err)
	}
	firstFormat, _ = first.Flags().GetString("format")
	secondFormat, _ = second.Flags().GetString("format")
	if firstFormat != "json" || secondFormat != "text" {
		t.Fatalf("flag state leaked: first=%q second=%q", firstFormat, secondFormat)
	}
}

func TestSystemScanNormalizesFormatLocally(t *testing.T) {
	root := t.TempDir()
	cmd := NewSystemScanCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{root, "--format", "JSON"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	var report map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &report); err != nil {
		t.Fatalf("stdout should contain only JSON: %v\n%s", err, stdout.String())
	}
	got, err := cmd.Flags().GetString("format")
	if err != nil {
		t.Fatal(err)
	}
	if got != "JSON" {
		t.Fatalf("normalization mutated flag: got %q", got)
	}
}

func TestSystemScanJSONOutputUsesStderrStatus(t *testing.T) {
	root := t.TempDir()
	output := filepath.Join(t.TempDir(), "report.json")
	cmd := NewSystemScanCmd()
	var stdout, stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{root, "--format", "json", "--output", output})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout should stay empty with --output, got %q", stdout.String())
	}
	if stderr.Len() == 0 {
		t.Fatal("status should be written to stderr")
	}
	if _, err := os.Stat(output); err != nil {
		t.Fatalf("JSON report missing: %v", err)
	}
}
