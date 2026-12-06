package pzmtest

import (
	"io/fs"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzm"
	"go.uber.org/mock/gomock"
)

// Fixture provides the inputs to one isolated in-process invocation.
type Fixture struct {
	args     []string
	input    string
	files    fs.FS
	terminal bool
}

// NewFixture selects the command line, including its verb.
func NewFixture(args ...string) Fixture { return Fixture{args: slices.Clone(args)} }

// WithInput supplies the bytes the command reads from standard input.
func (fixture Fixture) WithInput(input string) Fixture { fixture.input = input; return fixture }

// WithConfig selects the filesystem holding parser and tool settings.
func (fixture Fixture) WithConfig(files fs.FS) Fixture { fixture.files = files; return fixture }

// WithTerminal selects whether the invocation has an interactive terminal.
func (fixture Fixture) WithTerminal(terminal bool) Fixture {
	fixture.terminal = terminal
	return fixture
}

// Result captures a completed invocation's exit status and both streams.
type Result struct {
	code           int
	output, errors string
}

// Code returns the command's exit status.
func (result Result) Code() int { return result.code }

// Output returns everything written to standard output.
func (result Result) Output() string { return result.output }

// Errors returns everything written to standard error.
func (result Result) Errors() string { return result.errors }

// Run builds a tool with a fresh mock controller. Test cleanup verifies its
// outstanding expectations. By default, the fixture sees an empty config tree.
func Run(test testing.TB, build func(*gomock.Controller) *pzm.Tool, fixture Fixture) Result {
	test.Helper()
	tool := build(gomock.NewController(test))
	var out, errs strings.Builder
	files := fixture.files
	if files == nil {
		files = fstest.MapFS{}
	}
	invocation := pzm.NewInvocation(strings.NewReader(fixture.input), &out, &errs).WithConfig(files).WithTerminal(fixture.terminal)
	code := tool.Invoke(fixture.args, invocation)
	return Result{code, out.String(), errs.String()}
}
