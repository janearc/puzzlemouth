// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// completing is a tool with a verb of every shape a completion must offer.
func completing() *pzm.Tool {
	tool, _ := built()
	tool.Flags(pzm.Value("room", 'r', "which room it's in"))
	tool.Verb("tidy", verb.NoShort, "tidies: the room", "# tidy", "ExampleTidy",
		readsOnly, doNothing, pzm.Switch("fast", verb.NoShort, "in a hurry"),
		pzm.Value("into", 'i', "where it goes"))
	tool.Alias("clean", "tidy")
	return tool
}

// offered is what zsh would show for words, the last of them being typed. The
// completion system's own functions are stood in for by ones that print.
func offered(t *testing.T, words ...string) string {
	t.Helper()
	shell, err := exec.LookPath("zsh")
	if err != nil {
		t.Skip("there is no zsh here to complete in")
	}
	code, script, errs := run(completing(), "--completion", "zsh")
	if code != exitOK {
		t.Fatalf("code %d: %s", code, errs)
	}
	const stands = "compdef() { }\n_files() { print FILES }\n" +
		"_describe() { print -l -- ${(P)2} }\n"
	const asks = "\nwords=(\"$@\"); CURRENT=$#; _demo\n"
	call := append([]string{"-f", "-c", stands + script + asks, "zsh"},
		words...)
	out, err := exec.Command(shell, call...).CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	return string(out)
}

// TestCompletionOffersWhatWasDeclared
//
//	tests: Tool.RunWith, Tool.Flags, Tool.Alias
//	behaviour: zsh is offered the verbs, then the chosen verb's flags, with their help
//	ft:id=pzm.completion.offers_what_was_declared
//	ft:role=correctness
//	ft:inputs=inline;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-21
func TestCompletionOffersWhatWasDeclared(t *testing.T) {
	for _, each := range []struct {
		words []string
		want  string
	}{
		{[]string{"demo", ""}, "tidy:tidies: the room"},
		{[]string{"demo", "help", ""}, "foo-bar:foos the bar"},
		{[]string{"demo", "tidy", "-"}, "--fast:in a hurry"},
		{[]string{"demo", "clean", "-"}, "--fast:in a hurry"},
		{[]string{"demo", "--tidy", "-"}, "-i:where it goes"},
		{[]string{"demo", "-"}, "--room:which room it's in"},
		{[]string{"demo", "tidy", "--into", ""}, "FILES"},
		{[]string{"demo", "tidy", ""}, "FILES"},
	} {
		if got := offered(t, each.words...); !strings.Contains(got, each.want) {
			t.Errorf("%q offers\n%swithout %q", each.words, got, each.want)
		}
	}
}

// TestCompletionDoesNotOfferAnotherVerbsFlags
//
//	tests: Tool.RunWith
//	behaviour: a flag is offered only after the verb that declares it
//	anti-test of: TestCompletionOffersWhatWasDeclared
//	ft:id=pzm.completion.does_not_offer_another_verbs_flags
//	ft:role=correctness
//	ft:inputs=inline;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-21
func TestCompletionDoesNotOfferAnotherVerbsFlags(t *testing.T) {
	for _, words := range [][]string{{"demo", "baz", "-"}, {"demo", "-"}} {
		if got := offered(t, words...); strings.Contains(got, "--fast") {
			t.Errorf("%q offers tidy's flag:\n%s", words, got)
		}
	}
}

// TestAToolsOwnCompletionStands
//
//	tests: Tool.RunWith
//	behaviour: a tool that declares a completion verb answers --completion with it
//	ft:id=pzm.completion.a_tools_own_stands
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-21
func TestAToolsOwnCompletionStands(t *testing.T) {
	tool, _ := built()
	tool.Verb("completion", verb.NoShort, "its own", "# completion",
		"ExampleCompletion", readsOnly, failVerb)
	if code, out, _ := run(tool, "--completion", "zsh"); code == exitOK ||
		strings.Contains(out, "compdef") {
		t.Errorf("code %d, and pzm answered:\n%s", code, out)
	}
}

// TestCompletionRefusesAShellItDoesNotKnow
//
//	tests: Tool.RunWith
//	behaviour: no shell, another shell or two shells exit 2 and print no script
//	ft:id=pzm.completion.refuses_a_shell_it_does_not_know
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-21
func TestCompletionRefusesAShellItDoesNotKnow(t *testing.T) {
	for _, args := range [][]string{{"--completion"}, {"--completion="},
		{"--completion", "fish"}, {"--completion", "zsh", "zsh"},
		{"--completion=zsh", "zsh"}} {
		code, out, errs := run(completing(), args...)
		if code != exitRefused || out != "" || !strings.Contains(errs, "zsh") {
			t.Errorf("%q: code %d, out %q, errs %q", args, code, out, errs)
		}
	}
}
