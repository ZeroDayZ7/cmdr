package system

import (
	"bufio"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"os"
	pathpkg "path"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"
	customcommands "github.com/zerodayz7/cmdr/internal/customcommands"
	"github.com/zerodayz7/cmdr/internal/logger"
)

const (
	defaultChecksumAlgo = "sha256"
	copyBufferSize      = 64 * 1024
	maxChecksumLineSize = 1024 * 1024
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
				return &customcommands.ProcessError{
					Code: 1,
					Err:  errors.New("invalid SHA hash: --verify requires a hash value"),
				}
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

			outPath := ""
			if !verificationMode {
				outPath = resolveChecksumOutputPath(filePath, algorithm, outputFile, autoOutput)
				if outPath != "" {
					sameTarget, err := sameChecksumTarget(filePath, outPath)
					if err != nil {
						return err
					}
					if sameTarget {
						overwriteErr := fmt.Errorf("output file %q cannot overwrite input file %q", outPath, filePath)
						return writeProcessError(cmd.ErrOrStderr(), overwriteErr, "[ERROR] %v\n", overwriteErr)
					}
				}
			}

			var expected string
			var referencedName string
			if verifyRequested {
				if err := validateChecksumHash(algorithm, verifyHash); err != nil {
					return writeProcessError(cmd.ErrOrStderr(), err, "[ERROR] %v\n", err)
				}
				expected = verifyHash
			}

			if checkRequested {
				if strings.TrimSpace(checkFile) == "" {
					return &customcommands.ProcessError{
						Code: 1,
						Err:  errors.New("--check requires a checksum file path"),
					}
				}
				expected, referencedName, err = readChecksumFile(checkFile)
				if err != nil {
					return err
				}
				if err := validateChecksumHash(algorithm, expected); err != nil {
					return writeProcessError(cmd.ErrOrStderr(), err, "[ERROR] %v\n", err)
				}
				trimmedExpected := strings.TrimSpace(expected)
				if referencedName != "" && !checksumNameMatches(filePath, referencedName) {
					nameErr := fmt.Errorf("checksum filename %q does not refer to %q", referencedName, filePath)
					return writeProcessError(
						cmd.ErrOrStderr(),
						nameErr,
						"[ERROR] %s verification failed\nExpected: %s\nError: checksum filename %q does not refer to %q\n",
						strings.ToUpper(algorithm),
						trimmedExpected,
						referencedName,
						filePath,
					)
				}
			}

			if l != nil {
				l.Debug("Starting checksum calculation", "file", filePath, "algo", algorithm)
			}

			checksum, err := calculateChecksum(cmd.Context(), filePath, algorithm)
			if err != nil {
				return err
			}

			if verificationMode {
				return verifyChecksum(cmd, algorithm, checksum, expected)
			}

			if outPath != "" {
				if err := os.WriteFile(outPath, []byte(checksum+"\n"), 0o644); err != nil {
					return fmt.Errorf("error writing to file %s: %w", outPath, err)
				}
				if l != nil {
					l.Success("Checksum saved to %s", outPath)
				}
				return nil
			}

			if l != nil {
				l.Success("%s  %s", checksum, filePath)
			} else if out := cmd.OutOrStdout(); out != nil {
				_, _ = fmt.Fprintf(out, "%s  %s\n", checksum, filePath)
			}

			return nil
		},
	}

	cmd.Flags().BoolVarP(&autoOutput, "output", "o", false, "Generate checksum file automatically")
	cmd.Flags().StringVarP(&outputFile, "file", "f", "", "Custom output filename")
	cmd.Flags().StringVarP(&algo, "algo", "a", defaultChecksumAlgo, "Algorithm: sha256|sha512|md5")
	cmd.Flags().StringVar(&verifyHash, "verify", "", "Verify the file against an expected hash")
	cmd.Flags().StringVar(&checkFile, "check", "", "Verify the file using a checksum file")

	return cmd
}

func resolveChecksumOutputPath(filePath string, algorithm string, outputFile string, autoOutput bool) string {
	switch {
	case outputFile != "":
		return filepath.Clean(outputFile)
	case autoOutput:
		return filepath.Clean(filePath + "." + algorithm)
	default:
		return ""
	}
}

func sameChecksumTarget(inputPath string, outputPath string) (bool, error) {
	absInput, err := filepath.Abs(filepath.Clean(inputPath))
	if err != nil {
		return false, fmt.Errorf("resolve input file path %s: %w", inputPath, err)
	}
	absOutput, err := filepath.Abs(filepath.Clean(outputPath))
	if err != nil {
		return false, fmt.Errorf("resolve output file path %s: %w", outputPath, err)
	}

	if strings.EqualFold(absInput, absOutput) {
		return true, nil
	}

	inInfo, inErr := os.Stat(absInput)
	if inErr != nil {
		return false, nil
	}
	outInfo, outErr := os.Stat(absOutput)
	if outErr != nil {
		return false, nil
	}
	return os.SameFile(inInfo, outInfo), nil
}

func normalizeChecksumAlgorithm(algo string) (string, error) {
	algorithm := strings.ToLower(strings.TrimSpace(algo))
	if algorithm == "" {
		algorithm = defaultChecksumAlgo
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

func newChecksumHasher(algorithm string) (hash.Hash, error) {
	switch algorithm {
	case "sha256":
		return sha256.New(), nil
	case "sha512":
		return sha512.New(), nil
	case "md5":
		return md5.New(), nil
	default:
		return nil, fmt.Errorf("unsupported algorithm: %s", algorithm)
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

	hasher, err := newChecksumHasher(algorithm)
	if err != nil {
		return "", err
	}

	writer := &contextHashWriter{ctx: ctx, hash: hasher}
	buf := make([]byte, copyBufferSize)
	if _, err := io.CopyBuffer(writer, file, buf); err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", fmt.Errorf("error reading file %s: %w", filePath, err)
	}

	return hex.EncodeToString(hasher.Sum(nil)), nil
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

func expectedChecksumHexLen(algorithm string) (int, error) {
	switch algorithm {
	case "sha256":
		return 64, nil
	case "sha512":
		return 128, nil
	case "md5":
		return 32, nil
	default:
		return 0, fmt.Errorf("unsupported algorithm: %s", algorithm)
	}
}

func isHexASCII(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		isDigit := c >= '0' && c <= '9'
		isLowerHex := c >= 'a' && c <= 'f'
		isUpperHex := c >= 'A' && c <= 'F'
		if !isDigit && !isLowerHex && !isUpperHex {
			return false
		}
	}
	return true
}

func validateChecksumHash(algorithm string, value string) error {
	expectedLength, err := expectedChecksumHexLen(algorithm)
	if err != nil {
		return err
	}

	label := strings.ToUpper(algorithm)
	hashValue := strings.TrimSpace(value)
	if len(hashValue) != expectedLength {
		return fmt.Errorf("invalid %s hash: length must be %d hexadecimal characters", label, expectedLength)
	}
	if !isHexASCII(hashValue) {
		return fmt.Errorf("invalid %s hash: contains non-hexadecimal characters", label)
	}
	return nil
}

func writeChecksumLine(w io.Writer, format string, args ...any) error {
	if w == nil {
		return nil
	}
	_, err := fmt.Fprintf(w, format, args...)
	return err
}

func writeProcessError(w io.Writer, err error, format string, args ...any) error {
	if writeErr := writeChecksumLine(w, format, args...); writeErr != nil {
		return &customcommands.ProcessError{
			Code: 1,
			Err:  errors.Join(err, writeErr),
		}
	}
	return &customcommands.ProcessError{
		Code: 1,
		Err:  err,
	}
}

func verifyChecksum(cmd *cobra.Command, algorithm string, calculated string, expected string) error {
	if err := validateChecksumHash(algorithm, expected); err != nil {
		return writeProcessError(cmd.ErrOrStderr(), err, "[ERROR] %v\n", err)
	}

	label := strings.ToUpper(algorithm)
	trimmedExpected := strings.TrimSpace(expected)
	if strings.EqualFold(calculated, trimmedExpected) {
		if err := writeChecksumLine(cmd.OutOrStdout(), "[OK] %s verified\n", label); err != nil {
			return &customcommands.ProcessError{
				Code: 1,
				Err:  fmt.Errorf("write verification result: %w", err),
			}
		}
		return nil
	}

	verificationErr := fmt.Errorf("%s verification failed", label)
	return writeProcessError(
		cmd.ErrOrStderr(),
		verificationErr,
		"[ERROR] %s verification failed\nCalculated: %s\nExpected: %s\n",
		label,
		calculated,
		trimmedExpected,
	)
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

	fields := strings.Fields(resultLine)
	if len(fields) == 0 {
		return "", "", errors.New("checksum file is empty")
	}
	if len(fields) == 1 {
		return fields[0], "", nil
	}

	hashValue = fields[0]
	filename = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(resultLine[len(hashValue):]), "*"))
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
