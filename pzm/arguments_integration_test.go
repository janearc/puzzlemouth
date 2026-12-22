// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// TestNamedArgumentsThroughDispatch
//
//	tests: Tool.Declare, Command.WithArguments, Tool.RunWith, Call.Words
//	behaviour: declared positions bind words to names, and a wrong count or help request never runs the verb
//	ft:id=pzm.arguments_integration.named_arguments_through_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestNamedArgumentsThroughDispatch(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	for _, declaration := range []struct {
		name string
		args []pzm.Argument
	}{
		{"single", []pzm.Argument{pzm.Word("FIRST"), pzm.Word("LAST").Optional()}},
		{"rest", []pzm.Argument{pzm.Word("FIRST"), pzm.Rest("LAST")}},
		{"text", []pzm.Argument{pzm.Word("FIRST"), pzm.Text("LAST").Optional()}},
	} {
		tool.Declare(pzm.NewCommand(verb.Name(declaration.name), "read names", "# read", "Example_read", readsOnly, writePositions).WithFlags(pzm.Switch("quiet", 'q', "be quiet")).WithArguments(declaration.args...))
	}
	for _, tc := range []struct {
		line string
		code int
		want string
	}{
		{"single", exitRefused, ""}, {"single a", exitOK, `false ["a"] []`}, {"single a b", exitOK, `false ["a"] ["b"]`}, {"single a b c", exitRefused, ""},
		{"rest a", exitRefused, ""}, {"rest a b -q c", exitOK, `true ["a"] ["b" "c"]`}, {"text -q a b --quiet c", exitOK, `true ["a"] ["b --quiet c"]`}, {"text a", exitOK, `false ["a"] []`},
		{"text a --quiet hello", exitOK, `false ["a"] ["--quiet hello"]`}, {"text --help", exitOK, "quote shell metacharacters"}, {"--agent-help", exitOK, "text text: put options first"},
		{"single --help", exitOK, "single FIRST [LAST]"}, {"rest --help", exitOK, "rest FIRST LAST..."}, {"text --help", exitOK, "text FIRST [LAST...]"},
	} {
		var out, errs strings.Builder
		code := tool.RunWith(strings.Fields(tc.line), nil, &out, &errs)
		if code != tc.code || !strings.Contains(out.String(), tc.want) || tc.code != exitOK && out.Len() != none {
			t.Errorf("%s: %d %q %q", tc.line, code, out.String(), errs.String())
		}
	}
}

// TestInvalidArgumentDeclarations
//
//	tests: Command.WithArguments, Tool.Check
//	behaviour: Check refuses repeated, badly named or wrongly ordered argument positions
//	ft:id=pzm.arguments_integration.invalid_argument_declarations
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestInvalidArgumentDeclarations(t *testing.T) {
	argument := pzm.Word("A")
	for _, args := range [][]pzm.Argument{{argument, argument}, {pzm.Word("lower")}, {pzm.Word("A").Optional(), pzm.Word("B")}, {pzm.Rest("A"), pzm.Word("B")}, {pzm.Text("A"), pzm.Word("B")}} {
		tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
		tool.Declare(pzm.NewCommand("say", "say", "# say", "Example_say", readsOnly, doNothing).WithArguments(args...))
		if err := tool.Check(); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
}

// TestInvalidDeclarationDiagnosticsThroughDispatch
//
//	tests: Tool.Arguments, Tool.RunWith
//	behaviour: a tool with a bad declaration refuses to run and its error names what is wrong
//	ft:id=pzm.arguments_integration.invalid_declaration_diagnostics_through_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestInvalidDeclarationDiagnosticsThroughDispatch(t *testing.T) {
	cmd := pzm.NewCommand("read", "read", "# read", "Example_read", readsOnly, unexpectedDispatch)
	for _, tc := range []struct {
		name    string
		declare func(*pzm.Tool)
		want    string
	}{
		{"bad name", leaveArgumentsUndeclared, "tool declaration"},
		{"sample", declareOnMissingVerb, "arguments for unknown verb missing"},
		{"sample", declareArgumentsTwice, "arguments for read already declared"},
		{"sample", declareInvalidArgumentName, `invalid argument "bad" at position 2`},
	} {
		tool := pzm.NewTool(verb.Name(tc.name), "sample", pzm.BuildInfo{})
		tool.Declare(cmd)
		tc.declare(tool)
		var errs strings.Builder
		if code := tool.RunWith([]string{"read"}, nil, nil, &errs); code != exitRefused || !strings.Contains(errs.String(), tc.want) {
			t.Fatalf("expected %q, got %d %s", tc.want, code, errs.String())
		}
	}
}

// TestExplicitlyEmptyArgumentsThroughDispatch
//
//	tests: Command.WithArguments, Tool.RunWith
//	behaviour: a verb declared with no arguments runs bare and refuses any word after it
//	ft:id=pzm.arguments_integration.explicitly_empty_arguments_through_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestExplicitlyEmptyArgumentsThroughDispatch(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	var calls callCount
	tool.Declare(pzm.NewCommand("read", "read", "# read", "Example_read", readsOnly, calls.record).WithArguments())
	for _, tc := range []struct {
		words []string
		code  int
	}{{[]string{"read"}, exitOK}, {[]string{"read", "unexpected"}, exitRefused}} {
		var out, errs strings.Builder
		if code := tool.RunWith(tc.words, nil, &out, &errs); code != tc.code {
			t.Fatalf("%q: %d %s", tc.words, code, errs.String())
		}
	}
	if calls != one {
		t.Fatalf("dispatched %d times", calls)
	}
}

// TestCachedTextHelpKeepsQuotingInstructions
//
//	tests: pzm.Text, Tool.RunWith
//	behaviour: only text verbs carry the quoting advice, and every help spelling prints the same page
//	ft:id=pzm.arguments_integration.cached_text_help_keeps_quoting_instructions
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestCachedTextHelpKeepsQuotingInstructions(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	text := pzm.Text("TEXT")
	tool.Declare(pzm.NewCommand("say", "say", "# say", "Example_say", readsOnly, doNothing).WithArguments(text))
	file := pzm.Word("FILE")
	tool.Declare(readCommand("none").WithArguments())
	tool.Declare(readCommand("one").WithArguments(file))

	var agent strings.Builder
	if code := tool.RunWith([]string{"--agent-help"}, nil, &agent, nil); code != exitOK ||
		!strings.Contains(agent.String(), "text say: put options first") ||
		strings.Contains(agent.String(), "text one:") || strings.Contains(agent.String(), "text none:") {
		t.Fatalf("unexpected text-argument instructions: %d %s", code, agent.String())
	}
	var previous string
	for _, words := range [][]string{{"say", "--help"}, {"help", "say"}, {"say", "-h"}} {
		var out strings.Builder
		if code := tool.RunWith(words, nil, &out, nil); code != exitOK || !strings.Contains(out.String(), "quote shell metacharacters") || previous != "" && previous != out.String() {
			t.Fatalf("%q: %d %q", words, code, out.String())
		}
		previous = out.String()
	}
}

// TestFlagCollisionReportsEachMatchingCommandOnce
//
//	tests: Tool.Declare, Command.WithShort, Command.WithFlags, Tool.RunWith
//	behaviour: a flag reusing a verb's selector is reported once for that verb and no handler runs
//	ft:id=pzm.arguments_integration.flag_collision_reports_each_matching_command_once
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestFlagCollisionReportsEachMatchingCommandOnce(t *testing.T) {
	for _, tc := range []struct {
		short verb.Short
		beta  bool
	}{{'a', false}, {'b', true}} {
		tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
		collision := pzm.Switch("alpha", tc.short, "duplicate command selector")
		tool.Declare(forbiddenCommand("alpha").WithShort('a'))
		tool.Declare(forbiddenCommand("beta").WithShort('b'))
		tool.Declare(forbiddenCommand("owner").WithFlags(collision))

		var errs strings.Builder
		code := tool.RunWith([]string{"owner"}, nil, nil, &errs)
		if code != exitRefused || strings.Count(errs.String(), "asks for verb alpha") != one || strings.Contains(errs.String(), "asks for verb beta") != tc.beta {
			t.Fatalf("%c: %d %s", tc.short, code, errs.String())
		}
	}
}

func writePositions(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "%t %q %q", call.Given("quiet"), call.Words("FIRST"), call.Words("LAST"))
	return err
}

// TestCommandAroundRunsAfterValidation
//
//	tests: Command.Around, Command.WithArguments, Tool.RunWith
//	behaviour: a wrapper runs only for a valid call, never for help or a refused word count
//	ft:id=pzm.arguments_integration.command_around_runs_after_validation
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-07
func TestCommandAroundRunsAfterValidation(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	var setup, handler callCount
	tool.Declare(pzm.NewCommand("read", "read a file", "# read\n\nRead the file once.",
		"Example_read", readsOnly, handler.record).WithArguments(pzm.Word("FILE")).
		Around(func(name verb.Name, next pzm.Do) pzm.Do {
			if name != "read" {
				t.Fatalf("wrapper got %q", name)
			}
			return func(call pzm.Call) error {
				setup++
				return next(call)
			}
		}))
	for _, args := range [][]string{{"read"}, {"read", "one", "two"}} {
		if code, _, _ := run(tool, args...); code != exitRefused {
			t.Fatalf("%v returned %d", args, code)
		}
	}
	if code, out, _ := run(tool, "read", "--help"); code != exitOK ||
		!strings.Contains(out, "read FILE") || !strings.Contains(out, "Read the file once.") {
		t.Fatalf("help returned %d, %q", code, out)
	}
	if setup != 0 || handler != 0 {
		t.Fatalf("help or invalid arguments ran setup %d or handler %d times", setup, handler)
	}
	if code, _, _ := run(tool, "read", "one"); code != exitOK || setup != 1 || handler != 1 {
		t.Fatalf("valid call returned %d, setup %d, handler %d", code, setup, handler)
	}
}

func leaveArgumentsUndeclared(*pzm.Tool) {}

func declareOnMissingVerb(tool *pzm.Tool) { tool.Arguments("missing", pzm.Word("A")) }

func declareArgumentsTwice(tool *pzm.Tool) { tool.Arguments("read"); tool.Arguments("read") }

func declareInvalidArgumentName(tool *pzm.Tool) {
	tool.Arguments("read", pzm.Word("GOOD"), pzm.Word("bad"))
}

func readCommand(name verb.Name) pzm.Command {
	return pzm.NewCommand(name, "read", "# read", "Example_read", readsOnly, doNothing)
}

// callCount records how often a declared handler ran.
type callCount int

// record increments the dispatch count.
func (calls *callCount) record(pzm.Call) error { (*calls)++; return nil }

// unexpectedDispatch fails the test if an invalid declaration or help request runs a handler.
func unexpectedDispatch(pzm.Call) error { panic("unexpected handler dispatch") }

// forbiddenCommand declares a handler that must never run in validation tests.
func forbiddenCommand(name verb.Name) pzm.Command {
	return pzm.NewCommand(name, "read", "# read", "Example_read", readsOnly, unexpectedDispatch)
}
