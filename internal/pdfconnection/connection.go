package pdfconnection

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"gopkg.in/yaml.v3"
)

const DefaultConfig = `# CMDR PDF Connection
# Kolejność plików określa kolejność dokumentów w wynikowym PDF.

extension: pdf

output: combined.pdf

files:
  - name: Wprowadzenie
    file: "00"
  - name: Dokument techniczny
    file: "01"
  - file: "02"
`

type Config struct {
	Extension string      `yaml:"extension"`
	Output    string      `yaml:"output"`
	Files     []FileEntry `yaml:"files"`
}

type FileEntry struct {
	Name       string
	File       string
	HasName    bool
	Structured bool
}

// UnmarshalYAML accepts both the legacy scalar form and the named mapping form.
func (entry *FileEntry) UnmarshalYAML(node *yaml.Node) error {
	if node == nil {
		return fmt.Errorf("file entry must not be null")
	}
	switch node.Kind {
	case yaml.ScalarNode:
		if node.Tag == "!!null" {
			return fmt.Errorf("file entry must not be null")
		}
		entry.File = node.Value
		return nil
	case yaml.MappingNode:
		entry.Structured = true
		if len(node.Content)%2 != 0 {
			return fmt.Errorf("file entry must be a mapping of name/file fields")
		}
		seen := make(map[string]bool, len(node.Content)/2)
		for i := 0; i < len(node.Content); i += 2 {
			keyNode, valueNode := node.Content[i], node.Content[i+1]
			if keyNode.Kind != yaml.ScalarNode || keyNode.Tag != "!!str" {
				return fmt.Errorf("file entry keys must be strings")
			}
			key := keyNode.Value
			if seen[key] {
				return fmt.Errorf("file entry contains duplicate %q field", key)
			}
			seen[key] = true
			if key != "name" && key != "file" {
				return fmt.Errorf("file entry contains unknown field %q", key)
			}
			if valueNode.Kind != yaml.ScalarNode || valueNode.Tag == "!!null" {
				return fmt.Errorf("file entry field %q must be a non-null scalar", key)
			}
			switch key {
			case "name":
				entry.Name = valueNode.Value
				entry.HasName = true
			case "file":
				entry.File = valueNode.Value
			}
		}
		if !seen["file"] {
			return fmt.Errorf("file entry requires a file field")
		}
		return nil
	default:
		return fmt.Errorf("file entry must be a scalar path or a name/file mapping")
	}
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
	bookmarkTitles := make([]string, 0, len(cfg.Files))
	needsDocumentBookmarks := false
	for _, entry := range cfg.Files {
		name := strings.TrimSpace(entry.File)
		if name == "" {
			return Result{}, fmt.Errorf("invalid connection config %s: files contains an empty entry", configPath)
		}
		if entry.HasName && strings.TrimSpace(entry.Name) == "" {
			return Result{}, fmt.Errorf("invalid connection config %s: file %q has an empty name", configPath, name)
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
		if entry.HasName {
			bookmarkTitles = append(bookmarkTitles, strings.TrimSpace(entry.Name))
		} else {
			bookmarkTitles = append(bookmarkTitles, filepath.Base(path))
		}
		needsDocumentBookmarks = needsDocumentBookmarks || entry.Structured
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
	if needsDocumentBookmarks {
		if err := applyDocumentBookmarks(candidatePath, inputPaths, bookmarkTitles, inputPages); err != nil {
			return Result{}, fmt.Errorf("apply document bookmark names: %w", err)
		}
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
	for i, entry := range cfg.Files {
		if strings.TrimSpace(entry.File) == "" {
			return fmt.Errorf("files entry %d requires a non-empty file", i+1)
		}
		if entry.HasName && strings.TrimSpace(entry.Name) == "" {
			return fmt.Errorf("files entry %d name must not be empty", i+1)
		}
	}
	return nil
}

func applyDocumentBookmarks(pdfPath string, inputPaths, titles []string, pageCounts []int) error {
	if len(inputPaths) != len(titles) || len(pageCounts) != len(titles) {
		return fmt.Errorf("got %d input paths, %d names, and %d page counts", len(inputPaths), len(titles), len(pageCounts))
	}
	bookmarks := make([]pdfcpu.Bookmark, 0, len(titles))
	expectedPage := 1
	for i, inputPath := range inputPaths {
		input, err := os.Open(inputPath)
		if err != nil {
			return fmt.Errorf("open source PDF %s bookmarks: %w", inputPath, err)
		}
		sourceBookmarks, bookmarkErr := api.Bookmarks(input, model.NewDefaultConfiguration())
		closeErr := input.Close()
		if bookmarkErr != nil {
			return fmt.Errorf("read source PDF %s bookmarks: %w", inputPath, bookmarkErr)
		}
		if closeErr != nil {
			return fmt.Errorf("close source PDF %s bookmarks: %w", inputPath, closeErr)
		}
		bookmarks = append(bookmarks, pdfcpu.Bookmark{
			Title: titles[i], PageFrom: expectedPage,
			Kids: shiftBookmarks(sourceBookmarks, expectedPage-1),
		})
		expectedPage += pageCounts[i]
	}

	candidate, err := os.CreateTemp(filepath.Dir(pdfPath), ".cmdr-connection-bookmarks-*.pdf")
	if err != nil {
		return fmt.Errorf("create bookmark candidate: %w", err)
	}
	candidatePath := candidate.Name()
	if err := candidate.Close(); err != nil {
		_ = os.Remove(candidatePath)
		return fmt.Errorf("close bookmark candidate: %w", err)
	}
	if err := os.Remove(candidatePath); err != nil {
		return fmt.Errorf("prepare bookmark candidate: %w", err)
	}
	defer func() { _ = os.Remove(candidatePath) }()

	if err := api.AddBookmarksFile(pdfPath, candidatePath, bookmarks, true, model.NewDefaultConfiguration()); err != nil {
		return fmt.Errorf("write named PDF bookmarks: %w", err)
	}
	if err := api.ValidateFile(candidatePath, model.NewDefaultConfiguration()); err != nil {
		return fmt.Errorf("PDF with named bookmarks is invalid: %w", err)
	}
	pages, err := api.PageCountFile(candidatePath)
	if err != nil {
		return fmt.Errorf("count pages after bookmark update: %w", err)
	}
	expectedPages := 0
	for _, count := range pageCounts {
		expectedPages += count
	}
	if pages != expectedPages {
		return fmt.Errorf("bookmark update changed page count: got %d, expected %d", pages, expectedPages)
	}
	if err := replaceFile(candidatePath, pdfPath); err != nil {
		return fmt.Errorf("install PDF with named bookmarks: %w", err)
	}
	return nil
}

func shiftBookmarks(bookmarks []pdfcpu.Bookmark, offset int) []pdfcpu.Bookmark {
	for i := range bookmarks {
		bookmarks[i].PageFrom += offset
		if bookmarks[i].PageThru > 0 {
			bookmarks[i].PageThru += offset
		}
		bookmarks[i].Kids = shiftBookmarks(bookmarks[i].Kids, offset)
	}
	return bookmarks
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
