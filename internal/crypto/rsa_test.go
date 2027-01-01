package crypto

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGenerateRSAKeyRefusesExistingPairUnlessOverwriteIsExplicit(t *testing.T) {
	dir := t.TempDir()
	privatePath := filepath.Join(dir, "private.pem")
	publicPath := filepath.Join(dir, "public.pem")
	if err := os.WriteFile(privatePath, []byte("old private"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(publicPath, []byte("old public"), 0o644); err != nil {
		t.Fatal(err)
	}

	if err := GenerateRSAKey(2048, privatePath, publicPath); err == nil {
		t.Fatal("key generation unexpectedly replaced existing keys")
	}
	private, err := os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	public, err := os.ReadFile(publicPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(private) != "old private" || string(public) != "old public" {
		t.Fatalf("existing key data changed: private=%q public=%q", private, public)
	}

	if err := GenerateRSAKeyWithOverwrite(2048, privatePath, publicPath, true); err != nil {
		t.Fatalf("explicit overwrite failed: %v", err)
	}
	private, err = os.ReadFile(privatePath)
	if err != nil {
		t.Fatal(err)
	}
	public, err = os.ReadFile(publicPath)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(private), "old private") || strings.Contains(string(public), "old public") {
		t.Fatal("explicit overwrite did not publish new key material")
	}
}

func TestPublishRSAKeyPairRollsBackFailureBetweenFiles(t *testing.T) {
	dir := t.TempDir()
	privatePath := filepath.Join(dir, "private.pem")
	publicPath := filepath.Join(dir, "public.pem")
	privateTemp := filepath.Join(dir, "private.tmp")
	publicTemp := filepath.Join(dir, "public.tmp")
	for path, content := range map[string]string{
		privatePath: "old private", publicPath: "old public",
		privateTemp: "new private", publicTemp: "new public",
	} {
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	wantErr := errors.New("simulated second publication failure")
	calls := 0
	err := publishRSAKeyPairWith(privateTemp, publicTemp, privatePath, publicPath, true, func(src, dst string, replace bool) error {
		calls++
		if calls == 2 {
			return wantErr
		}
		if !replace {
			t.Fatal("overwrite mode was not passed to publisher")
		}
		return replaceEncryptedFile(src, dst)
	})
	if !errors.Is(err, wantErr) {
		t.Fatalf("publish error = %v, want %v", err, wantErr)
	}
	for path, want := range map[string]string{privatePath: "old private", publicPath: "old public"} {
		got, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Errorf("%s = %q, want %q", path, got, want)
		}
	}
}
