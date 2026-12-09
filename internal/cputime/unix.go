//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package cputime

import (
	"time"

	"golang.org/x/sys/unix"
)

// Workload counts CPU charged to this process and its reaped children.
func Workload() (time.Duration, error) {
	return totalUsage(unix.RUSAGE_SELF, unix.RUSAGE_CHILDREN)
}

// Own counts CPU charged to this process alone, without its reaped
// children.
func Own() (time.Duration, error) {
	return totalUsage(unix.RUSAGE_SELF)
}

const noCPU = 0 // Defined duration when accounting cannot supply a result.

// totalUsage adds CPU time for the requested resource scopes.
func totalUsage(scopes ...int) (time.Duration, error) {
	var total time.Duration
	for _, scope := range scopes {
		used, err := usage(scope)
		if err != nil {
			return noCPU, err
		}
		total += used
	}
	return total, nil
}

// usage adds user and system time for one resource scope.
func usage(who int) (time.Duration, error) {
	var usageRecord unix.Rusage
	if err := unix.Getrusage(who, &usageRecord); err != nil {
		return noCPU, err
	}
	return time.Duration(usageRecord.Utime.Nano() + usageRecord.Stime.Nano()), nil
}
