package config

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/janearc/puzzlemouth/internal/defaults"
)

// divider is what comes between a key's words and its tail.
const divider = " :: "

// noKey is why a line is refused when no key comes before its divider.
const noKey = `there is no key before the "::"`

// reading tracks the destination, current block and diagnostics for one file.
type reading struct {
	name    string
	value   reflect.Value
	keys    []key
	seen    map[string]bool
	cleared map[int]bool
	refused []error
	open    *opened
}

// opened holds the element and keys of the block currently being read.
type opened struct {
	name    string
	element reflect.Value
	keys    []key
	seen    map[string]bool
	cleared map[int]bool
}

// Read applies raw configuration to into and reports invalid lines together.
// Diagnostics identify the file, line and key. On error, into keeps its original values.
//
// Omitted keys retain their defaults. A supplied slice key replaces its default
// with entries in file order. A block accepts tabs, spaces or both for indentation.
// Unknown keys, invalid counts, repeated scalar keys, type mismatches, misplaced
// tails, orphaned indentation and LineSetter errors all cause the read to fail.
func (schema Schema[File]) Read(name string, raw []byte, into *File) error {
	if into == nil {
		return fmt.Errorf("%s: there is nowhere to read the file into",
			name)
	}
	work := *into
	file := &reading{name: name, value: reflect.ValueOf(&work).Elem(),
		keys: schema.keys, seen: map[string]bool{},
		cleared: map[int]bool{}}
	for at, text := range strings.Split(string(raw), "\n") {
		file.line(at+one, strings.TrimRight(text, "\r"))
	}
	if err := errors.Join(file.refused...); err != nil {
		return err
	}
	*into = work
	return nil
}

// line skips comments and blanks, then dispatches keys according to their indentation.
func (file *reading) line(at int, text string) {
	trimmed := strings.TrimLeft(text, " \t")
	if strings.TrimSpace(trimmed) == "" || strings.HasPrefix(trimmed, "#") {
		return
	}
	switch {
	case trimmed == text:
		file.open = nil
		file.top(at, trimmed)
	case file.open == nil:
		file.refuse(at, firstWord(trimmed), "it is indented, but "+
			"under no block")
	default:
		file.inside(at, trimmed)
	}
}

// firstWord is the first word of a line, for naming in a refusal.
func firstWord(text string) string {
	return strings.Fields(text)[first]
}

// refuse records why a line cannot be read, by line and key.
func (file *reading) refuse(at int, name, why string) {
	file.refuseWith(at, name, errors.New(why))
}

// refuseWith adds file, line and key context while preserving the original error.
func (file *reading) refuseWith(at int, name string, err error) {
	named := ": "
	if name != "" {
		named = ": " + name + ": "
	}
	file.refused = append(file.refused,
		fmt.Errorf("%s:%d%s%w", file.name, at, named, err))
}

// top reads a line at the left margin: a key of the file.
func (file *reading) top(at int, text string) {
	each, line, ok := file.parse(at, text, file.keys, "")
	if !ok {
		return
	}
	if each.shape == single && file.seen[each.name] {
		file.refuse(at, each.name, twice)
		return
	}
	file.seen[each.name] = true
	field := file.value.Field(each.field)
	if each.shape != block {
		file.set(at, each, field, file.cleared, line)
		return
	}
	file.begin(at, each, field, line)
}

// twice explains why a scalar key cannot be repeated.
const twice = "this key is on one line at most, and it is set again"

// begin starts a block from the opening line.
func (file *reading) begin(at int, each key, field reflect.Value,
	line parsedLine) {
	if !file.cleared[each.field] {
		field.SetZero()
		file.cleared[each.field] = true
	}
	fresh := reflect.New(field.Type().Elem()).Elem()
	field.Set(reflect.Append(field, fresh))
	element := field.Index(field.Len() - one)
	file.open = &opened{name: each.name, element: element,
		keys: each.element.keys, seen: map[string]bool{},
		cleared: map[int]bool{}}
	opening := each.element.opening
	words := element.Field(opening.field)
	if err := fill(words, opening.kind, line); err != nil {
		file.refuseWith(at, each.name, err)
	}
}

// inside reads a line indented under the open block.
func (file *reading) inside(at int, text string) {
	block := file.open
	each, line, ok := file.parse(at, text, block.keys, block.name)
	if !ok {
		return
	}
	if each.shape == single && block.seen[each.name] {
		file.refuse(at, each.name, twice)
		return
	}
	block.seen[each.name] = true
	field := block.element.Field(each.field)
	file.set(at, each, field, block.cleared, line)
}

// set fills a field. The first line for a slice replaces its defaults.
func (file *reading) set(at int, each key, field reflect.Value,
	cleared map[int]bool, line parsedLine) {
	var err error
	if each.shape == many {
		if !cleared[each.field] {
			field.SetZero()
			cleared[each.field] = true
		}
		elem := reflect.New(field.Type().Elem()).Elem()
		err = fill(elem, each.kind, line)
		field.Set(reflect.Append(field, elem))
	} else {
		err = fill(field, each.kind, line)
	}
	if err != nil {
		file.refuseWith(at, each.name, err)
	}
}

// parsedLine holds the tokens, tail and location used while filling a field.
type parsedLine struct {
	words []string
	tail  string
	at    int
}

// fill reads a line into a value of the kind.
func fill(into reflect.Value, how kind, line parsedLine) error {
	switch how {
	case asSetter:
		fresh, err := defaults.Copy(into.Interface())
		if err != nil {
			return err
		}
		into.Set(reflect.ValueOf(fresh))
		setter := into.Addr().Interface().(LineSetter)
		return setter.SetLine(Line{Words: slices.Clone(line.words), Tail: line.tail, At: line.at})
	case asInt:
		got, err := strconv.Atoi(line.words[first])
		if err != nil {
			return fmt.Errorf("%q is not a whole number",
				line.words[first])
		}
		into.SetInt(int64(got))
	case asWords:
		words := reflect.MakeSlice(into.Type(), len(line.words), len(line.words))
		for i, word := range line.words {
			words.Index(i).SetString(word)
		}
		into.Set(words)
	default:
		into.SetString(strings.Join(line.words, " "))
	}
	return nil
}

// keyNamed is the key among may called name, and whether there is one.
func keyNamed(may []key, name string) (key, bool) {
	for _, each := range may {
		if each.name == name {
			return each, true
		}
	}
	return key{}, false
}

// parse reads a line's first word as a key and checks the line against it.
func (file *reading) parse(at int, text string, may []key,
	inside string) (key, parsedLine, bool) {
	head, tail, tailed := strings.Cut(text, divider)
	tail = strings.TrimSpace(tail)
	words := strings.Fields(head)
	if len(words) == none {
		file.refuse(at, "", noKey)
		return key{}, parsedLine{}, false
	}
	name := words[first]
	words = words[one:]
	if len(words) > none && words[first] == "=" {
		words = words[one:]
	}
	each, known := keyNamed(may, name)
	if !known {
		file.refuse(at, name, unknown(may, inside))
		return key{}, parsedLine{}, false
	}
	words, tailed = emptyTail(each, words, tailed)
	if why := each.takes(len(words), tailed, tail); why != "" {
		file.refuse(at, name, why)
		return key{}, parsedLine{}, false
	}
	line := parsedLine{words: words, at: at}
	if each.tail {
		line.tail = tail
	}
	return each, line, true
}

// emptyTail recognizes a trailing "::" as an empty tail only for keys that accept tails.
func emptyTail(each key, words []string, tailed bool) ([]string, bool) {
	last := len(words) - one
	if tailed || !each.tail || last < none || words[last] != "::" {
		return words, tailed
	}
	return words[:last], true
}

// takes is why a line does not match its key, or nothing when it does.
func (each key) takes(words int, tailed bool, tail string) string {
	switch {
	case words < each.least || words > each.most:
		return fmt.Sprintf("this key takes %s, and this line has %d",
			each.wanted(), words)
	case tailed && !each.tail:
		return fmt.Sprintf("this key takes no tail after %q",
			strings.TrimSpace(divider))
	case each.tail && tail == "":
		return fmt.Sprintf("this key takes a tail after %q",
			strings.TrimSpace(divider))
	}
	return ""
}

// wanted is the word count a key requires.
func (each key) wanted() string {
	switch {
	case strings.HasSuffix(each.words, "+"):
		return "at least " + counted(each.least)
	case each.most == each.least:
		return counted(each.least)
	}
	return fmt.Sprintf("%d to %s", each.least, counted(each.most))
}

// counted is a number of words, said.
func counted(words int) string {
	if words == one {
		return "1 word"
	}
	return fmt.Sprintf("%d words", words)
}

// unknown lists the keys available where an unrecognized key appeared.
func unknown(may []key, inside string) string {
	var names []string
	for _, each := range may {
		names = append(names, each.name)
	}
	list := strings.Join(names, ", ")
	if inside != "" {
		return fmt.Sprintf("this is not a key of %s; its keys are %s",
			inside, list)
	}
	return fmt.Sprintf("this is not a key; the keys are %s", list)
}
