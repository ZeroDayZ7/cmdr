//go:build windows

package pdf

import (
	"os"
	"os/exec"
	"strconv"
	"syscall"
)

const createNewProcessGroup = 0x00000200

func prepareChromiumProcess(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewProcessGroup | 0x08000000}
	command.Cancel = func() error {
		if command.Process == nil {
			return os.ErrProcessDone
		}
		kill := exec.Command("taskkill", "/T", "/F", "/PID", strconv.Itoa(command.Process.Pid))
		if err := kill.Run(); err != nil {
			return command.Process.Kill()
		}
		return nil
	}
}
