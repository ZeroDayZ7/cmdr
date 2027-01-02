package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	custom "github.com/zerodayz7/cmdr/internal/customcommands"
)

func executeForTest(args ...string) (string, error) {
	var out bytes.Buffer
	rootCmd.SetOut(&out)
	rootCmd.SetErr(&out)
	rootCmd.SetArgs(args)
	err := rootCmd.Execute()
	rootCmd.SetArgs(nil)
	rootCmd.SetOut(nil)
	rootCmd.SetErr(nil)
	return out.String(), err
}

func hasHelpCommandEntry(output, name string) bool {
	for _, line := range strings.Split(output, "\n") {
		fields := strings.Fields(line)
		if len(fields) > 0 && fields[0] == name && strings.HasPrefix(line, "  ") {
			return true
		}
	}
	return false
}

func TestRootHelpIncludesBanner(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, err := executeForTest("--help")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "DEVELOPER TOOLKIT") || !strings.Contains(out, "Available Commands:") {
		t.Fatalf("unexpected root help:\n%s", out)
	}
}

func TestBuildAppearsOnlyUnderBookHelp(t *testing.T) {
	rootHelp, err := executeForTest("--help")
	if err != nil {
		t.Fatal(err)
	}
	if hasHelpCommandEntry(rootHelp, "build") {
		t.Fatalf("root help still lists standalone build:\n%s", rootHelp)
	}
	bookHelp, err := executeForTest("book", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if !hasHelpCommandEntry(bookHelp, "build") {
		t.Fatalf("book help does not list build:\n%s", bookHelp)
	}
}

func TestSubcommandHelpHasNoBanner(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, err := executeForTest("assets", "--help")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "DEVELOPER TOOLKIT") {
		t.Fatalf("subcommand help unexpectedly included banner:\n%s", out)
	}
}

func TestVersionCommandHasNoBanner(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, err := executeForTest("version")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "DEVELOPER TOOLKIT") {
		t.Fatalf("version command unexpectedly included banner:\n%s", out)
	}
}

func TestPDFHelpIncludesExamplesAndNumericPrefix(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	out, err := executeForTest("assets", "pdf", "--help")
	if err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"Examples:", "cmdr assets pdf ./pages", "--recursive --max-size 2MB", "numeric prefix"} {
		if !strings.Contains(out, text) {
			t.Fatalf("PDF help missing %q:\n%s", text, out)
		}
	}
}

func TestBookCommandsAreRegistered(t *testing.T) {
	book, _, err := rootCmd.Find([]string{"book"})
	if err != nil || book == nil || book.Name() != "book" {
		t.Fatalf("book command is not registered: command=%v err=%v", book, err)
	}
	for _, name := range []string{"create", "init", "check", "preview", "build", "info"} {
		child, _, err := book.Find([]string{name})
		if err != nil || child == nil || child.Name() != name {
			t.Fatalf("book command %q is not registered: command=%v err=%v", name, child, err)
		}
	}
}

func TestGlobalConfigCommandIsRegistered(t *testing.T) {
	config, _, err := rootCmd.Find([]string{"config"})
	if err != nil || config == nil || config.Name() != "config" {
		t.Fatalf("global config command is not registered: command=%v err=%v", config, err)
	}
	for _, name := range []string{"get", "set", "path"} {
		child, _, err := config.Find([]string{name})
		if err != nil || child == nil || child.Name() != name {
			t.Fatalf("global config command %q is not registered: command=%v err=%v", name, child, err)
		}
	}
}

func TestCustomInitCommand(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)

	var out bytes.Buffer
	initCmd := newCustomInitCmd()
	initCmd.SetOut(&out)
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(home, ".cmdr", custom.ConfigFileName)
	if !strings.Contains(out.String(), path) || !strings.Contains(out.String(), "gstatus") {
		t.Fatalf("unexpected init output:\n%s", out.String())
	}

	out.Reset()
	initCmd.SetOut(&out)
	if err := initCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "already exists") {
		t.Fatalf("second init should report existing configuration:\n%s", out.String())
	}
}

func TestDefaultCustomCommandsRegistration(t *testing.T) {
	root := &cobra.Command{Use: "cmdr"}
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	configDir := filepath.Join(home, ".cmdr")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(configDir, custom.ConfigFileName)
	created, err := custom.Initialize(path)
	if err != nil || !created {
		t.Fatalf("initialize defaults: created=%v err=%v", created, err)
	}

	registerCustomCommands(root)
	for name := range custom.DefaultConfig().Commands {
		found, _, err := root.Find([]string{name})
		if err != nil || found == nil || found.Name() != name {
			t.Fatalf("default command %q not registered: found=%v err=%v", name, found, err)
		}
	}
}

func TestCustomCommandRegistrationConflictHandling(t *testing.T) {
	root := &cobra.Command{Use: "cmdr"}
	root.AddCommand(&cobra.Command{Use: "tree"})
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	configDir := filepath.Join(home, ".cmdr")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	config := `{"commands":{"tree":{"command":"git","args":["status"]},"gstatus":{"description":"Git status","command":"git","args":["status","--short"]}}}`
	if err := os.WriteFile(filepath.Join(configDir, "commands.json"), []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	registerCustomCommands(root)
	foundBuiltin, _, err := root.Find([]string{"tree"})
	if err != nil || foundBuiltin == nil || foundBuiltin.Name() != "tree" {
		t.Fatalf("built-in tree should remain registered: found=%v err=%v", foundBuiltin, err)
	}
	found, _, err := root.Find([]string{"gstatus"})
	if err != nil || found == nil || found.Name() != "gstatus" {
		t.Fatalf("custom gstatus not registered: found=%v err=%v", found, err)
	}
}
