package book

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	bookengine "github.com/zerodayz7/cmdr/internal/book"
)

func TestCreateCheckAndPreviewCommands(t *testing.T) {
	parent := t.TempDir()
	var output bytes.Buffer
	cmd := NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"create", "sample-book", "--title", "Sample Book", "--author", "Test", "--template", "minimal", "--dir", parent})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	project := filepath.Join(parent, "sample-book")
	output.Reset()
	cmd = NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"check", project})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Book project is valid") {
		t.Fatalf("unexpected check output: %s", output.String())
	}
	output.Reset()
	cmd = NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"preview", project})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	previewPath := filepath.Join(project, "output", "preview.html")
	if _, err := os.Stat(previewPath); err != nil {
		t.Fatalf("preview was not generated: %v", err)
	}
	if !strings.Contains(output.String(), "HTML preview generated") {
		t.Fatalf("unexpected preview output: %s", output.String())
	}
}

func TestBookHelpListsProfilesAndWorkflow(t *testing.T) {
	var output bytes.Buffer
	cmd := NewBookCmd()
	cmd.SetOut(&output)
	cmd.SetErr(&output)
	cmd.SetArgs([]string{"-h"})
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"technical", "academic", "history", "classic", "modern", "minimal", "book.yaml", "headless Chromium", "cmdr book check", "cmdr book preview", "cmdr book build"} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("book help missing %q", expected)
		}
	}
}

func TestBookBuildKeepsArgumentsAndFlags(t *testing.T) {
	bookCmd := NewBookCmd()
	buildCmd, _, err := bookCmd.Find([]string{"build"})
	if err != nil || buildCmd == nil {
		t.Fatalf("book build command is not registered: %v", err)
	}
	if buildCmd.Use != "build <project-directory>" {
		t.Fatalf("book build usage changed: %q", buildCmd.Use)
	}
	for _, name := range []string{"output", "force", "browser", "theme", "mode"} {
		if buildCmd.Flags().Lookup(name) == nil {
			t.Errorf("book build flag --%s is missing", name)
		}
	}
	if output := buildCmd.Flags().Lookup("output"); output == nil || output.Shorthand != "o" {
		t.Errorf("book build output shorthand changed: %+v", output)
	}
	if mode := buildCmd.Flags().Lookup("mode"); mode == nil || mode.DefValue != "full" {
		t.Errorf("book build default mode changed: %+v", mode)
	}
}

func TestCreateAndInitGenerateParsableEducationalManifest(t *testing.T) {
	parent := t.TempDir()
	var output bytes.Buffer
	createCmd := NewBookCmd()
	createCmd.SetOut(&output)
	createCmd.SetErr(&output)
	createCmd.SetArgs([]string{"create", "sample", "--title", "Sample", "--template", "history", "--dir", parent})
	if err := createCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	created := filepath.Join(parent, "sample")
	createdData, err := os.ReadFile(filepath.Join(created, bookengine.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bookengine.LoadProject(created); err != nil {
		t.Fatalf("created manifest did not parse: %v\n%s", err, createdData)
	}
	for _, text := range []string{"CMDR Book manifest", "Profile:", "Compatibility alias", "styles/code.css", "Relative output directory", "directory: \"chapters/01-introduction\""} {
		if !strings.Contains(string(createdData), text) {
			t.Errorf("created manifest missing %q", text)
		}
	}

	existing := filepath.Join(t.TempDir(), "existing")
	if err := os.MkdirAll(filepath.Join(existing, "chapters"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(existing, "chapters", "01-intro.md"), []byte("# Intro\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	output.Reset()
	initCmd := NewBookCmd()
	initCmd.SetOut(&output)
	initCmd.SetErr(&output)
	initCmd.SetArgs([]string{"init", existing, "--title", "Existing"})
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	initializedData, err := os.ReadFile(filepath.Join(existing, bookengine.ManifestName))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := bookengine.LoadProject(existing); err != nil {
		t.Fatalf("initialized manifest did not parse: %v\n%s", err, initializedData)
	}
	for _, text := range []string{"CMDR Book manifest", "Profile:", "Compatibility alias", "styles/code.css", "Relative output directory"} {
		if !strings.Contains(string(initializedData), text) {
			t.Errorf("initialized manifest missing %q", text)
		}
	}
}
