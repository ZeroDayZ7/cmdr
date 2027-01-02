package customcommands

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"

	"github.com/zerodayz7/cmdr/internal/profiles"
)

const ConfigFileName = "commands.json"

var namePattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

type Command struct {
	Description string   `json:"description"`
	Executable  string   `json:"command"`
	Args        []string `json:"args,omitempty"`
	Output      string   `json:"output,omitempty"`
}

type Config struct {
	Commands        map[string]Command `json:"commands"`
	InvalidCommands map[string]string  `json:"-"`
}

func ConfigPath() (string, error) {
	dir, err := profiles.GetConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, ConfigFileName), nil
}

func DefaultConfig() Config {
	return Config{Commands: map[string]Command{
		"gstatus": {Description: "Show Git working tree status", Executable: "git", Args: []string{"status", "--short"}},
		"gdiff":   {Description: "Show unstaged Git changes", Executable: "git", Args: []string{"diff"}},
		"glog":    {Description: "Show recent commits", Executable: "git", Args: []string{"log", "-5", "--oneline"}},
		"gbranch": {Description: "Show current Git branch", Executable: "git", Args: []string{"branch", "--show-current"}},
		"gremote": {Description: "List Git remotes", Executable: "git", Args: []string{"remote", "-v"}},
		"gstash":  {Description: "List Git stashes", Executable: "git", Args: []string{"stash", "list"}},
		"goenv":   {Description: "Show Go environment", Executable: "go", Args: []string{"env", "GOPATH", "GOMOD", "GOVERSION"}},
		"gtest":   {Description: "Run all Go tests", Executable: "go", Args: []string{"test", "./..."}},
		"gvet":    {Description: "Run Go static analysis", Executable: "go", Args: []string{"vet", "./..."}},
		"gexport": {Description: "Export recent Git history", Executable: "git log --oneline -50 > history.txt"},
	}}
}

func Initialize(path string) (bool, error) {
	if strings.TrimSpace(path) == "" {
		resolved, err := ConfigPath()
		if err != nil {
			return false, err
		}
		path = resolved
	}

	if _, err := os.Lstat(path); err == nil {
		return false, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return false, fmt.Errorf("check custom commands config %s: %w", path, err)
	}

	parent := filepath.Dir(path)
	if err := os.MkdirAll(parent, 0o755); err != nil {
		return false, fmt.Errorf("create custom commands directory %s: %w", parent, err)
	}

	cfg := DefaultConfig()
	if err := Validate(cfg); err != nil {
		return false, err
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return false, fmt.Errorf("encode custom commands config: %w", err)
	}
	data = append(data, '\n')

	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if errors.Is(err, os.ErrExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("create custom commands config %s: %w", path, err)
	}

	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(path)
		}
	}()
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return false, fmt.Errorf("write custom commands config %s: %w", path, err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return false, fmt.Errorf("sync custom commands config %s: %w", path, err)
	}
	if err := file.Close(); err != nil {
		return false, fmt.Errorf("close custom commands config %s: %w", path, err)
	}
	ok = true
	return true, nil
}

func Load(path string) (Config, error) {
	if strings.TrimSpace(path) == "" {
		resolved, err := ConfigPath()
		if err != nil {
			return Config{}, err
		}
		path = resolved
	}
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return Config{Commands: map[string]Command{}}, nil
	}
	if err != nil {
		return Config{}, fmt.Errorf("read custom commands config %s: %w", path, err)
	}
	if duplicate, err := duplicateCommandName(data); err != nil {
		return Config{}, fmt.Errorf("invalid JSON in %s: %w", path, err)
	} else if duplicate != "" {
		return Config{}, fmt.Errorf("invalid JSON in %s: duplicate custom command name %q", path, duplicate)
	}
	if duplicate, err := duplicateJSONObjectField(data); err != nil {
		return Config{}, fmt.Errorf("invalid JSON in %s: %w", path, err)
	} else if duplicate != "" {
		return Config{}, fmt.Errorf("invalid JSON in %s: duplicate field %q", path, duplicate)
	}
	var rawConfig struct {
		Commands map[string]json.RawMessage `json:"commands"`
	}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&rawConfig); err != nil {
		return Config{}, fmt.Errorf("invalid JSON in %s: %w", path, err)
	}
	if err := ensureSingleJSONDocument(decoder); err != nil {
		return Config{}, fmt.Errorf("invalid JSON in %s: %w", path, err)
	}
	cfg := Config{Commands: make(map[string]Command), InvalidCommands: make(map[string]string)}
	for name, rawDefinition := range rawConfig.Commands {
		definition, err := decodeCommandDefinition(rawDefinition)
		if err != nil {
			cfg.InvalidCommands[name] = err.Error()
			continue
		}
		cfg.Commands[name] = definition
	}
	return cfg, nil
}

func decodeCommandDefinition(data json.RawMessage) (Command, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 || trimmed[0] != '{' {
		return Command{}, errors.New("definition must be a JSON object")
	}
	if duplicate, err := duplicateJSONObjectField(trimmed); err != nil {
		return Command{}, err
	} else if duplicate != "" {
		return Command{}, fmt.Errorf("duplicate field %q", duplicate)
	}
	decoder := json.NewDecoder(bytes.NewReader(trimmed))
	decoder.DisallowUnknownFields()
	var definition Command
	if err := decoder.Decode(&definition); err != nil {
		return Command{}, err
	}
	if err := ensureSingleJSONDocument(decoder); err != nil {
		return Command{}, err
	}
	return definition, nil
}

// duplicateJSONObjectField checks duplicate keys in one JSON object without
// descending into nested values. It is used for the config envelope and each
// command definition separately so one bad definition can be isolated.
func duplicateJSONObjectField(data []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil {
		return "", err
	}
	opening, ok := first.(json.Delim)
	if !ok || opening != '{' {
		return "", nil
	}
	seen := make(map[string]bool)
	for decoder.More() {
		token, err := decoder.Token()
		if err != nil {
			return "", err
		}
		key, ok := token.(string)
		if !ok {
			return "", errors.New("object key is not a string")
		}
		if seen[key] {
			return key, nil
		}
		seen[key] = true
		var value json.RawMessage
		if err := decoder.Decode(&value); err != nil {
			return "", err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return "", err
	}
	return "", nil
}

func duplicateCommandName(data []byte) (string, error) {
	decoder := json.NewDecoder(bytes.NewReader(data))
	first, err := decoder.Token()
	if err != nil {
		return "", err
	}
	opening, ok := first.(json.Delim)
	if !ok || opening != '{' {
		return "", nil
	}
	for decoder.More() {
		keyToken, err := decoder.Token()
		if err != nil {
			return "", err
		}
		key, _ := keyToken.(string)
		if key != "commands" {
			var value any
			if err := decoder.Decode(&value); err != nil {
				return "", err
			}
			continue
		}
		opening, err := decoder.Token()
		if err != nil {
			return "", err
		}
		commandsOpening, ok := opening.(json.Delim)
		if !ok || commandsOpening != '{' {
			return "", nil
		}
		names := make(map[string]bool)
		for decoder.More() {
			nameToken, err := decoder.Token()
			if err != nil {
				return "", err
			}
			name, _ := nameToken.(string)
			if names[name] {
				return name, nil
			}
			names[name] = true
			var raw json.RawMessage
			if err := decoder.Decode(&raw); err != nil {
				return "", err
			}
		}
		if _, err := decoder.Token(); err != nil {
			return "", err
		}
	}
	if _, err := decoder.Token(); err != nil {
		return "", err
	}
	return "", nil
}

func ensureSingleJSONDocument(decoder *json.Decoder) error {
	var extra any
	if err := decoder.Decode(&extra); err == io.EOF {
		return nil
	} else if err != nil {
		return err
	}
	return errors.New("configuration contains multiple JSON documents")
}

func Validate(cfg Config) error {
	issues := make([]string, 0, len(cfg.InvalidCommands)+len(cfg.Commands))
	names := make([]string, 0, len(cfg.InvalidCommands)+len(cfg.Commands))
	for name := range cfg.InvalidCommands {
		names = append(names, name)
	}
	for name := range cfg.Commands {
		names = append(names, name)
	}
	sort.Strings(names)
	seen := make(map[string]bool, len(names))
	for _, name := range names {
		if seen[name] {
			continue
		}
		seen[name] = true
		if message, invalid := cfg.InvalidCommands[name]; invalid {
			issues = append(issues, fmt.Sprintf("custom command %q: %s", name, message))
			continue
		}
		if err := ValidateCommand(name, cfg.Commands[name]); err != nil {
			issues = append(issues, err.Error())
		}
	}
	if len(issues) > 0 {
		return errors.New(strings.Join(issues, "\n"))
	}
	return nil
}

func ValidateCommand(name string, definition Command) error {
	if !namePattern.MatchString(name) {
		return fmt.Errorf("invalid custom command name %q: use letters, digits, '_' or '-', starting with a letter", name)
	}
	executable := strings.TrimSpace(definition.Executable)
	if executable == "" {
		return fmt.Errorf("custom command %q has no executable", name)
	}
	if strings.IndexByte(executable, 0) >= 0 {
		return fmt.Errorf("custom command %q has an invalid executable", name)
	}
	for i, arg := range definition.Args {
		if strings.IndexByte(arg, 0) >= 0 {
			return fmt.Errorf("custom command %q has an invalid argument at index %d", name, i)
		}
	}
	if strings.IndexByte(definition.Output, 0) >= 0 {
		return fmt.Errorf("custom command %q has an invalid output path", name)
	}
	return nil
}

func Write(path string, cfg Config) error {
	if err := Validate(cfg); err != nil {
		return err
	}
	if strings.TrimSpace(path) == "" {
		resolved, err := ConfigPath()
		if err != nil {
			return err
		}
		path = resolved
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create custom commands directory: %w", err)
	}
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return fmt.Errorf("encode custom commands config: %w", err)
	}
	data = append(data, '\n')

	tmp, err := os.CreateTemp(filepath.Dir(path), ".cmdr-commands-*.tmp")
	if err != nil {
		return fmt.Errorf("create temporary config: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("set temporary config permissions: %w", err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("write temporary config: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("sync temporary config: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("close temporary config: %w", err)
	}

	if _, err := os.Stat(path); err == nil {
		backupPath := path + ".bak"
		if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("prepare config backup %s: %w", backupPath, err)
		}
		if err := os.Rename(path, backupPath); err != nil {
			return fmt.Errorf("backup config %s: %w", path, err)
		}
		if err := os.Rename(tmpPath, path); err != nil {
			_ = os.Rename(backupPath, path)
			return fmt.Errorf("replace config %s: %w", path, err)
		}
		if err := os.Remove(backupPath); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("config replaced but backup could not be removed: %s: %w", backupPath, err)
		}
	} else if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("save config %s: %w", path, err)
	}
	return nil
}

func Execute(definition Command, args []string, stdout, stderr io.Writer, workingDir string, stdin ...io.Reader) error {
	var input io.Reader = os.Stdin
	if len(stdin) > 0 && stdin[0] != nil {
		input = stdin[0]
	}
	return ExecuteWithStdin(definition, args, stdout, stderr, workingDir, input)
}

func ExecuteWithStdin(definition Command, args []string, stdout, stderr io.Writer, workingDir string, stdin io.Reader) error {
	if strings.TrimSpace(definition.Executable) == "" {
		return errors.New("custom command executable is required")
	}

	var cmd *exec.Cmd
	if len(definition.Args) > 0 {
		commandArgs := append([]string(nil), definition.Args...)
		commandArgs = append(commandArgs, args...)
		cmd = exec.Command(definition.Executable, commandArgs...)
	} else {
		if len(args) > 0 {
			return errors.New("runtime arguments cannot be appended to a shell command; quote arguments in the command configuration")
		}
		if runtime.GOOS == "windows" {
			cmd = exec.Command("cmd.exe", "/C", definition.Executable)
		} else {
			cmd = exec.Command("/bin/sh", "-c", definition.Executable)
		}
	}
	cmd.Dir = workingDir
	if stdin == nil {
		cmd.Stdin = os.Stdin
	} else {
		cmd.Stdin = stdin
	}

	if strings.TrimSpace(definition.Output) != "" {
		outputPath := filepath.Clean(definition.Output)
		if !filepath.IsAbs(outputPath) {
			outputPath = filepath.Join(workingDir, outputPath)
		}
		if _, err := os.Stat(outputPath); err == nil {
			return fmt.Errorf("custom command output already exists: %s", outputPath)
		} else if !os.IsNotExist(err) {
			return fmt.Errorf("check custom command output %s: %w", outputPath, err)
		}
		if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
			return fmt.Errorf("create custom command output directory: %w", err)
		}
		tmp, err := os.CreateTemp(filepath.Dir(outputPath), ".cmdr-output-*.tmp")
		if err != nil {
			return fmt.Errorf("create temporary custom command output: %w", err)
		}
		tmpPath := tmp.Name()
		defer func() { _ = os.Remove(tmpPath) }()
		cmd.Stdout = tmp
		cmd.Stderr = stderr
		if err := cmd.Run(); err != nil {
			_ = tmp.Close()
			return formatExecError(err)
		}
		if err := tmp.Sync(); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("sync custom command output: %w", err)
		}
		if err := tmp.Close(); err != nil {
			return fmt.Errorf("close custom command output: %w", err)
		}
		if err := os.Link(tmpPath, outputPath); err != nil {
			if os.IsExist(err) {
				return fmt.Errorf("custom command output already exists: %s", outputPath)
			}
			return fmt.Errorf("save custom command output %s: %w", outputPath, err)
		}
		return nil
	}

	cmd.Stdout = stdout
	cmd.Stderr = stderr
	if err := cmd.Run(); err != nil {
		return formatExecError(err)
	}
	return nil
}

type ProcessError struct {
	Code int
	Err  error
}

func (e *ProcessError) Error() string {
	if e.Code >= 0 {
		return fmt.Sprintf("custom command exited with code %d", e.Code)
	}
	return fmt.Sprintf("execute custom command: %v", e.Err)
}

func formatExecError(err error) error {
	if exitErr, ok := errors.AsType[*exec.ExitError](err); ok {
		return &ProcessError{Code: exitErr.ExitCode(), Err: err}
	}
	return &ProcessError{Code: -1, Err: err}
}
