// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// peek runs look bare. Its other verb is tidy, which writes. So a test
// can tell which ran. look fails when a test asks it to.
func peek(failing bool) *pzm.Tool {
	tool := pzm.New("peek", "looks without touching", "", "", "", "")
	tool.Flags(pzm.Value("in", verb.NoShort, "where to look"))
	action := look
	if failing {
		action = cannotSee
	}
	tool.Verb("look", 'l', "says what is there", "# look", "Example_look",
		readsOnly, action)
	facts := verb.NewFacts(verb.WritesTo("the room"), verb.Changes, verb.ThisMachine, verb.NoOne, verb.Light)
	tool.Verb("tidy", verb.NoShort, "puts things away", "# tidy", "Example_tidy", facts, tidyRoom)
	tool.Bare("look")
	return tool
}

// Called bare, peek runs the verb named. Its exit code is that verb's: 0
// when it runs and 1 when it fails. Words after the tool read as before.
//
//	tests: Tool.Bare, Tool.Invoke, Invocation.WithTerminal
//	behaviour: at a terminal a call with no words runs the bare verb and exits with that verb's code
//	ft:id=pzm.bare.a_bare_call_runs_the_verb_named
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-21
func TestABareCallRunsTheVerbNamed(t *testing.T) {
	for _, each := range []struct {
		args    []string
		failing bool
		code    int
		out     string
		errs    string
	}{
		{nil, false, exitOK, "nothing out of place\n", ""},
		{[]string{}, false, exitOK, "nothing out of place\n", ""},
		{nil, true, exitFailed, "", "peek look: could not see\n"},
		{[]string{"look"}, false, exitOK, "nothing out of place\n", ""},
		{[]string{"tidy"}, false, exitOK, "tidied\n", ""},
		{[]string{"tidy", "--dry-run"}, false, exitOK, "would tidy\n", ""},
		{[]string{"stray"}, false, exitRefused, "", "peek: there is no verb stray\n"},
		{[]string{"--in", "attic"}, false, exitRefused, "", ""},
	} {
		var out, errs strings.Builder
		in := pzm.NewInvocation(nil, &out, &errs).WithTerminal(true)
		code := peek(each.failing).Invoke(each.args, in)
		if code != each.code || out.String() != each.out ||
			each.errs != "" && errs.String() != each.errs {
			t.Errorf("peek %q: code %d, out %q, errs %q; want %d, %q, %q",
				each.args, code, out.String(), errs.String(), each.code,
				each.out, each.errs)
		}
	}
}

// The tool's own flags with no verb are still refused. Given --in and
// nothing else, the tool has been asked something it cannot tell.
//
//	tests: Tool.Bare, Tool.Run
//	behaviour: the tool's own flags with no verb are refused even where a bare verb is named
//	ft:id=pzm.bare.tool_flags_alone_are_still_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-21
func TestToolFlagsAloneAreStillRefused(t *testing.T) {
	var out, errs strings.Builder
	code := peek(false).Run([]string{"--in", "attic"}, &out, &errs)
	if code != exitRefused || out.Len() != none || !strings.Contains(errs.String(),
		"no verb") {
		t.Errorf("peek --in attic: code %d, out %q, errs %q", code,
			out.String(), errs.String())
	}
}

// --help and --agent-help still print help, and each says what a bare
// call runs; a tool that names none says nothing of it.
//
//	tests: Tool.Bare, Tool.Run
//	behaviour: both help pages name the bare verb, and a tool without one says nothing of it
//	ft:id=pzm.bare.help_says_what_a_bare_call_runs
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-21
func TestHelpSaysWhatABareCallRuns(t *testing.T) {
	for _, each := range []struct {
		args []string
		says string
	}{
		{[]string{"--help"}, "peek with nothing after it, at a terminal, " +
			"is peek look\n"},
		{[]string{"--agent-help"}, "bare peek: runs look at a terminal, " +
			"and prints --help elsewhere\n"},
	} {
		var out, errs strings.Builder
		if code := peek(false).Run(each.args, &out, &errs); code != exitOK ||
			!strings.Contains(out.String(), each.says) {
			t.Errorf("peek %q: code %d, out %q", each.args, code,
				out.String())
		}
	}
	plain := pzm.New("hi", "says hello", "", "", "", "")
	plain.Verb("hello", verb.NoShort, "says hello", "# hello", "Example_hello",
		readsOnly, hello)
	for _, args := range [][]string{nil, {"--help"}, {"--agent-help"}} {
		var out, errs strings.Builder
		if code := plain.Run(args, &out, &errs); code != exitOK ||
			strings.Contains(out.String(), "bare") ||
			strings.Contains(out.String(), "nothing after it") {
			t.Errorf("hi %q: code %d, out %q", args, code, out.String())
		}
	}
	var out, errs strings.Builder
	plain.Run(nil, &out, &errs)
	if !strings.HasPrefix(out.String(), "hi: says hello\n") {
		t.Errorf("hi with nothing after it printed %q, not its help",
			out.String())
	}
}

// Check refuses a Bare that names none of the tool's verbs. pzm's own
// verbs count as none. It refuses a second Bare too. Such a tool runs
// nothing.
//
//	tests: Tool.Bare, Tool.Check, Tool.Run
//	behaviour: a Bare naming no verb of the tool's, or given twice, is refused and runs nothing
//	anti-test of: TestBareMayComeFirst
//	ft:id=pzm.bare.bare_is_refused_when_it_names_no_verb
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-21
func TestBareIsRefusedWhenItNamesNoVerb(t *testing.T) {
	for _, each := range []struct {
		names []verb.Name
		says  string
	}{
		{[]verb.Name{"glance"}, "pzm.Bare names glance, which is no verb " +
			"of peek's"},
		{[]verb.Name{"seal"}, "pzm.Bare names seal"},
		{[]verb.Name{"look", "tidy"}, "pzm.Bare was called 2 times"},
	} {
		tool := pzm.New("peek", "looks without touching", "", "", "", "")
		tool.Verb("look", verb.NoShort, "says what is there", "# look",
			"Example_look", readsOnly, look)
		tool.Verb("tidy", verb.NoShort, "puts things away", "# tidy", "Example_tidy",
			readsOnly, look)
		for _, name := range each.names {
			tool.Bare(name)
		}
		if err := tool.Check(); err == nil ||
			!strings.Contains(err.Error(), each.says) {
			t.Errorf("Bare %q: Check said %v", each.names, err)
		}
		var out, errs strings.Builder
		if code := tool.Run(nil, &out, &errs); code != exitRefused || out.Len() != none {
			t.Errorf("Bare %q: a bare call ran, code %d, out %q",
				each.names, code, out.String())
		}
	}
}

// Bare may come before the verb it names is declared.
//
//	tests: Tool.Bare, Tool.Verb, Tool.Invoke
//	behaviour: Bare may name a verb that is declared after it
//	ft:id=pzm.bare.bare_may_come_first
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-21
func TestBareMayComeFirst(t *testing.T) {
	tool := pzm.New("peek", "looks without touching", "", "", "", "")
	tool.Bare("look")
	tool.Verb("look", verb.NoShort, "says what is there", "# look", "Example_look",
		readsOnly, look)
	var out, errs strings.Builder
	in := pzm.NewInvocation(nil, &out, &errs).WithTerminal(true)
	if code := tool.Invoke(nil, in); code != exitOK ||
		out.String() != "nothing out of place\n" {
		t.Errorf("code %d, out %q, errs %q", code, out.String(),
			errs.String())
	}
}

// doc/bare.md shows the help lines peek prints, word for word.
//
//	tests: Tool.Run
//	behaviour: the bare-call help lines in doc/bare.md are the ones the tool prints
//	ft:id=pzm.bare.bare_md_shows_what_the_tool_says
//	ft:role=correctness
//	ft:inputs=fixture:../doc/bare.md
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-21
func TestBareMdShowsWhatTheToolSays(t *testing.T) {
	raw, err := os.ReadFile("../doc/bare.md")
	if err != nil {
		t.Fatal(err)
	}
	page := string(raw)
	for _, each := range []struct {
		line string
		args []string
	}{
		{"peek with nothing after it, at a terminal, is peek look",
			[]string{"--help"}},
		{"peek VERB [ARGS], or peek --VERB [ARGS]", []string{"--help"}},
		{"bare peek: runs look at a terminal, and prints --help elsewhere",
			[]string{"--agent-help"}},
	} {
		if !strings.Contains(page, "\n    "+each.line+"\n") {
			t.Errorf("doc/bare.md does not show %q", each.line)
		}
		var out, errs strings.Builder
		peek(false).Run(each.args, &out, &errs)
		if !strings.Contains(out.String(), each.line+"\n") {
			t.Errorf("peek %q does not say %q:\n%s", each.args, each.line,
				out.String())
		}
	}
}

// Away from a terminal a bare call prints the help and runs nothing. That
// is how an agent's shell runs it. The verb still runs by name.
//
//	tests: Tool.Bare, Tool.Run
//	behaviour: away from a terminal a bare call prints help, and the verb still runs by name
//	anti-test of: TestABareCallRunsTheVerbNamed
//	ft:id=pzm.bare.a_bare_call_away_from_a_terminal_prints_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-21
func TestABareCallAwayFromATerminalPrintsHelp(t *testing.T) {
	tool := peek(false)
	var out, errs strings.Builder
	if code := tool.Run(nil, &out, &errs); code != exitOK ||
		!strings.HasPrefix(out.String(), "peek: looks without touching\n") ||
		strings.Contains(out.String(), "nothing out of place") {
		t.Errorf("peek bare, away from a terminal: code %d, out %q", code,
			out.String())
	}
	out.Reset()
	if code := tool.Run([]string{"look"}, &out, &errs); code != exitOK ||
		out.String() != "nothing out of place\n" {
		t.Errorf("peek look, away from a terminal: code %d, out %q", code,
			out.String())
	}
}

// With no check put in its place, a tool asks of the call itself. None
// of these is a terminal: /dev/null; a pipe; a file on disk; a reader
// that is no file. Each bare call prints the help.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: a bare call through RunWith prints help for each of these streams and runs nothing
//	ft:id=pzm.bare.only_a_terminal_is_a_terminal
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-21
func TestOnlyATerminalIsATerminal(t *testing.T) {
	tool := pzm.New("peek", "looks without touching", "", "", "", "")
	tool.Verb("look", verb.NoShort, "says what is there", "# look", "Example_look",
		readsOnly, look)
	tool.Bare("look")
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	file, err := os.Create(t.TempDir() + "/out")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	for name, in := range map[string]io.Reader{"/dev/null": null,
		"a pipe": reader, "a string": strings.NewReader("")} {
		var out, errs strings.Builder
		tool.RunWith(nil, in, &out, &errs)
		if strings.Contains(out.String(), "nothing out of place") {
			t.Errorf("with %s for input, a bare call ran look", name)
		}
	}
	// As output /dev/null is opened to write; opened to read, writing the
	// help to it fails.
	sink, err := os.Create(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer sink.Close()
	for name, out := range map[string]*os.File{"/dev/null": sink,
		"a file": file} {
		var errs strings.Builder
		if code := tool.RunWith(nil, null, out, &errs); code != exitOK {
			t.Errorf("with %s for output, a bare call exited %d", name,
				code)
		}
	}
	raw, _ := os.ReadFile(file.Name())
	if strings.Contains(string(raw), "nothing out of place") ||
		!strings.HasPrefix(string(raw), "peek: ") {
		t.Errorf("a bare call written to a file printed %q", raw)
	}
}

func tidyRoom(call pzm.Call) error {
	said := "tidied"
	if call.DryRun() {
		said = "would tidy"
	}
	_, err := fmt.Fprintln(call.Out(), said)
	return err
}

func cannotSee(pzm.Call) error { return errors.New("could not see") }

// One terminal invocation must not change how the next call to the same tool runs.
//
//	tests: Tool.Invoke, Invocation.WithTerminal
//	behaviour: terminal state given to one invocation does not carry into the next on the same tool
//	ft:id=pzm.bare.terminal_selection_belongs_to_one_invocation
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTerminalSelectionBelongsToOneInvocation(t *testing.T) {
	tool := peek(false)
	var out, errs strings.Builder
	in := pzm.NewInvocation(nil, &out, &errs)
	for _, terminal := range []bool{false, true, false} {
		out.Reset()
		if rc := tool.Invoke(nil, in.WithTerminal(terminal)); rc != exitOK || errs.Len() != none {
			t.Fatal(rc, errs.String())
		}
		if terminal && out.String() != "nothing out of place\n" || !terminal && !strings.HasPrefix(out.String(), "peek: looks without touching\n") {
			t.Fatal(terminal, out.String())
		}
	}
}

// Bare takes the canonical verb name even when the short spelling selects
// the same handler on the command line.
//
//	tests: Tool.Bare, Command.WithShort, Tool.Invoke
//	behaviour: Bare given a verb's short flag instead of its name is refused and runs nothing
//	ft:id=pzm.bare.bare_refuses_a_short_selector_as_its_declaration_name
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestBareRefusesAShortSelectorAsItsDeclarationName(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	command := pzm.NewCommand("read", "read", "# read", "Example_read", readsOnly, unexpectedDispatch)
	tool.Declare(command.WithShort('r'))
	tool.Bare("-r")
	var out, errs strings.Builder
	code := tool.Invoke(nil, pzm.NewInvocation(nil, &out, &errs).WithTerminal(true))
	if code != exitRefused || out.Len() != none || !strings.Contains(errs.String(), "pzm.Bare names -r, which is no verb of sample's") {
		t.Fatal(code, out.String(), errs.String())
	}
}
