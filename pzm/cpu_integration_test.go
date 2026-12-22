// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build windows || darwin || linux || freebsd || netbsd || openbsd || dragonfly

package pzm_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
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

// Each measurement runs in its own process so parallel tests cannot spend
// CPU in the accounting interval. The third fixture idles one token unit
// then does the remaining real work outside the idler.
//
//	tests: Tool.CheckShares, CPUWorkload.WithStreams, Call.Share
//	behaviour: real hashing passes the share check only when its idler paces all of the work
//	ft:id=pzm.cpu_integration.real_cpu_enforcement
//	ft:role=correctness
//	ft:inputs=env;child-process
//	ft:constraints=wall-clock;build-tags:windows,darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestRealCPUEnforcement(t *testing.T) {
	mode := os.Getenv("PZM_TEST_CPU_FIXTURE")
	if mode == "" {
		for _, name := range []string{"paced", "ignored", "token"} {
			timeout := time.Duration(policy.Int("cpu-test-timeout-seconds")) * time.Second
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
			cmd := exec.CommandContext(ctx, os.Args[firstWord], "-test.v", "-test.run=^TestRealCPUEnforcement$")
			cmd.Env = append(os.Environ(), "PZM_TEST_CPU_FIXTURE="+name)
			out, err := cmd.CombinedOutput()
			cancel()
			t.Logf("%s: %s", name, out)
			if err != nil {
				t.Fatalf("%s: %v: %s", name, err, out)
			}
		}
		return
	}
	tool := pzm.New("probe", "measures work", "", "", "", "")
	tool.Verb("work", verb.NoShort, "works", "# work", "Example_work", verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.FullCPU), cpuFixture(mode).run)
	if err := tool.CheckShares(); err == nil {
		t.Fatal("missing workload passed")
	}
	var result bytes.Buffer
	err := tool.CheckShares(pzm.NewCPUWorkload("work").WithStreams(strings.NewReader("seed"), &result).WithReport(os.Stdout))
	if result.Len() != sha256.Size {
		t.Fatalf("handler wrote %d digest bytes", result.Len())
	}
	switch mode {
	case "paced":
		if err != nil {
			t.Fatal(err)
		}
	case "ignored":
		if err == nil || !strings.Contains(err.Error(), "no units") {
			t.Fatalf("ignored: %v", err)
		}
	case "token":
		if err == nil || !strings.Contains(err.Error(), "cores") {
			t.Fatalf("token: %v", err)
		}
	}
}

// TestCPUWorkloadDeclarationAndDispatchErrors
//
//	tests: Tool.CheckShares, pzm.NewCPUWorkload, CPUWorkload.WithStreams
//	behaviour: missing, duplicate, misnamed, failing and undispatched workloads each fail the check
//	ft:id=pzm.cpu_integration.cpu_workload_declaration_and_dispatch_errors
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:windows,darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestCPUWorkloadDeclarationAndDispatchErrors(t *testing.T) {
	tool := pzm.New("sample", "sample", "", "", "", "")
	heavy := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.FullCPU)
	tool.Verb("work", verb.NoShort, "work", "# work", "Example_work", heavy, copyThenFail)
	tool.Verb("light", verb.NoShort, "light", "# light", "Example_light", readsOnly, doNothing)
	var diagnostic strings.Builder
	work := pzm.NewCPUWorkload("work").WithStreams(strings.NewReader("failure detail"), &diagnostic)
	for _, tc := range []struct {
		words []pzm.CPUWorkload
		want  string
	}{
		{nil, "needs a CPUWorkload"},
		{[]pzm.CPUWorkload{work, work}, "duplicate"},
		{[]pzm.CPUWorkload{work, pzm.NewCPUWorkload("other")}, "no heavy verb"},
		{[]pzm.CPUWorkload{work, pzm.NewCPUWorkload("age")}, "no heavy verb"},
		{[]pzm.CPUWorkload{work, pzm.NewCPUWorkload("light")}, "no heavy verb"},
		{[]pzm.CPUWorkload{work}, "fixture failed"},
		{[]pzm.CPUWorkload{pzm.NewCPUWorkload("work", "--help")}, "did not dispatch"},
	} {
		if err := tool.CheckShares(tc.words...); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("expected %s: %v", tc.want, err)
		}
	}
	if diagnostic.String() != "failure detail" {
		t.Fatalf("workload failed without running its handler: %q", diagnostic.String())
	}
}

// copyThenFail lets the workload test observe the verb’s input and output on failure.
func copyThenFail(call pzm.Call) error {
	if _, err := io.Copy(call.Out(), call.In()); err != nil {
		return err
	}
	return errors.New("fixture failed")
}

// cpuFixture chooses how the worker paces its hash batches.
type cpuFixture string

// run accounts for completed hash batches and copies the final digest to the supplied output.
func (mode cpuFixture) run(call pzm.Call) error {
	batch := policy.Int("cpu-fixture-hash-batch")
	target := time.Duration(policy.Int("cpu-fixture-ms")) * time.Millisecond
	idler := call.Share().Idler()
	start, err := cputime.Workload()
	if err != nil {
		return err
	}
	seed, err := io.ReadAll(call.In())
	if err != nil {
		return err
	}
	if string(seed) != "seed" {
		return errors.New("unexpected workload input")
	}
	data := sha256.Sum256(seed)
	for unit := none; ; unit++ {
		paced := mode == "paced" || mode == "token" && unit == none
		if paced {
			if err := idler.Begin(); err != nil {
				return err
			}
		}
		for range batch {
			data = sha256.Sum256(data[:])
		}
		if paced {
			if err := idler.Idle(context.Background()); err != nil {
				return err
			}
		}
		used, err := cputime.Workload()
		if err != nil {
			return err
		}
		if used-start >= target {
			break
		}
	}
	_, err = call.Out().Write(data[:])
	return err
}
