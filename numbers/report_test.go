// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package numbers_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
)

// threeBad is a file of three entries, each with a different fault, and
// one entry that is sound.
const threeBad = `numbers:
  - name: guessed
    value: 1
    says: a kind that is neither
    kind: guessed
  - name: fine
    value: 2
    says: nothing wrong
    kind: picked
    by: j
  - name: unsourced
    value: 3
    says: measured with no source
    kind: measured
  - name: unpicked
    value: 4
    says: picked by no one
    kind: picked
`

// Re-reading keeps each result independent even when both files use the same keys.
//
//	tests: numbers.Read, Numbers.Get, Number.From
//	behaviour: two reads of like files give separate values and sources
//	ft:id=numbers.report.files_own_their_measured_sources
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestFilesOwnTheirMeasuredSources(t *testing.T) {
	first, err := numbers.Read("first.yaml", []byte(sound))
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.ReplaceAll(sound, "value: 6.84", "value: 7.04")
	second, err := numbers.Read("second.yaml", []byte(updated))
	if err != nil {
		t.Fatal(err)
	}
	original, err := first.Get("continuous-speed")
	if err != nil {
		t.Fatal(err)
	}
	changed, err := second.Get("continuous-speed")
	if err != nil {
		t.Fatal(err)
	}
	if fmt.Sprint(original.Value()) != "6.84" || fmt.Sprint(changed.Value()) != "7.04" || original.From() == changed.From() {
		t.Fatal("files share a number or its source")
	}
}

// Anti-test: Read walks every entry. Three bad entries in one file are
// all reported, each named by its number, and the sound one is not.
//
//	tests: numbers.Read
//	behaviour: every bad entry is named in one error and the sound one is not
//	ft:id=numbers.report.every_bad_entry_is_reported_together
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestEveryBadEntryIsReportedTogether(t *testing.T) {
	read, err := numbers.Read("bad.yaml", []byte(threeBad))
	if err == nil {
		t.Fatal("a file of three bad entries was taken")
	}
	for _, name := range []string{"guessed", "unsourced", "unpicked"} {
		if !strings.Contains(err.Error(), name+":") {
			t.Errorf("the error does not name %s: %v", name, err)
		}
	}
	if strings.Contains(err.Error(), "fine") {
		t.Errorf("the error names the sound entry: %v", err)
	}
	if read != nil {
		t.Errorf("a refusal came back with numbers: %+v", read)
	}
}

// Anti-test: one of each kind of refusal Read makes, in one file: a bad
// kind, a measured number with no source, a picked one with no picker, a
// name written twice and a name the YAML reader would rewrite.
//
//	tests: numbers.Read
//	behaviour: each kind of entry fault is reported from one file
//	ft:id=numbers.report.each_kind_of_refusal_is_reported_in_one_file
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestEachKindOfRefusalIsReportedInOneFile(t *testing.T) {
	file := threeBad +
		"  - name: fine\n    value: 5\n    says: again\n    kind: picked\n    by: j\n" +
		"  - name: 010\n    value: 6\n    says: a number's name\n    kind: picked\n    by: j\n"
	read, err := numbers.Read("bad.yaml", []byte(file))
	if err == nil || read != nil {
		t.Fatalf("taken: %+v, %v", read, err)
	}
	for _, piece := range []string{"guessed:", "unsourced:", "unpicked:",
		"fine is written twice", "call the number something else"} {
		if !strings.Contains(err.Error(), piece) {
			t.Errorf("the error lacks %q: %v", piece, err)
		}
	}
}

// Anti-test: the file name is on the joined error once, not on each
// refusal.
const singleFileName = 1 // Defined by the diagnostic header shared by all entries.

// TestTheFileNameIsOnTheErrorOnce
//
//	tests: numbers.Read
//	behaviour: the file is named once for all entry refusals
//	ft:id=numbers.report.the_file_name_is_on_the_error_once
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestTheFileNameIsOnTheErrorOnce(t *testing.T) {
	_, err := numbers.Read("bad.yaml", []byte(threeBad))
	if err == nil {
		t.Fatal("a file of three bad entries was taken")
	}
	if got := strings.Count(err.Error(), "bad.yaml"); got != singleFileName {
		t.Errorf("the file is named %d times, not once: %v", got, err)
	}
}

// An unreadable YAML field stops the read before domain validation. It keeps
// its source line and names the file once.
//
//	tests: numbers.Read
//	behaviour: an unknown key stops the read at its line before entries are judged
//	ft:id=numbers.report.yaml_refusal_stops_entry_validation
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestYAMLRefusalStopsEntryValidation(t *testing.T) {
	file := strings.ReplaceAll(threeBad, "    says: nothing wrong\n",
		"    says: nothing wrong\n    colour: red\n")
	read, err := numbers.Read("bad.yaml", []byte(file))
	if err == nil || read != nil {
		t.Fatalf("taken: %+v, %v", read, err)
	}
	if !strings.Contains(err.Error(), "line 9") ||
		!strings.Contains(err.Error(), "colour") {
		t.Errorf("the unknown key is not at its line: %v", err)
	}
	if got := strings.Count(err.Error(), "bad.yaml"); got != singleFileName {
		t.Errorf("the file is named %d times, not once: %v", got, err)
	}
	for _, name := range []string{"guessed:", "unsourced:", "unpicked:"} {
		if strings.Contains(err.Error(), name) {
			t.Errorf("validated entries after YAML refusal: %v", err)
		}
	}
}

// Anti-test: an empty file holds no numbers and is not a refusal. A file
// with a numbers key and no entries is the same.
//
//	tests: numbers.Read
//	behaviour: an empty file or empty list gives no numbers and no error
//	ft:id=numbers.report.a_file_with_no_numbers_is_no_refusal
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAFileWithNoNumbersIsNoRefusal(t *testing.T) {
	for _, empty := range []string{"", "numbers: []\n", "# nothing\n"} {
		read, err := numbers.Read("empty.yaml", []byte(empty))
		if err != nil || read != nil {
			t.Errorf("%q: %+v, %v", empty, read, err)
		}
	}
}

// TestUnnamedEntriesReportTheirOneBasedPosition
//
//	tests: numbers.Read
//	behaviour: an entry with no name is reported by its position counted from one
//	ft:id=numbers.report.unnamed_entries_report_their_one_based_position
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestUnnamedEntriesReportTheirOneBasedPosition(t *testing.T) {
	_, err := numbers.Read("unnamed.yaml", []byte("numbers:\n  - {}\n  - {}\n"))
	want := "unnamed.yaml:\n  entry 1: a number has no name\n  entry 2: a number has no name"
	if err == nil || err.Error() != want {
		t.Fatalf("got %v, want %q", err, want)
	}
}
