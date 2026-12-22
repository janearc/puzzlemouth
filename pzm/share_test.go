// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// These tests hold pzm's --share to doc/share.md: every heavy verb is
// given it, a share that cannot be is refused before the verb runs, and
// the verb is handed the share as a value, never a string to parse.

// milled is a tool with two verbs: grind is heavy and look is light.
func milled() *pzm.Tool {
	tool := pzm.New("mill", "grinds what it is given", "", "", "", "")
	tool.Verb("grind", 'g', "grinds at its share", "# grind",
		"Example_grind", heavy, grind)
	tool.Verb("look", 'l', "says hello", "# look", "Example_hello",
		readsOnly, hello, pzm.Switch("loud", verb.NoShort, "says it louder"))
	return tool
}

// the test: a heavy verb is given --share however it is asked for and
// wherever among its words the flag is, and is handed what was given.
//
//	tests: Tool.Verb, Call.Share
//	behaviour: a heavy verb receives --share however the flag and verb are placed
//	ft:id=pzm.share.a_heavy_verb_is_given_share
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestAHeavyVerbIsGivenShare(t *testing.T) {
	for _, args := range [][]string{{"grind", "--share", "0.5"},
		{"grind", "--share=0.5"}, {"--grind", "--share", "0.5"},
		{"-g", "--share", "0.5"}, {"--share", "0.5", "grind"}} {
		code, out, errs := run(milled(), args...)
		if code != exitOK || out != "1 worker at 0.5 of a core\n" {
			t.Errorf("%q: code %d, out %q, errs %q", args, code, out, errs)
		}
	}
}

// the test: a heavy verb given no --share runs at one core.
//
//	tests: Call.Share
//	behaviour: a heavy verb with no --share gets one core
//	ft:id=pzm.share.a_heavy_verb_given_no_share_runs_at_one_core
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestAHeavyVerbGivenNoShareRunsAtOneCore(t *testing.T) {
	code, out, errs := run(milled(), "grind")
	if code != exitOK || out != "1 worker at 1 of a core\n" {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// the anti-test: a share that cannot be is refused before the verb runs:
// nothing is written, and the refusal names --share.
//
//	tests: Tool.Run
//	behaviour: an impossible share is refused before the verb runs
//	anti-test of: TestAHeavyVerbIsGivenShare
//	ft:id=pzm.share.a_share_that_cannot_be_is_refused_before_the_verb_runs
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestAShareThatCannotBeIsRefusedBeforeTheVerbRuns(t *testing.T) {
	for _, given := range []string{"0", "-1", "half", "NaN", "Inf",
		"1e9", ""} {
		code, out, errs := run(milled(), "grind", "--share", given)
		if code != exitRefused || out != "" ||
			!strings.Contains(errs, "--share") {
			t.Errorf("%q: code %d, out %q, errs %q", given, code, out, errs)
		}
	}
}

// the anti-test: a light verb has no --share.
//
//	tests: Tool.Run
//	behaviour: a light verb rejects --share as an unknown flag
//	ft:id=pzm.share.share_is_only_for_a_heavy_verb
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-08
func TestShareIsOnlyForAHeavyVerb(t *testing.T) {
	code, out, errs := run(milled(), "look", "--share", "1")
	if code != exitRefused || out != "" ||
		!strings.Contains(errs, "unknown flag: --share") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// the anti-test: a light verb's share is the zero share, which no work
// may begin under.
//
//	tests: Call.Share
//	behaviour: beginning work under a light verb's share fails
//	ft:id=pzm.share.a_light_verbs_share_begins_nothing
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-08
func TestALightVerbsShareBeginsNothing(t *testing.T) {
	var probe lightShareProbe
	tool := pzm.New("mill", "grinds what it is given", "", "", "", "")
	tool.Verb("look", 'l', "says hello", "# look", "Example_hello",
		readsOnly, probe.begin)
	if code, _, errs := run(tool, "look"); code != exitOK || probe.err == nil {
		t.Errorf("code %d, errs %q, began %v", code, errs, probe.err)
	}
}

// the test: --help shows --share for a heavy verb and not a light one.
//
//	tests: Tool.Run
//	behaviour: help lists --share for a heavy verb and not for a light one
//	ft:id=pzm.share.the_help_says_share
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestTheHelpSaysShare(t *testing.T) {
	_, grindHelp, _ := run(milled(), "grind", "--help")
	_, lookHelp, _ := run(milled(), "look", "--help")
	if !strings.Contains(grindHelp, "--share") ||
		strings.Contains(lookHelp, "--share") {
		t.Errorf("grind:\n%s\nlook:\n%s", grindHelp, lookHelp)
	}
}

// TestMalformedShareNamesTheUnparseableValue
//
//	tests: Tool.Run
//	behaviour: a share that is not a number is quoted back in the refusal
//	ft:id=pzm.share.malformed_share_names_the_unparseable_value
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestMalformedShareNamesTheUnparseableValue(t *testing.T) {
	code, out, errs := run(milled(), "grind", "--share", "half")
	if code != exitRefused || out != "" || !strings.Contains(errs, `--share "half" is no number of cores`) {
		t.Fatal(code, out, errs)
	}
}

type lightShareProbe struct{ err error }

func (probe *lightShareProbe) begin(call pzm.Call) error {
	probe.err = call.Share().Idler().Begin()
	return nil
}
