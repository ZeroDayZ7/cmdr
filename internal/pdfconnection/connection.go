package pdfconnection

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"gopkg.in/yaml.v3"
)

const DefaultConfig = `# CMDR PDF Connection
# Kolejność plików określa kolejność dokumentów w wynikowym PDF.

extension: pdf

output: combined.pdf

files:
  - "00"
  - "01"
  - "02"
`

type Config struct {
	Extension string   `yaml:"extension"`
	Output    string   `yaml:"output"`
	Files     []string `yaml:"files"`
}

type Result struct {
	OutputPath  string
	InputPaths  []string
	InputPages  []int
	OutputPages int
}

func Init(configPath string, force bool) (string, error) {
	configPath, err := filepath.Abs(configPath)
	if err != nil {
		return "", fmt.Errorf("resolve connection config path: %w", err)
	}
	if _, err := os.Lstat(configPath); err == nil && !force {
		return "", fmt.Errorf("connection config already exists: %s (use --force to replace it)", configPath)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("check connection config: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(configPath), 0o755); err != nil {
		return "", fmt.Errorf("create connection config directory: %w", err)
	}
	candidate, err := os.CreateTemp(filepath.Dir(configPath), ".cmdr-connection-*.yaml")
	if err != nil {
		return "", fmt.Errorf("create connection config candidate: %w", err)
	}
	candidatePath := candidate.Name()
	if _, err := candidate.WriteString(DefaultConfig); err != nil {
		_ = candidate.Close()
		_ = os.Remove(candidatePath)
		return "", fmt.Errorf("write connection config: %w", err)
	}
	if err := candidate.Close(); err != nil {
		_ = os.Remove(candidatePath)
		return "", fmt.Errorf("close connection config: %w", err)
	}
	if err := replaceFile(candidatePath, configPath); err != nil {
		_ = os.Remove(candidatePath)
		return "", fmt.Errorf("install connection config: %w", err)
	}
	return configPath, nil
}

func Build(configPath string, force bool) (Result, error) {
	configPath, err := filepath.Abs(configPath)
	if err != nil {
		return Result{}, fmt.Errorf("resolve connection config path: %w", err)
	}
	info, err := os.Stat(configPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return Result{}, fmt.Errorf("connection config does not exist: %s", configPath)
		}
		return Result{}, fmt.Errorf("access connection config: %w", err)
	}
	if !info.Mode().IsRegular() {
		return Result{}, fmt.Errorf("connection config is not a regular file: %s", configPath)
	}

	data, err := os.ReadFile(configPath)
	if err != nil {
		return Result{}, fmt.Errorf("read connection config %s: %w", configPath, err)
	}
	var cfg Config
	decoder := yaml.NewDecoder(bytes.NewReader(data))
	decoder.KnownFields(true)
	if err := decoder.Decode(&cfg); err != nil {
		return Result{}, fmt.Errorf("invalid YAML in %s: %w", configPath, err)
	}
	if err := validateConfig(cfg); err != nil {
		return Result{}, fmt.Errorf("invalid connection config %s: %w", configPath, err)
	}

	configDir := filepath.Dir(configPath)
	inputPaths := make([]string, 0, len(cfg.Files))
	inputPages := make([]int, 0, len(cfg.Files))
	for _, name := range cfg.Files {
		name = strings.TrimSpace(name)
		if name == "" {
			return Result{}, fmt.Errorf("invalid connection config %s: files contains an empty entry", configPath)
		}
		path := name
		if filepath.Ext(path) == "" {
			path += "." + cfg.Extension
		}
		if !filepath.IsAbs(path) {
			path = filepath.Join(configDir, filepath.FromSlash(path))
		}
		path = filepath.Clean(path)
		inputInfo, err := os.Stat(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return Result{}, fmt.Errorf("missing input PDF: %s", path)
			}
			return Result{}, fmt.Errorf("access input PDF %s: %w", path, err)
		}
		if !inputInfo.Mode().IsRegular() {
			return Result{}, fmt.Errorf("input PDF is not a regular file: %s", path)
		}
		conf := model.NewDefaultConfiguration()
		if err := api.ValidateFile(path, conf); err != nil {
			return Result{}, fmt.Errorf("invalid PDF %s: %w", path, err)
		}
		pages, err := api.PageCountFile(path)
		if err != nil {
			return Result{}, fmt.Errorf("cannot read PDF %s: %w", path, err)
		}
		if pages < 1 {
			return Result{}, fmt.Errorf("PDF contains no pages: %s", path)
		}
		inputPaths = append(inputPaths, path)
		inputPages = append(inputPages, pages)
	}

	outputPath := strings.TrimSpace(cfg.Output)
	if !filepath.IsAbs(outputPath) {
		outputPath = filepath.Join(configDir, filepath.FromSlash(outputPath))
	}
	outputPath = filepath.Clean(outputPath)
	if !strings.EqualFold(filepath.Ext(outputPath), ".pdf") {
		return Result{}, fmt.Errorf("invalid connection output path %s: output must end with .pdf", outputPath)
	}
	if err := os.MkdirAll(filepath.Dir(outputPath), 0o755); err != nil {
		return Result{}, fmt.Errorf("create output directory: %w", err)
	}
	if _, err := os.Lstat(outputPath); err == nil && !force {
		return Result{}, fmt.Errorf("output PDF already exists: %s (use --force to replace it)", outputPath)
	} else if err != nil && !errors.Is(err, os.ErrNotExist) {
		return Result{}, fmt.Errorf("check output PDF: %w", err)
	}

	candidate, err := os.CreateTemp(filepath.Dir(outputPath), ".cmdr-connection-*.pdf")
	if err != nil {
		return Result{}, fmt.Errorf("create candidate PDF: %w", err)
	}
	candidatePath := candidate.Name()
	if err := candidate.Close(); err != nil {
		_ = os.Remove(candidatePath)
		return Result{}, fmt.Errorf("close candidate PDF: %w", err)
	}
	if err := os.Remove(candidatePath); err != nil {
		return Result{}, fmt.Errorf("prepare candidate PDF path: %w", err)
	}
	defer func() { _ = os.Remove(candidatePath) }()

	conf := model.NewDefaultConfiguration()
	if err := api.MergeCreateFile(inputPaths, candidatePath, false, conf); err != nil {
		return Result{}, fmt.Errorf("merge PDFs: %w", err)
	}
	if err := api.ValidateFile(candidatePath, conf); err != nil {
		return Result{}, fmt.Errorf("merged PDF is invalid: %w", err)
	}
	outputPages, err := api.PageCountFile(candidatePath)
	if err != nil {
		return Result{}, fmt.Errorf("count merged PDF pages: %w", err)
	}
	expectedPages := 0
	for _, pages := range inputPages {
		expectedPages += pages
	}
	if outputPages != expectedPages {
		return Result{}, fmt.Errorf("merged PDF page count mismatch: got %d, expected %d", outputPages, expectedPages)
	}
	if err := replaceFile(candidatePath, outputPath); err != nil {
		return Result{}, fmt.Errorf("install merged PDF: %w", err)
	}

	return Result{
		OutputPath:  outputPath,
		InputPaths:  inputPaths,
		InputPages:  inputPages,
		OutputPages: outputPages,
	}, nil
}

func validateConfig(cfg Config) error {
	cfg.Extension = strings.ToLower(strings.TrimSpace(cfg.Extension))
	if cfg.Extension == "" {
		cfg.Extension = "pdf"
	}
	if cfg.Extension != "pdf" {
		return fmt.Errorf("unsupported extension %q (only pdf is supported)", cfg.Extension)
	}
	if strings.TrimSpace(cfg.Output) == "" {
		return fmt.Errorf("output is required")
	}
	if len(cfg.Files) == 0 {
		return fmt.Errorf("files must contain at least one entry")
	}
	return nil
}

func replaceFile(source, destination string) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0o755); err != nil {
		return err
	}
	backup, err := os.CreateTemp(filepath.Dir(destination), ".cmdr-backup-*")
	if err != nil {
		return err
	}
	backupPath := backup.Name()
	if err := backup.Close(); err != nil {
		_ = os.Remove(backupPath)
		return err
	}
	if err := os.Remove(backupPath); err != nil {
		return err
	}

	hadDestination := false
	if _, err := os.Lstat(destination); err == nil {
		if err := os.Rename(destination, backupPath); err != nil {
			return err
		}
		hadDestination = true
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := os.Rename(source, destination); err != nil {
		if hadDestination {
			_ = os.Rename(backupPath, destination)
		}
		return err
	}
	if hadDestination {
		_ = os.Remove(backupPath)
	}
	return nil
}
