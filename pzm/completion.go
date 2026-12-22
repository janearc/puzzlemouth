package pzm

import (
	"fmt"
	"io"
	"maps"
	"slices"
	"strings"
)

// completionFlag asks for a shell's completion script. A tool that declares
// the name itself keeps it.
const completionFlag = "--completion"

// completionShell is the one shell there is a script for.
const completionShell = "zsh"

// completion answers --completion and the shell after it, and reports whether
// args asked it.
func (tool *Tool) completion(args []string, out io.Writer) (bool, error) {
	if len(args) == none {
		return false, nil
	}
	asked, shell, attached := strings.Cut(args[first], "=")
	if _, declared := tool.plan.meanings[completionFlag]; declared ||
		asked != completionFlag {
		return false, nil
	}
	rest := args[one:]
	if !attached && some(rest) {
		shell, rest = rest[first], rest[one:]
	}
	if shell != completionShell || some(rest) {
		return true, fmt.Errorf("%s takes one shell, and %s is the one "+
			"there is a script for", completionFlag, completionShell)
	}
	_, err := io.WriteString(out, tool.zshCompletion())
	return true, err
}

// zshCompletion is a script that completes the tool's verbs, then each verb's
// own flags, with their help beside them, and files everywhere else.
func (tool *Tool) zshCompletion() string {
	name := string(tool.name)
	forms := map[string][]string{}
	for _, alias := range slices.Sorted(maps.Keys(tool.aliases)) {
		target := tool.aliases[alias]
		forms[target] = append(forms[target], alias)
	}
	var verbs, chosen, flags strings.Builder
	for _, each := range tool.verbs {
		called := each.verb.Name()
		verbs.WriteString("\t\t" + zshChoice(called, each.verb.Help()) + "\n")
		words := append([]string{called, each.verb.Long()}, forms[called]...)
		if short := each.verb.Short(); short != "" {
			words = append(words, short)
		}
		fmt.Fprintf(&chosen, "\t\t%s) verb=%s; break ;;\n",
			strings.Join(words, "|"), called)
		if own := each.allFlags(); some(own) {
			fmt.Fprintf(&flags, "\t%s)\n%s\t\t;;\n", called, zshFlags(own))
		}
	}
	verbs.WriteString("\t\t" + zshChoice("help", "help for a verb") + "\n")
	return fmt.Sprintf(`# zsh completion for %[1]s. In .zshrc, after compinit:
#	source <(%[1]s %[2]s %[3]s)
_%[1]s() {
	local word verb= before=${words[CURRENT-1]}
	local -a verbs flags takes
	verbs=(
%[4]s	)
	for word in "${(@)words[2,CURRENT-1]}"; do
		case $word in
		help) verb=help; break ;;
%[5]s		esac
	done
%[6]s	case $verb in
%[7]s	esac
	if (( ${takes[(Ie)$before]} )); then
		_files
	elif [[ ${words[CURRENT]} == -* ]]; then
		_describe option flags
	elif [[ -z $verb || $verb == help ]]; then
		_describe verb verbs
	else
		_files
	fi
}
compdef _%[1]s %[1]s
`, name, completionFlag, completionShell, verbs.String(), chosen.String(),
		zshFlags(slices.Concat(tool.flags, presentationFlags)),
		flags.String())
}

// zshFlags adds flags to the ones offered, and those that take the next word
// as their value to the ones a file may follow.
func zshFlags(flags []Flag) string {
	var said strings.Builder
	for _, each := range flags {
		spellings := []string{each.declared.Long()}
		if short := each.declared.Short(); short != "" {
			spellings = append(spellings, short)
		}
		for _, spelling := range spellings {
			fmt.Fprintf(&said, "\t\tflags+=(%s)\n",
				zshChoice(spelling, each.declared.Help()))
			if each.kind != switchKind && !each.optional {
				fmt.Fprintf(&said, "\t\ttakes+=(%s)\n", spelling)
			}
		}
	}
	return said.String()
}

// zshChoice is a word and its help as _describe reads them, quoted.
func zshChoice(word, help string) string {
	text := strings.ReplaceAll(word+":"+help, `\`, `\\`)
	return "'" + strings.ReplaceAll(text, "'", `'\''`) + "'"
}
