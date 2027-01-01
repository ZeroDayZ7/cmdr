package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPDFConnectionCommandsRegistered(t *testing.T) {
	pdf, _, err := rootCmd.Find([]string{"pdf"})
	if err != nil || pdf == nil {
		t.Fatal("pdf command is not registered")
	}
	conn, _, err := pdf.Find([]string{"conn"})
	if err != nil || conn == nil {
		t.Fatal("pdf conn command is not registered")
	}
	connection, _, err := conn.Find([]string{"connection"})
	if err != nil || connection == nil {
		t.Fatal("pdf conn connection command is not registered")
	}
	initCmd, _, err := connection.Find([]string{"init"})
	if err != nil || initCmd == nil {
		t.Fatal("pdf conn connection init command is not registered")
	}
}

func TestPDFConnectionInitCreatesAndForceReplacesTemplate(t *testing.T) {
	dir := t.TempDir()
	cmd := NewPDFConnectionCmd()
	cmd.SetArgs([]string{"connection", "init", "--config", filepath.Join(dir, "connection.yaml")})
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
	for _, want := range []string{"extension: pdf", "output: combined.pdf", `- "00"`} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("template missing %q", want)
		}
	}
	cmd = NewPDFConnectionCmd()
	cmd.SetArgs([]string{"connection", "init", "--config", path})
	if err := cmd.Execute(); err == nil {
		t.Fatal("existing connection.yaml was overwritten without --force")
	}
}
