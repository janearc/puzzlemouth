// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"slices"
	"strings"
	"testing"

	"pgregory.net/rapid"
)

const (
	// fewestItems is the fewest items a list the property gives has.
	// It's defined.
	fewestItems = 1
	// mostItems is the most. It's defined.
	mostItems = 4
	// firstPlace is the first place in a list. It's defined.
	firstPlace = 0
)

// itemChars are what an item is made of. It has no comma, and some of
// its items begin with a hyphen.
const itemChars = "ab-_. 1"

// genItems draws the items of a list. None is empty.
func genItems(t *rapid.T) []string {
	chars := rapid.SampledFrom([]rune(itemChars))
	item := rapid.StringOfN(chars, fewestItems, mostItems, mostItems)
	return rapid.SliceOfN(item, fewestItems, mostItems).Draw(t, "items")
}

// The verb gets a list's items back as they were, in order. The value is
// the items joined by commas, and the flag may be spelled either way.
//
//	tests: List, Call.List
//	behaviour: a list returns its comma-separated items in order
//	ft:id=pzm.list.a_list_gives_back_its_items
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAListGivesBackItsItems(t *testing.T) {
	rapid.Check(t, checkItemsBack)
}

// checkItemsBack is one draw of that property.
func checkItemsBack(t *rapid.T) {
	items := genItems(t)
	joined := strings.Join(items, ",")
	spellings := [][]string{{"--tags=" + joined}, {"--tags", joined}}
	spelled := rapid.SampledFrom(spellings).Draw(t, "spelling")
	tool, seen := importer()
	code, _, errs := run(tool, append([]string{"import-agent"}, spelled...)...)
	if code != ranCode || !slices.Equal(seen.tags, items) {
		t.Fatalf("%q: code %d, errs %q, tags %q", spelled, code, errs,
			seen.tags)
	}
}

// Anti-test: an empty item refuses the call wherever it is in the list.
// The refusal says so and no verb runs.
//
//	tests: List, Tool.Run
//	behaviour: an empty item anywhere in a list refuses the call
//	anti-test of: TestAListGivesBackItsItems
//	ft:id=pzm.list.a_list_with_an_empty_item_is_refused
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAListWithAnEmptyItemIsRefused(t *testing.T) {
	rapid.Check(t, checkEmptyItem)
}

// checkEmptyItem is one draw of that property.
func checkEmptyItem(t *rapid.T) {
	items := genItems(t)
	at := rapid.IntRange(firstPlace, len(items)).Draw(t, "at")
	holed := slices.Insert(slices.Clone(items), at, "")
	tool, seen := importer()
	code, _, errs := run(tool, "import-agent", "--tags="+
		strings.Join(holed, ","))
	if code != refusedCode || !strings.Contains(errs, "has an empty item") ||
		seen.args != nil {
		t.Fatalf("%q: code %d, errs %q, heard %+v", holed, code, errs, seen)
	}
}

// Anti-test: a list given twice is refused, as any flag is. No verb
// runs.
//
//	tests: List, Tool.Run
//	behaviour: a repeated list flag is refused and no verb runs
//	ft:id=pzm.list.a_list_given_twice_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAListGivenTwiceIsRefused(t *testing.T) {
	tool, seen := importer()
	code, _, errs := run(tool, "import-agent", "--tags", "a", "--tags", "b")
	if code != refusedCode || !strings.Contains(errs, "given twice") ||
		seen.args != nil {
		t.Errorf("code %d, errs %q, heard %+v", code, errs, seen)
	}
}
