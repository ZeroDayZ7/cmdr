package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	fpdf "github.com/go-pdf/fpdf"
	"github.com/pdfcpu/pdfcpu/pkg/api"
)

func TestPDFConnectionCommandsRegistered(t *testing.T) {
	pdf, _, err := rootCmd.Find([]string{"pdf"})
	if err != nil || pdf == nil {
		t.Fatal("pdf command is not registered")
	}
	connection, _, err := pdf.Find([]string{"connection"})
	if err != nil || connection == nil {
		t.Fatal("pdf connection command is not registered")
	}
	if connection.Use != "connection" || len(connection.Aliases) != 1 || connection.Aliases[0] != "conn" {
		t.Fatalf("pdf connection command Use=%q aliases=%v", connection.Use, connection.Aliases)
	}
	conn, _, err := pdf.Find([]string{"conn"})
	if err != nil || connection != conn {
		t.Fatal("pdf conn is not an alias of pdf connection")
	}
	for _, name := range []string{"init", "build"} {
		child, _, err := connection.Find([]string{name})
		if err != nil || child == nil {
			t.Fatalf("pdf connection %s command is not registered", name)
		}
	}
}

func TestPDFConnectionAndAliasExecuteSameInit(t *testing.T) {
	for _, name := range []string{"connection", "conn"} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "connection.yaml")
			cmd := NewPDFCmd()
			cmd.SetArgs([]string{name, "init", "--config", path})
			var output strings.Builder
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(data), "name: Wprowadzenie") || !strings.Contains(string(data), `file: "00"`) {
				t.Fatalf("%s did not execute the canonical init implementation: %s", name, data)
			}
		})
	}
}

func TestPDFConnectionAndAliasBuildPDF(t *testing.T) {
	for _, name := range []string{"connection", "conn"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			sourcePath := filepath.Join(dir, "source.pdf")
			source := fpdf.New("P", "mm", "A4", "")
			source.AddPage()
			source.SetFont("Arial", "", 12)
			source.Cell(40, 10, "connection fixture")
			if err := source.OutputFileAndClose(sourcePath); err != nil {
				t.Fatal(err)
			}
			configPath := filepath.Join(dir, "connection.yaml")
			config := "extension: pdf\noutput: combined.pdf\nfiles:\n  - \"source\"\n"
			if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := NewPDFCmd()
			cmd.SetArgs([]string{name, "build", "--config", configPath})
			var output strings.Builder
			cmd.SetOut(&output)
			cmd.SetErr(&output)
			if err := cmd.Execute(); err != nil {
				t.Fatal(err)
			}
			mergedPath := filepath.Join(dir, "combined.pdf")
			if err := api.ValidateFile(mergedPath, nil); err != nil {
				t.Fatalf("%s did not generate a valid merged PDF: %v", name, err)
			}
			if pages, err := api.PageCountFile(mergedPath); err != nil || pages != 1 {
				t.Fatalf("%s output page count=%d, err=%v", name, pages, err)
			}
		})
	}
}

func TestPDFConnectionInitCreatesAndForceReplacesTemplate(t *testing.T) {
	dir := t.TempDir()
	cmd := NewPDFConnectionCmd()
	cmd.SetArgs([]string{"init", "--config", filepath.Join(dir, "connection.yaml")})
	var out strings.Builder
	cmd.SetOut(&out)
	cmd.SetErr(&out)
	if err := cmd.Execute(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "connection.yaml")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"extension: pdf", "output: combined.pdf", "name: Wprowadzenie", `file: "00"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("template missing %q", want)
		}
	}
	cmd = NewPDFConnectionCmd()
	cmd.SetArgs([]string{"init", "--config", path})
	if err := cmd.Execute(); err == nil {
		t.Fatal("existing connection.yaml was overwritten without --force")
	}
}
