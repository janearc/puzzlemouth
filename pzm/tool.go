// Package pzm lets tools declare commands, flags, arguments and help, then
// dispatch each invocation to its handler.
package pzm

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"testing"

	"github.com/janearc/puzzlemouth/internal/soleparser"
	"github.com/janearc/puzzlemouth/share"
	"github.com/janearc/puzzlemouth/verb"
	"golang.org/x/term"
)

// emptyInput supplies EOF to commands invoked without an input stream.
type emptyInput struct{}

// Read supplies end of input when an invocation has no input stream.
func (emptyInput) Read([]byte) (int, error) { return none, io.EOF }

// Do is what a verb does when it runs.
type Do func(call Call) error

// Presentation writes the verb's output in the mode selected for this invocation.
// Finish flushes buffered assistive records. Dispatch calls it after a successful verb.
type Presentation interface {
	io.Writer
	Record(label, value string) error
	Path(label, path string) error
	List(label string, items []string) error
	Finish() error
}

// Call supplies a handler with its arguments, options, streams and CPU grant.
type Call struct {
	output    Presentation
	positions []Argument
	config    any
	toolName  string
	args      []string
	in        io.Reader
	out       io.Writer
	verb      string
	flags     map[string]*flagValue
	share     share.Share
}

// Args returns the positional arguments, including every word after the -- delimiter.
func (call Call) Args() []string { return call.args }

// In is the input the verb reads.
func (call Call) In() io.Reader { return call.in }

// Out is where the verb writes what it has to say.
func (call Call) Out() io.Writer { return call.out }

// Output is the presentation handle for records, lists, paths and payloads.
func (call Call) Output() Presentation { return call.output }

// Tool holds a command's declarations and validates them before dispatch.
// Complete all declarations before concurrent runs.
type Tool struct {
	libraryExamples map[string]fs.FS
	files           fs.FS
	arguments       map[string][]Argument
	configuration   declaredConfig
	aliases         map[string]string
	name            verb.Name
	help            verb.Help
	stamps          BuildInfo
	loadSettings    func() (*settings, error)
	plan            *compiled
	flags           []Flag
	verbs           []declaredVerb
	verbSelectors   map[string]int // bare name or dashed short to declaration index
	flagSelectors   map[string]bool
	refused         []error
	bare            []verb.Name // what Bare named, each time it was called
	// Run supplies the executable path and terminal state for this invocation.
	executable string
	terminal   bool
}

// declaredVerb holds a validated verb, its flags and its handler.
type declaredVerb struct {
	verb  verb.Verb
	flags []Flag
	do    Do
}

// New creates a tool with its name, summary and four Game build stamps.
// Plain go builds may leave the stamps empty or set them to "dev".
func New(name verb.Name, help verb.Help, build Build, built Built,
	who Who, sids Sessions) *Tool {
	return NewTool(name, help, NewBuildInfo(build, built, who, sids))
}

// Verb registers a verb, its effects, options and handler. Check reports
// invalid declarations before dispatch. Verbs with write effects gain --dry-run.
func (tool *Tool) Verb(name verb.Name, short verb.Short, help verb.Help,
	page verb.Page, example verb.Example, facts verb.Facts, do Do,
	flags ...Flag) {
	tool.invalidatePlan()
	// Check reads the configuration and validates the help width.
	declared, err := verb.NewWithin(verb.Unlimited, name, short, help, page,
		example, facts)
	if err != nil {
		tool.refused = append(tool.refused, err)
		return
	}
	if err := tool.verbRefusal(*declared, do); err != nil {
		tool.refused = append(tool.refused, err)
		return
	}
	if err := flagsRefusal(nil, flags, make(map[string]bool)); err != nil {
		tool.refused = append(tool.refused, fmt.Errorf("verb %s: %w",
			name, err))
		return
	}
	if tool.verbSelectors == nil {
		tool.verbSelectors = make(map[string]int)
	}
	tool.verbSelectors[declared.Name()] = len(tool.verbs)
	if short := declared.Short(); short != "" {
		tool.verbSelectors[short] = len(tool.verbs)
	}
	// The tool keeps its own copy: flags is the caller's to change.
	tool.verbs = append(tool.verbs,
		declaredVerb{*declared, slices.Clone(flags), do})
}

// Bare selects a declared verb to run when no arguments are given and both
// standard input and output are terminals. Elsewhere a bare call prints help.
// Explicit --help always prints help. Choose a verb safe to run by accident.
// Check rejects repeated Bare declarations and unknown verbs.
func (tool *Tool) Bare(name verb.Name) {
	tool.invalidatePlan()
	tool.bare = append(tool.bare, name)
}

// terminals reports whether both streams are open terminal files.
func terminals(in io.Reader, out io.Writer) bool {
	return isTerminal(in) && isTerminal(out)
}

// isTerminal reports whether the supplied stream is an open terminal file.
func isTerminal(end any) bool {
	if file, ok := end.(*os.File); ok {
		descriptor := int(file.Fd())
		return term.IsTerminal(descriptor)
	}
	return false
}

// bareRefusals reports repeated Bare declarations and unknown targets.
func (tool *Tool) bareRefusals() []error {
	var refused []error
	if times := len(tool.bare); times > one {
		called := fmt.Errorf("pzm.Bare was called "+
			"%d times; a tool runs one verb bare", times)
		refused = append(refused, called)
	}
	for _, name := range tool.bare {
		if tool.declares(name) {
			continue
		}
		refused = append(refused, fmt.Errorf("pzm.Bare names %s, "+
			"which is no verb of %s's", name, tool.name))
	}
	return refused
}

// declares is whether one of the tool's own verbs has the name.
func (tool *Tool) declares(name verb.Name) bool {
	i, ok := tool.verbSelectors[string(name)]
	return ok && tool.verbs[i].verb.Name() == string(name)
}

// bareVerb is the verb the tool runs bare, or "" when it prints its help.
func (tool *Tool) bareVerb() verb.Name {
	if !some(tool.bare) {
		return ""
	}
	return tool.bare[first]
}

// Flags declares the tool's own flags. Every verb answers to them, given
// before the verb or among its words. Each call is checked against
// already declared flags.
func (tool *Tool) Flags(flags ...Flag) {
	tool.invalidatePlan()
	if tool.flagSelectors == nil {
		tool.flagSelectors = make(map[string]bool)
	}
	if err := flagsRefusal(tool.flags, flags, tool.flagSelectors); err != nil {
		tool.refused = append(tool.refused, fmt.Errorf("tool %s: %w",
			tool.name, err))
		return
	}
	tool.flags = append(tool.flags, flags...)
}

// verbRefusal checks the handler and rejects reserved or conflicting command selectors.
func (tool *Tool) verbRefusal(declared verb.Verb, do Do) error {
	name := declared.Name()
	if err := givenByPzm(name); err != nil {
		return fmt.Errorf("verb %s: %w", name, err)
	}
	switch {
	case do == nil:
		return fmt.Errorf("verb %s: it does nothing; give it a Do",
			name)
	case builtinNames[name]:
		return fmt.Errorf("verb %s: the name is pzm's own", name)
	case declared.Short() == "-h":
		return fmt.Errorf("verb %s: -h is pzm's own, for help", name)
	}
	earliest := len(tool.verbs)
	for _, selector := range [...]string{name, declared.Short()} {
		if i, exists := tool.verbSelectors[selector]; exists {
			earliest = min(earliest, i)
		}
	}
	if earliest < len(tool.verbs) {
		return fmt.Errorf("verb %s: its name or short flag is %s's", name, tool.verbs[earliest].verb.Name())
	}
	return nil
}

// flagsRefusal checks new flags against each other and the existing declarations.
func flagsRefusal(already, flags []Flag, known map[string]bool) error {
	var refused []error
	for i, each := range flags {
		refused = append(refused, flagRefusals(each)...)
		name, short := each.declared.Name(), each.declared.Short()
		if name == "" {
			continue
		}
		// Scan only on a collision, to report every earlier declaration in order.
		if known[name] || known[short] {
			for _, group := range [][]Flag{already, flags[:i]} {
				for _, other := range group {
					if clash(each, other) {
						err := fmt.Errorf("flag %s: its name or short flag is %s's", each.declared.Long(), other.declared.Long())
						refused = append(refused, err)
					}
				}
			}
		}
		known[name] = true
		if short != "" {
			known[short] = true
		}
	}
	if len(refused) != none {
		// A rejected batch contributes no flags to the next declaration.
		clear(known)
		for _, flag := range already {
			known[flag.declared.Name()] = true
			if short := flag.declared.Short(); short != "" {
				known[short] = true
			}
		}
	}
	return errors.Join(refused...)
}

// flagRefusals checks a flag independently of its neighbors.
func flagRefusals(each Flag) []error {
	switch {
	case each.err != nil:
		return []error{each.err}
	case each.declared.Name() == "":
		return []error{errors.New("a flag not made by pzm.Switch, " +
			"pzm.Value, pzm.OptionalValue or pzm.List")}
	}
	long := each.declared.Long()
	var refused []error
	if err := givenByPzm(each.declared.Name()); err != nil {
		refused = append(refused, fmt.Errorf("flag %s: %w", long, err))
	}
	if builtinNames[each.declared.Name()] ||
		each.declared.Short() == "-h" {
		refused = append(refused, fmt.Errorf("flag %s: the name or "+
			"short flag is pzm's own", long))
	}
	return refused
}

// clash checks whether two flags share a long name or short option.
func clash(one, other Flag) bool {
	short := one.declared.Short()
	return one.declared.Name() == other.declared.Name() ||
		short != "" && short == other.declared.Short()
}

// validate collects declaration, configuration and help-width errors before dispatch.
func (tool *Tool) validate() error {
	refused := append(slices.Clone(tool.refused), tool.clashes()...)
	if _, err := verb.NewFlag(verb.Unlimited, tool.name, verb.NoShort, tool.help); err != nil {
		refused = append(refused, fmt.Errorf("tool declaration: %w", err))
	}
	if set, err := tool.settings(); err != nil {
		refused = append(refused, err)
	} else {
		refused = append(refused, tool.helpRefusals(set.width)...)
	}
	refused = append(refused, tool.compatibilityErrors()...)
	var unknown []string
	for name := range tool.arguments {
		if !tool.declares(verb.Name(name)) {
			unknown = append(unknown, name)
		}
	}
	slices.Sort(unknown)
	for _, name := range unknown {
		refused = append(refused, fmt.Errorf("arguments for unknown verb %s", name))
	}
	bare := tool.bareRefusals()
	return errors.Join(append(refused, bare...)...)
}

// clashes reports ambiguous selectors across tool flags, commands and command flags.
func (tool *Tool) clashes() []error {
	var refused []error
	for _, toolFlag := range tool.flags {
		for _, each := range tool.verbs {
			clashed := clashesWith(toolFlag, each)
			refused = append(refused, clashed...)
		}
	}
	for _, owner := range tool.verbs {
		for _, flag := range owner.flags {
			byName, hasName := tool.verbSelectors[flag.declared.Name()]
			if hasName {
				name := tool.verbs[byName].verb.Name()
				refused = append(refused, askedFor(owner, flag, name))
			}
			if i, ok := tool.verbSelectors[flag.declared.Short()]; ok && (!hasName || i != byName) {
				name := tool.verbs[i].verb.Name()
				refused = append(refused, askedFor(owner, flag, name))
			}
		}
	}
	return refused
}

// askedFor is the refusal of a flag of owner's that asks for a verb.
func askedFor(owner declaredVerb, flag Flag, name string) error {
	return fmt.Errorf("verb %s: flag %s has the name or short flag that "+
		"asks for verb %s", owner.verb.Name(), flag.declared.Long(), name)
}

// clashesWith reports conflicts between a tool-wide flag and one command or its flags.
func clashesWith(toolFlag Flag, each declaredVerb) []error {
	var refused []error
	long, short := toolFlag.declared.Long(), toolFlag.declared.Short()
	if toolFlag.declared.Name() == each.verb.Name() ||
		short != "" && short == each.verb.Short() {
		name := each.verb.Name()
		refused = append(refused, fmt.Errorf("flag %s: its name or "+
			"short flag is verb %s's", long, name))
	}
	for _, verbFlag := range each.flags {
		if clash(toolFlag, verbFlag) {
			name, own := each.verb.Name(), verbFlag.declared.Long()
			refused = append(refused, fmt.Errorf("flag %s: verb "+
				"%s has its own %s", long, name, own))
		}
	}
	return refused
}

// Examples checks declarations, parser imports, executable examples and CPU
// workloads. Pass the module's test sources, usually os.DirFS(".").
func (tool *Tool) Examples(tests fs.FS, workloads ...CPUWorkload) error {
	verbs := make([]*verb.Verb, none, len(tool.verbs))
	for place := range tool.verbs {
		declared := &tool.verbs[place].verb
		if src := tool.libraryExamples[declared.Name()]; src != nil {
			if err := verb.Check(src, declared); err != nil {
				return err
			}
		} else {
			verbs = append(verbs, declared)
		}
	}
	if err := errors.Join(tool.Check(), CheckParserImports(tests), verb.Check(tests, verbs...)); err != nil {
		return err
	}
	return tool.CheckShares(workloads...)
}

// Run dispatches args with standard input, the supplied output streams and
// the running binary's path and terminal state. An unavailable executable
// path produces exit status 2.
func (tool *Tool) Run(args []string, out, errs io.Writer) int {
	path, err := os.Executable()
	return tool.start(args, os.Stdin, out, errs, path, err)
}

// start runs the command with the executable lookup result and stream terminal state.
func (tool *Tool) start(args []string, in io.Reader, out,
	errs io.Writer, path string, unknown error) int {
	if unknown != nil {
		fmt.Fprintf(errs, "%s: cannot tell where it is running: %v\n",
			tool.name, unknown)
		return statusUnread
	}
	invocation := *tool
	invocation.executable = path
	invocation.terminal = len(args) == none && terminals(in, out)
	return invocation.RunWith(args, in, out, errs)
}

// RunWith dispatches args using the supplied streams. It returns 0 on success,
// 1 for a handler error, and 2 for invalid input, declarations or help output
// failures. A nil input reads as EOF. Nil output streams discard writes.
// An invocation without arguments runs the Bare command at a terminal and
// prints root help otherwise.
func (tool *Tool) RunWith(args []string, in io.Reader, out,
	errs io.Writer) int {
	if in == nil {
		in = emptyInput{}
	}
	if out == nil {
		out = io.Discard
	}
	if errs == nil {
		errs = io.Discard
	}
	err := soleparser.Check(testing.Testing())
	if err == nil {
		err = tool.Check()
	}
	if err != nil {
		fmt.Fprintf(errs, "%s: %v\n", tool.name, err)
		return statusUnread
	}
	if len(args) == none && tool.terminal {
		if bare := tool.bareVerb(); bare != "" {
			args = []string{string(bare)}
		}
	}
	if page, ok := tool.simpleHelp(args); ok {
		if _, err := io.WriteString(out, page); err != nil {
			fmt.Fprintf(errs, "%s: %v\n", tool.name, err)
			return statusUnread
		}
		return statusRan
	}
	var result dispatchResult
	words, err := tool.verbFirst(args)
	if err == nil {
		root := tool.root(in, out, errs, &result, words[first])
		root.SetArgs(words)
		err = root.Execute()
	}
	return result.report(tool.name, errs, err)
}

// dispatchResult holds the name of the handler entered during this invocation
// and any error returned through a Cobra help callback.
type dispatchResult struct {
	handler string
	helpErr error
}

// report distinguishes errors raised before the handler from errors in the
// handler or its final output flush.
func (result dispatchResult) report(tool verb.Name, errs io.Writer, err error) int {
	if err == nil {
		err = result.helpErr
	}
	switch {
	case err == nil:
		return statusRan
	case result.handler != "":
		fmt.Fprintf(errs, "%s %s: %v\n", tool, result.handler, err)
		return statusFailed
	default:
		fmt.Fprintf(errs, "%s: %v\n", tool, err)
		return statusUnread
	}
}
