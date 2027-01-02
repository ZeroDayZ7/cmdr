package cmd

import (
	"bytes"
	"fmt"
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
		if !found.Hidden {
			t.Errorf("custom command %q should be hidden from root help", name)
		}
	}
	var help bytes.Buffer
	root.SetOut(&help)
	if err := root.Help(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(help.String(), "gstatus") || strings.Contains(help.String(), "gdiff") {
		t.Fatalf("custom commands leaked into root help:\n%s", help.String())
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

func TestHiddenCustomCommandStillDispatchesAndReceivesArguments(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(home, ".cmdr", custom.ConfigFileName)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	config := fmt.Sprintf(`{"commands":{"gstatus":{"description":"status test","command":%q,"args":["-test.run=TestCustomCommandDispatchHelperProcess","--","configured"]},"broken":{"command":" "}}}`, executable)
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CMDR_CUSTOM_DISPATCH_HELPER", "1")
	root := &cobra.Command{Use: "cmdr"}
	registerCustomCommands(root)
	command, _, err := root.Find([]string{"gstatus"})
	if err != nil || command == nil || !command.Hidden {
		t.Fatalf("hidden custom command is not dispatchable: command=%v err=%v", command, err)
	}
	if broken, _, err := root.Find([]string{"broken"}); err == nil && broken != nil && broken.Name() == "broken" {
		t.Fatal("semantically invalid custom command was registered")
	}
	root.SetArgs([]string{"gstatus", "runtime-argument"})
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	if err := root.Execute(); err != nil {
		t.Fatalf("dispatch hidden custom command: %v", err)
	}
	if !strings.Contains(output.String(), "configured|runtime-argument") {
		t.Fatalf("custom command did not receive configured/runtime arguments: %q", output.String())
	}
}

func TestCustomListReportsConflictsAndOnlyListsConfiguredNames(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	if err := custom.Write(filepath.Join(home, ".cmdr", custom.ConfigFileName), custom.Config{Commands: map[string]custom.Command{
		"tree":       {Description: "conflicts with command", Executable: "git"},
		"s":          {Description: "conflicts with alias", Executable: "git"},
		"help":       {Description: "reserved help name", Executable: "git"},
		"completion": {Description: "reserved completion name", Executable: "git"},
		"gstatus":    {Description: "custom status", Executable: "git"},
	}}); err != nil {
		t.Fatal(err)
	}
	root := &cobra.Command{Use: "cmdr"}
	root.AddCommand(&cobra.Command{Use: "tree"}, &cobra.Command{Use: "status", Aliases: []string{"s"}}, newCustomCmd())
	registerCustomCommands(root)
	root.SetArgs([]string{"custom", "list"})
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, expected := range []string{
		"tree\t[NOT REGISTERED: conflicts with system command \"tree\"]",
		"s\t[NOT REGISTERED: conflicts with alias \"s\" of system command \"status\"]",
		"help\t[NOT REGISTERED: name is reserved by Cobra's help command]",
		"completion\t[NOT REGISTERED: name is reserved by Cobra's completion command]",
		"gstatus\tcustom status",
	} {
		if !strings.Contains(text, expected) {
			t.Errorf("custom list missing %q:\n%s", expected, text)
		}
	}
	for _, systemName := range []string{"tree", "help", "completion"} {
		command, _, err := root.Find([]string{systemName})
		if err != nil || command == nil || command.Name() != systemName {
			t.Errorf("system command %q was not preserved: command=%v err=%v", systemName, command, err)
		}
	}
	for _, line := range strings.Split(text, "\n") {
		fields := strings.SplitN(line, "\t", 2)
		if len(fields) > 0 && (fields[0] == "status" || fields[0] == "pdf" || fields[0] == "book") {
			t.Errorf("custom list included an unconfigured system command %q:\n%s", fields[0], text)
		}
	}
}

func TestCustomValidateAggregatesDefinitionAndConflictIssues(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)
	configPath := filepath.Join(home, ".cmdr", custom.ConfigFileName)
	if err := os.MkdirAll(filepath.Dir(configPath), 0o700); err != nil {
		t.Fatal(err)
	}
	config := `{"commands":{"tree":{"command":" "},"empty":{"command":" "},"unknown":{"command":"git","shell":"bash"}}}`
	if err := os.WriteFile(configPath, []byte(config), 0o600); err != nil {
		t.Fatal(err)
	}
	root := &cobra.Command{Use: "cmdr"}
	root.AddCommand(&cobra.Command{Use: "tree"}, newCustomCmd())
	registerCustomCommands(root)
	root.SetArgs([]string{"custom", "validate"})
	var output bytes.Buffer
	root.SetOut(&output)
	root.SetErr(&output)
	err := root.Execute()
	if err == nil {
		t.Fatal("custom validate accepted invalid and conflicting definitions")
	}
	for _, name := range []string{"tree", "empty", "unknown"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("custom validate error omitted %s: %v", name, err)
		}
	}
	if !strings.Contains(err.Error(), "has no executable") || !strings.Contains(err.Error(), "conflicts with system command") {
		t.Fatalf("custom validate did not report both issues for one definition: %v", err)
	}
}

func TestCustomCommandDispatchHelperProcess(t *testing.T) {
	if os.Getenv("CMDR_CUSTOM_DISPATCH_HELPER") != "1" {
		return
	}
	for i, arg := range os.Args {
		if arg == "--" {
			_, _ = fmt.Fprint(os.Stdout, strings.Join(os.Args[i+1:], "|"))
			return
		}
	}
}
