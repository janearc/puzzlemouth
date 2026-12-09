package pzm

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/verb"
	"github.com/spf13/cobra"
)

// Argument declares a positional word. Optional positions follow required ones.
// Rest collects the remaining words. Text joins them and stops option parsing
// at the first positional word.
type Argument struct {
	name                 string
	optional, rest, text bool
}

// Word declares a positional argument that consumes one word.
func Word(name string) Argument { return Argument{name: name} }

// Rest keeps all remaining positional words as separate values.
func Rest(name string) Argument { return Argument{name: name, rest: true} }

// Text joins the remaining words into a phrase. Flags must precede the phrase.
func Text(name string) Argument { return Argument{name: name, text: true} }

// Optional permits the argument to be omitted.
func (argument Argument) Optional() Argument { argument.optional = true; return argument }

var argName = regexp.MustCompile("^[A-Z][A-Z0-9_]*$")

// Arguments replaces the unconstrained [ARGS] of a verb with named places.
// An explicit empty declaration accepts no positional arguments.
func (tool *Tool) Arguments(name verb.Name, args ...Argument) {
	tool.invalidatePlan()
	if tool.arguments == nil {
		tool.arguments = map[string][]Argument{}
	}
	if _, ok := tool.arguments[string(name)]; ok {
		tool.refused = append(tool.refused, fmt.Errorf("arguments for %s already declared", name))
		return
	}
	seen := map[string]bool{}
	optional := false
	for i, argument := range args {
		if !argName.MatchString(argument.name) || seen[argument.name] || optional && !argument.optional || (argument.rest || argument.text) && i != len(args)-one {
			tool.refused = append(tool.refused, fmt.Errorf("verb %s has an invalid argument %q at position %d", name, argument.name, i+one))
			return
		}
		optional = argument.optional
		seen[argument.name] = true
	}
	tool.arguments[string(name)] = slices.Clone(args)
}

// positions returns the declared arity. Provenance commands take no words.
func (tool *Tool) positions(name string) ([]Argument, bool) {
	if name == "age" || name == "who" {
		return nil, true
	}
	args, declared := tool.arguments[name]
	return args, declared
}

// argumentUsage renders optional and repeated arguments in the command synopsis.
func argumentUsage(args []Argument) string {
	var parts []string
	for _, argument := range args {
		name := argument.name
		if argument.rest || argument.text {
			name += "..."
		}
		if argument.optional {
			name = "[" + name + "]"
		}
		parts = append(parts, name)
	}
	return strings.Join(parts, " ")
}

// argumentValidator translates positional declarations into the counts Cobra accepts.
func argumentValidator(args []Argument) cobra.PositionalArgs {
	min := none
	for _, argument := range args {
		if !argument.optional {
			min++
		}
	}
	if len(args) > none && (args[len(args)-one].rest || args[len(args)-one].text) {
		return cobra.MinimumNArgs(min)
	}
	if min == len(args) {
		return cobra.ExactArgs(min)
	}
	return cobra.RangeArgs(min, len(args))
}

// Words returns the words in a declared positional argument. An omitted
// optional argument yields nil. Text has one element containing the phrase.
func (call Call) Words(name string) []string {
	for i, argument := range call.positions {
		if argument.name != name {
			continue
		}
		if i >= len(call.args) {
			return nil
		}
		if argument.text {
			return []string{strings.Join(call.args[i:], " ")}
		}
		if argument.rest {
			return slices.Clone(call.args[i:])
		}
		return []string{call.args[i]}
	}
	panic(fmt.Sprintf("pzm: %s has no argument %s", call.verb, name))
}
