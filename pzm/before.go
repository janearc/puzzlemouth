package pzm

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"unicode/utf8"
)

const (
	// oneWord is defined by a flag with no separate value operand.
	oneWord = 1
	// twoWords is how many it takes when its value is the next word.
	// It's defined.
	twoWords = 2
	// noWords is defined by leaving the current argument for the parser.
	noWords = 0
	// first is the place of the first word. It's defined.
	first = 0
)

// some is whether a list has anything in it.
func some[item any](list []item) bool { return len(list) > noWords }

// verbFirst moves an explicit verb or verb selector ahead of its options.
// It checks the ownership and arity of preceding options, including short
// clusters. Help and an unconsumed -- pass through to the parser.
// RunWith handles empty input. A successful result contains at least one
// word and leaves the caller's argument slice unchanged.
func (tool *Tool) verbFirst(args []string) ([]string, error) {
	read := &reading{tool: tool, tools: []string{}, verbs: []string{}}
	for at := first; at < len(args); {
		taken, how, err := read.word(args, at)
		switch {
		case err != nil:
			return nil, err
		case how == theParsers:
			return read.leftOver(args[at:])
		case how == theVerbsPlace:
			return read.named(tool.bareName(args[at]), args[at+oneWord:])
		}
		at += taken
		if read.asked != "" {
			return read.named(read.asked, args[at:])
		}
	}
	return read.leftOver(nil)
}

// how a word before the verb reads.
type how int

const (
	// aFlag is one flag or several run together. It includes any value
	// they took.
	aFlag how = iota
	// theVerbsPlace is a word that is no flag. The verb is here.
	theVerbsPlace
	// theParsers is a word left to the parser. It is help or a lone --.
	// It may be a tool flag with no value left to take.
	theParsers
)

// reading is the words before the verb, as far as they have been read.
type reading struct {
	tool  *Tool
	tools []string // the tool's flags, spelled for the parser
	verbs []string // the verbs' flags, spelled for the parser
	given []givenFlag
	aside []string // lone dashes, which are words for the verb
	asked string   // the verb asked for by its flag, if one was
}

// givenFlag holds a flag's name as typed and the verbs that own it.
type givenFlag struct {
	typed  string
	owners []string
}

// mark is how much of the reading there was before a word.
type mark struct {
	tools, verbs, given int
	asked               string
}

// marked is where the reading is now.
func (read *reading) marked() mark {
	return mark{len(read.tools), len(read.verbs), len(read.given),
		read.asked}
}

// undo restores the mark before handing an entire shorthand cluster to the parser.
func (read *reading) undo(was mark) {
	read.tools = read.tools[:was.tools]
	read.verbs = read.verbs[:was.verbs]
	read.given = read.given[:was.given]
	read.asked = was.asked
}

// word reads args[place] and reports how many words it consumed.
func (read *reading) word(args []string, place int) (int, how, error) {
	word := args[place]
	next, hasNext := wordAt(args, place+oneWord)
	if word == "--" {
		return noWords, theParsers, nil
	}
	if strings.HasPrefix(word, "--") {
		return read.long(word, next, hasNext)
	}
	if word == "-" {
		read.aside = append(read.aside, word)
		return oneWord, aFlag, nil
	}
	letters, short := strings.CutPrefix(word, "-")
	if !short {
		return noWords, theVerbsPlace, nil
	}
	base, _, _ := strings.Cut(letters, "=")
	if read.tool.plan.legacy[base] {
		return read.long(word, next, hasNext)
	}
	return read.short(letters, next, hasNext)
}

// wordAt is the word at place in words, if there is one.
func wordAt(words []string, place int) (string, bool) {
	if place < len(words) {
		return words[place], true
	}
	return "", false
}

// long reads a long flag, --name or --name=value.
func (read *reading) long(word, next string, hasNext bool) (int, how,
	error) {
	name, _, hasValue := strings.Cut(word, "=")
	flag := read.tool.meaning(name)
	if flag.long != "" {
		word = flag.long + strings.TrimPrefix(word, name)
	}
	switch {
	case flag.err != nil:
		return refusal(flag.err)
	case flag.whose == nobodys:
		return refusal(fmt.Errorf("unknown flag: %s", name))
	case flag.whose == parsers || flag.whose == asksVerb && hasValue:
		return noWords, theParsers, nil
	case flag.whose == asksVerb:
		return oneWord, aFlag, read.ask(flag.verb)
	case !flag.takes || hasValue:
		read.keep(flag, name, word)
		return oneWord, aFlag, nil
	case flag.optional && !read.optionalNext(next, hasNext):
		read.keep(flag, name, word+"=")
		return oneWord, aFlag, nil
	case hasNext:
		read.keep(flag, name, word+"="+next)
		return twoWords, aFlag, nil
	case flag.whose == toolsOwn:
		return noWords, theParsers, nil
	}
	read.keep(flag, name, word)
	return oneWord, aFlag, nil
}

// short reads short flags given without their dash. Switches may run
// together, as in pflag. The first flag that takes a value takes the rest
// of the word, after an = if there is one. With nothing left of the word,
// it takes the next word.
func (read *reading) short(letters, next string, hasNext bool) (int, how,
	error) {
	was := read.marked()
	for at, letter := range letters {
		name := "-" + string(letter)
		_, size := utf8.DecodeRuneInString(letters[at:])
		rest := letters[at+size:]
		flag := read.tool.meaning(name)
		switch {
		case flag.err != nil:
			return refusal(flag.err)
		case flag.whose == nobodys:
			return refusal(unknown(letter, letters[at:]))
		case flag.whose == parsers || flag.whose == asksVerb &&
			strings.HasPrefix(rest, "="):
			read.undo(was)
			return noWords, theParsers, nil
		case flag.whose == asksVerb:
			if err := read.ask(flag.verb); err != nil {
				return refusal(err)
			}
		case !flag.takes && strings.HasPrefix(rest, "="):
			read.keep(flag, name, flag.long+rest)
			return oneWord, aFlag, nil
		case !flag.takes:
			read.keep(flag, name, flag.long)
		case flag.optional && rest == "" && !read.optionalNext(next, hasNext):
			read.keep(flag, name, flag.long+"=")
			return oneWord, aFlag, nil
		case rest != "":
			read.keep(flag, name, flag.long+"="+
				strings.TrimPrefix(rest, "="))
			return oneWord, aFlag, nil
		case hasNext:
			read.keep(flag, name, flag.long+"="+next)
			return twoWords, aFlag, nil
		case flag.whose == toolsOwn:
			read.undo(was)
			return noWords, theParsers, nil
		default:
			read.keep(flag, name, flag.long)
		}
	}
	return oneWord, aFlag, nil
}

// refusal consumes the invalid word and returns its diagnostic.
func refusal(err error) (int, how, error) { return oneWord, aFlag, err }

// unknown is the refusal of a short flag nothing declares. It says the
// rest of the cluster from that letter, as the parser does.
func unknown(letter rune, from string) error {
	return fmt.Errorf("unknown shorthand flag: %q in -%s", letter, from)
}

// ask notes a verb asked for by its flag. Each call asks for one verb.
func (read *reading) ask(name string) error {
	if read.asked != "" {
		return errors.New("one verb at a time")
	}
	read.asked = name
	return nil
}

// keep notes a flag read, in the spelling the parser is given. typed is
// the flag as the call gave it, for a refusal to name.
func (read *reading) keep(flag meaning, typed, spelled string) {
	if flag.whose == toolsOwn {
		read.tools = append(read.tools, spelled)
		return
	}
	read.verbs = append(read.verbs, spelled)
	read.given = append(read.given, givenFlag{typed, flag.owners})
}

// named validates options against their selected verb and assembles the parser's
// arguments. The parser diagnoses unknown command names and handles help.
func (read *reading) named(name string, rest []string) ([]string, error) {
	declared := read.tool.isVerb(name)
	switch {
	case !declared && some(read.given):
		return nil, fmt.Errorf("%s is a flag of a verb, and %s is no "+
			"verb: a verb's flags come after it",
			read.given[first].typed, name)
	case !declared:
		return slices.Concat([]string{name}, read.tools, read.aside, rest), nil
	}
	for _, each := range read.given {
		if !slices.Contains(each.owners, name) {
			return nil, fmt.Errorf("%s is %s, not %s's", each.typed,
				ownedBy(each.owners), name)
		}
	}
	if read.tool.plan.hasCompatibility {
		positions := read.tool.arguments[name]
		rest = canonicalOptions(rest, read.tool.optionTable(name), len(positions) > none && positions[len(positions)-one].text)
	}
	return slices.Concat([]string{name}, read.tools, read.verbs, read.aside, rest), nil
}

// ownedBy is the verbs that declare a flag, as a flag's refusal says it.
func ownedBy(owners []string) string {
	return strings.Join(owners, "'s and ") + "'s"
}

// leftOver passes the remaining words to the parser. Verb-specific options
// require a verb, even if they appear before help or the delimiter.
func (read *reading) leftOver(rest []string) ([]string, error) {
	switch {
	case some(read.given) && some(rest):
		return nil, fmt.Errorf("%s is a flag of a verb, and %s comes "+
			"before any verb: a verb's flags come after it",
			read.given[first].typed, rest[first])
	case some(read.given):
		return nil, fmt.Errorf("%s is a flag of a verb, and no verb "+
			"comes after it", read.given[first].typed)
	}
	return slices.Concat(read.tools, read.aside, rest), nil
}

// optionalNext accepts a separate option value only if the next word cannot select a flag or verb.
func (read *reading) optionalNext(next string, exists bool) bool {
	return exists && !strings.HasPrefix(next, "-") && !read.tool.isVerb(next) && read.tool.aliases[next] == ""
}

// bareName resolves a declared bare alias before command lookup.
func (tool *Tool) bareName(word string) string {
	if target, ok := tool.aliases[word]; ok {
		return target
	}
	return word
}
