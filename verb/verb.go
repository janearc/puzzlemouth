// Package verb declares command names, flags, help, examples, and execution facts.
// Check verifies that each declared example has output for go test to check.
package verb

import (
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/janearc/puzzlemouth/config"
	"github.com/janearc/puzzlemouth/internal/naming"
	"github.com/janearc/puzzlemouth/internal/policy"
)

// Name is a verb's name, lowercase words joined by hyphens: foo-bar. Its
// long flag is the name: --foo-bar.
type Name string

// Short is a verb's one-letter flag, or NoShort.
type Short rune

// NoShort is a verb without a short flag.
// It's defined: no letter.
const NoShort Short = 0

// Help is the one line --help shows for a verb.
type Help string

// Page is the verb's page in visualdocs. It is markdown drawn by glamour.
type Page string

// Example is the name of the example function that shows a verb at work
// in the command's tests, such as Example_fooBar. go vet refuses an
// example named for an identifier that is not there, so a verb's example
// takes the Example_ form.
type Example string

// Verb is one thing a command does, with all of the above and its facts.
type Verb struct {
	name    Name
	short   Short
	help    Help
	page    Page
	example Example
	facts   Facts
}

// Width is the most characters a line of help may have.
type Width int

// DefaultHelpWidth is the default character limit for a help line.
const DefaultHelpWidth Width = policy.VerbDefaultHelpWidth

// Unlimited is a width that holds no help to any length.
const Unlimited Width = math.MaxInt

// SetLine reads a width from the line of a config: one word, a positive
// whole number. A word that is not one is refused, and the width is left
// as it was. It is what config reads a help-width line with.
func (width *Width) SetLine(line config.Line) error {
	word := line.Words()[firstWord]
	got, err := strconv.Atoi(word)
	if err != nil || got <= none {
		return fmt.Errorf("%q is not a positive whole number", word)
	}
	*width = Width(got)
	return nil
}

// TooLong is why help is over width characters, or nothing when it is
// not. Characters are counted, not bytes.
func TooLong(help Help, width Width) error {
	if utf8.RuneCountInString(string(help)) <= int(width) {
		return nil
	}
	return fmt.Errorf("help: it is over %d characters", width)
}

// New validates a verb and returns all declaration errors together.
func New(name Name, short Short, help Help, page Page,
	example Example, facts Facts) (*Verb, error) {
	return NewWithin(DefaultHelpWidth, name, short, help, page, example,
		facts)
}

// NewWithin is New with help held to width rather than the default.
func NewWithin(width Width, name Name, short Short, help Help, page Page,
	example Example, facts Facts) (*Verb, error) {
	refused := partsRefused(width, name, short, help)
	if strings.TrimSpace(string(page)) == "" {
		refused = append(refused, errors.New("page: it is empty"))
	}
	if !strings.HasPrefix(string(example), "Example") || len(example) == len("Example") {
		refused = append(refused, fmt.Errorf("example: %q does not name an example function", example))
	}
	for _, why := range facts.refusals() {
		refused = append(refused, errors.New("facts: "+why))
	}
	if len(refused) > none {
		return nil, fmt.Errorf("verb %s: %w", name,
			errors.Join(refused...))
	}
	return &Verb{name, short, help, page, example, facts}, nil
}

// partsRefused is what is wrong with the name, short flag and help that
// a verb and a flag share. They come in that order.
func partsRefused(width Width, name Name, short Short, help Help) []error {
	var refused []error
	if !naming.Valid(string(name)) {
		refused = append(refused, fmt.Errorf("name: %q is not lowercase words joined by hyphens", name))
	}
	if short != NoShort && !strings.ContainsRune(letters, rune(short)) {
		refused = append(refused, fmt.Errorf("short: %q is not a letter or a digit", rune(short)))
	}
	if !oneLine(string(help)) {
		refused = append(refused, errors.New("help: it is empty or more than one line"))
	}
	if err := TooLong(help, width); err != nil {
		refused = append(refused, err)
	}
	return refused
}

// letters are what a short flag may be: a shell passes each as it is.
const letters = "abcdefghijklmnopqrstuvwxyz" +
	"ABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789"

// oneLine is whether text is one line with something on it.
func oneLine(text string) bool {
	return strings.TrimSpace(text) != "" &&
		!strings.ContainsAny(text, "\r\n")
}

// Name is the verb's name.
func (made Verb) Name() string { return string(made.name) }

// Long is the verb's long flag, its name after two hyphens.
func (made Verb) Long() string { return "--" + string(made.name) }

// Short returns the short flag with its leading hyphen, or the empty string.
func (made Verb) Short() string {
	if made.short == NoShort {
		return ""
	}
	return "-" + string(rune(made.short))
}

// Help is the verb's line for --help.
func (made Verb) Help() string { return string(made.help) }

// Page is the verb's page in visualdocs.
func (made Verb) Page() string { return string(made.page) }

// Example is the name of the verb's example function.
func (made Verb) Example() string { return string(made.example) }

// Facts are what the verb does to the machine it runs on.
func (made Verb) Facts() Facts { return made.facts }
