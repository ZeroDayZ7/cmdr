package logger

import (
	"bytes"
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
