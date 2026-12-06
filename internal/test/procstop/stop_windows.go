package procstop

import (
	"errors"
	"os"
	"os/exec"
	"syscall"
)

const ctrlBreakEvent = 1

var generateConsoleCtrlEvent = syscall.NewLazyDLL("kernel32.dll").NewProc("GenerateConsoleCtrlEvent")

func Configure(command *exec.Cmd) {
	command.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}

func Stop(process *os.Process) error {
	if err := process.Signal(syscall.Signal(0)); !errors.Is(err, syscall.EWINDOWS) {
		return err
	}
	if succeeded, _, err := generateConsoleCtrlEvent.Call(ctrlBreakEvent, uintptr(process.Pid)); succeeded == 0 {
		return err
	}
	return nil
}
