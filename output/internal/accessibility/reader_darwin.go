package accessibility

import (
	"os"

	"golang.org/x/sys/unix"
)

// Active checks if VoiceOver is running for the current user.
func Active() bool {
	procs, _ := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	for _, process := range procs {
		if unix.ByteSliceToString(process.Proc.P_comm[:]) == "VoiceOver" {
			return true
		}
	}
	return false
}
