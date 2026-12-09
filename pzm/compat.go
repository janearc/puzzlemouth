package pzm

import (
	"fmt"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/verb"
)

// minimumLongName is defined by the short-option convention: a long option needs more than one letter.
const minimumLongName = 2

// OptionalValue is a value that may be given bare. Given distinguishes
// an empty value from an omitted option. Attach dash-leading values with =.
func OptionalValue(name verb.Name, short verb.Short, help verb.Help) Flag {
	flag := Value(name, short, help)
	flag.optional = true
	return flag
}

// LegacyLong accepts the full name after one dash. Exact legacy
// spellings are reserved to avoid hiding short options.
func (flag Flag) LegacyLong() Flag {
	return flag.LegacyLongAs(verb.Name(flag.declared.Name()))
}

// LegacyLongAs accepts a single-dash alias while retaining the canonical
// long name. Call reads the option under its canonical name.
func (flag Flag) LegacyLongAs(alias verb.Name) Flag {
	if _, err := verb.NewFlag(verb.Unlimited, alias, verb.NoShort, "legacy alias"); err != nil {
		flag.err = fmt.Errorf("legacy option -%s: %w", alias, err)
	}
	flag.legacy = string(alias)
	return flag
}

// Alias binds a bare command word. A compatibility alias named who or age
// only redirects the word. The corresponding --who or --age remains built in.
func (tool *Tool) Alias(word, target verb.Name) {
	tool.invalidatePlan()
	if tool.aliases == nil {
		tool.aliases = make(map[string]string)
	}
	if _, err := verb.NewFlag(verb.Unlimited, word, verb.NoShort, "alias"); err != nil {
		tool.refused = append(tool.refused, err)
		return
	}
	if _, exists := tool.aliases[string(word)]; exists {
		tool.refused = append(tool.refused, fmt.Errorf("alias %s given twice", word))
		return
	}
	tool.aliases[string(word)] = string(target)
}

// compatibilityErrors checks alias targets and option spellings for ambiguous declarations.
func (tool *Tool) compatibilityErrors() []error {
	var errs []error
	var invalid []string
	for word, target := range tool.aliases {
		if !tool.declares(verb.Name(target)) || tool.declares(verb.Name(word)) || word == "help" || word == "help-claude" || word == "agent-help" || reserved[word] != "" {
			invalid = append(invalid, word)
		}
	}
	slices.Sort(invalid)
	for _, word := range invalid {
		errs = append(errs, fmt.Errorf("invalid alias %s for %s", word, tool.aliases[word]))
	}
	// Before the verb, any declared short can begin a cluster.
	shorts := map[byte]bool{'h': false}
	errs = append(errs, legacyCollisions(tool.flags, nil)...)
	flags := slices.Clone(tool.flags)
	for _, each := range tool.verbs {
		flags = append(flags, each.flags...)
		errs = append(errs, legacyCollisions(each.flags, tool.flags)...)
		if short := each.verb.Short(); short != "" {
			shorts[short[one]] = false
		}
	}
	for _, flag := range flags {
		if short := flag.declared.Short(); short != "" {
			shorts[short[one]] = shorts[short[one]] || flag.kind != switchKind
		}
	}
	for _, flag := range flags {
		if name := flag.legacy; name != "" {
			ambiguous := true
			for i := none; i < len(name); i++ {
				takes, known := shorts[name[i]]
				if !known {
					ambiguous = false
					break
				}
				if takes {
					break
				}
			}
			if len(name) < minimumLongName || ambiguous {
				errs = append(errs, fmt.Errorf("legacy -%s overlaps shorthand -%c", name, name[first]))
			}
		}
	}
	return errs
}

// legacyCollisions refuses an alias that would resolve to two options
// in the same invocation.
func legacyCollisions(flags, shared []Flag) []error {
	var errs []error
	seen := map[string]bool{}
	for _, flag := range shared {
		if flag.legacy != "" {
			seen[flag.legacy] = true
		}
	}
	for _, flag := range flags {
		if flag.legacy == "" {
			continue
		}
		if seen[flag.legacy] {
			errs = append(errs, fmt.Errorf("legacy option -%s is declared twice", flag.legacy))
		}
		seen[flag.legacy] = true
	}
	return errs
}

// optionTable caches the option spellings accepted for one verb.
func (tool *Tool) optionTable(name string) map[string]Flag {
	if cached, ok := tool.plan.optionTables.Load(name); ok {
		return cached.(map[string]Flag)
	}
	flags := slices.Concat(tool.flags, presentationFlags)
	if i := tool.plan.verbs[name]; i < len(tool.verbs) {
		flags = append(flags, tool.verbs[i].allFlags()...)
	}
	var lookup map[string]Flag
	if slices.ContainsFunc(flags, Flag.needsTranslation) {
		lookup = make(map[string]Flag)
		for _, flag := range flags {
			lookup[flag.declared.Long()] = flag
			if short := flag.declared.Short(); short != "" {
				lookup[short] = flag
			}
			if flag.legacy != "" {
				lookup["-"+flag.legacy] = flag
			}
		}
	}
	tool.plan.optionTables.Store(name, lookup)
	return lookup
}

// canonicalOptions translates only declared compatibility options. It
// advances over required values, including --, before considering the
// next option and stops at an unconsumed delimiter.
func canonicalOptions(words []string, lookup map[string]Flag, text bool) []string {
	if lookup == nil {
		return words
	}
	out := make([]string, none, len(words))
	for i := none; i < len(words); i++ {
		word := words[i]
		out = append(out, word)
		if word == "--" {
			return append(out, words[i+one:]...)
		}
		if word == "-" || !strings.HasPrefix(word, "-") {
			if text {
				return append(out, words[i+one:]...)
			}
			continue
		}
		key, _, attached := strings.Cut(word, "=")
		flag, found := lookup[key]
		if flag.legacy != "" && key == "-"+flag.legacy {
			out[len(out)-one] = flag.declared.Long() + strings.TrimPrefix(word, key)
		}
		if !found && !strings.HasPrefix(word, "--") {
			// A short value takes the remainder of its cluster, or the next word.
			for offset := one; offset < len(word); offset++ {
				flag, found = lookup["-"+word[offset:offset+one]]
				if !found || flag.kind != switchKind {
					attached = offset+one < len(word)
					break
				}
			}
		}
		if flag.kind == switchKind || attached { // unknown flags also have the zero (switch) kind
			continue
		}
		if flag.optional && (i+one == len(words) || strings.HasPrefix(words[i+one], "-")) {
			out = append(out, "")
			continue
		}
		if i+one < len(words) {
			i++
			out = append(out, words[i])
		}
	}
	return out
}

// needsTranslation reports whether pflag needs compatibility spellings expanded.
func (flag Flag) needsTranslation() bool { return flag.optional || flag.legacy != "" }
