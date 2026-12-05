package utils

import (
	"bytes"
	"strings"
	"testing"
)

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

func TestAskConfirmationWithStreamsRejectsEOF(t *testing.T) {
	var out bytes.Buffer
	if AskConfirmationWithStreams("Continue?", strings.NewReader(""), &out) {
		t.Fatal("expected EOF to default to no")
	}
}
