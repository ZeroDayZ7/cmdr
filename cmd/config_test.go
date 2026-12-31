package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/globalconfig"
)

func TestConfigSetGetAndPathCommandsUseHomeCMDRDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	appData := filepath.Join(t.TempDir(), "AppData", "Roaming")
	t.Setenv("APPDATA", appData)

	var output bytes.Buffer
	setCmd := NewConfigCmd()
	setCmd.SetOut(&output)
	setCmd.SetErr(&output)
	setCmd.SetArgs([]string{"set", "book.browser", `C:\Program Files\Brave\brave.exe`})
	if err := setCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	wantDir := filepath.Join(home, ".cmdr")
	wantBookPath := filepath.Join(wantDir, "book-config.yaml")
	if !strings.Contains(output.String(), wantBookPath) {
		t.Fatalf("set command did not print Book config location: %s", output.String())
	}

	output.Reset()
	getCmd := NewConfigCmd()
	getCmd.SetOut(&output)
	getCmd.SetErr(&output)
	getCmd.SetArgs([]string{"get", "book.browser"})
	if err := getCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(output.String()) != `C:\Program Files\Brave\brave.exe` {
		t.Fatalf("get command returned %q", output.String())
	}

	output.Reset()
	pathCmd := NewConfigCmd()
	pathCmd.SetOut(&output)
	pathCmd.SetArgs([]string{"path"})
	if err := pathCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if strings.TrimSpace(output.String()) != wantDir {
		t.Fatalf("path command returned %q, want CMDR directory %q", output.String(), wantDir)
	}
	if _, err := os.Stat(wantBookPath); err != nil {
		t.Fatalf("Book config does not exist at reported location: %v", err)
	}
	if _, err := os.Stat(filepath.Join(appData, "cmdr", "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("unexpected config was written under APPDATA: err=%v", err)
	}
}

func TestConfigGetMissingSettingIsClear(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	cmd := NewConfigCmd()
	cmd.SetArgs([]string{"get", "book.browser"})
	if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), globalconfig.ErrKeyNotFound.Error()) {
		t.Fatalf("expected missing key message, got %v", err)
	}
}
