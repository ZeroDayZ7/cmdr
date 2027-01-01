package crypto

import (
	"testing"

	"github.com/spf13/cobra"
)

func TestEncryptCommandInstancesHaveIndependentFlagState(t *testing.T) {
	first := newEncryptCmd()
	second := newEncryptCmd()

	if err := first.Flags().Set("file", "first.txt"); err != nil {
		t.Fatal(err)
	}
	if err := first.Flags().Set("out", "first-output"); err != nil {
		t.Fatal(err)
	}
	if err := second.Flags().Set("file", "second.txt"); err != nil {
		t.Fatal(err)
	}
	if err := second.Flags().Set("out", "second-output"); err != nil {
		t.Fatal(err)
	}

	assertStringFlag(t, first, "file", "first.txt")
	assertStringFlag(t, first, "out", "first-output")
	assertStringFlag(t, second, "file", "second.txt")
	assertStringFlag(t, second, "out", "second-output")
	assertStringFlag(t, second, "dir", "")
}

func TestCryptoCommandDefaultsAndRequiredValidationRemain(t *testing.T) {
	random := newRandomCmd()
	gotLength, err := random.Flags().GetInt("length")
	if err != nil || gotLength != 16 {
		t.Fatalf("random length = %d, %v; want 16", gotLength, err)
	}
	assertStringFlag(t, random, "type", "string")

	generateKey := newGenerateKeyCmd()
	gotSize, err := generateKey.Flags().GetInt("size")
	if err != nil || gotSize != 4096 {
		t.Fatalf("generate-key size = %d, %v; want 4096", gotSize, err)
	}
	assertStringFlag(t, generateKey, "type", "rsa")

	for name, cmd := range map[string]*cobra.Command{
		"encrypt":      newEncryptCmd(),
		"decrypt":      newDecryptCmd(),
		"pass-encrypt": newPassEncryptCmd(),
		"pass-decrypt": newPassDecryptCmd(),
	} {
		cmd.SetArgs(nil)
		if err := cmd.Execute(); err == nil {
			t.Fatalf("%s should fail required flag validation", name)
		}
	}
	for name, cmd := range map[string]*cobra.Command{
		"encrypt":      newEncryptCmd(),
		"decrypt":      newDecryptCmd(),
		"pass-encrypt": newPassEncryptCmd(),
		"pass-decrypt": newPassDecryptCmd(),
		"generate-key": newGenerateKeyCmd(),
	} {
		flag := cmd.Flags().Lookup("force")
		if flag == nil || flag.DefValue != "false" {
			t.Errorf("%s force flag = %#v; want default false", name, flag)
		}
	}
}

func TestRandomCommandInstancesDoNotShareLength(t *testing.T) {
	first := newRandomCmd()
	second := newRandomCmd()

	if err := first.Flags().Set("length", "9"); err != nil {
		t.Fatal(err)
	}
	assertFlagInt(t, first, "length", 9)
	assertFlagInt(t, second, "length", 16)
}

func TestEncryptCommandRepeatedInstancesDoNotReuseFlags(t *testing.T) {
	first := newEncryptCmd()
	if err := first.Flags().Set("file", "first.txt"); err != nil {
		t.Fatal(err)
	}
	assertStringFlag(t, first, "file", "first.txt")

	second := newEncryptCmd()
	assertStringFlag(t, second, "file", "")
	fileFlag := second.Flags().Lookup("file")
	if fileFlag == nil || fileFlag.Shorthand != "f" {
		t.Fatal("encrypt -f shorthand was removed")
	}
	if err := second.Flags().Set("file", "second.txt"); err != nil {
		t.Fatal(err)
	}
	assertStringFlag(t, second, "file", "second.txt")
}

func assertStringFlag(t *testing.T, cmd *cobra.Command, name, want string) {
	t.Helper()
	got, err := cmd.Flags().GetString(name)
	if err != nil || got != want {
		t.Fatalf("flag %s = %q, %v; want %q", name, got, err, want)
	}
}

func assertFlagInt(t *testing.T, cmd *cobra.Command, name string, want int) {
	t.Helper()
	got, err := cmd.Flags().GetInt(name)
	if err != nil || got != want {
		t.Fatalf("flag %s = %d, %v; want %d", name, got, err, want)
	}
}
