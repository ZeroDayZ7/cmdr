package customcommands

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestLoadValidAndInvalidJSON(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "commands.json")
	valid := `{"commands":{"gstatus":{"description":"status","command":"git","args":["status","--short"]}}}`
	if err := os.WriteFile(path, []byte(valid), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(cfg); err != nil {
		t.Fatal(err)
	}
	if cfg.Commands["gstatus"].Executable != "git" {
		t.Fatalf("unexpected executable: %+v", cfg.Commands["gstatus"])
	}

	if err := os.WriteFile(path, []byte(`{"commands":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("expected invalid JSON error")
	}
}

func TestValidateNamesAndExecutable(t *testing.T) {
	badNames := Config{Commands: map[string]Command{"bad name": {Executable: "git"}}}
	if err := Validate(badNames); err == nil {
		t.Fatal("expected invalid name error")
	}
	missingExecutable := Config{Commands: map[string]Command{"gstatus": {Executable: " "}}}
	if err := Validate(missingExecutable); err == nil {
		t.Fatal("expected missing executable error")
	}
}

func TestExecuteStandardOutputAndArguments(t *testing.T) {
	var stdout, stderr bytes.Buffer
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	definition := Command{Executable: executable, Args: []string{"-test.run=TestCustomCommandHelperProcess", "--", "custom-output"}}
	if err := Execute(definition, nil, &stdout, &stderr, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() == 0 {
		t.Fatal("expected command output")
	}
}

func TestExecuteFileOutputIsAtomicAndDoesNotOverwrite(t *testing.T) {
	dir := t.TempDir()
	output := filepath.Join(dir, "result.txt")
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	definition := Command{Executable: executable, Args: []string{"-test.run=TestCustomCommandHelperProcess", "--", "new-output"}, Output: "result.txt"}
	var stdout, stderr bytes.Buffer
	if err := Execute(definition, nil, &stdout, &stderr, dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if len(data) == 0 {
		t.Fatal("output file is empty")
	}
	if err := Execute(definition, nil, &stdout, &stderr, dir); err == nil {
		t.Fatal("existing output should not be silently overwritten")
	}
}

func TestLoadMissingConfig(t *testing.T) {
	cfg, err := Load(filepath.Join(t.TempDir(), "missing.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(cfg.Commands) != 0 {
		t.Fatalf("missing config returned commands: %+v", cfg.Commands)
	}
}

func TestLoadRejectsDuplicateAndUnknownFields(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "commands.json")
	duplicates := `{"commands":{"gstatus":{"command":"git"},"gstatus":{"command":"git"}}}`
	if err := os.WriteFile(path, []byte(duplicates), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil || !strings.Contains(err.Error(), "duplicate custom command name") {
		t.Fatalf("expected duplicate name error, got %v", err)
	}

	unknown := `{"commands":{"gstatus":{"command":"git","shell":"bash"}}}`
	if err := os.WriteFile(path, []byte(unknown), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("an unknown field in one definition should be isolated: %v", err)
	}
	if _, ok := cfg.InvalidCommands["gstatus"]; !ok || len(cfg.Commands) != 0 {
		t.Fatalf("unknown field was not isolated to its definition: %+v", cfg)
	}
}

func TestLoadIsolatesSemanticDefinitionErrorsAndValidateReportsAll(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	data := `{"commands":{
		"gstatus":{"description":"valid","command":"git","args":["status"]},
		"emptyexe":{"command":" "},
		"unknown":{"command":"git","shell":"bash"},
		"duplicatefield":{"command":"git","command":"other"},
		"badargs":{"command":"git","args":"not-an-array"}
	}}`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("one invalid command definition blocked loading: %v", err)
	}
	if len(cfg.Commands) != 2 || cfg.Commands["gstatus"].Executable != "git" || cfg.Commands["emptyexe"].Executable != " " {
		t.Fatalf("validly decoded definitions were not retained: %+v", cfg.Commands)
	}
	if len(cfg.InvalidCommands) != 3 {
		t.Fatalf("invalid definitions=%v, want 3 isolated errors", cfg.InvalidCommands)
	}
	if err := Validate(cfg); err == nil {
		t.Fatal("Validate accepted invalid definitions")
	} else {
		for _, name := range []string{"emptyexe", "unknown", "duplicatefield", "badargs"} {
			if !strings.Contains(err.Error(), name) {
				t.Errorf("Validate error omitted %s: %v", name, err)
			}
		}
	}
}

func TestLoadStillRejectsInvalidJSONAsWholeConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "commands.json")
	if err := os.WriteFile(path, []byte(`{"commands":{"good":{"command":"git"},"broken":{"command":`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("malformed JSON was not rejected as a whole config")
	}
}

func TestExecuteRejectsMissingExecutableAndPropagatesExitCode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	workingDir := t.TempDir()
	if err := Execute(Command{Executable: filepath.Join(workingDir, "does-not-exist")}, nil, &stdout, &stderr, workingDir); err == nil {
		t.Fatal("expected process start error")
	}

	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	definition := Command{Executable: executable, Args: []string{"-test.run=TestCustomCommandHelperProcess", "--", "exit", "7"}}
	err = Execute(definition, nil, &stdout, &stderr, workingDir)
	if err == nil || !strings.Contains(err.Error(), "exited with code") {
		t.Fatalf("expected exit code error, got %v", err)
	}
	var processErr *ProcessError
	if !errors.As(err, &processErr) || processErr.Code != 7 {
		t.Fatalf("expected process code 7, got %+v", err)
	}
}

func TestExecuteForwardsStderr(t *testing.T) {
	var stdout, stderr bytes.Buffer
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	definition := Command{Executable: executable, Args: []string{"-test.run=TestCustomCommandHelperProcess", "--", "stderr"}}
	if err := Execute(definition, nil, &stdout, &stderr, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stderr.String(), "helper stderr") {
		t.Fatalf("stderr not forwarded: %q", stderr.String())
	}
}

func TestExecutePassesArgumentsSeparately(t *testing.T) {
	var stdout, stderr bytes.Buffer
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	definition := Command{Executable: executable, Args: []string{"-test.run=TestCustomCommandHelperProcess", "--", "args", "configured value"}}
	if err := Execute(definition, []string{"runtime value", "second"}, &stdout, &stderr, t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "configured value") || !strings.Contains(stdout.String(), "runtime value") {
		t.Fatalf("arguments not passed correctly: %q", stdout.String())
	}
}

func TestExecuteShellExpressions(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer

	if runtime.GOOS == "windows" {
		definition := Command{Executable: "echo hello>shell.txt && echo world>>shell.txt"}
		if err := Execute(definition, nil, &stdout, &stderr, dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "shell.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), "hello") || !strings.Contains(string(data), "world") {
			t.Fatalf("unexpected redirected output: %q", data)
		}

		stdout.Reset()
		if err := Execute(Command{Executable: "echo first | findstr first"}, nil, &stdout, &stderr, dir); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(stdout.String(), "first") {
			t.Fatalf("pipe output missing: %q", stdout.String())
		}
	} else {
		definition := Command{Executable: "printf 'hello' > shell.txt && printf 'world' >> shell.txt"}
		if err := Execute(definition, nil, &stdout, &stderr, dir); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "shell.txt"))
		if err != nil {
			t.Fatal(err)
		}
		if string(data) != "helloworld" {
			t.Fatalf("unexpected redirected output: %q", data)
		}

		stdout.Reset()
		if err := Execute(Command{Executable: "printf 'first\\nsecond\\n' | grep first"}, nil, &stdout, &stderr, dir); err != nil {
			t.Fatal(err)
		}
		if stdout.String() != "first\n" {
			t.Fatalf("pipe output = %q", stdout.String())
		}
	}
}

func TestExecuteShellEnvironmentAndWorkingDirectory(t *testing.T) {
	dir := t.TempDir()
	var stdout, stderr bytes.Buffer
	t.Setenv("CMDR_SHELL_TEST", "expanded")

	var command string
	if runtime.GOOS == "windows" {
		command = "echo %CMDR_SHELL_TEST% && cd"
	} else {
		command = "printf '%s\\n' \"$CMDR_SHELL_TEST\" && pwd"
	}
	if err := Execute(Command{Executable: command}, nil, &stdout, &stderr, dir); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "expanded") || !strings.Contains(stdout.String(), dir) {
		t.Fatalf("environment or working directory not preserved: %q", stdout.String())
	}
}

func TestExecuteShellNonZeroExitCode(t *testing.T) {
	var stdout, stderr bytes.Buffer
	command := "exit 7"
	if runtime.GOOS == "windows" {
		command = "exit /b 7"
	}
	err := Execute(Command{Executable: command}, nil, &stdout, &stderr, t.TempDir())
	var processErr *ProcessError
	if !errors.As(err, &processErr) || processErr.Code != 7 {
		t.Fatalf("expected shell exit code 7, got %v", err)
	}
}

func TestInitializeCreatesLoadableDefaultConfig(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "missing", ".cmdr")
	path := filepath.Join(dir, ConfigFileName)
	created, err := Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	if !created {
		t.Fatal("expected configuration to be created")
	}
	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := Validate(cfg); err != nil {
		t.Fatal(err)
	}
	for name, want := range DefaultConfig().Commands {
		got, ok := cfg.Commands[name]
		if !ok {
			t.Fatalf("default command %q is missing", name)
		}
		if got.Executable != want.Executable || fmt.Sprint(got.Args) != fmt.Sprint(want.Args) {
			t.Fatalf("default command %q mismatch: got %+v, want %+v", name, got, want)
		}
	}
}

func TestInitializeNeverOverwritesExistingConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, ConfigFileName)
	original := []byte(`{"commands":{"custom":{"command":"git","args":["status"]}}}`)
	if err := os.WriteFile(path, original, 0o600); err != nil {
		t.Fatal(err)
	}

	created, err := Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("existing configuration should not be replaced")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(data, original) {
		t.Fatalf("existing configuration was modified: got %q", data)
	}

	created, err = Initialize(path)
	if err != nil {
		t.Fatal(err)
	}
	if created {
		t.Fatal("second initialization should not replace the configuration")
	}
}

func TestInitializeReportsInvalidFilesystemPath(t *testing.T) {
	parentFile := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(parentFile, []byte("blocker"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Initialize(filepath.Join(parentFile, ConfigFileName)); err == nil {
		t.Fatal("expected invalid filesystem path error")
	}
}

func TestCustomCommandHelperProcess(t *testing.T) {
	for i, arg := range os.Args {
		if arg != "--" {
			continue
		}
		tail := os.Args[i+1:]
		if len(tail) > 0 && tail[0] == "exit" {
			if len(tail) > 1 {
				var code int
				_, _ = fmt.Sscanf(tail[1], "%d", &code)
				os.Exit(code)
			}
			os.Exit(1)
		}
		if len(tail) > 0 && tail[0] == "stderr" {
			_, _ = os.Stderr.WriteString("helper stderr")
			return
		}
		if len(tail) > 0 && tail[0] == "stdin" {
			data, _ := io.ReadAll(os.Stdin)
			_, _ = os.Stdout.Write(data)
			return
		}
		_, _ = os.Stdout.WriteString(strings.Join(tail, "|"))
		return
	}
}

func TestExecuteUsesAssignedStdin(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	description := Command{
		Executable: executable,
		Args:       []string{"-test.run=TestCustomCommandHelperProcess", "--", "stdin"},
	}
	if err := ExecuteWithStdin(description, nil, &stdout, &stderr, t.TempDir(), strings.NewReader("assigned-input\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(stdout.String(), "assigned-input") {
		t.Fatalf("expected assigned stdin in output, got %q", stdout.String())
	}
}

func TestExecuteVariadicCompatibility(t *testing.T) {
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	description := Command{
		Executable: executable,
		Args:       []string{"-test.run=TestCustomCommandHelperProcess", "--", "stdin"},
	}

	var assignedOut, assignedErr bytes.Buffer
	if err := Execute(description, nil, &assignedOut, &assignedErr, t.TempDir(), strings.NewReader("compatibility-input\n")); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(assignedOut.String(), "compatibility-input") {
		t.Fatalf("assigned stdin missing from output: %q", assignedOut.String())
	}

	var nilOut, nilErr bytes.Buffer
	if err := Execute(description, nil, &nilOut, &nilErr, t.TempDir(), nil); err != nil {
		t.Fatal(err)
	}

	var omittedOut, omittedErr bytes.Buffer
	if err := Execute(description, nil, &omittedOut, &omittedErr, t.TempDir()); err != nil {
		t.Fatal(err)
	}
}
