package cputime

import (
	"time"

	"golang.org/x/sys/windows"
)

// Workload adds kernel and user time charged to the current process.
func Workload() (time.Duration, error) {
	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(windows.CurrentProcess(), &creation, &exit, &kernel, &user); err != nil {
		return 0, err
	}
	return time.Duration(ticks(kernel)+ticks(user)) * filetimeTick, nil
}

// Own is the current process's time. Windows charges a process none of
// its children's, so it is Workload.
func Own() (time.Duration, error) { return Workload() }

// filetimeTick is defined by the Windows file-time format as a hundred nanoseconds.
const filetimeTick = 100 * time.Nanosecond

// ticks joins the high and low halves of a Windows file-time count.
func ticks(stamp windows.Filetime) uint64 {
	const wordBits = 32 // Defined width of each half of a Windows file-time count.
	return uint64(stamp.HighDateTime)<<wordBits | uint64(stamp.LowDateTime)
}
