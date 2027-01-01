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

func TestParseWindowsNetstatListenerPIDsMatchesExactLocalPort(t *testing.T) {
	output := []byte(`
  TCP    0.0.0.0:80          0.0.0.0:0              LISTENING       42
  TCP    [::]:80             [::]:0                 LISTENING       7
  TCP    0.0.0.0:8080        0.0.0.0:0              LISTENING       80
  TCP    10.0.0.1:1234       192.0.2.1:80           ESTABLISHED     99
  TCP    10.0.0.1:80         192.0.2.1:8080         ESTABLISHED     98
  TCP    10.0.0.1:80         0.0.0.0:0              TIME_WAIT       97
  UDP    0.0.0.0:80          *:*                                    96
`)
	pids, err := parseWindowsNetstatListenerPIDs(output, 80)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(pids, ",") != "7,42" {
		t.Fatalf("listener PIDs = %v, want [7 42]", pids)
	}
}

func TestGetWindowsPIDsByPortDistinguishesNoProcessAndNetstatFailure(t *testing.T) {
	pids, err := getWindowsPIDsByPort(43210, func(name string, args ...string) ([]byte, error) {
		if name != "netstat" || strings.Join(args, " ") != "-ano" {
			t.Fatalf("command = %s %v", name, args)
		}
		return []byte("Active Connections\n"), nil
	})
	if err != nil || len(pids) != 0 {
		t.Fatalf("empty netstat result = %v, %v; want no processes and no error", pids, err)
	}

	wantErr := errors.New("netstat unavailable")
	if _, err := getWindowsPIDsByPort(80, func(string, ...string) ([]byte, error) {
		return nil, wantErr
	}); !errors.Is(err, wantErr) {
		t.Fatalf("netstat error = %v, want %v", err, wantErr)
	}
}

func TestGetPIDsByPortRejectsInvalidPortBeforeCommand(t *testing.T) {
	for _, port := range []int{-1, 0, 65536} {
		if _, err := GetPIDsByPort(port); err == nil {
			t.Errorf("port %d was accepted", port)
		}
	}
	if _, err := parseWindowsNetstatListenerPIDs(nil, 65536); err == nil {
		t.Fatal("netstat parser accepted port 65536")
	}
}
