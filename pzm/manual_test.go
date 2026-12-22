// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"fmt"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/config"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// TestManualUsesTheExamplesOwnedByEachDeclaration
//
//	tests: Tool.Markdown, Tool.Examples, Command.WithExamples
//	behaviour: the manual takes each command's example from its own sources
//	ft:id=pzm.manual.manual_uses_the_examples_owned_by_each_declaration
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestManualUsesTheExamplesOwnedByEachDeclaration(t *testing.T) {
	host := exampleFile("Example_host", "999")
	local := exampleFile("Example_lib", "123")
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Declare(manualCommand("host", "Example_host"))
	command := manualCommand("library", "Example_lib")
	command = command.WithExamples(local)
	tool.Declare(command)
	if err := tool.Examples(host); err != nil {
		t.Fatal(err)
	}
	page, err := tool.Markdown(host)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# sample", "# library", "# host", "func Example_host", "func Example_lib", "println(123)", "println(999)"} {
		if !strings.Contains(page, want) {
			t.Error(want, page)
		}
	}
	page, err = tool.Markdown(nil)
	if err != nil || strings.Contains(page, "func Example") || !strings.Contains(page, "# library") || strings.Contains(page, "## Configuration") {
		t.Error(page, err)
	}
	checkInvalidManualSources(t, tool, host, local)
}

func checkInvalidManualSources(t *testing.T, tool *pzm.Tool, host, local fstest.MapFS) {
	t.Helper()
	for _, files := range []fstest.MapFS{{}, {"bad_test.go": {Data: []byte("broken!")}}} {
		if manual, err := tool.Markdown(files); err == nil || manual != "" {
			t.Fatal(manual, err)
		}
	}
	delete(local, "example_test.go")
	if err := tool.Examples(host); err == nil {
		t.Fatal("missing library example accepted")
	}
	if manual, err := tool.Markdown(host); err == nil || manual != "" {
		t.Fatal(manual, err)
	}
	local["bad_test.go"] = &fstest.MapFile{Data: []byte("broken!")}
	if manual, err := tool.Markdown(host); err == nil || manual != "" {
		t.Fatal(manual, err)
	}
	if _, err := tool.Markdown(host); err == nil || !strings.Contains(err.Error(), "bad_test.go:") {
		t.Fatalf("library syntax error lost: %v", err)
	}
	if _, err := tool.Markdown(fstest.MapFS{"host_test.go": {Data: []byte("broken!")}}); err == nil || !strings.Contains(err.Error(), "host_test.go:") {
		t.Fatalf("host syntax error lost: %v", err)
	}
	if manual, err := new(pzm.Tool).Markdown(nil); err == nil || manual != "" {
		t.Fatal(manual, err)
	}
}

func exampleFile(fn, word string) fstest.MapFS {
	return fstest.MapFS{"example_test.go": {Data: []byte("package sample\nfunc " + fn + "(){println(" + word + ")\n// Output: " + word + "\n}\n")}}
}

func manualCommand(name, example string) pzm.Command {
	return pzm.NewCommand(verb.Name(name), "describe", verb.Page("# "+name), verb.Example(example), readsOnly, doNothing)
}

// manualSettings declares the same scalar, tail and block syntax accepted at dispatch.
type manualSettings struct {
	Title  string        `config:"title,1-2" help:"a short title"`
	Note   manualNote    `config:"note,0,tail" help:"free text"`
	Groups []manualGroup `config:"group,1" help:"named group"`
}

// manualGroup has an opening name and an optional owner line.
type manualGroup struct {
	Name  string `opening:"group name"`
	Owner string `config:"owner,1" help:"group owner"`
}
type manualNote string

// SetLine retains the tail accepted by the note declaration.
func (note *manualNote) SetLine(line config.Line) error { *note = manualNote(line.Tail()); return nil }

func defaultManualSettings() manualSettings { return manualSettings{} }

// TestManualDocumentsConfigurationAcceptedAtDispatch
//
//	tests: Tool.Markdown, Configure, Invocation.WithConfig
//	behaviour: the manual lists the config keys that dispatch then reads
//	ft:id=pzm.manual.manual_documents_configuration_accepted_at_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestManualDocumentsConfigurationAcceptedAtDispatch(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	settings := manualReader(pzm.Configure(tool, defaultManualSettings))
	tool.Declare(pzm.NewCommand("show", "show", "# show", "Example_show", readsOnly, settings.show))
	manual, err := tool.Markdown(nil)
	if err != nil {
		t.Fatal(err)
	}
	want := "- `title` (words 1-2) — a short title\n- `note` (words 0, followed by ` :: TEXT`) — free text\n- `group` (words 1, opens a block) — named group\n  - `owner` (words 1) — group owner\n"
	if !strings.Contains(manual, "## Configuration") || !strings.Contains(manual, "`sample/config`") || !strings.Contains(manual, want) {
		t.Fatal(manual)
	}
	files := fstest.MapFS{"sample/config": {Data: []byte("title first words\nnote :: free words\ngroup A\n  owner Ada\n")}}
	var out, errs strings.Builder
	in := pzm.NewInvocation(nil, &out, &errs).WithConfig(files)
	if rc := tool.Invoke([]string{"show"}, in); rc != exitOK || out.String() != "first words|free words|A|Ada" {
		t.Fatal(rc, out.String(), errs.String())
	}
}

type manualReader func(pzm.Call) manualSettings

func (read manualReader) show(call pzm.Call) error {
	cfg := read(call)
	_, err := fmt.Fprintf(call.Out(), "%s|%s|%s|%s", cfg.Title, cfg.Note, cfg.Groups[firstWord].Name, cfg.Groups[firstWord].Owner)
	return err
}

// Even a zero Tool with a declaration must diagnose its missing constructor.
//
//	tests: Tool.Bare, Tool.Check
//	behaviour: a declaration on a zero Tool fails Check
//	ft:id=pzm.manual.a_declaration_on_an_uninitialized_tool_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestADeclarationOnAnUninitializedToolIsRefused(t *testing.T) {
	var tool pzm.Tool
	tool.Bare("read")
	if err := tool.Check(); err == nil || !strings.Contains(err.Error(), "declare the tool") {
		t.Fatalf("zero tool with a declaration: %v", err)
	}
}
