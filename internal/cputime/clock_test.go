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
