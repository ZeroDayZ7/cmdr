package cmd

import (
	"testing"
)

func TestPDFCommandDefaultsToFastAndSupportsOutput(t *testing.T) {
	cmd := NewPDFCmd()
	mode, err := cmd.Flags().GetString("mode")
	if err != nil {
		t.Fatal(err)
	}
	if mode != "fast" {
		t.Fatalf("standalone PDF mode=%q, want fast", mode)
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
}

func TestTopLevelBuildAndPDFCommandsRegistered(t *testing.T) {
	if build, _, err := rootCmd.Find([]string{"build"}); err != nil || build == nil {
		t.Fatalf("top-level build command is not registered: %v", err)
	}
	if pdf, _, err := rootCmd.Find([]string{"pdf"}); err != nil || pdf == nil {
		t.Fatalf("top-level pdf command is not registered: %v", err)
	}
}
