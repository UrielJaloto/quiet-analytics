//go:build !windows

package procstop

import (
	"os"
	"os/exec"
	"syscall"
)

func Configure(*exec.Cmd) {}

func Stop(process *os.Process) error {
	return process.Signal(syscall.SIGTERM)
}
