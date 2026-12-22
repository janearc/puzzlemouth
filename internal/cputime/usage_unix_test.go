// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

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

// TestWorkloadIncludesReapedCPU
//
//	tests: cputime.Workload
//	behaviour: the workload includes the CPU of a child that has been reaped
//	ft:id=cputime.usage_unix.workload_includes_reaped_cpu
//	ft:role=correctness
//	ft:inputs=env;child-process
//	ft:constraints=wall-clock;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-05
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
	minimum := reference(t, unix.RUSAGE_SELF, unix.RUSAGE_CHILDREN)
	used, err := cputime.Workload()
	maximum := reference(t, unix.RUSAGE_SELF, unix.RUSAGE_CHILDREN)
	if err != nil || used < minimum || used > maximum {
		t.Fatalf("expected %v <= %v <= %v: %v", minimum, used, maximum, err)
	}
}

// Own is the process's own CPU: a child it reaps adds none, so after a
// busy child the own reading is the self reading, not the whole.
//
//	tests: cputime.Own
//	behaviour: a reaped child adds nothing to the process's own CPU time
//	anti-test of: TestWorkloadIncludesReapedCPU
//	ft:id=cputime.usage_unix.own_leaves_out_reaped_cpu
//	ft:role=correctness
//	ft:inputs=env;child-process
//	ft:constraints=wall-clock;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-09
func TestOwnLeavesOutReapedCPU(t *testing.T) {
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
	command := exec.Command(executable, "-test.run=^TestOwnLeavesOutReapedCPU$")
	command.Env = append(os.Environ(), "PZM_RUSAGE_CHILD=1", "GORACE=atexit_sleep_ms=0")
	if err := command.Run(); err != nil {
		t.Fatal(err)
	}
	minimum := reference(t, unix.RUSAGE_SELF)
	used, err := cputime.Own()
	maximum := reference(t, unix.RUSAGE_SELF)
	whole := reference(t, unix.RUSAGE_SELF, unix.RUSAGE_CHILDREN)
	if err != nil || used < minimum || used > maximum || used >= whole {
		t.Fatalf("expected %v <= %v <= %v < %v: %v", minimum, used, maximum, whole, err)
	}
}

// reference reads the CPU charged to the scopes named.
func reference(t *testing.T, scopes ...int) time.Duration {
	t.Helper()
	var result time.Duration
	for _, scope := range scopes {
		var usageRecord unix.Rusage
		if err := unix.Getrusage(scope, &usageRecord); err != nil {
			t.Fatal(err)
		}
		result += time.Duration(usageRecord.Utime.Nano()) + time.Duration(usageRecord.Stime.Nano())
	}
	return result
}
