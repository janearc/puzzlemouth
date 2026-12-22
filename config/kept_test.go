// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/config"
)

// errNotAColour is a LineSetter's own refusal, which its caller tests
// for by identity.
var errNotAColour = errors.New("not a colour")

// colour reads its own line and refuses any word but red, with
// errNotAColour.
type colour struct{ name string }

func (each *colour) SetLine(line config.Line) error {
	if line.Words()[onlyWord] != "red" {
		return errNotAColour
	}
	each.name = line.Words()[onlyWord]
	return nil
}

// colours is a file of one colour line and a block of them.
type colours struct {
	Paint  colour   `config:"paint,1" help:"the colour of the walls"`
	Trims  []colour `config:"trim,1" help:"a colour for a trim"`
	Number int      `config:"number,1" help:"how many coats"`
}

// Regression, 2026-11-07: a LineSetter's refusal is kept. Read named it
// at its line and wrote out its text, so a caller could not find its own
// error with errors.Is. The line and the key are said as before.
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: errors.Is finds a LineSetter's own error, said with its line and key
//	ft:id=config.kept.a_line_setters_refusal_is_kept
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-07
func TestALineSettersRefusalIsKept(test *testing.T) {
	schema := buildSchema[colours](test)
	var into colours
	err := schema.Read("walls", []byte("paint blue\ntrim green\n"),
		&into)
	if !errors.Is(err, errNotAColour) {
		test.Fatalf("not kept: %v", err)
	}
	said := err.Error()
	for _, want := range []string{"walls:1: paint: not a colour",
		"walls:2: trim: not a colour"} {
		if !strings.Contains(said, want) {
			test.Errorf("%q does not say %q", said, want)
		}
	}
}

// a declaration refused by an error keeps it too: a words range that is
// not one is said at its field, and is the error parseRange gave.
//
//	tests: config.NewSchema
//	behaviour: a bad word range is refused at its field and wraps the range parser's error
//	ft:id=config.kept.a_declaration_refusal_is_kept
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-07
func TestADeclarationRefusalIsKept(test *testing.T) {
	type badRange struct {
		Paint []string `config:"paint,two" help:"the colour of the walls"`
	}
	_, err := config.NewSchema[badRange]()
	var joined interface{ Unwrap() []error }
	const soleRefusal = 1 // Defined by the one invalid field.
	if !errors.As(err, &joined) || len(joined.Unwrap()) != soleRefusal {
		test.Fatalf("declaration: %v", err)
	}
	const invalidPaintField = 0 // Defined by the order of fields in badRange.
	refusal := joined.Unwrap()[invalidPaintField]
	inner := errors.Unwrap(refusal)
	want := `"two" is not a range of words: N, N-M or N+`
	if inner == nil || inner.Error() != want ||
		refusal.Error() != "field Paint: "+want {
		test.Errorf("refusal %q wraps %v", refusal, inner)
	}
}
