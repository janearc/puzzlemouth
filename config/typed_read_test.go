// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/config"
)

// The lines a file is read from, in a name the errors carry.
const (
	// readName is the file's name in every error. It's defined.
	readName = "settings.game"
	// lineOne is a place in a file, counted from one. It's defined.
	lineOne = 1
	// lineTwo is a place in a file. It's defined.
	lineTwo = 2
	// lineThree is a place in a file. It's defined.
	lineThree = 3
	lineFour  = 4 // Defined position of the orphan field after a block closes.
	// lineFive is a place in a file. It's defined.
	lineFive = 5
	// httpPort is a listen line. It's defined.
	httpPort = 80
	// httpsPort is another listen line. It's defined.
	httpsPort = 443
	// wantPort is the number in the conversions file. It's defined.
	wantPort = 8080
	// keptPort is a default port the file does not change. It's defined.
	keptPort = 1
)

// where is how a refusal begins: the file, the line and the key.
func where(line int, key string) string {
	number := strconv.Itoa(line)
	return readName + ":" + number + ": " + key + ": "
}

// lines is a file of these lines, each ended.
func lines(each ...string) []byte {
	return []byte(strings.Join(each, "\n") + "\n")
}

// readInto reads the file into a copy of start, and gives it back with the
// error.
func readInto[File any](t *testing.T, start File, raw []byte) (File, error) {
	t.Helper()
	schema := buildSchema[File](t)
	into := start
	err := schema.Read(readName, raw, &into)
	return into, err
}

// refusedAt checks that err holds the refusal's beginning: file, line and
// key.
func refusedAt(t *testing.T, err error, line int, key string) {
	t.Helper()
	if err == nil {
		t.Fatalf("the file was read; wanted a refusal at %s", where(line, key))
	}
	text := err.Error()
	begins := where(line, key)
	if !strings.Contains(text, begins) {
		t.Errorf("wanted a refusal beginning %q, got:\n%s", begins, text)
	}
}

type scalarFile struct {
	Name string `config:"name,1" help:"the name"`
	Home string `config:"home,1" help:"where it lives"`
}

// TestAScalarKeyOnceIsRead
//
//	tests: Schema.Read
//	behaviour: a scalar key on one line fills its field and no other
//	ft:id=config.typed_read.a_scalar_key_once_is_read
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAScalarKeyOnceIsRead(t *testing.T) {
	got, err := readInto(t, scalarFile{}, lines("name game"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "game" || got.Home != "" {
		t.Errorf("read %+v", got)
	}
}

// TestAScalarKeyTwiceIsRefusedAtTheSecondLine
//
//	tests: Schema.Read
//	behaviour: a scalar key set again is refused at the second line
//	anti-test of: TestAScalarKeyOnceIsRead
//	ft:id=config.typed_read.a_scalar_key_twice_is_refused_at_the_second_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAScalarKeyTwiceIsRefusedAtTheSecondLine(t *testing.T) {
	_, err := readInto(t, scalarFile{}, lines("name game", "name other"))
	refusedAt(t, err, lineTwo, "name")
}

type sliceFile struct {
	Words [][]string `config:"words,1+" help:"a line of words"`
}

// TestASliceKeyManyTimesIsKeptInFileOrder
//
//	tests: Schema.Read
//	behaviour: each line of a slice key is one element, in file order, past comments
//	ft:id=config.typed_read.a_slice_key_many_times_is_kept_in_file_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestASliceKeyManyTimesIsKeptInFileOrder(t *testing.T) {
	file := lines("words one two", "# between", "words three", "words four five six")
	got, err := readInto(t, sliceFile{}, file)
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"one", "two"}, {"three"}, {"four", "five", "six"}}
	if !slices.EqualFunc(got.Words, want, slices.Equal) {
		t.Errorf("read %v", got.Words)
	}
}

type conversions struct {
	Name   string   `config:"name,1" help:"one word"`
	Author string   `config:"author,1+" help:"the rest of the line"`
	Port   int      `config:"port,1" help:"a whole number"`
	Tags   []string `config:"tags,1+" help:"the words"`
	Ports  []int    `config:"listen,1" help:"a whole number on each of many lines"`
}

// TestStringIntAndStringSliceAreConverted
//
//	tests: Schema.Read
//	behaviour: words are converted to a string, joined words, an int, a word list and repeated ints
//	ft:id=config.typed_read.string_int_and_string_slice_are_converted
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestStringIntAndStringSliceAreConverted(t *testing.T) {
	file := lines("name game", "author Ada  Byron   King", "port 8080",
		"tags a b c", "listen 80", "listen 443")
	got, err := readInto(t, conversions{}, file)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "game" || got.Author != "Ada Byron King" ||
		got.Port != wantPort {
		t.Errorf("read %+v", got)
	}
	if !slices.Equal(got.Tags, []string{"a", "b", "c"}) {
		t.Errorf("tags were %v", got.Tags)
	}
	if !slices.Equal(got.Ports, []int{httpPort, httpsPort}) {
		t.Errorf("ports were %v", got.Ports)
	}
}

// TestAnIntThatIsNotAWholeNumberIsRefusedAtItsLine
//
//	tests: Schema.Read
//	behaviour: an int key given a word is refused at its line and key
//	anti-test of: TestStringIntAndStringSliceAreConverted
//	ft:id=config.typed_read.an_int_that_is_not_a_whole_number_is_refused_at_its_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAnIntThatIsNotAWholeNumberIsRefusedAtItsLine(t *testing.T) {
	_, err := readInto(t, conversions{}, lines("name game", "port eighty"))
	refusedAt(t, err, lineTwo, "port")
}

// TestAStringSliceKeyOnTwoLinesIsRefusedAtTheSecond
//
//	tests: Schema.Read
//	behaviour: a word list field takes one line only
//	anti-test of: TestASliceKeyManyTimesIsKeptInFileOrder
//	ft:id=config.typed_read.a_string_slice_key_on_two_lines_is_refused_at_the_second
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAStringSliceKeyOnTwoLinesIsRefusedAtTheSecond(t *testing.T) {
	_, err := readInto(t, conversions{}, lines("tags a b", "tags c"))
	refusedAt(t, err, lineTwo, "tags")
}

// seeing keeps the line it was given, and refuses the word "bad".
type seeing struct {
	Got config.Line
}

var errBadWord = errors.New("bad is not a word here")

func (each *seeing) SetLine(line config.Line) error {
	each.Got = line
	if slices.Contains(line.Words(), "bad") {
		return errBadWord
	}
	return nil
}

type seeingFile struct {
	Run   []seeing `config:"run,2,tail" help:"a command and its tail"`
	Lint  []seeing `config:"lint,1+" help:"a rule"`
	Width seeing   `config:"width,1" help:"on one line at most"`
}

// TestALineSetterIsCalledWithTheRightWordsTailAndLine
//
//	tests: Schema.Read, LineSetter.SetLine, Line.Words, Line.Tail, Line.At
//	behaviour: a setter is handed the line's words, tail and line number
//	ft:id=config.typed_read.a_line_setter_is_called_with_the_right_words_tail_and_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestALineSetterIsCalledWithTheRightWordsTailAndLine(t *testing.T) {
	file := lines("# a comment", "", "run mocks . :: go generate ./...",
		"", "lint width 80")
	got, err := readInto(t, seeingFile{}, file)
	if err != nil {
		t.Fatal(err)
	}
	byKey := map[string]config.Line{}
	for _, each := range got.Run {
		byKey["run"] = each.Got
	}
	for _, each := range got.Lint {
		byKey["lint"] = each.Got
	}
	run := byKey["run"]
	if !slices.Equal(run.Words(), []string{"mocks", "."}) ||
		run.Tail() != "go generate ./..." || run.At() != lineThree {
		t.Errorf("run was given %+v", run)
	}
	lint := byKey["lint"]
	if !slices.Equal(lint.Words(), []string{"width", "80"}) ||
		lint.Tail() != "" || lint.At() != lineFive {
		t.Errorf("lint was given %+v", lint)
	}
}

// TestALineSettersErrorIsReportedAtItsLine
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: a setter's error is reported with its reason at the line and key
//	anti-test of: TestALineSetterIsCalledWithTheRightWordsTailAndLine
//	ft:id=config.typed_read.a_line_setters_error_is_reported_at_its_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestALineSettersErrorIsReportedAtItsLine(t *testing.T) {
	_, err := readInto(t, seeingFile{}, lines("lint fine", "lint bad"))
	refusedAt(t, err, lineTwo, "lint")
	text := err.Error()
	if !strings.Contains(text, errBadWord.Error()) {
		t.Errorf("the line setter's reason is not in: %v", text)
	}
}

// TestALineSetterScalarKeyTwiceIsRefusedAtTheSecondLine
//
//	tests: Schema.Read
//	behaviour: a second line for a scalar setter key is refused
//	ft:id=config.typed_read.a_line_setter_scalar_key_twice_is_refused_at_the_second_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestALineSetterScalarKeyTwiceIsRefusedAtTheSecondLine(t *testing.T) {
	_, err := readInto(t, seeingFile{}, lines("width 1", "width 2"))
	refusedAt(t, err, lineTwo, "width")
}

// TestDefaultsAreKeptWhenAKeyIsAbsent
//
//	tests: Schema.Read
//	behaviour: a field whose key is absent keeps the caller's value
//	ft:id=config.typed_read.defaults_are_kept_when_a_key_is_absent
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestDefaultsAreKeptWhenAKeyIsAbsent(t *testing.T) {
	start := scalarFile{Name: "default", Home: "nowhere"}
	got, err := readInto(t, start, lines("name set"))
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "set" || got.Home != "nowhere" {
		t.Errorf("read %+v", got)
	}
}

// TestAnEmptyFileKeepsEveryDefault
//
//	tests: Schema.Read
//	behaviour: reading no bytes leaves every field as the caller had it
//	ft:id=config.typed_read.an_empty_file_keeps_every_default
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAnEmptyFileKeepsEveryDefault(t *testing.T) {
	start := conversions{Name: "n", Port: keptPort, Tags: []string{"kept"}}
	got, err := readInto(t, start, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "n" || got.Port != keptPort || !slices.Equal(got.Tags, start.Tags) {
		t.Errorf("read %+v", got)
	}
}

// TestASliceKeyInTheFileReplacesItsDefault
//
//	tests: Schema.Read
//	behaviour: a slice key in the file replaces the default entries
//	anti-test of: TestDefaultsAreKeptWhenAKeyIsAbsent
//	ft:id=config.typed_read.a_slice_key_in_the_file_replaces_its_default
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestASliceKeyInTheFileReplacesItsDefault(t *testing.T) {
	start := sliceFile{Words: [][]string{{"default"}}}
	got, err := readInto(t, start, lines("words from the file"))
	if err != nil {
		t.Fatal(err)
	}
	want := [][]string{{"from", "the", "file"}}
	if !slices.EqualFunc(got.Words, want, slices.Equal) {
		t.Errorf("read %v", got.Words)
	}
}

// TestAnUnknownKeyIsRefusedAtItsLine
//
//	tests: Schema.Read
//	behaviour: an undeclared key is refused at its line
//	ft:id=config.typed_read.an_unknown_key_is_refused_at_its_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnUnknownKeyIsRefusedAtItsLine(t *testing.T) {
	_, err := readInto(t, scalarFile{}, lines("name game", "bogus 1"))
	refusedAt(t, err, lineTwo, "bogus")
}

type rangesFile struct {
	Exact   string `config:"exact,2" help:"exactly two"`
	Between string `config:"between,2-3" help:"two or three"`
	Least   string `config:"least,2+" help:"two or more"`
}

// TestWordsAreHeldToTheirRange
//
//	tests: Schema.Read
//	behaviour: exact, bounded and open ranges take counts inside them and refuse counts outside
//	ft:id=config.typed_read.words_are_held_to_their_range
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-30
func TestWordsAreHeldToTheirRange(t *testing.T) {
	taken("exact a b", t)
	taken("between a b", t)
	taken("between a b c", t)
	taken("least a b", t)
	taken("least a b c d e", t)
	refusedForWords("exact a", "exact", t)
	refusedForWords("exact a b c", "exact", t)
	refusedForWords("between a", "between", t)
	refusedForWords("between a b c d", "between", t)
	refusedForWords("least a", "least", t)
}

// taken checks that the line is read under rangesFile.
func taken(line string, t *testing.T) {
	t.Helper()
	_, err := readInto(t, rangesFile{}, lines(line))
	if err != nil {
		t.Errorf("%q was refused: %v", line, err)
	}
}

// refusedForWords checks that the line is refused under rangesFile.
func refusedForWords(line, key string, t *testing.T) {
	t.Helper()
	_, err := readInto(t, rangesFile{}, lines(line))
	refusedAt(t, err, lineOne, key)
}

type tailsFile struct {
	Name string   `config:"name,1" help:"takes no tail"`
	Run  []seeing `config:"run,1,tail" help:"takes a tail"`
}

// TestATailIsHandedToTheLineSetterTrimmed
//
//	tests: Schema.Read, Line.Tail
//	behaviour: the tail is trimmed and keeps any later double colon
//	ft:id=config.typed_read.a_tail_is_handed_to_the_line_setter_trimmed
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestATailIsHandedToTheLineSetterTrimmed(t *testing.T) {
	got, err := readInto(t, tailsFile{}, lines("run go ::    make all :: twice   "))
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range got.Run {
		if each.Got.Tail() != "make all :: twice" {
			t.Errorf("the tail was %q", each.Got.Tail())
		}
	}
}

// TestAKeyThatTakesATailRefusesALineWithNone
//
//	tests: Schema.Read
//	behaviour: a tailed key refuses a line with no divider
//	anti-test of: TestATailIsHandedToTheLineSetterTrimmed
//	ft:id=config.typed_read.a_key_that_takes_a_tail_refuses_a_line_with_none
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAKeyThatTakesATailRefusesALineWithNone(t *testing.T) {
	_, err := readInto(t, tailsFile{}, lines("run go"))
	refusedAt(t, err, lineOne, "run")
}

// TestAKeyThatTakesATailRefusesAnEmptyOne
//
//	tests: Schema.Read
//	behaviour: a tailed key refuses a divider with nothing after it
//	ft:id=config.typed_read.a_key_that_takes_a_tail_refuses_an_empty_one
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAKeyThatTakesATailRefusesAnEmptyOne(t *testing.T) {
	_, err := readInto(t, tailsFile{}, lines("run go ::"))
	refusedAt(t, err, lineOne, "run")
}

// TestAKeyThatTakesNoTailRefusesOne
//
//	tests: Schema.Read
//	behaviour: a key without a tail refuses a line that has one
//	ft:id=config.typed_read.a_key_that_takes_no_tail_refuses_one
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAKeyThatTakesNoTailRefusesOne(t *testing.T) {
	_, err := readInto(t, tailsFile{}, lines("name game :: and a tail"))
	refusedAt(t, err, lineOne, "name")
}

type project struct {
	Name string     `opening:"the project's name"`
	Road string     `config:"road,1" help:"where it is kept"`
	Dist string     `config:"dist,1" help:"where it is published"`
	Set  [][]string `config:"set,2+" help:"a name and its value"`
}

type projectFile struct {
	Name    string    `config:"name,1" help:"the name"`
	Project []project `config:"project,1" help:"a project's block"`
}

func projectsByName(each []project) map[string]project {
	byName := map[string]project{}
	for _, one := range each {
		byName[one.Name] = one
	}
	return byName
}

// TestABlockIsFilledIntoAStructSliceInFileOrder
//
//	tests: Schema.Read
//	behaviour: indented lines fill their own block, and blocks are kept in file order
//	ft:id=config.typed_read.a_block_is_filled_into_a_struct_slice_in_file_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestABlockIsFilledIntoAStructSliceInFileOrder(t *testing.T) {
	file := lines("name game", "project alpha", "  road ~/alpha.git",
		"project beta", "  road ~/beta.git", "  dist https://example.invalid/beta",
		"  set A one", "  set B two words", "name again")
	_, err := readInto(t, projectFile{}, file)
	if err == nil {
		t.Fatal("name twice should have been refused")
	}
	file = lines("name game", "project alpha", "  road ~/alpha.git",
		"project beta", "  road ~/beta.git", "  dist https://example.invalid/beta",
		"  set A one", "  set B two words")
	got, err := readInto(t, projectFile{}, file)
	if err != nil {
		t.Fatal(err)
	}
	var order []string
	for _, each := range got.Project {
		order = append(order, each.Name)
	}
	if !slices.Equal(order, []string{"alpha", "beta"}) {
		t.Errorf("the projects came in the order %v", order)
	}
	byName := projectsByName(got.Project)
	alpha := byName["alpha"]
	beta := byName["beta"]
	if alpha.Road != "~/alpha.git" || alpha.Dist != "" || alpha.Set != nil {
		t.Errorf("alpha was read as %+v", alpha)
	}
	wantSet := [][]string{{"A", "one"}, {"B", "two", "words"}}
	if beta.Road != "~/beta.git" || beta.Dist != "https://example.invalid/beta" ||
		!slices.EqualFunc(beta.Set, wantSet, slices.Equal) {
		t.Errorf("beta was read as %+v", beta)
	}
}

// TestBlockIndentationPreservesFieldsAndRequiresAnOpening
//
//	tests: Schema.Read
//	behaviour: any mix of tabs and spaces joins a block, and an unindented line closes it
//	ft:id=config.typed_read.block_indentation_preserves_fields_and_requires_an_opening
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestBlockIndentationPreservesFieldsAndRequiresAnOpening(t *testing.T) {
	const road = "road ~/alpha.git"
	const dist = "dist publish"
	for _, spaces := range []string{"\t", " ", " \t", "\t ", "  \t  ", "\t\t  "} {
		for _, next := range []string{spaces, "    ", "\t"} {
			file := lines("project alpha", spaces+road, next+dist, " \tset A one", "\t set B two", "project beta", next+"road ~/beta.git")
			got, err := readInto(t, projectFile{}, file)
			want := []project{
				{Name: "alpha", Road: "~/alpha.git", Dist: "publish", Set: [][]string{{"A", "one"}, {"B", "two"}}},
				{Name: "beta", Road: "~/beta.git"},
			}
			if err != nil || !reflect.DeepEqual(got.Project, want) {
				t.Fatalf("indent %q then %q: got %+v, %v", spaces, next, got, err)
			}
			// An unindented root key closes the block regardless of its earlier indentation.
			original := projectFile{Name: "original"}
			data := lines("project alpha", spaces+road, "name changed", next+dist)
			got, err = readInto(t, original, data)
			refusedAt(t, err, lineFour, "dist")
			if !reflect.DeepEqual(got, original) {
				t.Fatalf("invalid dist changed %+v", got)
			}
		}
	}
}

// TestATabIndentedLineUnderNoBlockIsRefused
//
//	tests: Schema.Read
//	behaviour: a line indented by a space and tab under no block is refused
//	ft:id=config.typed_read.a_tab_indented_line_under_no_block_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestATabIndentedLineUnderNoBlockIsRefused(t *testing.T) {
	_, err := readInto(t, projectFile{}, lines("name game", " \troad ~/a.git"))
	refusedAt(t, err, lineTwo, "road")
}

// TestAnIndentedLineUnderNoBlockIsRefused
//
//	tests: Schema.Read
//	behaviour: a line indented by spaces under no block is refused
//	ft:id=config.typed_read.an_indented_line_under_no_block_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnIndentedLineUnderNoBlockIsRefused(t *testing.T) {
	_, err := readInto(t, projectFile{}, lines("name game", "  road ~/a.git"))
	refusedAt(t, err, lineTwo, "road")
}

// TestAKeyOfTheFileInsideABlockIsRefused
//
//	tests: Schema.Read
//	behaviour: a top level key indented under a block is refused
//	ft:id=config.typed_read.a_key_of_the_file_inside_a_block_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAKeyOfTheFileInsideABlockIsRefused(t *testing.T) {
	_, err := readInto(t, projectFile{}, lines("project alpha", "  name game"))
	refusedAt(t, err, lineTwo, "name")
}

// TestAScalarKeyTwiceInOneBlockIsRefused
//
//	tests: Schema.Read
//	behaviour: a scalar key repeated within one block is refused at the second line
//	anti-test of: TestARoadInTwoBlocksIsNotTwice
//	ft:id=config.typed_read.a_scalar_key_twice_in_one_block_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAScalarKeyTwiceInOneBlockIsRefused(t *testing.T) {
	file := lines("project alpha", "  road a", "  road b")
	_, err := readInto(t, projectFile{}, file)
	refusedAt(t, err, lineThree, "road")
}

// TestARoadInTwoBlocksIsNotTwice
//
//	tests: Schema.Read
//	behaviour: the same scalar key in two blocks is accepted
//	ft:id=config.typed_read.a_road_in_two_blocks_is_not_twice
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestARoadInTwoBlocksIsNotTwice(t *testing.T) {
	file := lines("project alpha", "  road a", "project beta", "  road b")
	_, err := readInto(t, projectFile{}, file)
	if err != nil {
		t.Fatal(err)
	}
}

// TestEveryRefusalIsReportedTogetherNamedByFileLineAndKey
//
//	tests: Schema.Read
//	behaviour: every bad line is reported in one error by file, line and key
//	ft:id=config.typed_read.every_refusal_is_reported_together_named_by_file_line_and_key
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestEveryRefusalIsReportedTogetherNamedByFileLineAndKey(t *testing.T) {
	file := lines("name game", "bogus 1", "name again", "project alpha",
		"  road a b")
	_, err := readInto(t, projectFile{}, file)
	if err == nil {
		t.Fatal("the file was read")
	}
	text := err.Error()
	wanted := []string{where(lineTwo, "bogus"), where(lineThree, "name"),
		where(lineFive, "road")}
	for _, begins := range wanted {
		if !strings.Contains(text, begins) {
			t.Errorf("the refusals do not say %q:\n%s", begins, text)
		}
	}
}

// TestARefusedFileFillsNothing
//
//	tests: Schema.Read
//	behaviour: one bad line leaves the destination as the caller had it
//	ft:id=config.typed_read.a_refused_file_fills_nothing
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestARefusedFileFillsNothing(t *testing.T) {
	start := projectFile{Name: "default"}
	got, err := readInto(t, start, lines("name set", "project alpha",
		"  road a", "bogus 1"))
	if err == nil {
		t.Fatal("the file was read")
	}
	if got.Name != "default" || got.Project != nil {
		t.Errorf("a refused file left %+v", got)
	}
}

// TestLineSettersRefusalsAreReportedWithTheOthers
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: setter errors are reported beside unknown key errors
//	ft:id=config.typed_read.line_setters_refusals_are_reported_with_the_others
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestLineSettersRefusalsAreReportedWithTheOthers(t *testing.T) {
	_, err := readInto(t, seeingFile{}, lines("lint bad", "bogus", "lint bad"))
	refusedAt(t, err, lineOne, "lint")
	refusedAt(t, err, lineTwo, "bogus")
	refusedAt(t, err, lineThree, "lint")
}

type openedBySetter struct {
	Name seeing `opening:"read by a line setter"`
	Road string `config:"road,1" help:"where"`
}

type openedFile struct {
	Project []openedBySetter `config:"project,1+" help:"a block"`
}

// TestABlocksOpeningLineIsHandedToItsLineSetter
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: a block's opening words and line number reach a setter typed opening field
//	ft:id=config.typed_read.a_blocks_opening_line_is_handed_to_its_line_setter
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestABlocksOpeningLineIsHandedToItsLineSetter(t *testing.T) {
	got, err := readInto(t, openedFile{}, lines("", "project alpha beta", "  road a"))
	if err != nil {
		t.Fatal(err)
	}
	for _, each := range got.Project {
		line := each.Name.Got
		if !slices.Equal(line.Words(), []string{"alpha", "beta"}) ||
			line.At() != lineTwo {
			t.Errorf("the opening line was handed %+v", line)
		}
	}
}

// TestUnknownBlockFieldCannotReachItsOpeningValue
//
//	tests: Schema.Read
//	behaviour: an unknown key in a block is refused and no block is kept
//	ft:id=config.typed_read.unknown_block_field_cannot_reach_its_opening_value
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestUnknownBlockFieldCannotReachItsOpeningValue(t *testing.T) {
	type block struct {
		Name  int    `opening:"the number"`
		Child string `config:"child,1" help:"a child"`
	}
	type file struct {
		Blocks []block `config:"block,1" help:"a block"`
	}
	result, err := readInto(t, file{}, []byte("block 1\n  nonesuch value\n"))
	refusedAt(t, err, lineTwo, "nonesuch")
	if result.Blocks != nil {
		t.Fatal(result)
	}
}
