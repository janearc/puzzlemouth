// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package verb_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/verb"
)

// deletes are the facts of a verb that deletes in its state directory.
var deletes = verb.NewFacts(verb.WritesState, verb.Deletes,
	verb.ThisMachine, verb.NoOne, verb.Light)

// refused is why a verb with these facts cannot be made, or "".
func refused(facts verb.Facts) string {
	_, err := verb.New("foo", 'f', "h", "p", "ExampleFoo", facts)
	if err == nil {
		return ""
	}
	return err.Error()
}

// Facts with none stated are refused once for each part. Each refusal
// names the part and what to give, and all of them come at once.
//
//	tests: verb.New, verb.Facts
//	behaviour: unstated facts are refused once for each part, all in one error
//	ft:id=verb.facts.facts_left_out_are_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-18
func TestFactsLeftOutAreRefused(t *testing.T) {
	var unstated verb.Facts
	said := refused(unstated)
	for _, says := range []string{
		"facts: where it writes is not said: give WritesNothing, " +
			"WritesState, WritesConfig, WritesTree or WritesTo on " +
			"one line",
		"facts: what it does to what is there is not said: give " +
			"LeavesAlone, Changes or Deletes",
		"facts: whether it reaches outside the machine is not said: " +
			"give ThisMachine or Outside",
		"facts: whether it needs a person is not said: give NoOne, " +
			"Prompt, Passphrase, Confirmation or UntilEnded",
		"facts: how hard it works the machine is not said: give " +
			"Light, FullCPU, FullGPU or Delegated",
	} {
		if !strings.Contains(said, says) {
			t.Errorf("no facts: %q, want %q", said, says)
		}
	}
}

// Each part left out alone is refused alone, as is any value outside its
// kind.
//
//	tests: verb.New, verb.NewFacts
//	behaviour: a single unstated or unknown fact draws one refusal naming that part
//	ft:id=verb.facts.each_fact_is_stated
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-18
func TestEachFactIsStated(t *testing.T) {
	const unstatedKind = 0 // Defined by the zero value of a fact.
	const unknownKind = 9  // Defined to lie outside the enumeration in this fixture.
	for part, facts := range map[string]verb.Facts{
		"where it writes": verb.NewFacts("", verb.Deletes,
			verb.ThisMachine, verb.NoOne, verb.Light),
		"what it does to what is there": verb.NewFacts(verb.WritesState,
			unknownKind, verb.ThisMachine, verb.NoOne, verb.Light),
		"whether it reaches outside the machine": verb.NewFacts(
			verb.WritesState, verb.Deletes, unstatedKind, verb.NoOne, verb.Light),
		"whether it needs a person": verb.NewFacts(verb.WritesState,
			verb.Deletes, verb.ThisMachine, unknownKind, verb.Light),
		"how hard it works the machine": verb.NewFacts(verb.WritesState,
			verb.Deletes, verb.ThisMachine, verb.NoOne, unstatedKind),
	} {
		said := refused(facts)
		if strings.Count(said, "facts:") != one ||
			!strings.Contains(said, part+" is not said") {
			t.Errorf("%s left out: %q", part, said)
		}
	}
}

// Facts that cannot all be true are refused. Writing nothing means
// changing and deleting nothing. Each named place is one line and holds
// no semicolon, which --agent-help puts between the facts.
//
//	tests: verb.New, verb.NewFacts, verb.WritesTo
//	behaviour: contradictory facts and places holding a newline or semicolon are refused
//	ft:id=verb.facts.facts_that_cannot_be_are_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-18
func TestFactsThatCannotBeAreRefused(t *testing.T) {
	for _, each := range []struct {
		facts verb.Facts
		says  string
	}{
		{verb.NewFacts(verb.WritesNothing, verb.Deletes, verb.ThisMachine,
			verb.NoOne, verb.Light), "it writes nothing, so it cannot"},
		{verb.NewFacts(verb.WritesNothing, verb.Changes, verb.ThisMachine,
			verb.NoOne, verb.Light), "it writes nothing, so it cannot"},
		{verb.NewFacts(verb.WritesTo("a place\nand another"),
			verb.Deletes, verb.ThisMachine, verb.NoOne, verb.Light),
			"where it writes is not said"},
		{verb.NewFacts(verb.WritesTo("its state directory; the working "+
			"tree"), verb.Changes, verb.ThisMachine, verb.NoOne,
			verb.Light), "where it writes holds a semicolon, which " +
			"--agent-help puts between the facts: join two places " +
			"with and"},
		{verb.NewFacts(verb.WritesTo("nothing; leaves what is there"),
			verb.Deletes, verb.Outside, verb.Passphrase, verb.FullGPU),
			"holds a semicolon"},
	} {
		if said := refused(each.facts); !strings.Contains(said,
			each.says) {
			t.Errorf("%v: %q, want %q", each.facts, said, each.says)
		}
	}
}

// Writing anywhere changes things, and writing nothing does not.
//
//	tests: Facts.WritesAnything, verb.WritesTo, verb.New
//	behaviour: every place written counts as writing and WritesNothing does not
//	ft:id=verb.facts.writes_anything_is_writing_anywhere
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-18
func TestWritesAnythingIsWritingAnywhere(t *testing.T) {
	for _, place := range []verb.Writes{verb.WritesState,
		verb.WritesConfig, verb.WritesTree, verb.WritesTo("a channel")} {
		facts := verb.NewFacts(place, verb.Changes, verb.ThisMachine,
			verb.NoOne, verb.Light)
		if !facts.WritesAnything() || refused(facts) != "" {
			t.Errorf("writing %s: %q", place, refused(facts))
		}
	}
	if readsOnly.WritesAnything() {
		t.Error("writing nothing changes things")
	}
}

// Every stated fact has its words, so no line of --agent-help has a part
// missing.
//
//	tests: Facts.String, verb.New
//	behaviour: each stated fact renders as five non-empty parts separated by semicolons
//	ft:id=verb.facts.every_fact_has_words
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=census
//	added: 2026-10-18
func TestEveryFactHasWords(t *testing.T) {
	every := []verb.Facts{verb.NewFacts(verb.WritesNothing,
		verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.Light)}
	for _, existing := range []verb.Existing{verb.LeavesAlone,
		verb.Changes, verb.Deletes} {
		every = append(every, verb.NewFacts(verb.WritesTree, existing,
			verb.ThisMachine, verb.NoOne, verb.Light))
	}
	for _, reaches := range []verb.Reach{verb.ThisMachine, verb.Outside} {
		destination := verb.WritesTo("x")
		every = append(every, verb.NewFacts(destination,
			verb.Changes, reaches, verb.NoOne, verb.Light))
	}
	for _, needs := range []verb.Person{verb.NoOne, verb.Prompt,
		verb.Passphrase, verb.Confirmation, verb.UntilEnded} {
		every = append(every, verb.NewFacts(verb.WritesConfig,
			verb.Changes, verb.ThisMachine, needs, verb.Light))
	}
	for _, load := range []verb.Load{verb.Light, verb.FullCPU,
		verb.FullGPU, verb.Delegated} {
		every = append(every, verb.NewFacts(verb.WritesState,
			verb.Deletes, verb.ThisMachine, verb.NoOne, load))
	}
	const separators = 4 // Defined by the five components of a facts line.
	for _, facts := range every {
		said := facts.String()
		if refused(facts) != "" || strings.Count(said, "; ") != separators ||
			strings.Contains(said, "; ;") ||
			strings.HasSuffix(said, "; ") {
			t.Errorf("%q: %q", said, refused(facts))
		}
	}
}

// the test: a verb is heavy when it can hold a cpu or the gpu at full
// load, and light otherwise; pzm gives the heavy ones --share. A verb
// that hands its heavy work to another process is not heavy itself.
//
//	tests: Facts.Heavy
//	behaviour: only FullCPU and FullGPU loads are heavy
//	ft:id=verb.facts.heavy_is_a_full_load
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-11-08
func TestHeavyIsAFullLoad(t *testing.T) {
	for load, heavy := range map[verb.Load]bool{verb.Light: false,
		verb.FullCPU: true, verb.FullGPU: true, verb.Delegated: false} {
		facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
			verb.ThisMachine, verb.NoOne, load)
		if facts.Heavy() != heavy {
			t.Errorf("%v: heavy %v, not %v", facts, facts.Heavy(), heavy)
		}
	}
}

// A verb delegates only when it says Delegated, and runs until it is
// ended only when it says UntilEnded. Each is said in its own words.
//
//	tests: Facts.Delegates, Facts.RunsUntilEnded, Facts.String
//	behaviour: delegating and running until ended follow only their own facts and have their own words
//	ft:id=verb.facts.delegated_and_until_ended_are_their_own_facts
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-09
func TestDelegatedAndUntilEndedAreTheirOwnFacts(t *testing.T) {
	for load, delegates := range map[verb.Load]bool{verb.Light: false,
		verb.FullCPU: false, verb.FullGPU: false, verb.Delegated: true} {
		facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
			verb.ThisMachine, verb.NoOne, load)
		if facts.Delegates() != delegates || facts.RunsUntilEnded() {
			t.Errorf("%v: delegates %v, not %v", facts, facts.Delegates(),
				delegates)
		}
	}
	for needs, ended := range map[verb.Person]bool{verb.NoOne: false,
		verb.Prompt: false, verb.Passphrase: false,
		verb.Confirmation: false, verb.UntilEnded: true} {
		facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
			verb.ThisMachine, needs, verb.FullGPU)
		if facts.RunsUntilEnded() != ended || facts.Delegates() {
			t.Errorf("%v: until ended %v, not %v", facts,
				facts.RunsUntilEnded(), ended)
		}
	}
	both := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
		verb.ThisMachine, verb.UntilEnded, verb.Delegated).String()
	for _, says := range []string{"runs until a person ends it",
		"light, and waits on heavy work in another process"} {
		if !strings.Contains(both, says) {
			t.Errorf("%q does not say %q", both, says)
		}
	}
}

// writing is a command's test file with examples that run its verb wet
// and dry, and ones that only seem to run it dry.
var writing = fstest.MapFS{"tidy_test.go": {Data: []byte(`package tidy_test

func ExampleWet() {
	run("tidy")
	// Output:
}

func ExampleDry() {
	run("tidy", "--dry-run")
	// Output:
}

func ExampleListed() {
	tool.Run([]string{"tidy", "--dry-run"}, os.Stdout, os.Stderr)
	// Output:
}

func ExampleInAHelper() {
	where.keel("tidy", "--dry-run")
	// Output:
}

func ExampleInAComment() {
	// tidy "--dry-run" would show it
	run("tidy")
	// Output:
}

func ExampleSetAside() {
	dry := "--dry-run"
	_ = dry
	run("tidy")
	// Output:
}

func ExampleInAFunction() {
	run("tidy", func() { flag := "--dry-run"; _ = flag })
	// Output:
}
`)}}

// The example of a verb that writes must pass "--dry-run" to some call,
// alone or in a list. Naming it in a comment is not that. Nor is the
// string set aside or inside a function handed to the call. The check does
// not see which verb the call runs. One that writes nothing need not.
func checkWritingExample(t *testing.T, example verb.Example, facts verb.Facts) error {
	t.Helper()
	made, err := verb.New("tidy", 't', "h", "p", example, facts)
	if err != nil {
		t.Fatal(err)
	}
	return verb.Check(writing, made)
}

// TestAWritingVerbsExampleMustPassDryRun
//
//	tests: verb.New, verb.Check
//	behaviour: a writing verb's example must hand --dry-run to a call, alone or in a list
//	ft:id=verb.facts.a_writing_verbs_example_must_pass_dry_run
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-24
func TestAWritingVerbsExampleMustPassDryRun(t *testing.T) {
	for _, example := range []verb.Example{"ExampleWet",
		"ExampleInAComment", "ExampleSetAside", "ExampleInAFunction"} {
		if err := checkWritingExample(t, example, deletes); err == nil ||
			!strings.Contains(err.Error(), "verb tidy: it writes its "+
				"state directory, so "+string(example)+" must pass "+
				"\"--dry-run\" to some call, and none does") {
			t.Errorf("%s: %v", example, err)
		}
	}
	for _, example := range []verb.Example{"ExampleDry",
		"ExampleListed", "ExampleInAHelper"} {
		if err := checkWritingExample(t, example, deletes); err != nil {
			t.Errorf("%s: %v", example, err)
		}
	}
	if err := checkWritingExample(t, "ExampleWet", readsOnly); err != nil {
		t.Errorf("a verb that only reads: %v", err)
	}
}
