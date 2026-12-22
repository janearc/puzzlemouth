// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package numbers_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
)

// sound is a numbers file that conforms: one measured, one picked.
const sound = `numbers:
  - name: continuous-speed
    value: 6.84
    unit: m s-1 m-1/2
    says: the centreline speed over the root of the height
    kind: measured
    source:
      key: nbsir-79-1910
      where: table 1, pdf page 35, row v/z^1/2, weighted average
      page: 35
      text: "6.84"
  - name: deepest
    value: 2
    says: how many calls may stand inside one another
    kind: picked
    by: ada, 2026-10-18
`

// TestASoundFileIsReadByName
//
//	tests: numbers.Read, Numbers.Get, Number.From
//	behaviour: measured and picked numbers are found by name with their parts, in file order
//	ft:id=numbers.numbers.a_sound_file_is_read_by_name
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-18
func TestASoundFileIsReadByName(test *testing.T) {
	read, err := numbers.Read("sound.yaml", []byte(sound))
	if err != nil {
		test.Fatal(err)
	}
	speed, err := read.Get("continuous-speed")
	if err != nil || speed.From() == nil {
		test.Fatalf("the measured number: %+v, %v", speed, err)
	}
	from := speed.From()
	said := fmt.Sprint(speed.Value(), " ", speed.Unit(), " ",
		speed.Kind(), " ", from.Key(), " ", from.Page(), " ", from.Text())
	if said != "6.84 m s-1 m-1/2 measured nbsir-79-1910 35 6.84" {
		test.Errorf("the measured number: %s", said)
	}
	deepest, err := read.Get("deepest")
	if err != nil || deepest.By() != "ada, 2026-10-18" ||
		deepest.Kind() != numbers.Picked {
		test.Errorf("the picked number: %+v, %v", deepest, err)
	}
	var names []string
	for _, each := range read {
		names = append(names, each.Name())
	}
	if strings.Join(names, " ") != "continuous-speed deepest" {
		test.Errorf("in the order written: %v", names)
	}
}

// A number that is in the list is returned as a pointer to its entry, not
// a copy of it.
//
//	tests: Numbers.Get
//	behaviour: a found number points at its entry in the list, not at a copy
//	ft:id=numbers.numbers.a_found_number_is_the_entry_in_the_list
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAFoundNumberIsTheEntryInTheList(test *testing.T) {
	read, err := numbers.Read("sound.yaml", []byte(sound))
	if err != nil {
		test.Fatal(err)
	}
	for place := range read {
		got, err := read.Get(read[place].Name())
		if err != nil || got != &read[place] {
			test.Errorf("entry %d: %p, want %p, %v", place, got,
				&read[place], err)
		}
	}
}

// Anti-test: a number that is not in the list is nil with an error that
// names the number. The list carries no file, so the file is not named.
//
//	tests: Numbers.Get
//	behaviour: a missing name gives nil and an error naming it, not the file
//	ft:id=numbers.numbers.a_number_not_in_the_list_is_nil_and_named
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestANumberNotInTheListIsNilAndNamed(test *testing.T) {
	read, err := numbers.Read("sound.yaml", []byte(sound))
	if err != nil {
		test.Fatal(err)
	}
	got, err := read.Get("widest")
	if got != nil || err == nil || !strings.Contains(err.Error(), "widest") {
		test.Errorf("a number not there: %+v, %v", got, err)
	}
	if err != nil && strings.Contains(err.Error(), "sound.yaml") {
		test.Errorf("the error names the file: %v", err)
	}
	var none numbers.Numbers
	if got, err := none.Get("widest"); got != nil || err == nil {
		test.Errorf("a number in no list: %+v, %v", got, err)
	}
}

// TestAFileThatDoesNotConformIsRefusedWhole
//
//	tests: numbers.Read
//	behaviour: any one fault refuses the whole file and returns no numbers
//	anti-test of: TestASoundFileIsReadByName
//	ft:id=numbers.numbers.a_file_that_does_not_conform_is_refused_whole
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-18
func TestAFileThatDoesNotConformIsRefusedWhole(test *testing.T) {
	for why, bad := range map[string]string{
		"a key nobody knows": strings.ReplaceAll(sound, "    by:",
			"    colour: red\n    by:"),
		"a measured number with no source": strings.ReplaceAll(sound,
			"    source:\n      key: nbsir-79-1910\n", "    note:\n"+
				"      key: nbsir-79-1910\n"),
		"a picked number with no picker": strings.ReplaceAll(sound,
			"    by: ada, 2026-10-18\n", ""),
		"a kind that is neither": strings.ReplaceAll(sound,
			"kind: picked", "kind: guessed"),
		"a name written twice": strings.ReplaceAll(sound,
			"name: deepest", "name: continuous-speed"),
		"a number with no value": strings.ReplaceAll(sound,
			"    value: 2\n", ""),
	} {
		read, err := numbers.Read("bad.yaml", []byte(bad))
		if err == nil {
			test.Errorf("%s was taken", why)
		}
		if read != nil {
			test.Errorf("%s came back with numbers: %+v", why, read)
		}
	}
}

// Regression, 2026-11-07: a file's refusals are said and kept. The error
// says the file once and each refusal indented under it, and it unwraps
// to every one of them, so a caller can still reach each. They were
// formatted into one string with %s, and nothing could reach them.
//
//	tests: numbers.Read
//	behaviour: each entry's refusal is printed under the file name and can be unwrapped
//	ft:id=numbers.numbers.refusals_are_said_and_kept
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-07
func TestRefusalsAreSaidAndKept(test *testing.T) {
	bad := strings.ReplaceAll(sound, "kind: measured", "kind: guessed")
	bad = strings.ReplaceAll(bad, "    by: ada, 2026-10-18\n", "")
	_, err := numbers.Read("bad.yaml", []byte(bad))
	var joined interface{ Unwrap() []error }
	if err == nil || !errors.As(err, &joined) {
		test.Fatalf("not kept: %v", err)
	}
	each := joined.Unwrap()
	const invalidEntries = 2 // Defined by the two altered records above.
	if len(each) != invalidEntries {
		test.Fatalf("%d refusals kept, want 2: %v", len(each), each)
	}
	said := err.Error()
	var reasons []string
	for _, refusal := range each {
		reasons = append(reasons, refusal.Error())
	}
	want := "bad.yaml:\n  " + strings.Join(reasons, "\n  ")
	if said != want {
		test.Errorf("said %q, want %q", said, want)
	}
	if !strings.Contains(said, "guessed") ||
		!strings.Contains(said, "deepest") {
		test.Errorf("the refusals do not name what was wrong: %q", said)
	}
}
