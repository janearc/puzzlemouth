// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package verb_test

import (
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/verb"
)

// Every part of a verb wrong gives every refusal at once. They come in
// the order of the parts, and flags share the first three.
//
//	tests: verb.New
//	behaviour: every refused part of a verb is reported at once in the order of the parts
//	ft:id=verb.refusals.a_verb_wrong_in_every_part_says_so_in_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAVerbWrongInEveryPartSaysSoInOrder(t *testing.T) {
	_, err := verb.New("Foo Bar", '!', "", " ", "foo", verb.Facts{})
	if err == nil {
		t.Fatal("a verb wrong in every part was made")
	}
	want := strings.Join([]string{
		`verb Foo Bar: name: "Foo Bar" is not lowercase words joined by hyphens`,
		`short: '!' is not a letter or a digit`,
		`help: it is empty or more than one line`,
		`page: it is empty`,
		`example: "foo" does not name an example function`,
	}, "\n")
	if !strings.HasPrefix(err.Error(), want) {
		t.Errorf("got:\n%s\nwant it to start:\n%s", err, want)
	}
}

// Every part of a flag wrong gives the same refusals for the three parts
// it has, in the same order and words.
//
//	tests: verb.NewFlag
//	behaviour: every refused part of a flag is reported at once in the verb's order and words
//	ft:id=verb.refusals.a_flag_wrong_in_every_part_says_so_in_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAFlagWrongInEveryPartSaysSoInOrder(t *testing.T) {
	_, err := verb.NewFlag(verb.DefaultHelpWidth, "Foo Bar", '!', "")
	if err == nil {
		t.Fatal("a flag wrong in every part was made")
	}
	want := strings.Join([]string{
		`flag --Foo Bar: name: "Foo Bar" is not lowercase words joined by hyphens`,
		`short: '!' is not a letter or a digit`,
		`help: it is empty or more than one line`,
	}, "\n")
	if err.Error() != want {
		t.Errorf("got:\n%s\nwant:\n%s", err, want)
	}
}

const (
	// widest is how many characters help may have. It's defined by
	// verb.New: 70.
	widest = 70
	// tooWide is one more. It's defined.
	tooWide = widest + 1
)

// Both refuse help over the width in the same words. They count
// characters and not bytes, so the widest help is held.
//
//	tests: verb.NewFlag, verb.New
//	behaviour: verbs and flags refuse help over seventy characters with the same words
//	ft:id=verb.refusals.help_over_the_width_is_refused_by_both
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-24
func TestHelpOverTheWidthIsRefusedByBoth(t *testing.T) {
	over := strings.Repeat("é", tooWide)
	_, flagErr := verb.NewFlag(verb.DefaultHelpWidth, "foo", verb.NoShort, verb.Help(over))
	_, verbErr := verb.New("foo", verb.NoShort, verb.Help(over), "# p",
		"ExampleFoo", readsOnly)
	for who, err := range map[string]error{"flag": flagErr, "verb": verbErr} {
		if err == nil || !strings.Contains(err.Error(),
			"help: it is over 70 characters") {
			t.Errorf("%s: %v", who, err)
		}
	}
	exact := strings.Repeat("é", widest)
	if _, err := verb.NewFlag(verb.DefaultHelpWidth, "foo", verb.NoShort, verb.Help(exact)); err != nil {
		t.Errorf("the widest help was refused: %v", err)
	}
}
