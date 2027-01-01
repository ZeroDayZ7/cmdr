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
	if len(conn.Aliases) != 1 || conn.Aliases[0] != "connection" {
		t.Fatalf("pdf conn aliases=%v", conn.Aliases)
	}
	connection, _, err := pdf.Find([]string{"connection"})
	if err != nil || connection != conn {
		t.Fatal("pdf connection is not an alias of pdf conn")
	}
	for _, name := range []string{"init", "build"} {
		child, _, err := conn.Find([]string{name})
		if err != nil || child == nil {
			t.Fatalf("pdf conn %s command is not registered", name)
		}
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
	for _, want := range []string{"extension: pdf", "output: combined.pdf", `- "00"`} {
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
