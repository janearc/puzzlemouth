package pzm

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/output"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// root builds the Cobra command tree for one dispatch. A known verb needs
// only its command and the tool-wide flags. Help callbacks report write
// failures through the dispatch result because Cobra's callbacks cannot return errors.
func (tool *Tool) root(in io.Reader, out, errs io.Writer,
	result *dispatchResult, selected string) *cobra.Command {
	root := &cobra.Command{Use: string(tool.name), Short: string(tool.help),
		Args: cobra.ArbitraryArgs, SilenceUsage: true,
		SilenceErrors: true}
	root.SetOut(out)
	root.SetErr(errs)
	root.CompletionOptions.DisableDefaultCmd = true
	pages := helper{tool: tool, unwritten: &result.helpErr}
	root.SetHelpFunc(pages.help)
	if selected == "help" {
		topics := &cobra.Command{Use: "help [VERB]", RunE: tool.helpTopic}
		topics.SetHelpFunc(pages.topic)
		root.SetHelpCommand(topics)
	}

	toolValues := declare(root.PersistentFlags(), slices.Concat(tool.flags, presentationFlags))
	asked := map[string]*bool{}
	var verbs []declaredVerb
	if i, ok := tool.plan.verbs[selected]; ok {
		if i < len(tool.verbs) {
			verbs = tool.verbs[i : i+one]
		} else {
			verbs = tool.builtinVerbs()[i-len(tool.verbs) : i-len(tool.verbs)+one]
		}
	} else {
		verbs = tool.allVerbs()
		if selected != "help" && !strings.HasPrefix(selected, "-") {
			root.SetHelpFunc(missingHelp{selected, &result.helpErr}.refuse)
		}
	}
	for _, each := range verbs {
		root.AddCommand(tool.command(each, in, toolValues, result))
		name, help := each.verb.Name(), each.verb.Help()
		short := strings.TrimPrefix(each.verb.Short(), "-")
		asked[name] = root.Flags().BoolP(name, short, false, help)
	}
	root.Flags().SetNormalizeFunc(normalizeHelpFlag)
	agent := root.Flags().Bool("agent-help", false, "")
	root.RunE = rootRun{tool, asked, agent, toolValues}.run
	return root
}

// helpTopic resolves explicit requests through the same aliases as dispatch.
func (tool *Tool) helpTopic(command *cobra.Command, args []string) error {
	if err := cobra.MaximumNArgs(one)(command, args); err != nil {
		return err
	}
	if !some(args) {
		return command.Root().Help()
	}
	page, ok := tool.topicHelp(args[first])
	if !ok {
		return fmt.Errorf("unknown help topic %q", args[first])
	}
	_, err := io.WriteString(command.OutOrStdout(), page)
	return err
}

// normalizeHelpFlag keeps the old help spelling as a pflag alias.
func normalizeHelpFlag(_ *pflag.FlagSet, name string) pflag.NormalizedName {
	if name == "help-claude" {
		name = "agent-help"
	}
	return pflag.NormalizedName(name)
}

// toolFlagsAlone reports the tool-wide options supplied without a verb.
func toolFlagsAlone(toolValues map[string]*flagValue) error {
	var named []string
	for _, value := range toolValues {
		if value.given {
			named = append(named, value.flag.declared.Long())
		}
	}
	if !some(named) {
		return nil
	}
	slices.Sort(named)
	return fmt.Errorf("%s given, and no verb: a verb comes after "+
		"them", strings.Join(named, ", "))
}

// declare registers flags with pflag and indexes their per-run values by name.
func declare(set *pflag.FlagSet, flags []Flag) map[string]*flagValue {
	values := map[string]*flagValue{}
	for _, each := range flags {
		value := &flagValue{flag: each}
		values[each.declared.Name()] = value
		short := strings.TrimPrefix(each.declared.Short(), "-")
		parsed := set.VarPF(value, each.declared.Name(), short,
			each.declared.Help())
		if each.kind == switchKind {
			parsed.NoOptDefVal = each.declared.Long()
		}
	}
	return values
}

// command builds a Cobra command with its argument rules, flags and handler.
func (tool *Tool) command(each declaredVerb, in io.Reader,
	toolValues map[string]*flagValue, result *dispatchResult) *cobra.Command {
	command := &cobra.Command{Use: each.verb.Name(),
		Short: each.verb.Help(), Args: cobra.ArbitraryArgs}
	if args, ok := tool.positions(each.verb.Name()); ok {
		validate := argumentValidator(args)
		command.Args = func(cmd *cobra.Command, words []string) error {
			if err := validate(cmd, words); err != nil {
				if len(args) == 0 {
					return err
				}
				return fmt.Errorf("%w; usage: %s %s %s", err, tool.name,
					each.verb.Name(), argumentUsage(args))
			}
			return nil
		}
		if len(args) > none && args[len(args)-one].text {
			command.Flags().SetInterspersed(false)
		}
	}
	command.SetHelpFunc(helper{tool, &each, &result.helpErr}.help)
	values := declare(command.Flags(), each.allFlags())
	for name, value := range toolValues {
		values[name] = value
	}
	command.RunE = verbRun{each, in, values, tool, result}.run
	return command
}

// helper selects the root or verb help page and records output errors.
type helper struct {
	tool      *Tool
	verb      *declaredVerb
	unwritten *error
}

// help writes the requested page and records any write error for the caller.
func (writes helper) help(asking *cobra.Command, _ []string) {
	out := asking.OutOrStdout()
	if _, err := fmt.Fprint(out, writes.page()); err != nil {
		*writes.unwritten = err
	}
}

// topic also resolves a topic when Cobra handles a help flag on the help command itself.
func (writes helper) topic(command *cobra.Command, _ []string) {
	*writes.unwritten = writes.tool.helpTopic(command, command.Flags().Args())
}

// missingHelp reports the original unknown command when Cobra asks the root for help.
type missingHelp struct {
	name string
	err  *error
}

// refuse records the unresolved topic without writing an unrelated help page.
func (topic missingHelp) refuse(_ *cobra.Command, _ []string) {
	*topic.err = fmt.Errorf("unknown help topic %q", topic.name)
}

// page is the help to write.
func (writes helper) page() string {
	if writes.verb == nil {
		return writes.tool.toolHelp()
	}
	return writes.tool.verbHelp(*writes.verb)
}

// noVerbFirst answers root and agent help requests when argument selection
// found no verb. It diagnoses unknown words, misplaced selectors, and
// tool-wide options supplied without a command.
func (tool *Tool) noVerbFirst(asking *cobra.Command, args []string,
	asked map[string]*bool, agent bool,
	toolValues map[string]*flagValue) error {
	var selected string
	for name, value := range asked {
		if *value {
			if agent || selected != "" {
				return errors.New("one verb at a time")
			}
			selected = name
		}
	}
	switch {
	case agent && some(args):
		return fmt.Errorf("there is no verb %s", args[first])
	case agent:
		_, err := fmt.Fprint(asking.OutOrStdout(), tool.agentHelp())
		return err
	case selected != "":
		return fmt.Errorf("--%s comes first: %s --%s [ARGS]", selected, tool.name, selected)
	case some(args):
		return fmt.Errorf("there is no verb %s", args[first])
	}
	if err := toolFlagsAlone(toolValues); err != nil {
		return err
	}
	return asking.Help()
}

// allVerbs combines the tool's verbs with pzm's own.
func (tool *Tool) allVerbs() []declaredVerb {
	return append(slices.Clone(tool.verbs), tool.builtinVerbs()...)
}

// rootRun retains the parsed options needed to handle a call to the root.
type rootRun struct {
	tool       *Tool
	asked      map[string]*bool
	agent      *bool
	toolValues map[string]*flagValue
}

// run is rootRun as the command runs it.
func (root rootRun) run(asking *cobra.Command, args []string) error {
	return root.tool.noVerbFirst(asking, args, root.asked, *root.agent,
		root.toolValues)
}

// verbRun is what a verb's command does when it is asked for.
type verbRun struct {
	each   declaredVerb
	in     io.Reader
	values map[string]*flagValue
	tool   *Tool
	result *dispatchResult
}

// run resolves the CPU grant and configuration before invoking the handler.
func (named verbRun) run(asking *cobra.Command, args []string) error {
	runsAt, err := named.share()
	if err != nil {
		return err
	}
	var settings any
	if named.tool.configuration != nil {
		settings, err = named.tool.configuration.load(named.tool.files)
		if err != nil {
			return err
		}
	}
	force := named.values["output-mode"]
	var mode output.Mode
	if force != nil && force.given {
		mode = output.Mode(force.text)
		if mode == "" {
			return errors.New("--output-mode needs human, agent or assistive")
		}
	}
	if assistive := named.values["assistive-output"]; assistive != nil && assistive.given {
		if mode != "" && mode != output.Assistive {
			return errors.New("--assistive-output conflicts with --output-mode")
		}
		mode = output.Assistive
	}
	presentation, err := output.New(asking.OutOrStdout(), mode)
	if err != nil {
		return err
	}
	call := Call{output: presentation, args: args, in: named.in, config: settings, toolName: string(named.tool.name), positions: named.tool.arguments[named.each.verb.Name()],
		out: asking.OutOrStdout(), verb: named.each.verb.Name(),
		flags: named.values}
	if runsAt != nil {
		call.share = *runsAt
	}
	named.result.handler = call.verb
	if err := named.each.do(call); err != nil {
		return err
	}
	return presentation.Finish()
}
