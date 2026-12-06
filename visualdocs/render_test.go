package visualdocs_test

import (
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"github.com/janearc/puzzlemouth/visualdocs"
)

func say(pzm.Call) error { return nil }

func TestManualContainsDeclaredPageAndRunnableExample(t *testing.T) {
	tool := pzm.New("sample", "sample", "", "", "", "")
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.Light)
	command := pzm.NewCommand("say", "say", "# Say something", "Example_say", facts, say)
	tool.Declare(command)
	src := fstest.MapFS{"say_test.go": {Data: []byte("package sample\nfunc Example_say(){println(123)\n// Output: 123\n}\n")}}
	var out strings.Builder
	if err := visualdocs.Write(&out, tool, src); err != nil || !strings.Contains(out.String(), "# Say something") || !strings.Contains(out.String(), "func Example_say") {
		t.Fatal(out.String(), err)
	}
}

func TestManualToRegularFilePreservesMarkdownAndRefusesInvalidSource(t *testing.T) {
	file, err := os.CreateTemp(t.TempDir(), "manual")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	if err := visualdocs.Write(file, new(pzm.Tool), nil); err == nil {
		t.Fatal("invalid declaration wrote a manual")
	}
	tool := pzm.New("sample", "sample", "", "", "", "")
	if err := visualdocs.Write(file, tool, nil); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(file.Name())
	if err != nil {
		t.Fatal(err)
	}
	want, err := tool.Markdown(nil)
	if err != nil || string(got) != want {
		t.Fatal(string(got), want, err)
	}
}

// A broken output stream must reach the caller even when the manual is valid.
func TestManualPropagatesReaderFailure(t *testing.T) {
	input, output := io.Pipe()
	defer output.Close()
	failure := errors.New("manual consumer stopped")
	if err := input.CloseWithError(failure); err != nil {
		t.Fatal(err)
	}
	tool := pzm.New("sample", "sample", "", "", "", "")
	if err := visualdocs.Write(output, tool, nil); !errors.Is(err, failure) {
		t.Fatal(err)
	}
}
