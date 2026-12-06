// Package numbers reads named project values from YAML. Each entry has a value,
// an explanation and its provenance. A measured value identifies a source in
// sources.yaml, its location and the quoted text. A picked value records who
// chose it and when.
package numbers

import (
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/janearc/puzzlemouth/yamlfile"
)

// Kind is where a number came from: measured, or picked.
type Kind string

const (
	// Measured is a number read from a published source.
	Measured Kind = "measured"
	// Picked is a number someone chose, and said why.
	Picked Kind = "picked"
)

// Source identifies the location and quotation supporting a measured value.
type Source struct {
	key     string
	where   string
	page    int
	text    string
	excerpt string
}

// Key is the source's key in the project's sources.yaml.
func (source Source) Key() string { return source.key }

// Where returns the source's location as page, table, row and column.
func (source Source) Where() string { return source.where }

// Page is the page of a paged source the text is on, counted as the
// file counts them; none for a source that is not paged.
func (source Source) Page() int { return source.page }

// Text is what the source reads there, as a check would find it.
func (source Source) Text() string { return source.text }

// Excerpt optionally scopes numeric text to a surrounding quotation.
// This distinguishes a short value from unrelated page numbers.
func (source Source) Excerpt() string { return source.excerpt }

// Number holds a named value, its optional unit, its meaning and its provenance.
type Number struct {
	name  string
	value float64
	unit  string
	says  string
	kind  Kind
	from  *Source
	by    string
}

// Name is what the code asks for the number by.
func (number Number) Name() string { return number.name }

// Value is the number.
func (number Number) Value() float64 { return number.value }

// Unit is the number's unit, as written; none for a pure number.
func (number Number) Unit() string { return number.unit }

// Says is what the number is.
func (number Number) Says() string { return number.says }

// Kind is where the number came from.
func (number Number) Kind() Kind { return number.kind }

// From returns the source of a measured number. A picked number has none.
func (number Number) From() *Source { return number.from }

// By is who picked a number and when. A measured number has none.
func (number Number) By() string { return number.by }

// Numbers is a numbers file read: every number, in the order written.
type Numbers []Number

const (
	// fromPrefix asks ParseInt to take the base from the prefix, as 0x10
	// and 010 are written. It's defined by strconv.ParseInt: base 0.
	fromPrefix = 0
	firstEntry = 1 // Defined by the one-based entry numbering in diagnostics.
	// bits is the size a number is read at. It's defined: a float64 is
	// 64 bits.
	bits = 64
)

// Read returns the entries in file order. It rejects malformed YAML, unknown
// or duplicate keys, wrong types and entries missing required information.
// Entry names must be unique. Numeric spellings such as 010 and 0x10 are
// refused. Words such as yes and true retain their spelling.
//
// A YAML decoding error stops the read. Otherwise Read reports all invalid
// entries together under the file name and returns nil on error.
func Read(file string, raw []byte) (Numbers, error) {
	var document struct {
		Numbers []struct {
			Name  string
			Value *float64
			Unit  string
			Says  string
			Kind  Kind
			From  *struct {
				Key, Where, Text, Excerpt string
				Page                      int
			} `yaml:"source"`
			By string
		} `yaml:"numbers"`
	}
	if err := yamlfile.Read(file, raw, &document); err != nil {
		return nil, err
	}
	var written Numbers
	var refused []error
	seen := map[string]bool{}
	for place, wire := range document.Numbers {
		each := Number{name: wire.Name, unit: wire.Unit, says: wire.Says, kind: wire.Kind, by: wire.By}
		if from := wire.From; from != nil {
			each.from = &Source{key: from.Key, where: from.Where, text: from.Text, excerpt: from.Excerpt, page: from.Page}
		}
		if wire.Value != nil {
			each.value = *wire.Value
		}
		refused = append(refused, each.judged(place, wire.Value != nil, seen))
		written = append(written, each)
	}
	if err := errors.Join(refused...); err != nil {
		return nil, &refusals{file: file, joined: err}
	}
	return written, nil
}

// refusals reports the file name once and indents each underlying entry error.
type refusals struct {
	file   string
	joined error // errors.Join of each entry's refusal
}

// Error is the file, then each refusal indented under it.
func (all *refusals) Error() string {
	indented := strings.ReplaceAll(all.joined.Error(), "\n", "\n  ")
	return all.file + ":\n  " + indented
}

// Unwrap returns the joined refusals.
func (all *refusals) Unwrap() error { return all.joined }

// judged checks a decoded entry, records its name and reports missing values or duplicates.
func (number Number) judged(place int, valued bool,
	seen map[string]bool) error {
	err := number.refusal()
	switch {
	case number.name == "":
		return fmt.Errorf("entry %d: %w", place+firstEntry, err)
	case seen[number.name]:
		return fmt.Errorf("%s is written twice", number.name)
	}
	seen[number.name] = true
	if !valued && number.says != "" {
		unvalued := fmt.Errorf("%s: a number needs a value and says "+
			"what it is", number.name)
		return errors.Join(unvalued, err)
	}
	return err
}

// readAsNumber is whether a name parses as a number in any base, as 7,
// 010, 0x10, 1e3 and .5 do. Words such as inf and nan have no digit and
// are names.
func readAsNumber(name string) bool {
	_, intErr := strconv.ParseInt(name, fromPrefix, bits)
	_, floatErr := strconv.ParseFloat(name, bits)
	return strings.ContainsAny(name, "0123456789") &&
		(intErr == nil || floatErr == nil)
}

// refusal checks the entry name, explanation and provenance for its declared kind.
func (number Number) refusal() error {
	switch {
	case number.name == "":
		return errors.New("a number has no name")
	case readAsNumber(number.name):
		return fmt.Errorf("%s: this name reads as a number, in some "+
			"base, and Get(%q) would be hard to read; call the "+
			"number something else", number.name, number.name)
	case number.says == "":
		return fmt.Errorf("%s: a number needs a value and says what "+
			"it is", number.name)
	}
	switch number.kind {
	case Measured:
		return number.measuredRefusal()
	case Picked:
		return number.pickedRefusal()
	}
	return fmt.Errorf("%s: kind is measured or picked, not %q",
		number.name, number.kind)
}

// measuredRefusal is why a measured number is not one: it needs its whole
// source and no picker.
func (number Number) measuredRefusal() error {
	from := number.from
	if from == nil || from.key == "" || from.where == "" ||
		from.text == "" || number.by != "" {
		return fmt.Errorf("%s: a measured number names its "+
			"source's key, where in it, and the text there, and "+
			"no one picked it", number.name)
	}
	return nil
}

// pickedRefusal is why a picked number is not one: it needs who picked it
// and no source.
func (number Number) pickedRefusal() error {
	if number.by == "" || number.from != nil {
		return fmt.Errorf("%s: a picked number says who picked it and "+
			"when, and names no source", number.name)
	}
	return nil
}

// Get returns a pointer to the named entry in the list, or nil and an error naming the missing entry.
func (read Numbers) Get(name string) (*Number, error) {
	for place := range read {
		if read[place].name == name {
			return &read[place], nil
		}
	}
	return nil, fmt.Errorf("there is no number called %s", name)
}
