// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"bytes"
	"errors"
	"go/types"
	"os"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"golang.org/x/tools/go/packages"
)

// readsOnly are the facts of a verb that only reads, as most of the
// tests' verbs do.
var readsOnly = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.Light)

// ran is what a test tool's verbs saw: which verb, and its arguments.
type ran struct{ said []string }

// fooBar is the run of foo-bar: it says its arguments.
func (seen *ran) fooBar(call pzm.Call) error {
	words := strings.Join(call.Args(), " ")
	seen.said = append(seen.said, "foo-bar "+words)
	_, err := call.Out().Write([]byte("foo " + words))
	return err
}

// built is a tool with two verbs, foo-bar and baz, and what they saw.
func built() (*pzm.Tool, *ran) {
	seen := &ran{}
	tool := pzm.New("demo", "a tool for testing pzm", "", "", "", "")
	tool.Verb("foo-bar", 'f', "foos the bar", "# foo-bar", "ExampleFooBar", readsOnly,
		seen.fooBar)
	tool.Verb("baz", 'b', "fails, always", "# baz", "ExampleBaz", readsOnly,
		failVerb)
	return tool, seen
}

// run is a tool run with args: its exit code, and what it wrote to each.
func run(tool *pzm.Tool, args ...string) (int, string, string) {
	var out, errs bytes.Buffer
	code := tool.Run(args, &out, &errs)
	return code, out.String(), errs.String()
}

// A verb runs by its name, with the arguments after it.
//
//	tests: Tool.Verb, Tool.Run, Call.Args
//	behaviour: a verb named on the command line runs with the words after it
//	ft:id=pzm.tool.a_verb_runs_by_name
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestAVerbRunsByName(t *testing.T) {
	tool, seen := built()
	code, out, _ := run(tool, "foo-bar", "x", "y")
	if code != exitOK || out != "foo x y" || len(seen.said) != one {
		t.Errorf("code %d, out %q, saw %v", code, out, seen.said)
	}
}

// A verb answers to its long flag and its short one as to its name.
//
//	tests: Tool.Run
//	behaviour: a verb runs when asked for by its long or short flag
//	ft:id=pzm.tool.a_verb_answers_to_its_flags
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestAVerbAnswersToItsFlags(t *testing.T) {
	for _, asked := range []string{"--foo-bar", "-f"} {
		tool, _ := built()
		code, out, errs := run(tool, asked, "x")
		if code != exitOK || out != "foo x" {
			t.Errorf("%s: code %d, out %q, errs %q", asked, code, out, errs)
		}
	}
}

// A verb that fails says why, under the tool's and the verb's name, and
// the tool exits 1.
//
//	tests: Tool.Run
//	behaviour: a verb's error is printed under tool and verb names with exit 1
//	ft:id=pzm.tool.a_failing_verb_says_why
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestAFailingVerbSaysWhy(t *testing.T) {
	tool, _ := built()
	code, _, errs := run(tool, "baz")
	if code != exitFailed || !strings.Contains(errs, "demo baz: boom") {
		t.Errorf("code %d, errs %q", code, errs)
	}
}

// A tool asked for what it does not have says so and exits 2, and runs
// nothing.
//
//	tests: Tool.Run
//	behaviour: unknown verbs and two verb flags exit 2 and run nothing
//	anti-test of: TestAVerbRunsByName
//	ft:id=pzm.tool.what_is_not_there_exits_two
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestWhatIsNotThereExitsTwo(t *testing.T) {
	for _, asked := range [][]string{{"nope"}, {"--nope"},
		{"--foo-bar", "--baz"}} {
		tool, seen := built()
		code, _, errs := run(tool, asked...)
		if code != exitRefused || errs == "" || len(seen.said) != none {
			t.Errorf("%v: code %d, errs %q, ran %v", asked, code, errs, seen.said)
		}
	}
}

// A tool whose verbs are declared wrong never runs: it says what is wrong
// and exits 2, and Check, for its tests, says the same.
//
//	tests: Tool.Verb, Tool.Check
//	behaviour: a bad verb name stops all dispatch and Check reports it
//	ft:id=pzm.tool.a_bad_declaration_never_runs
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-14
func TestABadDeclarationNeverRuns(t *testing.T) {
	tool, seen := built()
	tool.Verb("Bad Name", 'q', "h", "p", "ExampleBad", readsOnly, seen.fooBar)
	code, _, errs := run(tool, "foo-bar")
	if code != exitRefused || !strings.Contains(errs, "Bad Name") || len(seen.said) != none {
		t.Errorf("code %d, errs %q, ran %v", code, errs, seen.said)
	}
	if err := tool.Check(); err == nil || !strings.Contains(err.Error(), "Bad Name") {
		t.Errorf("Check said %v", err)
	}
}

// Examples holds a tool's verbs to examples that are there and print what
// they claim, so the docs cannot drift. Nothing in pzm
// called verb.Check.
//
//	tests: Tool.Examples
//	behaviour: Examples accepts a verb with its example and refuses one without
//	ft:id=pzm.tool.examples_are_held
//	ft:role=regression
//	ft:inputs=fixture:pzm test sources
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-15
func TestExamplesAreHeld(t *testing.T) {
	nothing := doNothing
	held := pzm.New("demo", "a tool for testing pzm", "", "", "", "")
	held.Verb("make", 'm', "makes a tool", "# make", "ExampleNew", readsOnly, nothing)
	if err := held.Examples(os.DirFS(".")); err != nil {
		t.Errorf("an example that is there and holds: %v", err)
	}
	missing := pzm.New("demo", "a tool for testing pzm", "", "", "", "")
	missing.Verb("gone", 'g', "has no example", "# gone", "ExampleGone", readsOnly,
		nothing)
	if missing.Examples(os.DirFS(".")) == nil {
		t.Error("a verb with no example was let through")
	}
}

// A verb declared with nothing to do is refused like any other part left
// out, so the tool never calls through nil. It was found by probing.
//
//	tests: Tool.Verb, Tool.Check
//	behaviour: a verb with a nil handler is refused when declared
//	ft:id=pzm.tool.a_verb_with_nothing_to_do_is_refused
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-15
func TestAVerbWithNothingToDoIsRefused(t *testing.T) {
	tool, seen := built()
	tool.Verb("idle", 'i', "does nothing", "# idle", "ExampleIdle", readsOnly, nil)
	code, _, errs := run(tool, "idle")
	if code != exitRefused || !strings.Contains(errs, "give it a Do") || len(seen.said) != none {
		t.Errorf("code %d, errs %q, ran %v", code, errs, seen.said)
	}
	if tool.Check() == nil {
		t.Error("Check let a verb with no Do in")
	}
}

// -h is pzm's, for help. A verb given it is refused when declared, not
// left for cobra to panic over. Found by probing, 2026-10-15.
//
//	tests: Tool.Verb, Tool.Run
//	behaviour: a verb that takes -h is refused at dispatch
//	ft:id=pzm.tool.short_h_is_pzms
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-15
func TestShortHIsPzms(t *testing.T) {
	tool, _ := built()
	tool.Verb("hello", 'h', "says hello", "# hello", "ExampleHello", readsOnly,
		doNothing)
	code, _, errs := run(tool, "--help")
	if code != exitRefused || !strings.Contains(errs, "-h is pzm's own") {
		t.Errorf("code %d, errs %q", code, errs)
	}
}

// Two verbs may not share a name or a short flag, and any number may go
// without a short flag.
//
//	tests: Tool.Verb, Tool.Check
//	behaviour: shared names or short flags are refused, missing short flags are not
//	ft:id=pzm.tool.two_verbs_cannot_be_one
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-14
func TestTwoVerbsCannotBeOne(t *testing.T) {
	nothing := doNothing
	for _, second := range []struct {
		why   string
		name  verb.Name
		short verb.Short
	}{{"the same name", "foo-bar", 'q'}, {"the same short flag", "other", 'f'}} {
		tool, _ := built()
		tool.Verb(second.name, second.short, "h", "p", "ExampleOther", readsOnly, nothing)
		if tool.Check() == nil {
			t.Errorf("%s was let in", second.why)
		}
	}
	tool := pzm.New("demo", "a tool for testing pzm", "", "", "", "")
	tool.Verb("one", verb.NoShort, "h", "p", "ExampleOne", readsOnly, nothing)
	tool.Verb("two", verb.NoShort, "h", "p", "ExampleTwo", readsOnly, nothing)
	if err := tool.Check(); err != nil {
		t.Errorf("two verbs without short flags: %v", err)
	}
}

// --help, or nothing at all, lists every verb with its line of help.
//
//	tests: Tool.Run
//	behaviour: tool help names every verb and its line of help
//	ft:id=pzm.tool.help_lists_every_verb
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestHelpListsEveryVerb(t *testing.T) {
	for _, asked := range [][]string{{"--help"}, {}} {
		tool, _ := built()
		code, out, _ := run(tool, asked...)
		for _, want := range []string{"demo", "foo-bar", "foos the bar",
			"baz", "fails, always"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: code %d, help has no %q:\n%s", asked, code, want, out)
			}
		}
	}
}

// Nothing pzm exports names cobra or pflag, so a tool built on pzm cannot
// reach through it to the parser underneath.
var toolchainEnvironment = os.Environ()

// TestNothingExportedNamesTheParserUnderneath
//
//	tests: packages.Load
//	behaviour: no exported type, method or field mentions cobra or pflag
//	ft:id=pzm.tool.nothing_exported_names_the_parser_underneath
//	ft:role=correctness
//	ft:inputs=fixture:pzm sources;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=census
//	added: 2026-10-14
func TestNothingExportedNamesTheParserUnderneath(t *testing.T) {
	pkgs, err := packages.Load(&packages.Config{Env: toolchainEnvironment, Mode: packages.NeedTypes | packages.NeedName}, ".")
	if err != nil || len(pkgs) != one {
		t.Fatalf("load pzm: %v", err)
	}
	pkg := pkgs[firstWord]
	if len(pkg.Errors) > none {
		t.Fatal(pkg.Errors)
	}
	inspect := exportedType{t: t}
	for _, name := range pkg.Types.Scope().Names() {
		obj := pkg.Types.Scope().Lookup(name)
		if !obj.Exported() {
			continue
		}
		inspect.check(name, obj.Type())
		typ, ok := obj.Type().(*types.Named)
		if !ok {
			continue
		}
		for i := none; i < typ.NumMethods(); i++ {
			method := typ.Method(i)
			if method.Exported() {
				inspect.check(name+"."+method.Name(), method.Type())
			}
		}
		if st, ok := typ.Underlying().(*types.Struct); ok {
			for i := none; i < st.NumFields(); i++ {
				field := st.Field(i)
				if field.Exported() {
					inspect.check(name+"."+field.Name(), field.Type())
				}
			}
		} else {
			inspect.check(name, typ.Underlying())
		}
	}
}

func failVerb(pzm.Call) error { return errors.New("boom") }

// exportedType checks the packages referenced by a public declaration.
type exportedType struct {
	t    *testing.T
	name string
}

// check renders the full type, visiting each package name in its signature.
func (inspect exportedType) check(name string, typ types.Type) {
	inspect.name = name
	types.TypeString(types.Unalias(typ), inspect.qualify)
}

// qualify refuses parser-specific types on the public surface.
func (inspect exportedType) qualify(pkg *types.Package) string {
	path := pkg.Path()
	switch path {
	case "github.com/spf13/cobra", "github.com/spf13/pflag":
		inspect.t.Errorf("%s exposes %s", inspect.name, path)
	}
	return path
}

// Failure attribution is per invocation. A parse error on the same declared
// command must keep its refusal status even after the handler previously ran.
//
//	tests: Tool.RunWith
//	behaviour: a parse error after a handler failure still exits 2
//	ft:id=pzm.tool.handler_failure_does_not_change_the_next_refusal
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestHandlerFailureDoesNotChangeTheNextRefusal(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("read", "read", "# read", "Example_read", readsOnly, failVerb))
	var errs strings.Builder
	if code := tool.RunWith([]string{"read"}, nil, nil, &errs); code != exitFailed || errs.String() != "sample read: boom\n" {
		t.Fatal(code, errs.String())
	}
	errs.Reset()
	if code := tool.RunWith([]string{"read", "--absent"}, nil, nil, &errs); code != exitRefused || errs.String() != "sample: unknown flag: --absent\n" {
		t.Fatal(code, errs.String())
	}
}
