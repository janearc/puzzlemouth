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
