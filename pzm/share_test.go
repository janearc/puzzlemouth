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
func TestAHeavyVerbGivenNoShareRunsAtOneCore(t *testing.T) {
	code, out, errs := run(milled(), "grind")
	if code != exitOK || out != "1 worker at 1 of a core\n" {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// the anti-test: a share that cannot be is refused before the verb runs:
// nothing is written, and the refusal names --share.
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
func TestShareIsOnlyForAHeavyVerb(t *testing.T) {
	code, out, errs := run(milled(), "look", "--share", "1")
	if code != exitRefused || out != "" ||
		!strings.Contains(errs, "unknown flag: --share") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// the anti-test: a light verb's share is the zero share, which no work
// may begin under.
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
func TestTheHelpSaysShare(t *testing.T) {
	_, grindHelp, _ := run(milled(), "grind", "--help")
	_, lookHelp, _ := run(milled(), "look", "--help")
	if !strings.Contains(grindHelp, "--share") ||
		strings.Contains(lookHelp, "--share") {
		t.Errorf("grind:\n%s\nlook:\n%s", grindHelp, lookHelp)
	}
}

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
