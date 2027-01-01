package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
)

func TestSafeArchivePathRejectsTraversal(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"../escape", "/absolute", "a/../../escape"} {
		if _, err := safeArchivePath(dir, name); err == nil {
			t.Fatalf("expected unsafe path %q to fail", name)
		}
	}
}

func TestExtractZipAcceptsExpectedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.zip")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	writer := zip.NewWriter(file)
	for name, content := range map[string]string{"cmdr.exe": "binary", "README.md": "readme", "LICENSE": "license"} {
		entry, err := writer.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := entry.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	binary, err := ExtractArchive(path, t.TempDir(), "release.zip", "windows")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(binary)
	if err != nil || string(data) != "binary" {
		t.Fatalf("binary = %q, %v", data, err)
	}
}

func TestExtractZipRejectsUnexpectedAndTraversal(t *testing.T) {
	for _, name := range []string{"../cmdr.exe", "evil.txt"} {
		path := filepath.Join(t.TempDir(), "release.zip")
		file, _ := os.Create(path)
		writer := zip.NewWriter(file)
		entry, _ := writer.Create(name)
		_, _ = entry.Write([]byte("data"))
		_ = writer.Close()
		_ = file.Close()
		if _, err := ExtractArchive(path, t.TempDir(), "release.zip", "windows"); err == nil {
			t.Fatalf("expected %q to fail", name)
		}
	}
}

func TestExtractTarGzAcceptsExpectedFiles(t *testing.T) {
	path := filepath.Join(t.TempDir(), "release.tar.gz")
	file, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	gz := gzip.NewWriter(file)
	tw := tar.NewWriter(gz)
	for _, name := range []string{"cmdr", "README.md", "LICENSE"} {
		content := "data"
		if name == "cmdr" {
			content = "binary"
		}
		header := &tar.Header{Name: name, Mode: 0755, Size: int64(len(content)), Typeflag: tar.TypeReg}
		if err := tw.WriteHeader(header); err != nil {
			t.Fatal(err)
		}
		if _, err := tw.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}

	binary, err := ExtractArchive(path, t.TempDir(), "release.tar.gz", "linux")
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(binary)
	if err != nil || string(data) != "binary" {
		t.Fatalf("binary = %q, %v", data, err)
	}
}

func TestDownloadToFileWithProgress(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write(make([]byte, 100))
	}))
	defer server.Close()
	var calls int
	var downloaded, total int64
	err := DownloadToFileWithProgress(server.URL, filepath.Join(t.TempDir(), "archive"), 1024, func(d, t int64, _ time.Duration) {
		calls++
		downloaded, total = d, t
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls == 0 {
		t.Fatal("progress callback was not called")
	}
	if downloaded != 100 || total != 100 {
		t.Fatalf("progress = %d/%d", downloaded, total)
	}
}

func TestDownloadToFileUnknownContentLength(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Transfer-Encoding", "chunked")
		_, _ = w.Write([]byte("data"))
	}))
	defer server.Close()
	var total int64 = -99
	err := DownloadToFileWithProgress(server.URL, filepath.Join(t.TempDir(), "archive"), 1024, func(_, got int64, _ time.Duration) { total = got })
	if err != nil {
		t.Fatal(err)
	}
	if total != -1 {
		t.Fatalf("total = %d", total)
	}
}

func TestDownloadToFileHonorsHTTPStatusAndSize(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer server.Close()
	if err := DownloadToFile(server.URL, filepath.Join(t.TempDir(), "archive"), 1024); err == nil {
		t.Fatal("expected HTTP 403 error")
	}
}

func TestDownloadToFileLengthMismatch(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		_, _ = w.Write([]byte("short"))
	}))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "archive")
	err := DownloadToFile(server.URL, destination, 1024)
	if err == nil {
		t.Fatal("expected incomplete download error")
	}
	if !strings.Contains(err.Error(), "length mismatch") && !strings.Contains(err.Error(), "download interrupted") {
		t.Fatalf("expected incomplete download error, got %v", err)
	}
	if _, statErr := os.Stat(destination); !os.IsNotExist(statErr) {
		t.Fatal("partial archive should not replace destination")
	}
}

func TestDownloadContextTimeoutDuringBodyPreservesDestinationAndCleansTemp(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "100")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	dir := t.TempDir()
	destination := filepath.Join(dir, "archive.bin")
	if err := os.WriteFile(destination, []byte("old artifact"), 0o600); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancel()
	err := DownloadToFileWithProgressContext(ctx, server.URL, destination, 1024, func(int64, int64, time.Duration) {})
	if err == nil || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("body timeout error = %v, want context deadline exceeded", err)
	}
	select {
	case <-started:
	default:
		t.Fatal("server did not start the response body")
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "old artifact" {
		t.Fatalf("destination changed after timeout: %q", got)
	}
	assertNoDownloadTemps(t, dir)
}

func TestDownloadContextCancellationDuringBody(t *testing.T) {
	started := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("partial"))
		w.(http.Flusher).Flush()
		close(started)
		<-r.Context().Done()
	}))
	defer server.Close()

	dir := t.TempDir()
	destination := filepath.Join(dir, "archive.bin")
	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		result <- DownloadToFileContext(ctx, server.URL, destination, 1024)
	}()
	select {
	case <-started:
		cancel()
	case <-time.After(2 * time.Second):
		cancel()
		t.Fatal("server did not start the response body")
	}
	select {
	case err := <-result:
		if err == nil || !errors.Is(err, context.Canceled) {
			t.Fatalf("cancel error = %v, want context canceled", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("download did not stop after context cancellation")
	}
	assertNoDownloadTemps(t, dir)
}

func TestDownloadContextAllowsSlowTransferAndReportsProgress(t *testing.T) {
	content := bytes.Repeat([]byte("slow-data-"), 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(content)))
		flusher := w.(http.Flusher)
		for i := 0; i < len(content); i += 10 {
			end := i + 10
			if end > len(content) {
				end = len(content)
			}
			_, _ = w.Write(content[i:end])
			flusher.Flush()
			time.Sleep(25 * time.Millisecond)
		}
	}))
	defer server.Close()
	destination := filepath.Join(t.TempDir(), "archive.bin")
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var calls int
	var downloaded, total int64
	err := DownloadToFileWithProgressContext(ctx, server.URL, destination, 1024, func(d, t int64, _ time.Duration) {
		calls++
		downloaded, total = d, t
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(destination)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, content) {
		t.Fatalf("downloaded content = %q", got)
	}
	if calls == 0 || downloaded != int64(len(content)) || total != int64(len(content)) {
		t.Fatalf("progress calls=%d final=%d/%d", calls, downloaded, total)
	}
}

func assertNoDownloadTemps(t *testing.T, dir string) {
	t.Helper()
	matches, err := filepath.Glob(filepath.Join(dir, ".download-*.tmp"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) != 0 {
		t.Fatalf("partial download files remain: %v", matches)
	}
}
