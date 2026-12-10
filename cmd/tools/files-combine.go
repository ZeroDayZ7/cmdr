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
	"github.com/zerodayz7/cmdr/internal/annotate_origin"
	"github.com/zerodayz7/cmdr/internal/profiles"
	"github.com/zerodayz7/cmdr/internal/utils"
)

type filesCombineOptions struct {
	outputFile  string
	extensions  string
	excludeDirs string
	includeDirs string
	fileList    string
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
	cmd.Flags().StringVarP(&options.fileList, "file", "f", "", "Read files from a project-root text list (default: zmienione-pliki.txt)")
	cmd.Flags().Lookup("file").NoOptDefVal = "zmienione-pliki.txt"
	return cmd
}

// #region runFilesCombine
func runFilesCombine(cmd *cobra.Command, options filesCombineOptions) (retErr error) {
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

	var targets []string
	var listedFiles []string
	var projectRoot string
	if options.fileList != "" {
		projectRoot, err = findFilesCombineProjectRoot(currDir)
		if err != nil {
			return fmt.Errorf("cannot determine project root for file list: %w", err)
		}
		listedFiles, err = readFilesCombineList(projectRoot, options.fileList, cmd.ErrOrStderr())
		if err != nil {
			return err
		}
	} else if options.includeDirs != "" {
		targets = utils.ParseCommaSeparated(options.includeDirs)
	} else {
		targets = []string{"."}
	}

	file, err := os.Create(options.outputFile)
	if err != nil {
		return err
	}
	fileClosed := false
	defer func() {
		if fileClosed {
			return
		}
		if err := file.Close(); err != nil && retErr == nil {
			retErr = fmt.Errorf("failed to close combined file: %w", err)
		}
	}()

	writer := bufio.NewWriter(file)

	if options.fileList != "" {
		for _, path := range listedFiles {
			name := filepath.Base(path)
			ext := strings.ToLower(filepath.Ext(path))
			if !isAllowed(ext, name, finalExtensions, activeProfile) {
				continue
			}
			if isPathIgnored(projectRoot, path, ignoredItems, options.includeDirs) {
				continue
			}
			rel, relErr := filepath.Rel(projectRoot, path)
			if relErr != nil {
				rel = path
			}
			if err := writeFileContent(writer, path, filepath.ToSlash(rel), cmd.ErrOrStderr()); err != nil {
				return err
			}
		}
	} else {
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
	}

	if err := writer.Flush(); err != nil {
		return fmt.Errorf("failed to flush writer: %w", err)
	}
	fileClosed = true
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

// #region findFilesCombineProjectRoot
func findFilesCombineProjectRoot(startPath string) (string, error) {
	root, err := annotate_origin.FindProjectRoot(startPath, annotate_origin.Config{})
	if err != nil {
		return "", err
	}
	return filepath.Abs(root)
}

// #region readFilesCombineList
func readFilesCombineList(projectRoot, fileListPath string, stderr io.Writer) ([]string, error) {
	listName := strings.TrimSpace(fileListPath)
	if listName == "" {
		listName = "zmienione-pliki.txt"
	}

	projectRootAbs, err := filepath.Abs(projectRoot)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project root %q: %w", projectRoot, err)
	}
	projectRootAbs = filepath.Clean(projectRootAbs)

	resolvedRoot, err := filepath.EvalSymlinks(projectRootAbs)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve project root %q: %w", projectRootAbs, err)
	}
	resolvedRoot = filepath.Clean(resolvedRoot)

	normalizedListName := normalizeFilesCombineSeparators(listName)
	var listPath string
	if filepath.IsAbs(normalizedListName) {
		listPath = filepath.Clean(normalizedListName)
	} else {
		listPath = filepath.Join(projectRootAbs, normalizedListName)
	}

	lexicalInside, err := pathWithinRoot(projectRootAbs, listPath)
	if err != nil {
		return nil, fmt.Errorf("cannot validate file list path %q: %w", listPath, err)
	}
	if !lexicalInside {
		return nil, fmt.Errorf("file list %q is outside project root %q", listPath, projectRootAbs)
	}

	info, err := os.Lstat(listPath)
	if err != nil {
		return nil, fmt.Errorf("file list %q could not be opened: %w", listPath, err)
	}
	if info.IsDir() {
		return nil, fmt.Errorf("file list %q is a directory, not a text file", listPath)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return nil, fmt.Errorf("file list %q must not be a symlink", listPath)
	}

	evaluatedList, err := filepath.EvalSymlinks(listPath)
	if err != nil {
		return nil, fmt.Errorf("cannot resolve file list %q: %w", listPath, err)
	}
	evaluatedList = filepath.Clean(evaluatedList)
	canonicalInside, err := pathWithinRoot(resolvedRoot, evaluatedList)
	if err != nil {
		return nil, fmt.Errorf("cannot validate resolved file list %q: %w", evaluatedList, err)
	}
	if !canonicalInside {
		return nil, fmt.Errorf("file list %q resolves outside project root %q", listPath, resolvedRoot)
	}

	file, err := os.Open(listPath)
	if err != nil {
		return nil, fmt.Errorf("could not open file list %q: %w", listPath, err)
	}
	defer func() { _ = file.Close() }()

	files := make([]string, 0)
	seen := make(map[string]struct{})
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		resolved, ok := resolveListedFile(projectRootAbs, resolvedRoot, line)
		if !ok {
			if _, err := fmt.Fprintf(stderr, "Warning: Skipping unsafe file-list path %q\n", line); err != nil {
				return nil, fmt.Errorf("write file-list warning: %w", err)
			}
			continue
		}

		info, err := os.Lstat(resolved)
		if err != nil {
			if _, err := fmt.Fprintf(stderr, "Warning: Listed file does not exist: %s\n", resolved); err != nil {
				return nil, fmt.Errorf("write file-list warning: %w", err)
			}
			continue
		}
		if info.IsDir() {
			if _, err := fmt.Fprintf(stderr, "Warning: Listed path is a directory and was skipped: %s\n", resolved); err != nil {
				return nil, fmt.Errorf("write file-list warning: %w", err)
			}
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			if _, err := fmt.Fprintf(stderr, "Warning: Listed symlink was skipped: %s\n", resolved); err != nil {
				return nil, fmt.Errorf("write file-list warning: %w", err)
			}
			continue
		}

		key := normalizeFileKey(resolved)
		if _, exists := seen[key]; exists {
			continue
		}
		seen[key] = struct{}{}
		files = append(files, resolved)
	}
	if err := scanner.Err(); err != nil {
		return nil, fmt.Errorf("error reading file list %q: %w", listPath, err)
	}
	return files, nil
}

func normalizeFilesCombineSeparators(path string) string {
	path = strings.ReplaceAll(path, "\\", string(filepath.Separator))
	path = strings.ReplaceAll(path, "/", string(filepath.Separator))
	return filepath.Clean(path)
}

func resolveListedFile(projectRoot, resolvedRoot, line string) (string, bool) {
	normalized := normalizeFilesCombineSeparators(strings.TrimSpace(line))
	var resolved string
	if filepath.IsAbs(normalized) {
		resolved = filepath.Clean(normalized)
	} else {
		resolved = filepath.Join(projectRoot, normalized)
	}

	lexicalInside, err := pathWithinRoot(projectRoot, resolved)
	if err != nil || !lexicalInside {
		return "", false
	}

	info, err := os.Lstat(resolved)
	if err == nil {
		if info.Mode()&os.ModeSymlink != 0 {
			return "", false
		}

		evaluated, evalErr := filepath.EvalSymlinks(resolved)
		if evalErr != nil {
			return "", false
		}
		inside, evalInsideErr := pathWithinRoot(resolvedRoot, filepath.Clean(evaluated))
		if evalInsideErr != nil || !inside {
			return "", false
		}
		return filepath.Clean(resolved), true
	}
	if !os.IsNotExist(err) {
		return "", false
	}

	// Missing files are still reported by the caller.  Evaluate the nearest
	// existing ancestor so a symlink in a parent directory cannot conceal an
	// escape outside the project.
	ancestor := filepath.Dir(resolved)
	for {
		_, ancestorErr := os.Lstat(ancestor)
		if ancestorErr == nil {
			break
		}
		if !os.IsNotExist(ancestorErr) {
			return "", false
		}
		parent := filepath.Dir(ancestor)
		if parent == ancestor {
			return "", false
		}
		ancestor = parent
	}
	evaluatedAncestor, err := filepath.EvalSymlinks(ancestor)
	if err != nil {
		return "", false
	}
	inside, err := pathWithinRoot(resolvedRoot, filepath.Clean(evaluatedAncestor))
	if err != nil || !inside {
		return "", false
	}
	return filepath.Clean(resolved), true
}

func pathWithinRoot(root, candidate string) (bool, error) {
	rootAbs, err := filepath.Abs(root)
	if err != nil {
		return false, err
	}
	candidateAbs, err := filepath.Abs(candidate)
	if err != nil {
		return false, err
	}

	rootAbs = filepath.Clean(rootAbs)
	candidateAbs = filepath.Clean(candidateAbs)
	if filepath.VolumeName(rootAbs) != "" {
		rootAbs = strings.ToLower(rootAbs)
		candidateAbs = strings.ToLower(candidateAbs)
	}

	rel, err := filepath.Rel(rootAbs, candidateAbs)
	if err != nil {
		return false, err
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))), nil
}

func normalizeFileKey(path string) string {
	key := filepath.Clean(path)
	if filepath.VolumeName(key) != "" {
		key = strings.ToLower(key)
	}
	return key
}

func isPathIgnored(projectRoot, path string, ignored []string, includeDirs string) bool {
	if includeDirs != "" {
		included := false
		for _, target := range utils.ParseCommaSeparated(includeDirs) {
			cleanTarget := filepath.Clean(normalizeFilesCombineSeparators(target))
			targetAbs := filepath.Join(projectRoot, cleanTarget)
			rel, err := filepath.Rel(targetAbs, path)
			if err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				included = true
				break
			}
		}
		if !included {
			return true
		}
	}

	rel, err := filepath.Rel(projectRoot, path)
	if err != nil {
		return false
	}
	for _, part := range strings.FieldsFunc(filepath.ToSlash(rel), func(r rune) bool { return r == '/' }) {
		if isIgnored(part, ignored) {
			return true
		}
	}
	return false
}
