package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWritePreparedPasswordJSONPreservesOldAndPermissions(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "passwords.json")
	old := []byte(`{"password":"old"}`)
	if err := os.WriteFile(path, old, 0o640); err != nil {
		t.Fatal(err)
	}
	newData := []byte(`{"password":"new"}`)
	if err := writePreparedPasswordJSON(path, newData); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(newData) {
		t.Fatalf("content = %q", got)
	}
	if runtime.GOOS != "windows" {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0o640 {
			t.Fatalf("mode = %o", info.Mode().Perm())
		}
	}
}
