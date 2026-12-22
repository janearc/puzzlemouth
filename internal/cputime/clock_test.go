// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build windows || darwin || linux || freebsd || netbsd || openbsd || dragonfly

package cputime_test

import (
	"crypto/sha256"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/janearc/puzzlemouth/internal/cputime"
	"github.com/janearc/puzzlemouth/internal/policy"
)

// TestCPUClockAdvancesOnWork
//
//	tests: cputime.Workload
//	behaviour: busy hashing raises the CPU clock by no more than the machine could run
//	ft:id=cputime.clock.cpu_clock_advances_on_work
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=wall-clock;build-tags:windows,darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-05
func TestCPUClockAdvancesOnWork(t *testing.T) {
	start := time.Now()
	before, err := cputime.Workload()
	if err != nil {
		t.Fatal(err)
	}
	duration := time.Duration(policy.Int("cpu-fixture-ms")) * time.Millisecond
	batch := policy.Int("cpu-fixture-hash-batch")
	var digest [sha256.Size]byte
	for time.Since(start) < duration {
		for range batch {
			digest = sha256.Sum256(digest[:])
		}
	}
	runtime.KeepAlive(digest)
	after, err := cputime.Workload()
	capacity := time.Since(start) * time.Duration(runtime.NumCPU())
	if err != nil || after <= before || after-before > capacity {
		t.Fatalf("CPU clock %v to %v, capacity %v: %v", before, after, capacity, err)
	}
}

// TestElapsedSleepDoesNotConsumeTheSameCPUTime
//
//	tests: cputime.Workload
//	behaviour: an hour of virtual sleep is not charged as an hour of CPU
//	anti-test of: TestCPUClockAdvancesOnWork
//	ft:id=cputime.clock.elapsed_sleep_does_not_consume_the_same_cpu_time
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:windows,darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-06
func TestElapsedSleepDoesNotConsumeTheSameCPUTime(t *testing.T) {
	synctest.Test(t, checkSleepAccounting)
}

func checkSleepAccounting(t *testing.T) {
	before, err := cputime.Workload()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Hour)
	after, err := cputime.Workload()
	if err != nil || after < before || after-before >= time.Hour {
		t.Fatalf("one virtual hour of sleep was charged %v CPU: %v", after-before, err)
	}
}
