package bootstrap

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestWritePreparedPasswordJSONPreservesSecureExistingPermissions(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "passwords.json")
	old := []byte(`{"password":"old"}`)
	if err := os.WriteFile(path, old, 0o600); err != nil {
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
		if info.Mode().Perm() != 0o600 {
			t.Fatalf("mode = %o", info.Mode().Perm())
		}
	}
}

func TestWritePreparedPasswordJSONSecuresInsecureExistingPermissions(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}

	root := t.TempDir()
	path := filepath.Join(root, "passwords.json")
	if err := os.WriteFile(path, []byte(`{"password":"old"}`), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := writePreparedPasswordJSON(path, []byte(`{"password":"new"}`)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}

func TestWritePreparedPasswordJSONCreatesSecureFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		return
	}

	path := filepath.Join(t.TempDir(), "passwords.json")
	if err := writePreparedPasswordJSON(path, []byte(`{"password":"new"}`)); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}
