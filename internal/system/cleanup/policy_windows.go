//go:build windows

package cleanup

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/svc"
	"golang.org/x/sys/windows/svc/mgr"
)

func checkTargetCondition(_ context.Context, target Target) error {
	var services []string
	var label string
	switch target.condition {
	case conditionUpdateServices:
		services = []string{"wuauserv", "BITS", "UsoSvc", "DoSvc"}
		label = "Windows Update cache cleanup"
	case conditionWERService:
		services = []string{"WerSvc"}
		label = "Windows Error Reporting cleanup"
	default:
		return nil
	}
	manager, err := mgr.Connect()
	if err != nil {
		return fmt.Errorf("cannot verify service activity for %s: %w", label, err)
	}
	defer func() { _ = manager.Disconnect() }()

	for _, name := range services {
		service, err := manager.OpenService(name)
		if err != nil {
			if errorsIsWindowsCode(err, windows.ERROR_SERVICE_DOES_NOT_EXIST) {
				continue
			}
			return fmt.Errorf("cannot verify service %s; %s is blocked: %w", name, label, err)
		}
		status, queryErr := service.Query()
		_ = service.Close()
		if queryErr != nil {
			return fmt.Errorf("cannot query service %s; %s is blocked: %w", name, label, queryErr)
		}
		if status.State != svc.Stopped {
			return fmt.Errorf("service %s is not stopped; %s is blocked", name, label)
		}
	}
	return nil
}

func captureFileIdentity(path string) (FileIdentity, error) {
	handle, err := openFile(path, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return FileIdentity{}, err
	}
	defer func() { _ = windows.CloseHandle(handle) }()
	info, err := fileInfo(handle)
	if err != nil {
		return FileIdentity{}, err
	}
	if info.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 || info.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return FileIdentity{}, fmt.Errorf("candidate is a reparse point or directory")
	}
	return identityFromWindowsInfo(info), nil
}

func deleteFileByIdentity(ctx context.Context, root string, candidate FileCandidate) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	rootHandle, err := openFile(root, windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return fmt.Errorf("open target root: %w", err)
	}
	defer func() { _ = windows.CloseHandle(rootHandle) }()
	rootInfo, err := fileInfo(rootHandle)
	if err != nil {
		return fmt.Errorf("verify target root: %w", err)
	}
	if rootInfo.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 || rootInfo.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("target root is no longer a plain directory")
	}
	rootFinal, err := finalPath(rootHandle)
	if err != nil {
		return fmt.Errorf("resolve target root handle: %w", err)
	}
	if !strings.EqualFold(filepath.Clean(root), filepath.Clean(rootFinal)) {
		return fmt.Errorf("target root resolves to a different path; deletion blocked")
	}

	fileHandle, err := openFile(candidate.Path, windows.DELETE|windows.FILE_READ_ATTRIBUTES)
	if err != nil {
		return fmt.Errorf("open candidate: %w", err)
	}
	defer func() { _ = windows.CloseHandle(fileHandle) }()
	fileInfo, err := fileInfo(fileHandle)
	if err != nil {
		return fmt.Errorf("verify candidate: %w", err)
	}
	if fileInfo.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 || fileInfo.FileAttributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return fmt.Errorf("candidate is no longer a regular non-reparse file")
	}
	current := identityFromWindowsInfo(fileInfo)
	if current != candidate.Identity {
		return fmt.Errorf("candidate identity changed since scan; deletion blocked")
	}
	fileFinal, err := finalPath(fileHandle)
	if err != nil {
		return fmt.Errorf("resolve candidate handle: %w", err)
	}
	if !withinRoot(rootFinal, fileFinal) {
		return fmt.Errorf("candidate resolves outside the target root; deletion blocked")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	deleteFlag := byte(1)
	if err := windows.SetFileInformationByHandle(fileHandle, windows.FileDispositionInfo, &deleteFlag, uint32(unsafe.Sizeof(deleteFlag))); err != nil {
		return fmt.Errorf("mark candidate for deletion: %w", err)
	}
	return nil
}

func openFile(path string, access uint32) (windows.Handle, error) {
	pathPointer, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return windows.InvalidHandle, err
	}
	return windows.CreateFile(
		pathPointer,
		access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil,
		windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS,
		0,
	)
}

func fileInfo(handle windows.Handle) (windows.ByHandleFileInformation, error) {
	var info windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(handle, &info); err != nil {
		return windows.ByHandleFileInformation{}, err
	}
	return info, nil
}

func identityFromWindowsInfo(info windows.ByHandleFileInformation) FileIdentity {
	nanos := info.LastWriteTime.Nanoseconds()
	modified := time.Time{}
	if nanos > 0 {
		modified = time.Unix(0, nanos).UTC()
	}
	return FileIdentity{
		VolumeSerial: info.VolumeSerialNumber,
		FileIndex:    uint64(info.FileIndexHigh)<<32 | uint64(info.FileIndexLow),
		Size:         int64(uint64(info.FileSizeHigh)<<32 | uint64(info.FileSizeLow)),
		ModifiedAt:   modified,
	}
}

func finalPath(handle windows.Handle) (string, error) {
	buffer := make([]uint16, windows.MAX_LONG_PATH)
	length, err := windows.GetFinalPathNameByHandle(handle, &buffer[0], uint32(len(buffer)), 0)
	if err != nil {
		return "", err
	}
	if length == 0 || int(length) >= len(buffer) {
		return "", fmt.Errorf("final path exceeds Windows path buffer")
	}
	path := windows.UTF16ToString(buffer[:length])
	path = strings.TrimPrefix(path, `\\?\`)
	if strings.HasPrefix(strings.ToUpper(path), `UNC\`) {
		path = `\\` + strings.TrimPrefix(path, `UNC\`)
	}
	return filepath.Clean(path), nil
}

func withinRoot(root, candidate string) bool {
	root = strings.ToLower(filepath.Clean(root))
	candidate = strings.ToLower(filepath.Clean(candidate))
	relative, err := filepath.Rel(root, candidate)
	return err == nil && relative != "." && relative != ".." && !strings.HasPrefix(relative, ".."+string(filepath.Separator)) && !filepath.IsAbs(relative)
}

func errorsIsWindowsCode(err error, code syscall.Errno) bool {
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == code
}
