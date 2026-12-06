//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package pzm_test

import (
	"context"
	"crypto/sha256"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/cputime"
	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// Exercise a real external worker. The parent provides the idler, while
// the child's work can only be observed through reaped-child accounting.
func TestCPUOfExternalWorker(t *testing.T) {
	if os.Getenv("PZM_TEST_CHILD_HASH") == "1" {
		start, err := cputime.Workload()
		if err != nil {
			t.Fatal(err)
		}
		batch := policy.Int("cpu-fixture-hash-batch")
		target := time.Duration(policy.Int("cpu-child-fixture-ms")) * time.Millisecond
		var sum [sha256.Size]byte
		for {
			for range batch {
				sum = sha256.Sum256(sum[:])
			}
			now, err := cputime.Workload()
			if err != nil {
				t.Fatal(err)
			}
			if now-start >= target {
				return
			}
		}
	}
	for _, paced := range []bool{true, false} {
		tool := pzm.NewTool("jobs", "jobs", pzm.BuildInfo{})
		worker := externalWorker{t.Context(), paced}
		facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.FullCPU)
		tool.Declare(pzm.NewCommand("jobs", "run jobs", "# jobs", "Example_jobs", facts, worker.run))
		var report strings.Builder
		err := tool.CheckShares(pzm.NewCPUWorkload("jobs").WithReport(&report))
		if paced && err != nil || !paced && (err == nil || !strings.Contains(err.Error(), "cores")) {
			t.Fatal(paced, err, report.String())
		}
		t.Log(report.String())
	}
}

// externalWorker runs one CPU-consuming process under its assigned share.
type externalWorker struct {
	ctx   context.Context
	paced bool
}

// run brackets child CPU time with the consuming verb’s idler.
func (worker externalWorker) run(call pzm.Call) error {
	i := call.Share().Idler()
	if err := i.Begin(); err != nil {
		return err
	}
	if !worker.paced {
		if err := i.Idle(worker.ctx); err != nil {
			return err
		}
	}
	cmd := exec.CommandContext(worker.ctx, os.Args[firstWord], "-test.run=^TestCPUOfExternalWorker$")
	cmd.Env = append(os.Environ(), "PZM_TEST_CHILD_HASH=1", "GORACE=atexit_sleep_ms=0")
	if err := cmd.Run(); err != nil {
		return err
	}
	if worker.paced {
		return i.Idle(worker.ctx)
	}
	return nil
}
