//go:build unix

package control

import (
	"os/exec"
	"syscall"
)

// A background service must outlive the terminal that started it.
func detach(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
