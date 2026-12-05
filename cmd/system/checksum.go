package system

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/spf13/cobra"
	customcommands "github.com/zerodayz7/cmdr/internal/customcommands"
	"github.com/zerodayz7/cmdr/internal/logger"
)

func NewChecksumCmd(l logger.Logger) *cobra.Command {
	var autoOutput bool
	var outputFile string
	var algo string
	var verifyHash string
	var checkFile string

	cmd := &cobra.Command{
		Use:     "checksum [file]",
		Aliases: []string{"csum", "sha"},
		Short:   "Compute or verify checksum of a file",
		Long: `This command calculates or verifies the checksum of a given file.
Examples:
  cmdr checksum installer.msi
  cmdr checksum installer.msi --verify HASH
  cmdr checksum installer.msi --check installer.msi.sha256
  cmdr checksum installer.msi -a sha512 --verify HASH
  cmdr checksum example.txt -o       # auto-generate file example.sha256
  cmdr checksum example.txt -f out.txt # custom output file
`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			filePath := args[0]

			verifyRequested := cmd.Flags().Changed("verify")
			checkRequested := cmd.Flags().Changed("check")
			if verifyRequested && checkRequested {
				return errors.New("--verify and --check cannot be used together")
			}
			verificationMode := verifyRequested || checkRequested
			if verificationMode && (autoOutput || cmd.Flags().Changed("file") || cmd.Flags().Changed("output")) {
				return errors.New("--verify and --check cannot be combined with --output or --file")
			}

			if verifyRequested && strings.TrimSpace(verifyHash) == "" {
				return &customcommands.ProcessError{Code: 1, Err: errors.New("invalid SHA hash: --verify requires a hash value")}
			}

			algorithm, err := normalizeChecksumAlgorithm(algo)
			if err != nil {
				return err
			}

			if checkRequested && !cmd.Flags().Changed("algo") {
				if detected, ok := checksumAlgorithmForExtension(checkFile); ok {
					algorithm = detected
				}
			}

			var expected string
			var referencedName string
			if verifyRequested {
				if err := validateChecksumHash(algorithm, verifyHash); err != nil {
					if writeErr := writeChecksumLine(cmd.ErrOrStderr(), "[ERROR] %v\n", err); writeErr != nil {
						return &customcommands.ProcessError{Code: 1, Err: errors.Join(err, writeErr)}
					}
					return &customcommands.ProcessError{Code: 1, Err: err}
				}
				expected = verifyHash
			}

			if checkRequested {
				if strings.TrimSpace(checkFile) == "" {
					return &customcommands.ProcessError{Code: 1, Err: errors.New("--check requires a checksum file path")}
				}
				var err error
				expected, referencedName, err = readChecksumFile(checkFile)
				if err != nil {
					return err
				}
				if err := validateChecksumHash(algorithm, expected); err != nil {
					if writeErr := writeChecksumLine(cmd.ErrOrStderr(), "[ERROR] %v\n", err); writeErr != nil {
						return &customcommands.ProcessError{Code: 1, Err: errors.Join(err, writeErr)}
					}
					return &customcommands.ProcessError{Code: 1, Err: err}
				}
				if referencedName != "" && !checksumNameMatches(filePath, referencedName) {
					nameErr := fmt.Errorf("checksum filename %q does not refer to %q", referencedName, filePath)
					if writeErr := writeChecksumLine(cmd.ErrOrStderr(), "[ERROR] %s verification failed\nExpected: %s\nError: checksum filename %q does not refer to %q\n", strings.ToUpper(algorithm), strings.TrimSpace(expected), referencedName, filePath); writeErr != nil {
						return &customcommands.ProcessError{Code: 1, Err: errors.Join(nameErr, writeErr)}
					}
					return &customcommands.ProcessError{Code: 1, Err: nameErr}
				}
			}

			l.Debug("Starting checksum calculation", "file", filePath, "algo", algorithm)
			checksum, err := calculateChecksum(cmd.Context(), filePath, algorithm)
			if err != nil {
				return err
			}

			if verifyRequested {
				return verifyChecksum(cmd, algorithm, checksum, expected)
			}

			if checkRequested {
				return verifyChecksum(cmd, algorithm, checksum, expected)
			}

			outPath := ""
			if outputFile != "" {
				outPath = outputFile
			} else if autoOutput {
				outPath = filePath + "." + algorithm
			}

			if outPath != "" {
				if !filepath.IsAbs(outPath) {
					outPath = filepath.Join(".", outPath)
				}
				if err := os.WriteFile(outPath, []byte(checksum+"\n"), 0644); err != nil {
					return fmt.Errorf("error writing to file %s: %w", outPath, err)
				}
				l.Success("Checksum saved to %s", outPath)
			} else {
				l.Success("%s  %s", checksum, filePath)
			}

			return nil
		},
	}

	cmd.Flags().BoolVarP(&autoOutput, "output", "o", false, "Generate checksum file automatically")
	cmd.Flags().StringVarP(&outputFile, "file", "f", "", "Custom output filename")
	cmd.Flags().StringVarP(&algo, "algo", "a", "sha256", "Algorithm: sha256|sha512|md5")
	cmd.Flags().StringVar(&verifyHash, "verify", "", "Verify the file against an expected hash")
	cmd.Flags().StringVar(&checkFile, "check", "", "Verify the file using a checksum file")

	return cmd
}

func normalizeChecksumAlgorithm(algo string) (string, error) {
	algorithm := strings.ToLower(strings.TrimSpace(algo))
	if algorithm == "" {
		algorithm = "sha256"
	}
	switch algorithm {
	case "sha256", "sha512", "md5":
		return algorithm, nil
	default:
		return "", fmt.Errorf("unsupported algorithm: %s", algo)
	}
}

func checksumAlgorithmForExtension(path string) (string, bool) {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".sha256":
		return "sha256", true
	case ".sha512":
		return "sha512", true
	case ".md5":
		return "md5", true
	default:
		return "", false
	}
}

func calculateChecksum(ctx context.Context, filePath string, algorithm string) (checksum string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}

	file, err := os.Open(filePath)
	if err != nil {
		return "", fmt.Errorf("error opening file %s: %w", filePath, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			closeErr = fmt.Errorf("error closing file %s: %w", filePath, closeErr)
			if err == nil {
				checksum = ""
				err = closeErr
			} else {
				err = errors.Join(err, closeErr)
			}
		}
	}()

	var hasher hash.Hash
	switch algorithm {
	case "sha256":
		hasher = sha256.New()
	case "sha512":
		hasher = sha512.New()
	case "md5":
		hasher = md5.New()
	default:
		return "", fmt.Errorf("unsupported algorithm: %s", algorithm)
	}

	writer := &contextHashWriter{ctx: ctx, hash: hasher}
	if _, err := io.Copy(writer, file); err != nil {
		if errors.Is(err, context.Canceled) {
			return "", err
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", fmt.Errorf("error reading file %s: %w", filePath, err)
	}
	return fmt.Sprintf("%x", hasher.Sum(nil)), nil
}

type contextHashWriter struct {
	ctx  context.Context
	hash io.Writer
}

// Write checks context cancellation between streaming file reads. A blocked
// OS Read call cannot be interrupted until the system call returns.
func (w *contextHashWriter) Write(p []byte) (int, error) {
	if err := w.ctx.Err(); err != nil {
		return 0, err
	}
	return w.hash.Write(p)
}

func validateChecksumHash(algorithm string, value string) error {
	expectedLength := map[string]int{"sha256": 64, "sha512": 128, "md5": 32}[algorithm]
	label := strings.ToUpper(algorithm)
	hashValue := strings.TrimSpace(value)
	if len(hashValue) != expectedLength {
		return fmt.Errorf("invalid %s hash: length must be %d hexadecimal characters", label, expectedLength)
	}
	for _, char := range hashValue {
		if !unicode.Is(unicode.ASCII_Hex_Digit, char) {
			return fmt.Errorf("invalid %s hash: contains non-hexadecimal characters", label)
		}
	}
	return nil
}

func writeChecksumLine(w io.Writer, format string, args ...any) error {
	_, err := fmt.Fprintf(w, format, args...)
	return err
}

func verifyChecksum(cmd *cobra.Command, algorithm string, calculated string, expected string) error {
	if err := validateChecksumHash(algorithm, expected); err != nil {
		if writeErr := writeChecksumLine(cmd.ErrOrStderr(), "[ERROR] %v\n", err); writeErr != nil {
			return &customcommands.ProcessError{Code: 1, Err: errors.Join(err, writeErr)}
		}
		return &customcommands.ProcessError{Code: 1, Err: err}
	}

	label := strings.ToUpper(algorithm)
	if strings.EqualFold(calculated, strings.TrimSpace(expected)) {
		if err := writeChecksumLine(cmd.OutOrStdout(), "[OK] %s verified\n", label); err != nil {
			return &customcommands.ProcessError{Code: 1, Err: fmt.Errorf("write verification result: %w", err)}
		}
		return nil
	}

	verificationErr := fmt.Errorf("%s verification failed", label)
	if err := writeChecksumLine(cmd.ErrOrStderr(), "[ERROR] %s verification failed\nCalculated: %s\nExpected: %s\n", label, calculated, strings.TrimSpace(expected)); err != nil {
		return &customcommands.ProcessError{Code: 1, Err: errors.Join(verificationErr, err)}
	}
	return &customcommands.ProcessError{Code: 1, Err: verificationErr}
}

func readChecksumFile(path string) (hashValue string, filename string, err error) {
	file, err := os.Open(path)
	if err != nil {
		return "", "", fmt.Errorf("error reading checksum file %s: %w", path, err)
	}
	defer func() {
		if closeErr := file.Close(); closeErr != nil {
			closeErr = fmt.Errorf("error closing checksum file %s: %w", path, closeErr)
			if err == nil {
				hashValue = ""
				filename = ""
				err = closeErr
			} else {
				err = errors.Join(err, closeErr)
			}
		}
	}()

	scanner := bufio.NewScanner(file)
	const maxChecksumLineSize = 1024 * 1024
	scanner.Buffer(make([]byte, 4096), maxChecksumLineSize)
	var resultLine string
	lineCount := 0
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		lineCount++
		if lineCount > 1 {
			return "", "", errors.New("checksum file contains multiple entries; verification is ambiguous")
		}
		resultLine = line
	}
	if err := scanner.Err(); err != nil {
		return "", "", fmt.Errorf("error reading checksum file %s: %w", path, err)
	}
	if lineCount == 0 {
		return "", "", errors.New("checksum file is empty")
	}

	line := resultLine
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", "", errors.New("checksum file is empty")
	}
	if len(fields) == 1 {
		return fields[0], "", nil
	}

	hashValue = fields[0]
	filename = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[len(hashValue):]), "*"))
	if filename == "" {
		return "", "", errors.New("checksum file contains an invalid entry: missing filename")
	}
	return hashValue, filename, nil
}

func checksumNameMatches(filePath string, checksumName string) bool {
	windows := checksumPathIsWindows(filePath) || checksumPathIsWindows(checksumName)
	filePath = normalizeChecksumPath(filePath)
	checksumName = normalizeChecksumPath(checksumName)
	if checksumName == "" {
		return false
	}

	checksumDir, checksumBase := splitChecksumPath(checksumName)
	if checksumDir == "" {
		_, fileBase := splitChecksumPath(filePath)
		if windows {
			return strings.EqualFold(fileBase, checksumBase)
		}
		return fileBase == checksumBase
	}

	checksumAbsolute := strings.HasPrefix(checksumName, "/") || checksumPathIsDrivePath(checksumName) || checksumPathIsUNC(checksumName)
	fileAbsolute := strings.HasPrefix(filePath, "/") || checksumPathIsDrivePath(filePath) || checksumPathIsUNC(filePath)
	if checksumAbsolute {
		if windows {
			return strings.EqualFold(filePath, checksumName)
		}
		return filePath == checksumName
	}

	if fileAbsolute {
		cwd, err := os.Getwd()
		if err == nil {
			cwd = normalizeChecksumPath(cwd)
			resolvedChecksum := normalizeChecksumPath(cwd + "/" + checksumName)
			if windows {
				return strings.EqualFold(filePath, resolvedChecksum)
			}
			return filePath == resolvedChecksum
		}
		return false
	}

	if windows {
		return strings.EqualFold(filePath, checksumName)
	}
	return filePath == checksumName
}

func checksumPathIsWindows(path string) bool {
	path = strings.TrimSpace(path)
	if checksumPathIsUNC(path) || checksumPathIsDrivePath(path) {
		return true
	}
	return strings.Contains(path, "\\")
}

func checksumPathIsUNC(path string) bool {
	path = strings.ReplaceAll(strings.TrimSpace(path), "/", "\\")
	return strings.HasPrefix(path, "\\\\")
}

func checksumPathIsDrivePath(path string) bool {
	path = strings.TrimSpace(strings.ReplaceAll(path, "\\", "/"))
	return len(path) >= 2 && ((path[0] >= 'A' && path[0] <= 'Z') || (path[0] >= 'a' && path[0] <= 'z')) && path[1] == ':'
}

func normalizeChecksumPath(path string) string {
	path = strings.TrimSpace(path)
	path = strings.ReplaceAll(path, "\\", "/")
	path = strings.TrimPrefix(path, "./")
	if checksumPathIsUNC(path) {
		return strings.TrimRight(path, "/")
	}
	path = pathpkg.Clean(path)
	return strings.TrimSpace(strings.ReplaceAll(path, "\\", "/"))
}

func splitChecksumPath(path string) (directory string, base string) {
	path = strings.Trim(path, "/")
	index := strings.LastIndex(path, "/")
	if index < 0 {
		return "", path
	}
	return strings.Trim(path[:index], "/"), path[index+1:]
}
