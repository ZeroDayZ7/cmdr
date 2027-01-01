package crypto

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func withPasswordTerminalHooks(t *testing.T, isTerminal func(int) bool, readPassword func(int) ([]byte, error)) {
	t.Helper()
	oldCheck, oldRead := passwordTerminalCheck, passwordTerminalRead
	passwordTerminalCheck, passwordTerminalRead = isTerminal, readPassword
	t.Cleanup(func() { passwordTerminalCheck, passwordTerminalRead = oldCheck, oldRead })
}

func passwordCommand(t *testing.T) (*cobra.Command, *os.File, *bytes.Buffer) {
	t.Helper()
	readEnd, writeEnd, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		_ = readEnd.Close()
		_ = writeEnd.Close()
	})
	cmd := &cobra.Command{}
	cmd.SetIn(readEnd)
	stderr := &bytes.Buffer{}
	cmd.SetErr(stderr)
	return cmd, readEnd, stderr
}

func TestResolvePassphraseUsesHiddenTerminalPrompt(t *testing.T) {
	cmd, input, stderr := passwordCommand(t)
	withPasswordTerminalHooks(t, func(fd int) bool { return fd == int(input.Fd()) }, func(int) ([]byte, error) {
		return []byte("super-secret"), nil
	})

	got, err := resolvePassphrase(cmd, "")
	if err != nil || got != "super-secret" {
		t.Fatalf("resolvePassphrase() = %q, %v", got, err)
	}
	if strings.Contains(stderr.String(), got) || !strings.Contains(stderr.String(), "Password:") {
		t.Fatalf("prompt output leaked the password or omitted prompt: %q", stderr.String())
	}
}

func TestResolvePassphraseHandlesEOFAndEmptyInput(t *testing.T) {
	for _, test := range []struct {
		name string
		read func(int) ([]byte, error)
		want string
	}{
		{name: "EOF", read: func(int) ([]byte, error) { return nil, io.EOF }, want: "read password"},
		{name: "empty", read: func(int) ([]byte, error) { return []byte{}, nil }, want: "must not be empty"},
	} {
		t.Run(test.name, func(t *testing.T) {
			cmd, _, stderr := passwordCommand(t)
			withPasswordTerminalHooks(t, func(int) bool { return true }, test.read)
			got, err := resolvePassphrase(cmd, "")
			if err == nil || !strings.Contains(err.Error(), test.want) || got != "" {
				t.Fatalf("resolvePassphrase() = %q, %v; want error containing %q", got, err, test.want)
			}
			if strings.Contains(stderr.String(), "secret") {
				t.Fatalf("password appeared in prompt output: %q", stderr.String())
			}
		})
	}
}

func TestResolvePassphraseNoninteractiveAndExplicitSource(t *testing.T) {
	cmd, _, _ := passwordCommand(t)
	called := false
	withPasswordTerminalHooks(t, func(int) bool { return false }, func(int) ([]byte, error) {
		called = true
		return nil, errors.New("must not be called")
	})
	if _, err := resolvePassphrase(cmd, ""); err == nil || !strings.Contains(err.Error(), "--pass") {
		t.Fatalf("noninteractive missing password error = %v", err)
	}
	got, err := resolvePassphrase(cmd, "automation-secret")
	if err != nil || got != "automation-secret" {
		t.Fatalf("explicit password = %q, %v", got, err)
	}
	if called {
		t.Fatal("terminal password reader was invoked in noninteractive/explicit mode")
	}
}
