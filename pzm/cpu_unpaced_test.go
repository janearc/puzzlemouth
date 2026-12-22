// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package pzm_test

import (
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// grinds is a verb that can hold a cpu of its own.
var grinds = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.FullCPU)

// declareBoth gives a tool one heavy verb and one delegating verb, neither
// of which the check may run in these tests.
func declareBoth(t *testing.T, tool *pzm.Tool) {
	tool.Declare(pzm.NewCommand("grind", "grinds", "# grind",
		"Example_grind", grinds, neverRun{t}.run))
	tool.Declare(pzm.NewCommand("hand", "hands its work off", "# hand",
		"Example_hand", hands, neverRun{t}.run))
}

// A tool that leaves pacing out needs no workload for its heavy or its
// delegating verbs, and refuses one; the same verbs in an ordinary tool
// still need theirs. The two ways of saying what the check runs, a tool's
// LegacyUnpaced and a verb's own facts, hold together.
//
//	tests: Tool.LegacyUnpaced, Tool.CheckShares
//	behaviour: an unpaced tool needs and takes no workload, while an ordinary tool still needs one
//	ft:id=pzm.cpu_unpaced.a_legacy_unpaced_tool_needs_no_workloads
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-09
func TestALegacyUnpacedToolNeedsNoWorkloads(t *testing.T) {
	legacy := pzm.NewTool("legacy", "keeps its old contract", pzm.BuildInfo{})
	legacy.LegacyUnpaced()
	declareBoth(t, legacy)
	if err := legacy.CheckShares(); err != nil {
		t.Fatalf("an unpaced tool was asked for workloads: %v", err)
	}
	for _, name := range []verb.Name{"grind", "hand"} {
		err := legacy.CheckShares(pzm.NewCPUWorkload(name))
		if err == nil || !strings.Contains(err.Error(), "has no heavy verb") {
			t.Errorf("a workload for unpaced %s: %v", name, err)
		}
	}
	ordinary := pzm.NewTool("ordinary", "is checked", pzm.BuildInfo{})
	declareBoth(t, ordinary)
	err := ordinary.CheckShares()
	if err == nil || !strings.Contains(err.Error(), "needs a CPUWorkload") {
		t.Fatalf("an ordinary tool's heavy verb went unchecked: %v", err)
	}
}
