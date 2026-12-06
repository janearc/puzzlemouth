package pzm

import (
	"io"
	"io/fs"
	"sync"
)

// Invocation supplies the streams, terminal state, configuration and executable
// for one run. WithConfig takes a filesystem rooted above pzm/config and NAME/config.
type Invocation struct {
	input               io.Reader
	output, diagnostics io.Writer
	config              fs.FS
	terminal            bool
	executable          string
}

// NewInvocation supplies the three streams used for a single dispatch.
func NewInvocation(input io.Reader, output, diagnostics io.Writer) Invocation {
	return Invocation{input: input, output: output, diagnostics: diagnostics}
}

// WithConfig selects the filesystem holding the tool and parser settings.
func (in Invocation) WithConfig(files fs.FS) Invocation { in.config = files; return in }

// WithTerminal selects whether a bare invocation can run its terminal command.
func (in Invocation) WithTerminal(terminal bool) Invocation { in.terminal = terminal; return in }

// WithExecutable identifies the binary whose signature the who command checks.
func (in Invocation) WithExecutable(path string) Invocation { in.executable = path; return in }

// settings reads the shared parser settings from the invocation's filesystem.
func (in Invocation) settings() (*settings, error) {
	raw, err := fs.ReadFile(in.config, "pzm/config")
	return parseSettings("pzm/config", raw, err)
}

// Invoke runs the declared tool with the streams, settings and terminal state of one call.
func (tool *Tool) Invoke(args []string, in Invocation) int {
	call := *tool
	call.executable = in.executable
	call.terminal = in.terminal
	if in.config != nil {
		call.plan = new(compiled)
		call.files = in.config
		call.loadSettings = sync.OnceValues(in.settings)
	}
	return call.RunWith(args, in.input, in.output, in.diagnostics)
}
