package cmd

import (
	"testing"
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

func TestTopLevelBuildAndPDFCommandsRegistered(t *testing.T) {
	if build, _, err := rootCmd.Find([]string{"build"}); err != nil || build == nil {
		t.Fatalf("top-level build command is not registered: %v", err)
	}
	if pdf, _, err := rootCmd.Find([]string{"pdf"}); err != nil || pdf == nil {
		t.Fatalf("top-level pdf command is not registered: %v", err)
	}
}
