package pzm

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/output"
	"github.com/janearc/puzzlemouth/verb"
)

// builtinNames reserves the built-in commands and help spellings.
var builtinNames = map[string]bool{"help": true, "agent-help": true, "help-claude": true,
	"age": true, "who": true}

// presentationFlags selects how the framework writes a command's output.
var presentationFlags = []Flag{
	Value("output-mode", verb.NoShort, "select human, agent or assistive presentation"),
	Switch("assistive-output", verb.NoShort, "use linear assistive output"),
}
var reserved = map[string]string{
	"output-mode":      "--output-mode to every tool",
	"assistive-output": "--assistive-output to every tool",
	"dry-run":          "--dry-run to every verb whose facts say it writes",
	"share":            "--share to every heavy verb",
	"check-config":     "check-config to every tool",
	"edit-config":      "edit-config to every tool",
	"seal":             "seal to every tool",
}

// givenByPzm identifies the framework feature that reserves a declaration name.
func givenByPzm(name string) error {
	if gives, ok := reserved[name]; ok {
		return fmt.Errorf("pzm gives %s; see doc/verbs.md", gives)
	}
	return nil
}

// toolHelp returns the cached root help page.
func (tool *Tool) toolHelp() string { return tool.plan.toolHelp() }

// renderToolHelp lists the tool's verbs and the spellings that select them.
func (tool *Tool) renderToolHelp() string {
	var page strings.Builder
	fmt.Fprintf(&page, "%s: %s\n\n", tool.name, tool.help)
	wide := none
	for _, each := range tool.verbs {
		name := each.verb.Name()
		wide = max(wide, len(name))
	}
	for _, each := range tool.verbs {
		fmt.Fprintf(&page, "  %-*s    %-5s%s\n", wide, each.verb.Name(),
			each.verb.Short(), each.verb.Help())
	}
	for _, alias := range slices.Sorted(maps.Keys(tool.aliases)) {
		fmt.Fprintf(&page, "  %s    alias for %s\n", alias, tool.aliases[alias])
	}
	if some(tool.flags) {
		page.WriteString("\nfor every verb:\n" + flagLines(tool.flags))
	}
	fmt.Fprintf(&page, "\n%s VERB [ARGS], or %s --VERB [ARGS]\n", tool.name,
		tool.name)
	if bare := tool.bareVerb(); bare != "" {
		fmt.Fprintf(&page, "%s with nothing after it, at a "+
			"terminal, is %s %s\n", tool.name, tool.name, bare)
	}
	page.WriteString("--help for this, --agent-help for the same, " +
		"for an agent\n--age and --who for which build this is, " +
		"and who made it\n--output-mode " + string(output.Human) + "|" + string(output.Agent) + "|" + string(output.Assistive) + " or --assistive-output for presentation\n")
	return page.String()
}

// verbHelp renders a verb's usage and flags on first request and caches the page.
func (tool *Tool) verbHelp(each declaredVerb) string {
	name := each.verb.Name()
	if saved, ok := tool.plan.verbPages.Load(name); ok {
		return saved.(string)
	}
	page := tool.renderVerbSynopsis(each)
	if details := strings.TrimSpace(each.verb.Page()); details != "" {
		page += "\n" + details + "\n"
	}
	tool.plan.verbPages.Store(name, page)
	return page
}

// renderVerbSynopsis describes one verb's arguments, flags and effects.
func (tool *Tool) renderVerbSynopsis(each declaredVerb) string {
	also := fmt.Sprintf("%s %s", tool.name, each.verb.Long())
	if each.verb.Short() != "" {
		also += fmt.Sprintf(" or %s %s", tool.name, each.verb.Short())
	}
	usage := each.verb.Name() + " [ARGS]"
	if args, ok := tool.positions(each.verb.Name()); ok {
		usage = strings.TrimSpace(each.verb.Name() + " " + argumentUsage(args))
	}
	page := fmt.Sprintf("%s %s: %s\nthe same as %s\n", tool.name,
		usage, each.verb.Help(), also) + factLines(each.verb.Facts()) +
		flagLines(each.allFlags())
	if some(tool.flags) {
		page += "and for every verb:\n" + flagLines(tool.flags)
	}
	if args, _ := tool.positions(each.verb.Name()); len(args) > none && args[len(args)-one].text {
		page += "put options before the first positional word; quote shell metacharacters in text\n"
	}
	return page
}

// factLines are what a verb's --help says of its facts before it is run:
// that it runs until a person ends it, and so its --share is not measured,
// or that its heavy work runs in another process.
func factLines(facts verb.Facts) string {
	var said strings.Builder
	if facts.RunsUntilEnded() {
		said.WriteString("it runs until a person ends it")
		if facts.Heavy() {
			said.WriteString(", so its --share is not measured")
		}
		said.WriteString("\n")
	}
	if facts.Delegates() {
		said.WriteString("its heavy work runs in another process, " +
			"which it waits on\n")
	}
	return said.String()
}

// usage shows the flag's accepted spellings and value syntax.
func usage(flag Flag) string {
	said := flag.declared.Long()
	if flag.declared.Short() != "" {
		said += ", " + flag.declared.Short()
	}
	if flag.legacy != "" {
		said += ", -" + flag.legacy
	}
	if flag.optional {
		return said + " [VALUE]"
	}
	switch flag.kind {
	case valueKind:
		said += " VALUE"
	case listKind:
		said += " A,B"
	}
	return said
}

// flagLines aligns the flag spellings and their descriptions in two columns.
func flagLines(flags []Flag) string {
	wide := none
	for _, each := range flags {
		shown := usage(each)
		wide = max(wide, len(shown))
	}
	var lines strings.Builder
	for _, each := range flags {
		fmt.Fprintf(&lines, "  %-*s    %s\n", wide, usage(each),
			each.declared.Help())
	}
	return lines.String()
}

// agentHelp returns the cached, labelled command reference.
func (tool *Tool) agentHelp() string { return tool.plan.agentHelp() }

// renderAgentHelp writes the declarations as labelled records for an agent.
func (tool *Tool) renderAgentHelp() string {
	var page strings.Builder
	fmt.Fprintf(&page, "tool %s: %s\n", tool.name, tool.help)
	for _, alias := range slices.Sorted(maps.Keys(tool.aliases)) {
		fmt.Fprintf(&page, "alias %s: %s\n", alias, tool.aliases[alias])
	}
	for _, toolFlag := range slices.Concat(tool.flags, presentationFlags) {
		fmt.Fprintf(&page, "flag %s: %s\n", usage(toolFlag),
			toolFlag.declared.Help())
	}
	for _, each := range tool.allVerbs() {
		called := each.verb.Name()
		if each.verb.Short() != "" {
			called += " " + each.verb.Short()
		}
		fmt.Fprintf(&page, "verb %s: %s\n", called, each.verb.Help())
		if args, ok := tool.positions(each.verb.Name()); ok {
			usage := argumentUsage(args)
			if usage == "" {
				usage = "(none)"
			}
			fmt.Fprintf(&page, "args %s: %s\n", each.verb.Name(), usage)
			if len(args) > none && args[len(args)-one].text {
				fmt.Fprintf(&page, "text %s: put options first; pass literal argv or quote text for the shell\n", each.verb.Name())
			}
		}
		fmt.Fprintf(&page, "facts %s: %s\n", each.verb.Name(),
			each.verb.Facts())
		for _, verbFlag := range each.allFlags() {
			fmt.Fprintf(&page, "flag %s %s: %s\n", each.verb.Name(),
				usage(verbFlag), verbFlag.declared.Help())
		}
	}
	if bare := tool.bareVerb(); bare != "" {
		fmt.Fprintf(&page, "bare %s: runs %s at a terminal, and "+
			"prints --help elsewhere\n", tool.name, bare)
	}
	fmt.Fprintf(&page, "call %s VERB [ARGS] or %s --VERB [ARGS]; exit 0 "+
		"ran, 1 the verb failed, 2 nothing ran\n", tool.name, tool.name)
	return page.String()
}

// simpleHelp answers common help requests before constructing the parser.
func (tool *Tool) simpleHelp(args []string) (string, bool) {
	if len(args) == none {
		return tool.toolHelp(), true
	}
	if len(args) == twoWords {
		name := args[first]
		switch {
		case args[first] == "help":
			name = args[one]
		case args[one] == "--help" || args[one] == "-h":
		default:
			return "", false
		}
		return tool.topicHelp(name)
	}
	if len(args) != one {
		return "", false
	}
	switch args[first] {
	case "--help", "-h", "help":
		return tool.toolHelp(), true
	case "--help-claude", "--agent-help", "--help-claude=true", "--agent-help=true":
		return tool.agentHelp(), true
	}
	return "", false
}

// topicHelp resolves a help topic using the same aliases and verb selectors as dispatch.
func (tool *Tool) topicHelp(topic string) (string, bool) {
	if topic == "help" {
		return tool.toolHelp(), true
	}
	name := tool.bareName(topic)
	if strings.HasPrefix(topic, "-") {
		// Only a command selector has a verb. Unknown spellings and
		// ordinary options both resolve to the empty name.
		name = tool.plan.meanings[topic].verb
	}
	i, ok := tool.plan.verbs[name]
	if !ok {
		return "", false
	}
	if i < len(tool.verbs) {
		return tool.verbHelp(tool.verbs[i]), true
	}
	return tool.verbHelp(tool.builtinVerbs()[i-len(tool.verbs)]), true
}
