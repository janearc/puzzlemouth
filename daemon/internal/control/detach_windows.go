package control

import (
	"golang.org/x/sys/windows"
	"os/exec"
	"syscall"
)

// detach gives the child its own process group and detaches it from the console.
func detach(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: windows.DETACHED_PROCESS | windows.CREATE_NEW_PROCESS_GROUP}
}
