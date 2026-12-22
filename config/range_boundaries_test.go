// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/config"
)

// TestRangeUsesDecimal31BitBounds
//
//	tests: config.NewSchema, Schema.Read
//	behaviour: word counts up to 2147483647 are declared, and larger, malformed or inverted ones refused
//	ft:id=config.range_boundaries.range_uses_decimal31_bit_bounds
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestRangeUsesDecimal31BitBounds(t *testing.T) {
	type ranges struct {
		Ten       []quiet `config:"ten,10-10" help:"exactly ten words"`
		ThirtyOne []quiet `config:"thirty-one,31" help:"exactly thirty-one words"`
		Limit     []quiet `config:"limit,2147483647" help:"the largest supported count"`
		Open      []quiet `config:"open,2147483647+" help:"at least the largest supported count"`
	}
	type overflow struct {
		Words []quiet `config:"words,2147483648" help:"too large"`
	}
	type malformed struct {
		Words []quiet `config:"words,0-bad" help:"malformed upper bound"`
	}
	type inverted struct {
		Words []quiet `config:"words,3-2" help:"inverted bounds"`
	}

	const tenWords = 10       // Defined by the ten declaration.
	const thirtyOneWords = 31 // Defined by the thirty-one declaration.
	input := lines("ten"+strings.Repeat(" word", tenWords), "thirty-one"+strings.Repeat(" word", thirtyOneWords))
	_, err := readInto(t, ranges{}, input)
	if err != nil {
		t.Fatal(err)
	}
	_, err = readInto(t, ranges{}, lines("limit short"))
	if err == nil || !strings.Contains(err.Error(), "2147483647") {
		t.Fatalf("limit: %v", err)
	}
	_, err = readInto(t, ranges{}, lines("open short"))
	if err == nil || !strings.Contains(err.Error(), "at least 2147483647 words") {
		t.Fatalf("open upper bound: %v", err)
	}
	refusedByField[overflow](t, "Words")
	_, err = config.NewSchema[malformed]()
	if err == nil || !strings.Contains(err.Error(), `"0-bad" is not a range of words`) {
		t.Fatalf("malformed upper bound: %v", err)
	}
	refusedByField[inverted](t, "Words")
}
