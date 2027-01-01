//go:build windows

package profiles

import (
	"fmt"

	"golang.org/x/sys/windows"
)

func secureConfigDirectory(path string) error {
	return setPrivateDACL(path, true)
}

func secureConfigFile(path string) error {
	return setPrivateDACL(path, false)
}

func setPrivateDACL(path string, directory bool) error {
	token := windows.GetCurrentProcessToken()
	tokenUser, err := token.GetTokenUser()
	if err != nil {
		return fmt.Errorf("read current user SID: %w", err)
	}
	userSID := tokenUser.User.Sid.String()

	aceFlags := ""
	if directory {
		aceFlags = "OICI"
	}
	sddl := fmt.Sprintf("D:P(A;%s;FA;;;SY)(A;%s;FA;;;%s)", aceFlags, aceFlags, userSID)
	descriptor, err := windows.SecurityDescriptorFromString(sddl)
	if err != nil {
		return fmt.Errorf("create private security descriptor: %w", err)
	}
	dacl, _, err := descriptor.DACL()
	if err != nil {
		return fmt.Errorf("read private security descriptor DACL: %w", err)
	}
	if dacl == nil {
		return fmt.Errorf("private security descriptor has no DACL")
	}
	if err := windows.SetNamedSecurityInfo(
		path,
		windows.SE_FILE_OBJECT,
		windows.DACL_SECURITY_INFORMATION|windows.PROTECTED_DACL_SECURITY_INFORMATION,
		nil,
		nil,
		dacl,
		nil,
	); err != nil {
		return fmt.Errorf("apply private DACL: %w", err)
	}
	return nil
}
