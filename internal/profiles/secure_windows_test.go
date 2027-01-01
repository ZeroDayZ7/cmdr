//go:build windows

package profiles

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

func TestEnsureConfigDirAndAskConfigUsePrivateWindowsDACL(t *testing.T) {
	home := t.TempDir()
	t.Setenv("USERPROFILE", home)
	t.Setenv("HOME", home)

	dir, err := EnsureConfigDir()
	if err != nil {
		t.Fatal(err)
	}
	configPath := filepath.Join(dir, AskConfigFileName)
	if err := os.WriteFile(configPath, []byte(`{"gemini":{"apiKey":"secret"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SecureConfigFile(configPath); err != nil {
		t.Fatal(err)
	}

	token := windows.GetCurrentProcessToken()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	userSID := user.User.Sid.String()

	for _, path := range []string{dir, configPath} {
		sd, err := windows.GetNamedSecurityInfo(path, windows.SE_FILE_OBJECT, windows.DACL_SECURITY_INFORMATION)
		if err != nil {
			t.Fatalf("read ACL for %s: %v", path, err)
		}
		acl := sd.String()
		if !strings.Contains(acl, "D:P") || !strings.Contains(acl, ";;;SY)") || !strings.Contains(acl, ";;;"+userSID+")") {
			t.Errorf("ACL for %s is not explicitly private to SYSTEM and current user: %s", path, acl)
		}
		if strings.Contains(acl, ";;;WD)") || strings.Contains(acl, ";;;BU)") || strings.Contains(acl, ";;;AU)") {
			t.Errorf("ACL for %s grants access to a broad principal: %s", path, acl)
		}
	}
}
