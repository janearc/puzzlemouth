// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"fmt"
	"io"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// TestUnrelatedVerbsDoNotIncreaseWarmDispatchAllocations
//
//	tests: Tool.Declare, Tool.RunWith
//	behaviour: warm dispatch allocations stay bounded as verbs are added, and help is cached
//	ft:id=pzm.dispatch_cost.unrelated_verbs_do_not_increase_warm_dispatch_allocations
//	ft:role=hot-path
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestUnrelatedVerbsDoNotIncreaseWarmDispatchAllocations(t *testing.T) {
	small, large := dispatchBenchmarkTool(one), dispatchBenchmarkTool(policy.Int("pzm-benchmark-medium-verbs"))

	for _, args := range [][]string{{"verb0"}, {"verb0", "argument"}} {
		baseline := dispatchMeasure{t, small, args}
		expanded := dispatchMeasure{t, large, args}
		one, many := baseline.allocations(), expanded.allocations()
		if many > float64(policy.Int("pzm-allocation-factor"))*one {
			t.Fatalf("%v: %.0f allocations with 1 verb, %.0f with 64", args, one, many)
		}
	}
	for _, args := range [][]string{nil, {"--agent-help"}, {"--help"}, {"verb0", "--help"}, {"help", "verb0"}} {
		measure := dispatchMeasure{t, large, args}
		if allocations := measure.allocations(); allocations > one {
			t.Fatalf("%v cached help allocated %.0f times", args, allocations)
		}
	}
}

func dispatchBenchmarkTool(verbCount int) *pzm.Tool {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	for i := range verbCount {
		name := verb.Name(fmt.Sprintf("verb%d", i))
		tool.Declare(pzm.NewCommand(name, "read", "# read", "Example_read", readsOnly, doNothing))
	}
	return tool
}

// BenchmarkDeclarationAndDispatch
//
//	tests: pzm.NewTool, Tool.Declare, Tool.RunWith
//	behaviour: reports the cost of building a tool and its first dispatch at three verb counts
//	ft:id=pzm.dispatch_cost.declaration_and_dispatch
//	ft:role=hot-path
//	ft:inputs=inline
//	ft:constraints=wall-clock
//	ft:objective=allocs
//	ft:no-antitest=benchmark
//	added: 2026-12-06
func BenchmarkDeclarationAndDispatch(benchmark *testing.B) {
	for _, size := range []dispatchSize{one, dispatchSize(policy.Int("pzm-benchmark-medium-verbs")), dispatchSize(policy.Int("pzm-benchmark-large-verbs"))} {
		benchmark.Run(fmt.Sprint(size), size.run)
	}

}

// TestIndexedDeclarationDiagnostics
//
//	tests: Tool.Declare, Tool.Flags, Tool.Check
//	behaviour: selector conflicts name their owner, and a rejected batch's flags stay unclaimed
//	ft:id=pzm.dispatch_cost.indexed_declaration_diagnostics
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestIndexedDeclarationDiagnostics(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	run := doNothing
	first := pzm.NewCommand("first", "read", "# read", "Example_read", readsOnly, run)
	second := pzm.NewCommand("second", "read", "# read", "Example_read", readsOnly, run)
	tool.Declare(first.WithShort('a'))
	tool.Declare(second.WithShort('b'))
	tool.Declare(second.WithShort('a'))

	tool.Flags(pzm.Switch("one", 'x', "first"), pzm.Switch("two", 'y', "second"))
	tool.Flags(pzm.Switch("discarded", verb.NoShort, "discard"), pzm.Switch("two", 'x', "conflict"))
	tool.Flags(pzm.Switch("discarded", verb.NoShort, "valid on retry"))
	err := tool.Check()
	if err == nil {
		t.Fatal("conflicts accepted")
	}
	got := err.Error()
	if !strings.Contains(got, "verb second: its name or short flag is first's") ||
		!strings.Contains(got, "flag --two: its name or short flag is --one's\nflag --two: its name or short flag is --two's") ||
		strings.Contains(got, "--discarded") {
		t.Fatalf("unexpected diagnostics: %s", got)
	}
}

// dispatchMeasure measures a single public invocation with warm declarations.
type dispatchMeasure struct {
	t    *testing.T
	tool *pzm.Tool
	args []string
}

// allocations reports allocations per invocation after the warm-up.
func (sample dispatchMeasure) allocations() float64 {
	return testing.AllocsPerRun(policy.Int("pzm-allocation-runs"), sample.run)
}

// run dispatches the specified input, including the regular help paths.
func (sample dispatchMeasure) run() {
	if code := sample.tool.RunWith(sample.args, nil, io.Discard, io.Discard); code != exitOK {
		sample.t.Fatalf("%q: exit %d", sample.args, code)
	}
}

// dispatchSize is the number of verbs in a cold-start benchmark tool.
type dispatchSize int

// run measures construction and the first dispatch together.
func (size dispatchSize) run(benchmark *testing.B) {
	benchmark.ReportAllocs()
	for benchmark.Loop() {
		tool := dispatchBenchmarkTool(int(size))
		if code := tool.RunWith([]string{"verb0"}, nil, io.Discard, io.Discard); code != exitOK {
			benchmark.Fatalf("dispatch returned %d", code)
		}
	}
}
