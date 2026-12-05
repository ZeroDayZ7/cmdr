package bootstrap

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestPreparePasswordCommandInstancesHaveIndependentFlagState(t *testing.T) {
	first := NewPreparePasswordCmd()
	second := NewPreparePasswordCmd()

	if err := first.Flags().Set("file", "first.json"); err != nil {
		t.Fatal(err)
	}
	if err := first.Flags().Set("length", "24"); err != nil {
		t.Fatal(err)
	}
	if err := second.Flags().Set("file", "second.json"); err != nil {
		t.Fatal(err)
	}

	assertBootstrapStringFlag(t, first, "file", "first.json")
	assertBootstrapStringFlag(t, second, "file", "second.json")
	assertBootstrapStringFlag(t, second, "file", "second.json")

	length, err := first.Flags().GetInt("length")
	if err != nil || length != 24 {
		t.Fatalf("first length = %d, %v", length, err)
	}
	length, err = second.Flags().GetInt("length")
	if err != nil || length != 16 {
		t.Fatalf("second length = %d, %v; want 16", length, err)
	}
}

func assertBootstrapStringFlag(t *testing.T, cmd *cobra.Command, name, want string) {
	t.Helper()
	got, err := cmd.Flags().GetString(name)
	if err != nil || got != want {
		t.Fatalf("flag %s = %q, %v; want %q", name, got, err, want)
	}
}
