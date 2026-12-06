package config_test

import (
	"reflect"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/config"
	"go.uber.org/mock/gomock"
)

func TestReadingIntoNothingIsRefused(t *testing.T) {
	schema := buildSchema[scalarFile](t)
	err := schema.Read(readName, lines("name game"), nil)
	if err == nil || !strings.Contains(err.Error(), readName) {
		t.Errorf("reading into nothing gave %v", err)
	}
}

func TestTheZeroSchemaRefusesEveryLine(t *testing.T) {
	var schema config.Schema[scalarFile]
	var into scalarFile
	err := schema.Read(readName, lines("name game"), &into)
	refusedAt(t, err, lineOne, "name")
	if schema.Settings() != nil {
		t.Error("the zero schema holds settings")
	}
}

func TestALineWithOnlyADividerAndAnOddSpaceHasNoKey(t *testing.T) {
	_, err := readInto(t, scalarFile{}, lines("  :: a tail"))
	if err == nil || !strings.Contains(err.Error(), readName+":1: ") ||
		!strings.Contains(err.Error(), "no key") {
		t.Errorf("a line with no key gave %v", err)
	}
}

func TestAnEqualsSignAfterTheKeyReadsAsNothing(t *testing.T) {
	got, err := readInto(t, scalarFile{}, lines("name = game"))
	if err != nil || got.Name != "game" {
		t.Errorf("read %+v, %v", got, err)
	}
}

func TestAnEmptyTailAfterTheLastWordIsAMissingTail(t *testing.T) {
	_, err := readInto(t, tailsFile{}, lines("run go ::"))
	refusedAt(t, err, lineOne, "run")
}

func TestADoubleColonIsAWordWhereNoTailIsTaken(t *testing.T) {
	got, err := readInto(t, sliceFile{}, lines("words listen ::1 ::"))
	if err != nil || !reflect.DeepEqual(got.Words, [][]string{{"listen", "::1", "::"}}) {
		t.Errorf("read %+v, %v", got, err)
	}
}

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

func TestABlockWithNoOpeningFieldIsRefusedByField(t *testing.T) {
	refusedByField[bareFile](t, "Project")
}

type floatSlice struct {
	Ratios []float64 `config:"ratios,1" help:"a slice of what is not read"`
}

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

func TestAnOpeningTypeItCannotFillIsRefusedByField(t *testing.T) {
	refusedByField[floatOpeningFile](t, "Name")
}

type hidden struct {
	//lint:ignore U1000 This field exercises reflection over an unexported tagged field.
	secret string `config:"secret,1" help:"nobody can set this"`
}

func TestATaggedFieldThatIsNotExportedIsRefusedByField(t *testing.T) {
	refusedByField[hidden](t, "secret")
}

type bothTags struct {
	Both string `config:"both,1" opening:"and an opening" help:"both"`
}

func TestAFieldWithBothTagsIsRefusedByField(t *testing.T) {
	refusedByField[bothTags](t, "Both")
}

type tagTooLong struct {
	Long string `config:"long,1,tail,more" help:"too many parts"`
}

type tagNotTail struct {
	Odd string `config:"odd,1,trail" help:"a third part that is not tail"`
}

func TestATagWithTheWrongPartsIsRefusedByField(t *testing.T) {
	refusedByField[tagTooLong](t, "Long")
	refusedByField[tagNotTail](t, "Odd")
}

type openAndRanged struct {
	Both string `config:"both,1-2+" help:"two kinds of open end"`
}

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

func TestABlockWithATailIsRefusedByField(t *testing.T) {
	refusedByField[blockWithTail](t, "Project")
}

type setterCountsInts struct {
	Many []quiet `config:"many,0+" help:"zero or more, each a line"`
}

func TestARangeFromZeroIsAllowed(t *testing.T) {
	buildSchema[setterCountsInts](t)
}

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
