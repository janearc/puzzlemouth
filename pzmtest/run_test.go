// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzmtest_test

import (
	"fmt"
	"io"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/pzmtest"
	"github.com/janearc/puzzlemouth/verb"
	"go.uber.org/mock/gomock"
)

type settings struct {
	Who string `config:"who,1" help:"name"`
}

func defaults() settings { return settings{} }

type greeting struct{ read func(pzm.Call) settings }

func (handler greeting) say(call pzm.Call) error {
	if _, err := fmt.Fprint(call.Out(), handler.read(call).Who); err != nil {
		return err
	}
	_, err := io.Copy(call.Out(), call.In())
	return err
}

func greetingTool(*gomock.Controller) *pzm.Tool {
	tool := pzm.New("sample", "sample", "", "", "", "")
	handler := greeting{pzm.Configure(tool, defaults)}
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.Light)
	tool.Declare(pzm.NewCommand("say", "say", "# say", "Example_say", facts, handler.say))
	tool.Bare("say")
	return tool
}

// TestFixtureUsesDeclaredConfig
//
//	tests: pzmtest.NewFixture, Fixture.WithConfig, Fixture.WithInput, pzmtest.Run
//	behaviour: a fixture's config and input reach the handler and an empty one gives nothing
//	ft:id=pzmtest.run.fixture_uses_declared_config
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestFixtureUsesDeclaredConfig(t *testing.T) {
	files := fstest.MapFS{"sample/config": {Data: []byte("who ada")}}
	fixture := pzmtest.NewFixture("say").WithInput("!").WithConfig(files).WithTerminal(false)
	result := pzmtest.Run(t, greetingTool, fixture)
	if result.Code() != success || result.Output() != "ada!" || result.Errors() != "" {
		t.Fatal(result)
	}
	empty := pzmtest.Run(t, greetingTool, pzmtest.NewFixture("say"))
	if empty.Code() != success || empty.Output() != "" || empty.Errors() != "" {
		t.Fatal(empty)
	}
}

// A fixture with no words dispatches the declared bare verb only at a terminal.
//
//	tests: Fixture.WithTerminal, pzmtest.Run
//	behaviour: with no words the bare verb runs at a terminal and not on a pipe
//	ft:id=pzmtest.run.fixture_terminal_selects_bare_verb
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestFixtureTerminalSelectsBareVerb(t *testing.T) {
	fixture := pzmtest.NewFixture().WithInput("from stdin")
	bare := pzmtest.Run(t, greetingTool, fixture.WithTerminal(true))
	if bare.Code() != success || bare.Output() != "from stdin" || bare.Errors() != "" {
		t.Fatal(bare)
	}
	pipe := pzmtest.Run(t, greetingTool, fixture)
	if pipe.Code() != success || !strings.Contains(pipe.Output(), "say") || pipe.Output() == bare.Output() || pipe.Errors() != "" {
		t.Fatal(pipe)
	}
}

// A caller can reuse and edit its argv after creating an isolated fixture.
//
//	tests: pzmtest.NewFixture, pzmtest.Run
//	behaviour: editing the caller's words afterwards does not change the fixture
//	ft:id=pzmtest.run.fixture_owns_its_arguments
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestFixtureOwnsItsArguments(t *testing.T) {
	words := []string{"say"}
	fixture := pzmtest.NewFixture(words...).WithInput("hello")
	for i := range words {
		words[i] = "missing"
	}
	result := pzmtest.Run(t, greetingTool, fixture)
	if result.Code() != success || result.Output() != "hello" || result.Errors() != "" {
		t.Fatal(result)
	}
}
