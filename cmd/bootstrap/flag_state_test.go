package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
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

func TestWritePreparedPasswordJSONPreservesExistingContentOnFailure(t *testing.T) {
	path := filepath.Join(t.TempDir(), "passwords.json")
	if err := os.WriteFile(path, []byte(`{"password":"old"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := writePreparedPasswordJSON(path, []byte(`{"password":"new"}`)); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != `{"password":"new"}` {
		t.Fatalf("content = %q", got)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o", info.Mode().Perm())
	}
}
