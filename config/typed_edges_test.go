// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/config"
	"go.uber.org/mock/gomock"
)

// TestReadingIntoNothingIsRefused
//
//	tests: Schema.Read
//	behaviour: a nil destination is an error that names the file
//	ft:id=config.typed_edges.reading_into_nothing_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestReadingIntoNothingIsRefused(t *testing.T) {
	schema := buildSchema[scalarFile](t)
	err := schema.Read(readName, lines("name game"), nil)
	if err == nil || !strings.Contains(err.Error(), readName) {
		t.Errorf("reading into nothing gave %v", err)
	}
}

// TestTheZeroSchemaRefusesEveryLine
//
//	tests: Schema.Read, Schema.Settings
//	behaviour: the zero schema refuses a key and lists no settings
//	ft:id=config.typed_edges.the_zero_schema_refuses_every_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestTheZeroSchemaRefusesEveryLine(t *testing.T) {
	var schema config.Schema[scalarFile]
	var into scalarFile
	err := schema.Read(readName, lines("name game"), &into)
	refusedAt(t, err, lineOne, "name")
	if schema.Settings() != nil {
		t.Error("the zero schema holds settings")
	}
}

// TestALineWithOnlyADividerAndAnOddSpaceHasNoKey
//
//	tests: Schema.Read
//	behaviour: a line with only a divider and tail is refused as having no key
//	ft:id=config.typed_edges.a_line_with_only_a_divider_and_an_odd_space_has_no_key
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestALineWithOnlyADividerAndAnOddSpaceHasNoKey(t *testing.T) {
	_, err := readInto(t, scalarFile{}, lines("  :: a tail"))
	if err == nil || !strings.Contains(err.Error(), readName+":1: ") ||
		!strings.Contains(err.Error(), "no key") {
		t.Errorf("a line with no key gave %v", err)
	}
}

// TestAnEqualsSignAfterTheKeyReadsAsNothing
//
//	tests: Schema.Read
//	behaviour: an equals sign between a key and its words is skipped
//	ft:id=config.typed_edges.an_equals_sign_after_the_key_reads_as_nothing
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAnEqualsSignAfterTheKeyReadsAsNothing(t *testing.T) {
	got, err := readInto(t, scalarFile{}, lines("name = game"))
	if err != nil || got.Name != "game" {
		t.Errorf("read %+v, %v", got, err)
	}
}

// TestAnEmptyTailAfterTheLastWordIsAMissingTail
//
//	tests: Schema.Read
//	behaviour: a trailing divider with nothing after it counts as a missing tail
//	ft:id=config.typed_edges.an_empty_tail_after_the_last_word_is_a_missing_tail
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnEmptyTailAfterTheLastWordIsAMissingTail(t *testing.T) {
	_, err := readInto(t, tailsFile{}, lines("run go ::"))
	refusedAt(t, err, lineOne, "run")
}

// TestADoubleColonIsAWordWhereNoTailIsTaken
//
//	tests: Schema.Read
//	behaviour: a double colon that is not a divider is kept as a word
//	ft:id=config.typed_edges.a_double_colon_is_a_word_where_no_tail_is_taken
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestADoubleColonIsAWordWhereNoTailIsTaken(t *testing.T) {
	got, err := readInto(t, sliceFile{}, lines("words listen ::1 ::"))
	if err != nil || !reflect.DeepEqual(got.Words, [][]string{{"listen", "::1", "::"}}) {
		t.Errorf("read %+v, %v", got, err)
	}
}

// TestAWordRangeIsSaidInTheRefusal
//
//	tests: Schema.Read
//	behaviour: a wrong word count is refused saying how many words the key takes
//	ft:id=config.typed_edges.a_word_range_is_said_in_the_refusal
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAWordRangeIsSaidInTheRefusal(t *testing.T) {
	for _, line := range []string{"exact a", "between a", "least a"} {
		_, err := readInto(t, rangesFile{}, lines(line))
		text := err.Error()
		if !strings.Contains(text, "word") {
			t.Errorf("%q: %v", line, err)
		}
	}
	_, err := readInto(t, rangesFile{}, lines("exact a b c"))
	if !strings.Contains(err.Error(), "takes 2 words") {
		t.Errorf("the range was not said: %v", err)
	}
	_, err = readInto(t, rangesFile{}, lines("between a"))
	if !strings.Contains(err.Error(), "2 to 3 words") {
		t.Errorf("the range was not said: %v", err)
	}
	_, err = readInto(t, rangesFile{}, lines("least a"))
	if !strings.Contains(err.Error(), "at least 2 words") {
		t.Errorf("the range was not said: %v", err)
	}
}

type countedBlock struct {
	Port int    `opening:"a whole number"`
	Road string `config:"road,1" help:"where"`
}

type countedFile struct {
	Project []countedBlock `config:"project,1" help:"a block"`
}

// TestABlocksOpeningIntThatIsNotANumberIsRefusedAtItsLine
//
//	tests: Schema.Read
//	behaviour: a block's int opening that is not a number is refused at its line and key
//	ft:id=config.typed_edges.a_blocks_opening_int_that_is_not_a_number_is_refused_at_its_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestABlocksOpeningIntThatIsNotANumberIsRefusedAtItsLine(t *testing.T) {
	_, err := readInto(t, countedFile{}, lines("project eighty", "  road a"))
	refusedAt(t, err, lineOne, "project")
}

type bareBlock struct {
	Road string `config:"road,1" help:"where"`
}

type bareFile struct {
	Project []bareBlock `config:"project,1" help:"a block with nowhere for its word"`
}

// TestABlockWithNoOpeningFieldIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a block with nowhere for its opening word is refused
//	ft:id=config.typed_edges.a_block_with_no_opening_field_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestABlockWithNoOpeningFieldIsRefusedByField(t *testing.T) {
	refusedByField[bareFile](t, "Project")
}

type floatSlice struct {
	Ratios []float64 `config:"ratios,1" help:"a slice of what is not read"`
}

// TestASliceOfATypeItCannotFillIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a slice of floats is refused
//	ft:id=config.typed_edges.a_slice_of_a_type_it_cannot_fill_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestASliceOfATypeItCannotFillIsRefusedByField(t *testing.T) {
	refusedByField[floatSlice](t, "Ratios")
}

type intOpening struct {
	Count int    `opening:"a count"`
	Road  string `config:"road,1" help:"where"`
}

type intOpeningFile struct {
	Project []intOpening `config:"project,2" help:"two words for one int"`
}

// TestAnIntOpeningThatIsGivenTwoWordsIsRefused
//
//	tests: config.NewSchema
//	behaviour: a block that gives two words to an int opening is refused
//	ft:id=config.typed_edges.an_int_opening_that_is_given_two_words_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnIntOpeningThatIsGivenTwoWordsIsRefused(t *testing.T) {
	refusedByField[intOpeningFile](t, "Project")
}

type blankOpening struct {
	Name string `opening:" "`
	Road string `config:"road,1" help:"where"`
}

type blankOpeningFile struct {
	Project []blankOpening `config:"project,1" help:"a block"`
}

// TestAnOpeningWithNoHelpIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: an opening field with blank help is refused
//	ft:id=config.typed_edges.an_opening_with_no_help_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnOpeningWithNoHelpIsRefusedByField(t *testing.T) {
	refusedByField[blankOpeningFile](t, "Name")
}

type floatOpening struct {
	Name float64 `opening:"a float"`
	Road string  `config:"road,1" help:"where"`
}

type floatOpeningFile struct {
	Project []floatOpening `config:"project,1" help:"a block"`
}

// TestAnOpeningTypeItCannotFillIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a float opening field is refused
//	ft:id=config.typed_edges.an_opening_type_it_cannot_fill_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnOpeningTypeItCannotFillIsRefusedByField(t *testing.T) {
	refusedByField[floatOpeningFile](t, "Name")
}

type hidden struct {
	//lint:ignore U1000 This field exercises reflection over an unexported tagged field.
	secret string `config:"secret,1" help:"nobody can set this"`
}

// TestATaggedFieldThatIsNotExportedIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a config tag on an unexported field is refused
//	ft:id=config.typed_edges.a_tagged_field_that_is_not_exported_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestATaggedFieldThatIsNotExportedIsRefusedByField(t *testing.T) {
	refusedByField[hidden](t, "secret")
}

type bothTags struct {
	Both string `config:"both,1" opening:"and an opening" help:"both"`
}

// TestAFieldWithBothTagsIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a field tagged as both a key and an opening is refused
//	ft:id=config.typed_edges.a_field_with_both_tags_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAFieldWithBothTagsIsRefusedByField(t *testing.T) {
	refusedByField[bothTags](t, "Both")
}

type tagTooLong struct {
	Long string `config:"long,1,tail,more" help:"too many parts"`
}

type tagNotTail struct {
	Odd string `config:"odd,1,trail" help:"a third part that is not tail"`
}

// TestATagWithTheWrongPartsIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a tag with too many parts or a third part other than tail is refused
//	ft:id=config.typed_edges.a_tag_with_the_wrong_parts_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestATagWithTheWrongPartsIsRefusedByField(t *testing.T) {
	refusedByField[tagTooLong](t, "Long")
	refusedByField[tagNotTail](t, "Odd")
}

type openAndRanged struct {
	Both string `config:"both,1-2+" help:"two kinds of open end"`
}

// TestARangeThatIsOpenAndRangedIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a range with both two bounds and a plus is refused
//	ft:id=config.typed_edges.a_range_that_is_open_and_ranged_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestARangeThatIsOpenAndRangedIsRefusedByField(t *testing.T) {
	refusedByField[openAndRanged](t, "Both")
}

type blockWithTail struct {
	Project []blockOfTail `config:"project,1,tail" help:"a block with a tail"`
}

type blockOfTail struct {
	Name string `opening:"its name"`
	Road string `config:"road,1" help:"where"`
}

// TestABlockWithATailIsRefusedByField
//
//	tests: config.NewSchema
//	behaviour: a block key that takes a tail is refused
//	ft:id=config.typed_edges.a_block_with_a_tail_is_refused_by_field
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestABlockWithATailIsRefusedByField(t *testing.T) {
	refusedByField[blockWithTail](t, "Project")
}

type setterCountsInts struct {
	Many []quiet `config:"many,0+" help:"zero or more, each a line"`
}

// TestARangeFromZeroIsAllowed
//
//	tests: config.NewSchema
//	behaviour: an open range starting at zero is accepted
//	ft:id=config.typed_edges.a_range_from_zero_is_allowed
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestARangeFromZeroIsAllowed(t *testing.T) {
	buildSchema[setterCountsInts](t)
}

// TestSettingsAreACopyTheCallerMayChange
//
//	tests: Schema.Settings, Setting.In
//	behaviour: changing a returned settings list or inner list leaves the schema as it was
//	ft:id=config.typed_edges.settings_are_a_copy_the_caller_may_change
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestSettingsAreACopyTheCallerMayChange(t *testing.T) {
	schema := buildSchema[documented](t)
	settings := schema.Settings()
	for index, each := range settings {
		if children := each.In(); children != nil {
			clear(children)
		}
		settings[index] = config.Setting{}
	}
	for _, each := range schema.Settings() {
		if each.Key() == "" {
			t.Fatal("changed the schema through its returned list")
		}
		for _, child := range each.In() {
			if child.Key() == "" {
				t.Fatal("changed the schema through an inner list")
			}
		}
	}

}

// TestBlocksReplaceDefaultsOnceAndDiagnoseTheirOwnKeys
//
//	tests: Schema.Read
//	behaviour: blocks replace default blocks without changing them, and bad keys list the block's keys
//	ft:id=config.typed_edges.blocks_replace_defaults_once_and_diagnose_their_own_keys
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestBlocksReplaceDefaultsOnceAndDiagnoseTheirOwnKeys(t *testing.T) {
	original := projectFile{Project: []project{{Name: "default", Road: "original"}}}
	got, err := readInto(t, original, lines("project alpha", "  road a", "project beta", "  dist b"))
	if err != nil || !reflect.DeepEqual(got.Project, []project{{Name: "alpha", Road: "a"}, {Name: "beta", Dist: "b"}}) {
		t.Fatal(got, err)
	}
	if !reflect.DeepEqual(original.Project, []project{{Name: "default", Road: "original"}}) {
		t.Fatal(original)
	}
	_, err = readInto(t, original, lines("project alpha", "  typo x"))
	if err == nil || !strings.Contains(err.Error(), "this is not a key of project; its keys are") {
		t.Fatal(err)
	}
	_, err = readInto(t, tailsFile{}, lines("run ::"))
	if err == nil || !strings.Contains(err.Error(), "takes 1 word, and this line has 0") {
		t.Fatal(err)
	}
}

type privateSetter struct{ values map[string]string }

func (setter *privateSetter) SetLine(config.Line) error {
	setter.values["changed"] = "changed"
	return nil
}

// TestUnsafeSetterDefaultsAreRefusedBeforeSetLine
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: a setter default holding a private map is refused and the map is not changed
//	ft:id=config.typed_edges.unsafe_setter_defaults_are_refused_before_set_line
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestUnsafeSetterDefaultsAreRefusedBeforeSetLine(t *testing.T) {
	type settings struct {
		Setting privateSetter `config:"setting,1" help:"test value"`
	}
	initial := settings{Setting: privateSetter{values: map[string]string{"original": "unchanged"}}}
	_, err := readInto(t, initial, lines("setting one"))
	if err == nil || !strings.Contains(err.Error(), "cannot isolate mutable default") || !reflect.DeepEqual(initial.Setting.values, map[string]string{"original": "unchanged"}) {
		t.Fatal(err, initial)
	}
}

// TestSetterWithAnExternalControllerIsRefusedBeforeDispatch
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: a mock setter that cannot be copied is refused without SetLine being called
//	ft:id=config.typed_edges.setter_with_an_external_controller_is_refused_before_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSetterWithAnExternalControllerIsRefusedBeforeDispatch(t *testing.T) {
	type file struct {
		Setting config.MockLineSetter `config:"setting,1" help:"one externally observed setting"`
	}
	controller := gomock.NewController(t)
	setter := config.NewMockLineSetter(controller)
	const noDispatch = 0 // Defined as zero calls before the reader isolates the default.
	setter.EXPECT().SetLine(gomock.Any()).Times(noDispatch)
	_, err := readInto(t, file{Setting: *setter}, lines("setting changed"))
	if err == nil || !strings.Contains(err.Error(), "cannot isolate mutable default") {
		t.Fatalf("expected the isolation refusal, got %v", err)
	}
}
