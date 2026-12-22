// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// toolHelp is what --help says of the test tool: its line, one line per
// verb, and how to call it.
const toolHelp = `demo: a tool for testing pzm

  foo-bar    -f   foos the bar
  baz        -b   fails, always
  quiet           has no short flag

demo VERB [ARGS], or demo --VERB [ARGS]
--help for this, --agent-help for the same, for an agent
--age and --who for which build this is, and who made it
--output-mode human|agent|assistive or --assistive-output for presentation
`

// helped is the test tool with a verb that has no short flag, to show
// the column it leaves empty.
func helped() *pzm.Tool {
	tool, _ := built()
	tool.Verb("quiet", verb.NoShort, "has no short flag", "# quiet", "ExampleQuiet", readsOnly,
		doNothing)
	return tool
}

// --help, -h, help, and nothing at all, each say the tool's help.
//
//	tests: Tool.Run
//	behaviour: help flags, help and no arguments print the tool's help
//	ft:id=pzm.help.the_tools_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestTheToolsHelp(t *testing.T) {
	for _, asked := range [][]string{{"--help"}, {"-h"}, {"help"}, {}} {
		code, out, errs := run(helped(), asked...)
		if code != exitOK || out != toolHelp {
			t.Errorf("%v: code %d, errs %q, help:\n%s", asked, code, errs, out)
		}
	}
}

// A verb's own help says what it does and every way to ask for it.
//
//	tests: Tool.Run
//	behaviour: a verb's help gives its line, every way to call it and its page
//	ft:id=pzm.help.a_verbs_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestAVerbsHelp(t *testing.T) {
	cases := map[string][]string{
		"demo foo-bar [ARGS]: foos the bar\n" +
			"the same as demo --foo-bar or demo -f\n\n# foo-bar\n": {"foo-bar", "--help"},
		"demo quiet [ARGS]: has no short flag\n" +
			"the same as demo --quiet\n\n# quiet\n": {"help", "quiet"},
	}
	for want, asked := range cases {
		code, out, errs := run(helped(), asked...)
		if code != exitOK || out != want {
			t.Errorf("%v: code %d, errs %q, help:\n%s", asked, code, errs, out)
		}
	}
}

// agentHelp is what --agent-help says of the test tool: one labelled line
// per thing and how it exits. Each verb's facts have their own line.
const agentHelp = `tool demo: a tool for testing pzm
flag --output-mode VALUE: select human, agent or assistive presentation
flag --assistive-output: use linear assistive output
verb foo-bar -f: foos the bar
facts foo-bar: ` + readOnlyWords + `
verb baz -b: fails, always
facts baz: ` + readOnlyWords + `
verb quiet: has no short flag
facts quiet: ` + readOnlyWords + `
verb age: which commit this is, and how long ago it was made
args age: (none)
facts age: ` + readOnlyWords + `
verb who: who built this, and the sessions behind it
args who: (none)
facts who: ` + readOnlyWords + `
call demo VERB [ARGS] or demo --VERB [ARGS]; exit 0 ran, 1 the verb failed, 2 nothing ran
`

// readOnlyWords are the facts of a verb that only reads, in words.
const readOnlyWords = "writes nothing; leaves what is there; stays on " +
	"this machine; needs no one; light on the machine"

// --agent-help says the tool to an agent, and is one verb at a time like
// any other.
//
//	tests: Tool.Run
//	behaviour: agent help is one line per item and cannot be combined with a verb
//	ft:id=pzm.help.the_tools_agent_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-14
func TestTheToolsAgentHelp(t *testing.T) {
	code, out, errs := run(helped(), "--agent-help")
	if code != exitOK || out != agentHelp {
		t.Errorf("code %d, errs %q, agent help:\n%s", code, errs, out)
	}
	if code, _, _ := run(helped(), "--agent-help", "--foo-bar"); code != exitRefused {
		t.Errorf("--agent-help with --foo-bar: code %d", code)
	}
}

// TestBuiltinSyntaxRefusesSurplusArguments
//
//	tests: Tool.Run
//	behaviour: age, who and help refuse extra arguments
//	ft:id=pzm.help.builtin_syntax_refuses_surplus_arguments
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-07
func TestBuiltinSyntaxRefusesSurplusArguments(t *testing.T) {
	for _, args := range [][]string{
		{"age", "extra"}, {"--age", "extra"}, {"who", "extra"},
		{"--who", "extra"}, {"help", "foo-bar", "extra"},
		{"help", "foo-bar", "extra", "--help"},
	} {
		if code, out, errs := run(helped(), args...); code != exitRefused || out != "" ||
			!strings.Contains(errs, "received") {
			t.Errorf("%v: %d, out %q, err %q", args, code, out, errs)
		}
	}
}

// The names pzm answers to itself cannot be a tool's verbs.
//
//	tests: Tool.Verb, Tool.Check
//	behaviour: a verb named for a built-in fails Check
//	ft:id=pzm.help.pzms_own_names_are_taken
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-14
func TestPzmsOwnNamesAreTaken(t *testing.T) {
	for _, name := range []string{"help", "agent-help", "age", "who"} {
		tool, _ := built()
		tool.Verb(verb.Name(name), verb.NoShort, "h", "p", "ExampleTaken", readsOnly,
			doNothing)
		if err := tool.Check(); err == nil || !strings.Contains(err.Error(), name) {
			t.Errorf("%s: Check said %v", name, err)
		}
	}
}

// TestVerbHelpReflectsLaterDeclarations
//
//	tests: Tool.Flags, Tool.RunWith
//	behaviour: verb help includes a tool flag declared after help was first shown
//	ft:id=pzm.help.verb_help_reflects_later_declarations
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestVerbHelpReflectsLaterDeclarations(t *testing.T) {
	tool := helped()
	var first strings.Builder
	if code := tool.RunWith([]string{"foo-bar", "--help"}, nil, &first, nil); code != exitOK {
		t.Fatal(code)
	}
	tool.Flags(pzm.Value("extra", verb.NoShort, "added later"))
	for _, args := range [][]string{{"foo-bar", "--help"}, {"foo-bar", "-h"}, {"help", "foo-bar"}} {
		var page strings.Builder
		if code := tool.RunWith(args, nil, &page, nil); code != exitOK || !strings.Contains(page.String(), "--extra VALUE") || page.String() == first.String() {
			t.Fatal(args, code, page.String())
		}
	}
}
