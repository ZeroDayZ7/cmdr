package logger

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestConsoleLoggerUsesAssignedStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := &ConsoleLogger{IsVerbose: true, Out: &stdout, Err: &stderr}

	log.Success("saved")
	log.Info("working")
	log.Debug("verbose")
	log.Error("failed")

	for _, text := range []string{"[OK]", "[INFO]", "[DEBUG]"} {
		if !strings.Contains(stdout.String(), text) {
			t.Fatalf("stdout %q missing %q", stdout.String(), text)
		}
	}
	if !strings.Contains(stderr.String(), "[ERROR]") {
		t.Fatalf("stderr %q missing error output", stderr.String())
	}
}

func TestConsoleLoggerDebugRequiresVerbose(t *testing.T) {
	var stdout bytes.Buffer
	log := &ConsoleLogger{IsVerbose: false, Out: &stdout}
	log.Debug("hidden")
	if stdout.Len() != 0 {
		t.Fatalf("debug output should be hidden, got %q", stdout.String())
	}
}

func TestConsoleLoggerFallsBackToStandardStreams(t *testing.T) {
	originalOut := os.Stdout
	originalErr := os.Stderr
	t.Cleanup(func() {
		os.Stdout = originalOut
		os.Stderr = originalErr
	})

	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stdoutR.Close(); _ = stdoutW.Close() })
	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = stderrR.Close(); _ = stderrW.Close() })

	os.Stdout = stdoutW
	os.Stderr = stderrW
	log := &ConsoleLogger{IsVerbose: true}
	log.Success("fallback success")
	log.Error("fallback error")
	_ = stdoutW.Close()
	_ = stderrW.Close()

	var stdout bytes.Buffer
	_, _ = stdout.ReadFrom(stdoutR)
	var stderr bytes.Buffer
	_, _ = stderr.ReadFrom(stderrR)
	if !strings.Contains(stdout.String(), "fallback success") {
		t.Fatalf("stdout fallback missing: %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "fallback error") {
		t.Fatalf("stderr fallback missing: %q", stderr.String())
	}
}
