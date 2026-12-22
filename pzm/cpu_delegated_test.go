// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package pzm_test

import (
	"context"
	"crypto/sha256"
	"errors"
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

// window is a heavy verb that runs until a person ends it.
var window = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.UntilEnded, verb.FullGPU)

// hands is a verb whose heavy work runs in another process it waits on.
var hands = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.Delegated)

// neverRun fails the test that declared it if the check runs it.
type neverRun struct{ t *testing.T }

// run is a window that would never end: the check must not call it.
func (never neverRun) run(pzm.Call) error {
	never.t.Error("the check ran a verb that runs until a person ends it")
	return errors.New("ran")
}

// A verb that runs until a person ends it is not run by the check and
// needs no workload; a workload given for one is refused, and its help
// says it runs until it is ended and that its share is not measured.
//
//	tests: Tool.CheckShares, Tool.Run
//	behaviour: the share check never runs an until-ended verb, refuses it a workload and says so in help
//	ft:id=pzm.cpu_delegated.a_verb_that_runs_until_ended_is_not_run
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-09
func TestAVerbThatRunsUntilEndedIsNotRun(t *testing.T) {
	tool := pzm.NewTool("viewer", "views", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("window", "opens a window", "# window",
		"Example_window", window, neverRun{t}.run))
	if err := tool.CheckShares(); err != nil {
		t.Fatal(err)
	}
	err := tool.CheckShares(pzm.NewCPUWorkload("window"))
	if err == nil || !strings.Contains(err.Error(), "runs until a person ends it") {
		t.Fatalf("a workload for a window: %v", err)
	}
	var help strings.Builder
	tool.Run([]string{"window", "--help"}, &help, &help)
	for _, says := range []string{"--share", "runs until a person ends it, " +
		"so its --share is not measured"} {
		if !strings.Contains(help.String(), says) {
			t.Errorf("help does not say %q: %s", says, help.String())
		}
	}
}

// A delegating verb has no --share, says in its help where its heavy
// work runs, and still needs a workload.
//
//	tests: Tool.CheckShares, Tool.Run
//	behaviour: a delegating verb needs a workload, takes no --share and says where its work runs
//	ft:id=pzm.cpu_delegated.a_delegating_verb_needs_a_workload_and_has_no_share
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-09
func TestADelegatingVerbNeedsAWorkloadAndHasNoShare(t *testing.T) {
	tool := pzm.NewTool("jobs", "jobs", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("hand", "hands work on", "# hand",
		"Example_hand", hands, doNothing))
	err := tool.CheckShares()
	if err == nil || !strings.Contains(err.Error(), "needs a CPUWorkload") {
		t.Fatalf("a delegating verb with no workload: %v", err)
	}
	var help strings.Builder
	tool.Run([]string{"hand", "--help"}, &help, &help)
	if strings.Contains(help.String(), "--share") ||
		!strings.Contains(help.String(), "runs in another process") {
		t.Errorf("help: %s", help.String())
	}
	var refused strings.Builder
	if code := tool.Run([]string{"hand", "--share=0.25"}, &refused, &refused); code == 0 {
		t.Errorf("--share was taken by a delegating verb: %s", refused.String())
	}
}

// A delegating verb that waits on a busy child passes: the child's CPU is
// the child's. A start-up burst in its own process, under its minimum,
// passes. Sustained work of its own, past the minimum, is caught.
//
//	tests: Tool.CheckShares, CPUWorkload.WithReport
//	behaviour: a child's CPU is not charged to a delegating verb, but its own sustained work is refused
//	ft:id=pzm.cpu_delegated.a_delegating_verb_is_held_to_its_own_process
//	ft:role=correctness
//	ft:inputs=env;child-process
//	ft:constraints=wall-clock;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-09
func TestADelegatingVerbIsHeldToItsOwnProcess(t *testing.T) {
	burst := time.Duration(policy.Int("cpu-child-fixture-ms")) * time.Millisecond
	if os.Getenv("PZM_TEST_DELEGATED_CHILD") == "1" {
		hashFor(t, burst)
		return
	}
	sustained := burst + time.Duration(policy.Int("cpu-check-delegated-minimum-ms"))*time.Millisecond
	for _, each := range []struct {
		work pzm.Do
		want string
	}{
		{waitOnChild{t.Context()}.run, ""},
		{hashHere{t, burst}.run, ""},
		{hashHere{t, sustained}.run, "its own process"},
	} {
		tool := pzm.NewTool("jobs", "jobs", pzm.BuildInfo{})
		tool.Declare(pzm.NewCommand("hand", "hands work on", "# hand",
			"Example_hand", hands, each.work))
		var report strings.Builder
		err := tool.CheckShares(pzm.NewCPUWorkload("hand").WithReport(&report))
		if (err == nil) != (each.want == "") || err != nil && !strings.Contains(err.Error(), each.want) {
			t.Errorf("want %q: %v: %s", each.want, err, report.String())
		}
		t.Log(report.String())
	}
}

// waitOnChild hands its heavy work to a child process and waits.
type waitOnChild struct{ ctx context.Context }

// run starts the busy child and waits on it.
func (wait waitOnChild) run(pzm.Call) error {
	command := exec.CommandContext(wait.ctx, os.Args[firstWord],
		"-test.run=^TestADelegatingVerbIsHeldToItsOwnProcess$")
	command.Env = append(os.Environ(), "PZM_TEST_DELEGATED_CHILD=1",
		"GORACE=atexit_sleep_ms=0")
	return command.Run()
}

// hashHere says it delegates and works in its own process for a while.
type hashHere struct {
	t     *testing.T
	while time.Duration
}

// run hashes in its own process for its while.
func (here hashHere) run(pzm.Call) error {
	hashFor(here.t, here.while)
	return nil
}

// hashFor hashes until the process has used the CPU given.
func hashFor(t *testing.T, target time.Duration) {
	start, err := cputime.Own()
	if err != nil {
		t.Fatal(err)
	}
	batch := policy.Int("cpu-fixture-hash-batch")
	var sum [sha256.Size]byte
	for {
		for range batch {
			sum = sha256.Sum256(sum[:])
		}
		now, err := cputime.Own()
		if err != nil {
			t.Fatal(err)
		}
		if now-start >= target {
			return
		}
	}
}
