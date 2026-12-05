package utils

import (
	"bufio"
	"bytes"
	"errors"
	"os"
	"strings"
	"testing"
)

type confirmationWriteError struct{}

func (confirmationWriteError) Write([]byte) (int, error) {
	return 0, errors.New("write failed")
}

func TestAskConfirmationWithStreams(t *testing.T) {
	var out bytes.Buffer
	confirmed := AskConfirmationWithStreams("Continue?", strings.NewReader("yes\n"), &out)
	if !confirmed {
		t.Fatal("expected confirmation")
	}
	if !strings.Contains(out.String(), "Continue?") {
		t.Fatalf("prompt missing from assigned output: %q", out.String())
	}
}

func TestAskConfirmationWithSharedReader(t *testing.T) {
	reader := bufio.NewReader(strings.NewReader("yes\nyes\n"))
	var out bytes.Buffer
	if !AskConfirmationWithStreams("First?", reader, &out) {
		t.Fatal("expected first confirmation")
	}
	if !AskConfirmationWithStreams("Second?", reader, &out) {
		t.Fatal("expected second confirmation")
	}
}

func TestAskConfirmationDefaultsAndAnswers(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		want  bool
	}{
		{name: "yes", input: "yes\n", want: true},
		{name: "no", input: "no\n", want: false},
		{name: "empty", input: "\n", want: false},
		{name: "EOF without newline", input: "yes", want: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			if got := AskConfirmationWithStreams("Continue?", strings.NewReader(test.input), &out); got != test.want {
				t.Fatalf("confirmation = %v, want %v", got, test.want)
			}
		})
	}
}

func TestAskConfirmationPromptWriteError(t *testing.T) {
	if AskConfirmationWithStreams("Continue?", strings.NewReader("yes\n"), confirmationWriteError{}) {
		t.Fatal("write failure must not confirm")
	}
}

func TestTerminateProcessWithStreamsReturnsCommandError(t *testing.T) {
	original := runProcessCommand
	runProcessCommand = func(string, ...string) ([]byte, error) {
		return nil, errors.New("termination failed")
	}
	t.Cleanup(func() { runProcessCommand = original })

	err := TerminateProcessWithStreams("123", "linux", &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "failed to terminate process 123") {
		t.Fatalf("expected termination error, got %v", err)
	}
}

func TestShowProcessInfoWithStreamsNilWriterFallback(t *testing.T) {
	original := runProcessCommand
	runProcessCommand = func(string, ...string) ([]byte, error) {
		return []byte("process details"), nil
	}
	t.Cleanup(func() { runProcessCommand = original })

	originalStdout := os.Stdout
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = writeEnd
	t.Cleanup(func() {
		os.Stdout = originalStdout
		_ = readEnd.Close()
		_ = writeEnd.Close()
	})

	if err := ShowProcessInfoWithStreams("123", "linux", nil); err != nil {
		t.Fatal(err)
	}
	_ = writeEnd.Close()
	var output bytes.Buffer
	_, _ = output.ReadFrom(readEnd)
	if !strings.Contains(output.String(), "process details") {
		t.Fatalf("stdout fallback missing: %q", output.String())
	}
}
