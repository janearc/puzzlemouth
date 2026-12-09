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
	Key     string `yaml:"key"`
	Where   string `yaml:"where"`
	Page    int    `yaml:"page"`
	Text    string `yaml:"text"`
	Excerpt string `yaml:"excerpt,omitempty"`
}

// Number holds a named value, its optional unit, its meaning and its provenance.
type Number struct {
	Name  string  `yaml:"name"`
	Value float64 `yaml:"value"`
	Unit  string  `yaml:"unit"`
	Says  string  `yaml:"says"`
	Kind  Kind    `yaml:"kind"`
	From  *Source `yaml:"source"`
	By    string  `yaml:"by"`
}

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
		each := Number{Name: wire.Name, Unit: wire.Unit, Says: wire.Says, Kind: wire.Kind, By: wire.By}
		if from := wire.From; from != nil {
			each.From = &Source{Key: from.Key, Where: from.Where, Text: from.Text, Excerpt: from.Excerpt, Page: from.Page}
		}
		if wire.Value != nil {
			each.Value = *wire.Value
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
	case number.Name == "":
		return fmt.Errorf("entry %d: %w", place+firstEntry, err)
	case seen[number.Name]:
		return fmt.Errorf("%s is written twice", number.Name)
	}
	seen[number.Name] = true
	if !valued && number.Says != "" {
		unvalued := fmt.Errorf("%s: a number needs a value and says "+
			"what it is", number.Name)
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
	case number.Name == "":
		return errors.New("a number has no name")
	case readAsNumber(number.Name):
		return fmt.Errorf("%s: this name reads as a number, in some "+
			"base, and Get(%q) would be hard to read; call the "+
			"number something else", number.Name, number.Name)
	case number.Says == "":
		return fmt.Errorf("%s: a number needs a value and says what "+
			"it is", number.Name)
	}
	switch number.Kind {
	case Measured:
		return number.measuredRefusal()
	case Picked:
		return number.pickedRefusal()
	}
	return fmt.Errorf("%s: kind is measured or picked, not %q",
		number.Name, number.Kind)
}

// measuredRefusal is why a measured number is not one: it needs its whole
// source and no picker.
func (number Number) measuredRefusal() error {
	from := number.From
	if from == nil || from.Key == "" || from.Where == "" ||
		from.Text == "" || number.By != "" {
		return fmt.Errorf("%s: a measured number names its "+
			"source's key, where in it, and the text there, and "+
			"no one picked it", number.Name)
	}
	return nil
}

// pickedRefusal is why a picked number is not one: it needs who picked it
// and no source.
func (number Number) pickedRefusal() error {
	if number.By == "" || number.From != nil {
		return fmt.Errorf("%s: a picked number says who picked it and "+
			"when, and names no source", number.Name)
	}
	return nil
}

// Get returns a pointer to the named entry in the list, or nil and an error naming the missing entry.
func (read Numbers) Get(name string) (*Number, error) {
	for place := range read {
		if read[place].Name == name {
			return &read[place], nil
		}
	}
	return nil, fmt.Errorf("there is no number called %s", name)
}
