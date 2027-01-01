package book

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const pdfTextHelperTestName = "TestPdftotextProcessHelper"

func TestPdftotextProcessHelper(t *testing.T) {
	mode := os.Getenv("CMDR_PDFTOTEXT_HELPER_MODE")
	if mode == "" {
		return
	}
	switch mode {
	case "output":
		_, _ = fmt.Fprint(os.Stdout, os.Getenv("CMDR_PDFTOTEXT_HELPER_OUTPUT"))
	case "wait":
		for {
			time.Sleep(time.Hour)
		}
	case "exit":
		os.Exit(17)
	default:
		os.Exit(18)
	}
}

func usePdftotextTestProcess(t *testing.T, mode, output string) {
	t.Helper()
	oldLookup, oldArgs := lookUpPdftotext, pdftotextArguments
	lookUpPdftotext = func(string) (string, error) { return os.Args[0], nil }
	pdftotextArguments = func(string) []string { return []string{"-test.run=" + pdfTextHelperTestName} }
	t.Setenv("CMDR_PDFTOTEXT_HELPER_MODE", mode)
	t.Setenv("CMDR_PDFTOTEXT_HELPER_OUTPUT", output)
	t.Cleanup(func() {
		lookUpPdftotext = oldLookup
		pdftotextArguments = oldArgs
	})
}

func TestExtractHeadingMarkerPagesUsesExternalTextOutput(t *testing.T) {
	firstID := hex.EncodeToString([]byte("first-chapter"))
	lastID := hex.EncodeToString([]byte("last-chapter"))
	usePdftotextTestProcess(t, "output", "CMDRHEADING:"+firstID+"\fpage two\fCMDRHEADING:"+lastID)

	pages, err := extractHeadingMarkerPages(context.Background(), "unused.pdf")
	if err != nil {
		t.Fatal(err)
	}
	if pages[firstID] != 1 || pages[lastID] != 3 {
		t.Fatalf("heading pages = %v, want %s=1 and %s=3", pages, firstID, lastID)
	}
}

func TestExtractHeadingMarkerPagesDistinguishesCanceledTimeoutAndExit(t *testing.T) {
	t.Run("canceled", func(t *testing.T) {
		usePdftotextTestProcess(t, "wait", "")
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(80 * time.Millisecond)
			cancel()
		}()
		_, err := extractHeadingMarkerPages(ctx, "unused.pdf")
		if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), "canceled") {
			t.Fatalf("cancellation error = %v", err)
		}
	})

	t.Run("deadline", func(t *testing.T) {
		usePdftotextTestProcess(t, "wait", "")
		ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
		defer cancel()
		_, err := extractHeadingMarkerPages(ctx, "unused.pdf")
		if !errors.Is(err, context.DeadlineExceeded) || !strings.Contains(err.Error(), "timed out") {
			t.Fatalf("deadline error = %v", err)
		}
	})

	t.Run("program exit", func(t *testing.T) {
		usePdftotextTestProcess(t, "exit", "")
		_, err := extractHeadingMarkerPages(context.Background(), "unused.pdf")
		if err == nil || !strings.Contains(err.Error(), "exited with code 17") || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("process exit error = %v", err)
		}
	})
}

func TestBuildProjectPDFCancellationCleansTemporaryHTMLAndCandidate(t *testing.T) {
	root, err := Create(CreateOptions{Name: "cancel-book", Directory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	browser, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	output := filepath.Join(root, "output", "canceled.pdf")
	_, err = BuildProjectPDF(ctx, root, ProjectBuildOptions{Output: "output/canceled.pdf", Browser: browser})
	if err == nil || !strings.Contains(err.Error(), "canceled") {
		t.Fatalf("canceled build error = %v", err)
	}
	for _, pattern := range []string{".cmdr-book-*.html", filepath.Join("output", ".cmdr-candidate-*.pdf")} {
		matches, err := filepath.Glob(filepath.Join(root, pattern))
		if err != nil {
			t.Fatal(err)
		}
		if len(matches) != 0 {
			t.Errorf("temporary files remain for %s: %v", pattern, matches)
		}
	}
	if _, err := os.Stat(output); !os.IsNotExist(err) {
		t.Fatalf("canceled build left destination PDF: %v", err)
	}
}
