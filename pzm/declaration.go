package pzm

import (
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"sync"

	"github.com/janearc/puzzlemouth/config"
	"github.com/janearc/puzzlemouth/verb"
)

// NewTool declares a tool with the build information reported by its provenance commands.
func NewTool(name verb.Name, help verb.Help, info BuildInfo) *Tool {
	return &Tool{name: name, help: help, plan: new(compiled), loadSettings: sync.OnceValues(readSettings), stamps: info}
}

// Command holds a verb declaration until Tool.Declare registers it.
type Command struct {
	name         verb.Name
	short        verb.Short
	help         verb.Help
	page         verb.Page
	example      verb.Example
	exampleFiles fs.FS
	facts        verb.Facts
	run          Do
	flags        []Flag
	arguments    []Argument
	aliases      []verb.Name
}

// NewCommand describes a verb's help, effects and handler. Tool.Check reports
// invalid declarations together before a handler can run.
func NewCommand(name verb.Name, help verb.Help, page verb.Page, example verb.Example, facts verb.Facts, run Do) Command {
	return Command{name: name, help: help, page: page, example: example, facts: facts, run: run}
}

// WithShort adds a single-letter selector for the verb.
func (command Command) WithShort(short verb.Short) Command {
	command.short = short
	return command
}

// WithExamples locates the Go example in a library's own source files.
func (command Command) WithExamples(files fs.FS) Command {
	command.exampleFiles = files
	return command
}

// WithFlags sets the options owned by this command.
func (command Command) WithFlags(flags ...Flag) Command {
	command.flags = slices.Clone(flags)
	return command
}

// WithArguments declares positional words. An empty call accepts no words.
// Omit the call to accept free-form arguments.
func (command Command) WithArguments(arguments ...Argument) Command {
	command.arguments = append([]Argument{}, arguments...)
	return command
}

// WithAliases adds bare words that dispatch to this command.
func (command Command) WithAliases(names ...verb.Name) Command {
	command.aliases = slices.Clone(names)
	return command
}

// Declare registers a command's handler, options, arguments, aliases and example source.
func (tool *Tool) Declare(command Command) {
	tool.Verb(command.name, command.short, command.help, command.page, command.example, command.facts, command.run, command.flags...)
	if command.exampleFiles != nil {
		if tool.libraryExamples == nil {
			tool.libraryExamples = map[string]fs.FS{}
		}
		tool.libraryExamples[string(command.name)] = command.exampleFiles
	}
	if command.arguments != nil {
		tool.Arguments(command.name, command.arguments...)
	}
	for _, word := range command.aliases {
		tool.Alias(word, command.name)
	}
}

// Markdown builds a manual from the tool's commands and configuration schema.
// Supply embedded test sources to include executable examples, or nil to omit examples.
func (tool *Tool) Markdown(examples fs.FS) (string, error) {
	if err := tool.Check(); err != nil {
		return "", err
	}
	var manual strings.Builder
	fmt.Fprintf(&manual, "# %s\n\n%s\n", tool.name, tool.help)
	var snippets map[string]string
	if examples != nil {
		var err error
		snippets, err = verb.ExampleSources(examples)
		if err != nil {
			return "", err
		}
	}
	for _, declared := range tool.verbs {
		fmt.Fprintf(&manual, "\n%s\n\n```text\n%s```\n", declared.verb.Page(), tool.verbHelp(declared))
		if examples != nil {
			available := snippets
			if files := tool.libraryExamples[declared.verb.Name()]; files != nil {
				var err error
				available, err = verb.ExampleSources(files)
				if err != nil {
					return "", err
				}
			}
			src, ok := available[declared.verb.Example()]
			if !ok {
				return "", fmt.Errorf("missing example %s", declared.verb.Example())
			}
			fmt.Fprintf(&manual, "\n```go\n%s\n```\n", src)
		}
	}
	if tool.configuration != nil {
		manual.WriteString("\n## Configuration\n\n")
		fmt.Fprintf(&manual, "The file `%s/config` accepts the following keys. Each entry gives the allowed word count.\n\n", tool.name)
		writeSettingList(&manual, tool.configuration.Settings(), "")
	}
	return manual.String(), nil
}

// writeSettingList preserves declaration order and nests each block’s child keys.
func writeSettingList(manual *strings.Builder, settings []config.Setting, indent string) {
	for _, setting := range settings {
		fmt.Fprintf(manual, "%s- `%s` (words %s", indent, setting.Key(), setting.Words())
		if setting.Tail() {
			manual.WriteString(", followed by ` :: TEXT`")
		}
		if setting.Block() {
			manual.WriteString(", opens a block")
		}
		fmt.Fprintf(manual, ") — %s\n", setting.Help())
		if setting.Block() {
			writeSettingList(manual, setting.In(), indent+"  ")
		}
	}
}
