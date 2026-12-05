package system

import (
	"bytes"
	"context"
	"crypto/md5"
	"crypto/sha256"
	"crypto/sha512"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	customcommands "github.com/zerodayz7/cmdr/internal/customcommands"
	"github.com/zerodayz7/cmdr/internal/logger"
)

func executeChecksumForTest(t *testing.T, args ...string) (string, string, error) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	cmd := NewChecksumCmd(&logger.ConsoleLogger{})
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

func writeTestFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestChecksumVerifySHA256Match(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("hello verification"))
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("hello verification")))
	stdout, stderr, err := executeChecksumForTest(t, path, "--verify", strings.ToUpper(sum))
	if err != nil || !strings.Contains(stdout, "[OK] SHA256 verified") {
		t.Fatalf("verify failed: err=%v stderr=%q output=%q", err, stderr, stdout)
	}
}

func TestChecksumVerifySHA256Mismatch(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("hello"))
	_, stderr, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("0", 64))
	if err == nil || !strings.Contains(stderr, "[ERROR] SHA256 verification failed") || !strings.Contains(stderr, "Calculated:") {
		t.Fatalf("unexpected mismatch: err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumVerifySHA512Match(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("sha512 test"))
	sum := fmt.Sprintf("%x", sha512.Sum512([]byte("sha512 test")))
	stdout, stderr, err := executeChecksumForTest(t, path, "-a", "sha512", "--verify", sum)
	if err != nil || !strings.Contains(stdout, "[OK] SHA512 verified") {
		t.Fatalf("verify failed: err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumVerifyBadLength(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("hello"))
	_, stderr, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("a", 63))
	if err == nil || !strings.Contains(stderr, "length must be 64") {
		t.Fatalf("expected length error, err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumVerifyInvalidCharacters(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("hello"))
	_, stderr, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("a", 63)+"z")
	if err == nil || !strings.Contains(stderr, "non-hexadecimal") {
		t.Fatalf("expected character error, err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumVerifyMissingFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.bin")
	_, _, err := executeChecksumForTest(t, missing, "--verify", strings.Repeat("a", 64))
	if err == nil || !strings.Contains(err.Error(), "error opening file") {
		t.Fatalf("expected missing file error, got %v", err)
	}
}

func TestChecksumCheckFileWithName(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "installer.msi")
	content := []byte("installer bytes")
	if err := os.WriteFile(path, content, 0o644); err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256(content))
	checkPath := filepath.Join(dir, "installer.msi.sha256")
	if err := os.WriteFile(checkPath, []byte(sum+"  installer.msi\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err != nil || !strings.Contains(stdout, "[OK] SHA256 verified") {
		t.Fatalf("check failed: err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumCheckHashOnly(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("hash only"))
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("hash only")))
	checkPath := filepath.Join(filepath.Dir(path), "payload.sha256")
	if err := os.WriteFile(checkPath, []byte("  "+sum+"  \r\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, _, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err != nil || !strings.Contains(stdout, "[OK] SHA256 verified") {
		t.Fatalf("check failed: err=%v output=%q", err, stdout)
	}
}

func TestChecksumCheckWrongName(t *testing.T) {
	path := writeTestFile(t, "actual.bin", []byte("test"))
	checkPath := filepath.Join(filepath.Dir(path), "actual.sha256")
	if err := os.WriteFile(checkPath, []byte(strings.Repeat("a", 64)+"  other.bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err == nil || !strings.Contains(stderr, "does not refer") {
		t.Fatalf("expected filename mismatch, err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumCheckEmptyFile(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	checkPath := filepath.Join(filepath.Dir(path), "empty.sha256")
	if err := os.WriteFile(checkPath, []byte(" \r\n\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err == nil || !strings.Contains(err.Error(), "empty") {
		t.Fatalf("expected empty file error, got %v", err)
	}
}

func TestChecksumCheckMultipleEntries(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	checkPath := filepath.Join(filepath.Dir(path), "many.sha256")
	content := strings.Repeat("a", 64) + "  one.bin\n" + strings.Repeat("b", 64) + "  two.bin\n"
	if err := os.WriteFile(checkPath, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err == nil || !strings.Contains(err.Error(), "multiple entries") {
		t.Fatalf("expected ambiguous entry error, got %v", err)
	}
}

func TestChecksumVerifyAndCheckConflict(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	_, _, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("a", 64), "--check", "x.sha256")
	if err == nil || !strings.Contains(err.Error(), "cannot be used together") {
		t.Fatalf("expected flag conflict, got %v", err)
	}
}

func TestChecksumLegacyCalculation(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("legacy mode"))
	calculated, err := calculateChecksum(context.Background(), path, "sha256")
	if err != nil {
		t.Fatal(err)
	}
	sum := fmt.Sprintf("%x", sha256.Sum256([]byte("legacy mode")))
	if calculated != sum {
		t.Fatalf("legacy checksum = %q, want %q", calculated, sum)
	}
}

func TestChecksumMismatchProcessErrorCode(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	_, _, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("0", 64))
	var processErr *customcommands.ProcessError
	if err == nil || !errors.As(err, &processErr) || processErr.Code != 1 {
		t.Fatalf("expected process exit code 1, got %v", err)
	}
}

func TestChecksumNameMatchesRejectsIdenticalBaseInDifferentDirectories(t *testing.T) {
	if checksumNameMatches("C:\\work\\one\\payload.bin", "C:\\work\\two\\payload.bin") {
		t.Fatal("same basename in different directories must not match")
	}
	if checksumNameMatches("/work/one/payload.bin", "/work/two/payload.bin") {
		t.Fatal("same basename in different directories must not match")
	}
}

func TestChecksumNameMatchesSeparatorsAndStandardPaths(t *testing.T) {
	if !checksumNameMatches("C:\\work\\payload.bin", "payload.bin") {
		t.Fatal("base-only checksum name should match")
	}
	if !checksumNameMatches("C:\\work\\payload.bin", "C:/work/payload.bin") {
		t.Fatal("Windows and slash-normalized paths should match")
	}
	if checksumNameMatches("/work/payload.bin", "work/payload.bin") {
		t.Fatal("relative path must not be accepted as an absolute suffix")
	}
}

func TestChecksumAutoDetectMD5(t *testing.T) {
	content := []byte("md5 auto")
	path := writeTestFile(t, "payload.bin", content)
	sum := fmt.Sprintf("%x", md5.Sum(content))
	checkPath := filepath.Join(filepath.Dir(path), "payload.md5")
	if err := os.WriteFile(checkPath, []byte(sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err != nil || !strings.Contains(stdout, "[OK] MD5 verified") {
		t.Fatalf("MD5 auto-detection failed: err=%v stderr=%q output=%q", err, stderr, stdout)
	}
}

func TestChecksumExplicitAlgoOverridesMD5Extension(t *testing.T) {
	content := []byte("explicit algorithm")
	path := writeTestFile(t, "payload.bin", content)
	sum := fmt.Sprintf("%x", sha256.Sum256(content))
	checkPath := filepath.Join(filepath.Dir(path), "payload.md5")
	if err := os.WriteFile(checkPath, []byte(sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := executeChecksumForTest(t, path, "--algo", "sha256", "--check", checkPath)
	if err != nil || !strings.Contains(stdout, "[OK] SHA256 verified") {
		t.Fatalf("explicit algorithm should override extension: err=%v stderr=%q output=%q", err, stderr, stdout)
	}
}

func TestChecksumExtensionAlgorithmMismatch(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	checkPath := filepath.Join(filepath.Dir(path), "payload.sha256")
	if err := os.WriteFile(checkPath, []byte(strings.Repeat("a", 128)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err == nil || !strings.Contains(stderr, "length must be 64") {
		t.Fatalf("expected algorithm/hash length mismatch, err=%v stderr=%q", err, stderr)
	}
}

func TestChecksumMalformedCheckFile(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	checkPath := filepath.Join(filepath.Dir(path), "malformed.sha256")
	if err := os.WriteFile(checkPath, []byte("not-a-checksum entry.bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err == nil {
		t.Fatal("malformed checksum entry should fail")
	}
}

func TestChecksumCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	path := writeTestFile(t, "payload.bin", []byte("cancel test"))
	_, err := calculateChecksum(ctx, path, "sha256")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context cancellation, got %v", err)
	}
}

func TestChecksumVerifyAndOutputConflict(t *testing.T) {
	path := writeTestFile(t, "payload.bin", []byte("test"))
	_, _, err := executeChecksumForTest(t, path, "--verify", strings.Repeat("a", 64), "--output")
	if err == nil || !strings.Contains(err.Error(), "cannot be combined") {
		t.Fatalf("expected verification/output conflict, got %v", err)
	}
}

func TestReadChecksumFileStandardCRLFAndStar(t *testing.T) {
	tests := []struct {
		name     string
		content  string
		wantName string
	}{
		{name: "lf", content: strings.Repeat("a", 64) + "  payload.bin\n", wantName: "payload.bin"},
		{name: "crlf", content: strings.Repeat("b", 64) + "  payload.bin\r\n", wantName: "payload.bin"},
		{name: "star", content: strings.Repeat("c", 64) + " *payload.bin\n", wantName: "payload.bin"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "sum.sha256")
			if err := os.WriteFile(path, []byte(tt.content), 0o644); err != nil {
				t.Fatal(err)
			}
			hashValue, name, err := readChecksumFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if len(hashValue) != 64 || name != tt.wantName {
				t.Fatalf("parsed hash/name = %q/%q", hashValue, name)
			}
		})
	}
}

func TestReadChecksumFileHashOnlyAndLongLineLimit(t *testing.T) {
	dir := t.TempDir()
	hashOnly := filepath.Join(dir, "hash-only.sha256")
	sum := strings.Repeat("d", 64)
	if err := os.WriteFile(hashOnly, []byte(sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	got, name, err := readChecksumFile(hashOnly)
	if err != nil || got != sum || name != "" {
		t.Fatalf("hash-only parse = %q/%q err=%v", got, name, err)
	}

	tooLong := filepath.Join(dir, "too-long.sha256")
	if err := os.WriteFile(tooLong, []byte(strings.Repeat("a", 1024*1024+1)+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, _, err = readChecksumFile(tooLong)
	if err == nil {
		t.Fatal("expected scanner line limit error")
	}
}

func TestChecksumNameMatchesWindowsCaseAndSeparators(t *testing.T) {
	if !checksumNameMatches("C:\\Work\\One\\Payload.bin", "c:/work/one/payload.bin") {
		t.Fatal("Windows paths should match regardless of case and separators")
	}
	if !checksumNameMatches("C:\\Work\\One\\Payload.bin", "C:\\work\\one\\payload.bin") {
		t.Fatal("backslash Windows paths should match")
	}
	if checksumNameMatches("C:\\Work\\One\\Payload.bin", "C:\\Work\\Two\\Payload.bin") {
		t.Fatal("different Windows directories must not match")
	}
}

func TestChecksumNameMatchesLinuxCaseSensitive(t *testing.T) {
	if !checksumNameMatches("/work/one/payload.bin", "/work/one/payload.bin") {
		t.Fatal("identical Linux paths should match")
	}
	if checksumNameMatches("/work/one/Payload.bin", "/work/one/payload.bin") {
		t.Fatal("Linux paths must remain case-sensitive")
	}
	if checksumNameMatches("/work/one/payload.bin", "/work/two/payload.bin") {
		t.Fatal("different Linux directories must not match")
	}
}

func TestChecksumCheckAutoDetectSHA256SHA512(t *testing.T) {
	content := []byte("auto detect")
	path := writeTestFile(t, "payload.bin", content)

	tests := []struct {
		extension string
		algorithm string
		sum       string
	}{
		{extension: ".sha256", algorithm: "SHA256", sum: fmt.Sprintf("%x", sha256.Sum256(content))},
		{extension: ".sha512", algorithm: "SHA512", sum: fmt.Sprintf("%x", sha512.Sum512(content))},
	}
	for _, tt := range tests {
		t.Run(tt.extension, func(t *testing.T) {
			checkPath := filepath.Join(filepath.Dir(path), "payload"+tt.extension)
			if err := os.WriteFile(checkPath, []byte(tt.sum+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			stdout, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
			if err != nil || !strings.Contains(stdout, "[OK] "+tt.algorithm+" verified") {
				t.Fatalf("auto-detection failed: err=%v stderr=%q output=%q", err, stderr, stdout)
			}
		})
	}
}

func TestChecksumCheckUnknownExtensionDefaultsSHA256(t *testing.T) {
	content := []byte("unknown extension")
	path := writeTestFile(t, "payload.bin", content)
	sum := fmt.Sprintf("%x", sha256.Sum256(content))
	checkPath := filepath.Join(filepath.Dir(path), "payload.sum")
	if err := os.WriteFile(checkPath, []byte(sum+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout, stderr, err := executeChecksumForTest(t, path, "--check", checkPath)
	if err != nil || !strings.Contains(stdout, "[OK] SHA256 verified") {
		t.Fatalf("unknown extension should default to SHA256: err=%v stderr=%q output=%q", err, stderr, stdout)
	}
}

func TestChecksumWriteFailuresReturnProcessError(t *testing.T) {
	badWriter := &errorWriter{}
	cmd := NewChecksumCmd(&logger.ConsoleLogger{})
	cmd.SetOut(badWriter)
	cmd.SetErr(badWriter)
	calculated := strings.Repeat("a", 64)

	if err := verifyChecksum(cmd, "sha256", calculated, calculated); err == nil {
		t.Fatal("stdout write failure should fail")
	} else {
		var processErr *customcommands.ProcessError
		if !errors.As(err, &processErr) || processErr.Code != 1 {
			t.Fatalf("stdout write failure should return ProcessError code 1, got %v", err)
		}
	}

	if err := verifyChecksum(cmd, "sha256", calculated, strings.Repeat("0", 64)); err == nil {
		t.Fatal("stderr write failure should fail")
	} else {
		var processErr *customcommands.ProcessError
		if !errors.As(err, &processErr) || processErr.Code != 1 {
			t.Fatalf("stderr write failure should return ProcessError code 1, got %v", err)
		}
	}
}

func TestChecksumCancellationDuringRead(t *testing.T) {
	path := filepath.Join(t.TempDir(), "large.bin")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	chunk := bytes.Repeat([]byte("a"), 32*1024)
	for i := 0; i < 1024; i++ {
		if _, err := file.Write(chunk); err != nil {
			_ = file.Close()
			t.Fatal(err)
		}
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = calculateChecksum(ctx, path, "sha256")
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation before/during read, got %v", err)
	}

	ctx, cancel = context.WithCancel(context.Background())
	writer := &contextHashWriter{ctx: ctx, hash: sha256.New()}
	cancel()
	if _, err := writer.Write(bytes.Repeat([]byte("b"), 4096)); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected canceled streaming writer, got %v", err)
	}
}

type errorWriter struct{}

func (errorWriter) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestChecksumPathIsWindowsUNCAndDrive(t *testing.T) {
	for _, path := range []string{
		`C:\Work\Payload.bin`,
		`C:/Work/Payload.bin`,
		`\\server\share\Payload.bin`,
		`//server/share/Payload.bin`,
	} {
		if !checksumPathIsWindows(path) {
			t.Errorf("expected Windows path: %q", path)
		}
	}
	for _, path := range []string{
		`/work/payload.bin`,
		`work/payload.bin`,
		`./payload.bin`,
	} {
		if checksumPathIsWindows(path) {
			t.Errorf("expected POSIX/relative path: %q", path)
		}
	}
}

func TestChecksumNameMatchesUNCAndDrive(t *testing.T) {
	if !checksumNameMatches(`\\server\share\Payload.bin`, `\\SERVER\SHARE\payload.bin`) {
		t.Fatal("UNC Windows paths should match case-insensitively")
	}
	if !checksumNameMatches(`C:\Work\Payload.bin`, `C:/work/payload.bin`) {
		t.Fatal("drive-letter Windows paths should match")
	}
	if checksumNameMatches(`\\server\share\Payload.bin`, `\\server\other\payload.bin`) {
		t.Fatal("different UNC directories must not match")
	}
}

func TestChecksumNameMatchesRelativeDoesNotUseSuffix(t *testing.T) {
	if !checksumNameMatches("/srv/releases/other/payload.bin", "payload.bin") {
		t.Fatal("basename-only checksum entries should remain accepted")
	}
	if checksumNameMatches("/srv/releases/one/payload.bin", "releases/two/payload.bin") {
		t.Fatal("relative checksum path must not match as an arbitrary suffix")
	}
	if checksumNameMatches("/srv/releases/one/payload.bin", "one/payload.bin") {
		t.Fatal("relative path must not match an unrelated absolute suffix")
	}
}

func TestChecksumEmptyVerifyDoesNotOpenFile(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing.bin")
	_, _, err := executeChecksumForTest(t, missing, "--verify", "")
	var processErr *customcommands.ProcessError
	if err == nil || !errors.As(err, &processErr) || processErr.Code != 1 {
		t.Fatalf("expected empty --verify validation process error, got %v", err)
	}
	if !strings.Contains(processErr.Err.Error(), "--verify requires a hash value") {
		t.Fatalf("expected empty verify message, got %v", processErr.Err)
	}
}

func TestChecksumCheckNameMismatchDoesNotOpenTarget(t *testing.T) {
	dir := t.TempDir()
	missingTarget := filepath.Join(dir, "missing.bin")
	checkPath := filepath.Join(dir, "missing.sha256")
	sum := strings.Repeat("a", 64)
	if err := os.WriteFile(checkPath, []byte(sum+"  wrong.bin\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, stderr, err := executeChecksumForTest(t, missingTarget, "--check", checkPath)
	if err == nil || !strings.Contains(stderr, "does not refer") {
		t.Fatalf("expected filename mismatch before target read, err=%v stderr=%q", err, stderr)
	}
}
