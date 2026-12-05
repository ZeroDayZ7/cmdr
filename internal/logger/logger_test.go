package logger

import (
	"bytes"
	"testing"
)

func TestConsoleLoggerUsesAssignedStreams(t *testing.T) {
	var stdout, stderr bytes.Buffer
	log := &ConsoleLogger{IsVerbose: true, Out: &stdout, Err: &stderr}

	log.Success("saved")
	log.Info("working")
	log.Debug("verbose")
	log.Error("failed")

	if stdout.String() == "" {
		t.Fatal("expected stdout diagnostics")
	}
	if stderr.String() == "" {
		t.Fatal("expected stderr diagnostics")
	}
}
