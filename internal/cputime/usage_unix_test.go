//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package cputime_test

import (
	"os"
	"os/exec"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/cputime"
	"github.com/janearc/puzzlemouth/internal/policy"
	"golang.org/x/sys/unix"
)

func TestWorkloadIncludesReapedCPU(t *testing.T) {
	if os.Getenv("PZM_RUSAGE_CHILD") == "1" {
		duration := time.Duration(policy.Int("cpu-child-fixture-ms")) * time.Millisecond
		end := time.Now().Add(duration)
		for time.Now().Before(end) {
			_, _ = os.Stat(os.DevNull)
		}
		return
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	command := exec.Command(executable, "-test.run=^TestWorkloadIncludesReapedCPU$")
	command.Env = append(os.Environ(), "PZM_RUSAGE_CHILD=1", "GORACE=atexit_sleep_ms=0")
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	minimum := reference(t)
	used, err := cputime.Workload()
	maximum := reference(t)
	if err != nil || used < minimum || used > maximum {
		t.Fatalf("expected %v <= %v <= %v: %v", minimum, used, maximum, err)
	}
}

func reference(t *testing.T) time.Duration {
	t.Helper()
	var result time.Duration
	for _, scope := range []int{unix.RUSAGE_SELF, unix.RUSAGE_CHILDREN} {
		var usageRecord unix.Rusage
		if err := unix.Getrusage(scope, &usageRecord); err != nil {
			t.Fatal(err)
		}
		result += time.Duration(usageRecord.Utime.Nano()) + time.Duration(usageRecord.Stime.Nano())
	}
	return result
}
