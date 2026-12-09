//go:build !(windows || darwin || linux || freebsd || netbsd || openbsd || dragonfly)

package cputime

import (
	"errors"
	"time"
)

// Workload reports that this platform has no process CPU clock.
func Workload() (time.Duration, error) {
	return 0, errors.New("process CPU accounting is unavailable on this platform")
}

// Own reports that this platform has no process CPU clock.
func Own() (time.Duration, error) { return Workload() }
