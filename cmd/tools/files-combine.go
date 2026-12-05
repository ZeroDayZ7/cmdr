package tools

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/spf13/cobra"
	"github.com/zerodayz7/cmdr/internal/profiles"
	"github.com/zerodayz7/cmdr/internal/utils"
)

type filesCombineOptions struct {
	outputFile  string
	extensions  string
	excludeDirs string
	includeDirs string
}

// #region NewFilesCombineCmd
func NewFilesCombineCmd() *cobra.Command {
	options := filesCombineOptions{outputFile: "combined.txt"}
	cmd := &cobra.Command{
		Use:     "files-combine",
		Aliases: []string{"fc", "combine-files"},
		Short:   "Combine contents of files based on detected project profile",
		RunE: func(cmd *cobra.Command, args []string) error {
			return runFilesCombine(cmd, options)
		},
	}

	cmd.Flags().StringVarP(&options.extensions, "extensions", "e", "", "Override: Comma-separated extensions (e.g. go,proto)")
	cmd.Flags().StringVarP(&options.outputFile, "name", "n", "combined.txt", "Name of the output file")
	cmd.Flags().StringVarP(&options.excludeDirs, "exclude", "x", "", "Override: Additional directories to exclude")
	cmd.Flags().StringVarP(&options.includeDirs, "dir", "d", "", "Target directories to scan, comma-separated (e.g. internal/profiles,pkg)")
	return cmd
}

// #region runFilesCombine
func runFilesCombine(cmd *cobra.Command, options filesCombineOptions) error {
	cfg, err := profiles.LoadConfigWithOutput(cmd.OutOrStdout())
	if err != nil {
		return err
	}

	currDir, _ := os.Getwd()
	activeProfile := profiles.DetectProjectProfile(currDir, cfg)

	finalExtensions := prepareExtensions(activeProfile, options)
	ignoredItems := prepareIgnored(cfg, activeProfile, options)

	if activeProfile != nil {
		if _, err := fmt.Fprintf(cmd.OutOrStdout(), "Detected profile: %s\n", activeProfile.Name); err != nil {
			return err
		}
	}

	// Ustalamy punkty startowe dla skanowania
	targets := []string{"."}
	if options.includeDirs != "" {
		targets = utils.ParseCommaSeparated(options.includeDirs)
	}

	file, err := os.Create(options.outputFile)
	if err != nil {
		return err
	}

	writer := bufio.NewWriter(file)

	// Iterujemy po każdym wskazanym katalogu docelowym
	for _, target := range targets {
		// Czyścimy ścieżkę (np. usuwamy zbędne slashe na końcu)
		targetClean := filepath.Clean(target)

		// Sprawdzamy czy katalog w ogóle istnieje, żeby nie wywalić się w połowie zapisu
		if _, err := os.Stat(targetClean); os.IsNotExist(err) {
			if _, err := fmt.Fprintf(cmd.ErrOrStderr(), "Warning: Target directory does not exist: %s\n", targetClean); err != nil {
				return err
			}
			continue
		}

		err = filepath.Walk(targetClean, func(path string, info os.FileInfo, err error) error {
			if err != nil {
				return err
			}

			name := info.Name()

			if info.IsDir() {
				// Bezpieczne sprawdzanie ignorowanych folderów niezależnie od głębokości ścieżki
				if isIgnored(name, ignoredItems) {
					return filepath.SkipDir
				}
				return nil
			}

			ext := strings.ToLower(filepath.Ext(path))
			if !isAllowed(ext, name, finalExtensions, activeProfile) {
				return nil
			}

			// Przekazujemy 'path' zamiast 'name' do nagłówka pliku,
			// aby w pliku wynikowym było widać pełną ścieżkę (np. internal/profiles/file.go)
			return writeFileContent(writer, path, path, cmd.ErrOrStderr())
		})

		if err != nil {
			return err
		}
	}

	if err := writer.Flush(); err != nil {
		_ = file.Close()
		return fmt.Errorf("failed to flush writer: %w", err)
	}
	if err := file.Close(); err != nil {
		return fmt.Errorf("failed to close combined file: %w", err)
	}

	if _, err := fmt.Fprintf(cmd.OutOrStdout(), "✅ Finished! Combined into: %s\n", options.outputFile); err != nil {
		return fmt.Errorf("write files-combine status: %w", err)
	}
	return nil
}

// #region prepareExtensions
func prepareExtensions(p *profiles.Profile, options filesCombineOptions) []string {
	if options.extensions != "" {
		return utils.ParseCommaSeparated(options.extensions)
	}
	if p != nil {
		return p.Extensions
	}
	return []string{".ts", ".tsx", ".jsx", ".json"}
}

// #region prepareIgnored
func prepareIgnored(cfg *profiles.Config, p *profiles.Profile, options filesCombineOptions) []string {
	list := cfg.Global.Ignore
	if p != nil {
		list = append(list, p.Ignore...)
	}
	if options.excludeDirs != "" {
		list = append(list, utils.ParseCommaSeparated(options.excludeDirs)...)
	}
	return list
}

// #region isIgnored
func isIgnored(name string, ignoredList []string) bool {
	return slices.Contains(ignoredList, name)
}

// #region isAllowed
func isAllowed(ext, name string, allowedExts []string, p *profiles.Profile) bool {
	found := false
	for _, e := range allowedExts {
		if strings.TrimPrefix(e, ".") == strings.TrimPrefix(ext, ".") {
			found = true
			break
		}
	}
	if !found {
		return false
	}

	// Twarde zabezpieczenie dla plików generowanych w ekosystemie Flutter/Dart
	if strings.HasSuffix(name, ".g.dart") || strings.HasSuffix(name, ".freezed.dart") {
		return false
	}

	if p != nil && len(p.Generated) > 0 {
		for _, gen := range p.Generated {
			if strings.HasSuffix(name, gen) {
				return false
			}
		}
	}

	return true
}

// #region writeFileContent
func writeFileContent(w *bufio.Writer, path, headerName string, stderr io.Writer) error {
	content, err := os.ReadFile(path)
	if err != nil {
		if _, writeErr := fmt.Fprintf(stderr, "Warning: could not read file %s: %v\n", path, err); writeErr != nil {
			return fmt.Errorf("write read-file warning: %w", writeErr)
		}
		return nil
	}

	if _, err := fmt.Fprintf(w, "───────────── %s ─────────────\n", headerName); err != nil {
		return fmt.Errorf("failed to write header for %s: %w", headerName, err)
	}

	if _, err := w.Write(content); err != nil {
		return fmt.Errorf("failed to write content of %s: %w", headerName, err)
	}

	if _, err := w.WriteString("\n\n"); err != nil {
		return fmt.Errorf("failed to write separator after %s: %w", headerName, err)
	}

	return nil
}
