//go:build windows

package gemini

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/zerodayz7/cmdr/internal/profiles"
	"golang.org/x/sys/windows"
)

func TestSaveConfigPublishesFileWithPrivateWindowsDACL(t *testing.T) {
	home := setGeminiTestHome(t)
	dir, err := profiles.EnsureConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, profiles.AskConfigFileName)
	if err := os.WriteFile(path, []byte(`{"gemini":{"apiKey":"old-secret"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := DefaultConfig()
	cfg.APIKey = "replacement-secret"
	if err := SaveConfig(cfg); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, profiles.ConfigDirName)); err != nil {
		t.Fatal(err)
	}

	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	userSID := user.User.Sid.String()

	for _, target := range []string{dir, path} {
		sd, err := windows.GetNamedSecurityInfo(target, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatalf("read ACL for %s: %v", target, err)
		}
		acl := sd.String()
		if !strings.Contains(acl, "D:P") || !strings.Contains(acl, ";;;SY)") || !strings.Contains(acl, ";;;"+userSID+")") {
			t.Errorf("ACL for %s is not protected for SYSTEM and current user: %s", target, acl)
		}
		for _, principal := range []string{"WD", "BU", "AU"} {
			if strings.Contains(acl, ";;;"+principal+")") {
				t.Errorf("ACL for %s grants access to broad principal %s: %s", target, principal, acl)
			}
		}
	}
}
