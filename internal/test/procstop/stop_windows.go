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
	return sendBreak(process.Pid)
}

func sendBreak(groupID int) error {
	if succeeded, _, err := generateConsoleCtrlEvent.Call(ctrlBreakEvent, uintptr(groupID)); succeeded == 0 {
		return err
	}
	return nil
}
