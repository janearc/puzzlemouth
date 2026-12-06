package yamlfile_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
	"github.com/janearc/puzzlemouth/yamlfile"
)

func TestTypedLosses(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	for _, raw := range []string{"count: 1.9", "count: -1.9", "count: 1.00000000000000001", "ports: [1, null, 3]", "ports: [1, ~, 3]"} {
		config := struct {
			Count int
			Ports []int
		}{examples.OriginalCount, slices.Clone(examples.OriginalPorts)}
		if err := yamlfile.Read("sample", []byte(raw), &config); err == nil || config.Count != examples.OriginalCount || !slices.Equal(config.Ports, examples.OriginalPorts) {
			t.Errorf("%s: %+v %v", raw, config, err)
		}
	}
	if _, err := numbers.Read("sample", []byte("numbers: [null]")); err == nil {
		t.Error("accepted null number")
	}
}

func TestExactSchemaNumbers(t *testing.T) {
	for _, tc := range []struct {
		schema, input string
		valid         bool
	}{
		{`{"maximum":0.1}`, "0.10000000000000001", false},
		{`{"const":0.10000000000000001}`, "0.10000000000000001", true},
		{`{"const":[0.10000000000000001,0.10000000000000001]}`, "[&x 1.0000000000000001e-1, *x]", true},
		{`{"const":18446744073709551617}`, "18446744073709551617", true},
		{`{"const":1e400}`, "1e400", true},
		{`{"const":"1e400"}`, "!!str 1e400", true},
		{`{"const":16}`, "0x10", true},
		{`{"const":"0.10000000000000001"}`, "'0.10000000000000001'", true},
	} {
		schema, err := yamlfile.NewSchema("check.json", []byte(tc.schema))
		if err != nil {
			t.Fatal(err)
		}
		_, err = schema.Read("sample", []byte(tc.input))
		if (err == nil) != tc.valid {
			t.Errorf("%s vs %s: %v", tc.schema, tc.input, err)
		}
	}
}

func TestPointerDefaultIntoSlice(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	values := slices.Clone(examples.OriginalValues)
	x := struct {
		Selected *int
		Values   []int
		Other    string
	}{&values[second], values, ""}
	if err := yamlfile.Read("sample", []byte("other: changed"), &x); err != nil {
		t.Fatal(err)
	}
	*x.Selected = examples.WriteThroughView
	if x.Values[second] != examples.WriteThroughView || values[second] != examples.OriginalValues[second] {
		t.Fatalf("read %v, original %v", x.Values, values)
	}
}

func TestTypedNullableAndExactValues(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type row struct {
		Count int
		Ports []*int
	}
	x := struct {
		Row row `yaml:",inline"`
	}{}
	raw := "count: 9.0\nports: [1, &empty null, *empty, 3]"
	if err := yamlfile.Read("sample", []byte(raw), &x); err != nil || x.Row.Count != examples.UpdatedCount || !reflect.DeepEqual(x.Row.Ports, examples.NullablePorts) {
		t.Fatalf("%+v %v", x, err)
	}
	for _, tc := range []struct {
		raw string
		ok  bool
	}{
		{"<<: {count: 4.5}", false}, {"count: 2\n<<: {count: 4.5}", true},
		{"count: 1.5", false}, {"count: null", false},
	} {
		err := yamlfile.Read("sample", []byte(tc.raw), &x)
		if (err == nil) != tc.ok {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
}

func TestPointerIntoSpareCapacity(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type point *int
	values := slices.Clone(examples.OriginalValues)
	x := struct {
		Values   []int
		Selected point
		Other    string
	}{values[:singleton], &values[third], ""}
	if err := yamlfile.Read("sample", []byte("other: changed"), &x); err != nil {
		t.Fatal(err)
	}
	*x.Selected = examples.WriteThroughView
	if x.Values[:cap(x.Values)][third] != examples.WriteThroughView || values[third] != examples.OriginalValues[third] {
		t.Fatalf("read %v, original %v", x.Values[:cap(x.Values)], values)
	}
}

func TestEquivalentMapKeysRefused(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type doc struct {
		Values map[int]string `yaml:"v"`
	}
	for _, tc := range []struct{ raw, first, second string }{
		{"v: {1: first, 0x1: second}", "line 1, column 5", "line 1, column 15"},
		{"v:\n  1: first\n  01: second", "line 2, column 3", "line 3, column 3"},
	} {
		x := doc{map[int]string{examples.StandaloneKey: "default"}}
		err := yamlfile.Read("settings.yaml", []byte(tc.raw), &x)
		if err == nil || !strings.Contains(err.Error(), tc.first) || !strings.Contains(err.Error(), tc.second) || len(x.Values) != singleton || x.Values[examples.StandaloneKey] != "default" {
			t.Errorf("%q: got %+v, error %v", tc.raw, x, err)
		}
	}
	x := doc{}
	if err := yamlfile.Read("settings.yaml", []byte("v: {1: explicit, <<: {0x1: merged, 2: other}}"), &x); err != nil || x.Values[examples.ExplicitKey] != "explicit" || x.Values[examples.InheritedKey] != "other" {
		t.Fatalf("merge precedence: %+v, %v", x, err)
	}
}

func TestDefaultPointerToStructField(t *testing.T) {
	t.Run("heap owner", testHeapOwner)
	t.Run("inline owner", testInlineOwner)
}

type options struct{ Count int }

func testHeapOwner(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	original := &options{examples.OriginalCount}
	x := struct {
		Count   *int
		Options *options
	}{&original.Count, original}
	if err := yamlfile.Read("settings.yaml", []byte("options: {count: 9}"), &x); err != nil || x.Count != &x.Options.Count || *x.Count != examples.UpdatedCount || original.Count != examples.OriginalCount {
		t.Fatalf("count %d, options %+v, original %+v, error %v", *x.Count, x.Options, original, err)
	}
}
func testInlineOwner(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	x := struct {
		Options options
		Count   *int
	}{Options: options{examples.OriginalCount}}
	x.Count = &x.Options.Count
	if err := yamlfile.Read("settings.yaml", []byte("count: 9\nunknown: 1"), &x); err == nil || x.Count != &x.Options.Count || x.Options.Count != examples.OriginalCount {
		t.Fatalf("rollback: %+v, %v", x, err)
	}
	if err := yamlfile.Read("settings.yaml", []byte("count: 9"), &x); err != nil || x.Count != &x.Options.Count || x.Options.Count != examples.UpdatedCount {
		t.Fatalf("commit: %+v, %v", x, err)
	}
}

func TestNestedDefaultOwnersAndReferencesInContainers(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type leaf struct {
		Count int `yaml:"v"`
	}
	type outer struct{ Leaf leaf }
	type data struct {
		Ref    *int
		Leaf   *leaf
		Owner  *outer
		Inline [singleton]leaf
		Refs   map[string]any
		Self   *data
	}
	defaults := data{Owner: &outer{}}
	defaults.Self = &defaults
	defaults.Leaf = &defaults.Owner.Leaf
	defaults.Ref = &defaults.Leaf.Count
	defaults.Refs = map[string]any{"value": []*int{&defaults.Inline[first].Count}}
	if err := yamlfile.Read("sample", []byte("owner: {leaf: {v: 9}}\ninline: [{v: 5}]"), &defaults); err != nil {
		t.Fatal(err)
	}
	if defaults.Self != &defaults || defaults.Leaf != &defaults.Owner.Leaf || defaults.Ref != &defaults.Owner.Leaf.Count || *defaults.Ref != examples.UpdatedCount ||
		defaults.Refs["value"].([]*int)[first] != &defaults.Inline[first].Count || defaults.Inline[first].Count != examples.InlineCount {
		t.Fatal("lost interior pointer")
	}
}

func TestMapKeyCollisionsUseGoEquality(t *testing.T) {
	var flags map[bool]string
	if err := yamlfile.Read("sample", []byte("{yes: first, true: second}"), &flags); err == nil {
		t.Fatal("accepted equivalent boolean keys")
	}
	var typed map[any]string
	if err := yamlfile.Read("sample", []byte("{1: number, '01': text}"), &typed); err != nil || len(typed) != pairSize {
		t.Fatal(typed, err)
	}
	var free any
	if err := yamlfile.Read("sample", []byte("[{1: first, 0x1: second}]"), &free); err == nil {
		t.Fatal("accepted equivalent nested keys")
	}
}

func TestTypedMergeUsesEffectiveValues(t *testing.T) {
	type mergeCase struct {
		YAML                string
		WantTrue, WantFalse int
		Valid               bool
	}
	for _, tc := range fixture[[]mergeCase](t, "merged-flags.json") {
		var x map[bool]int
		err := yamlfile.Read("sample", []byte(tc.YAML), &x)
		if (err == nil) != tc.Valid || x[true] != tc.WantTrue || x[false] != tc.WantFalse {
			t.Errorf("%s: %v %v", tc.YAML, x, err)
		}
	}
}

func TestDefaultSliceIntoInlineArray(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	var x struct {
		View   []int
		Values [pairSize]int
	}
	x.Values = [pairSize]int(examples.OriginalValues)
	x.View = x.Values[:]
	if err := yamlfile.Read("sample", []byte("values: [3, 4]"), &x); err != nil {
		t.Fatal(err)
	}
	if &x.View[first] != &x.Values[first] || x.View[second] != examples.UpdatedValues[second] {
		t.Fatalf("view %v, array %v", x.View, x.Values)
	}
}

func TestTypedMergeAliasesAndRefusals(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type options struct{ Flags map[bool]int }
	x := options{Flags: map[bool]int{false: examples.OriginalFlag}}
	for _, raw := range []string{"<<: {unknown: 3}", "flags: {<<: 1}", "flags: &a {<<: *a}", "flags: {<<: {yes: 1, true: 2}}", "flags: {<<: {true: 1.5}}"} {
		if err := yamlfile.Read("sample", []byte(raw), &x); err == nil || len(x.Flags) != singleton || x.Flags[false] != examples.OriginalFlag {
			t.Fatalf("%q: %+v, %v", raw, x, err)
		}
	}
	type doc struct {
		Defaults map[string]any
		Flags    map[bool]int
	}
	var config doc
	if err := yamlfile.Read("sample", []byte("defaults: &base {true: 2.5, off: 4}\nflags: {yes: 7, <<: *base}"), &config); err != nil || config.Flags[true] != examples.ExplicitFlag || config.Flags[false] != examples.InheritedFlag || config.Defaults["true"] != examples.UntypedFlag {
		t.Fatalf("%+v, %v", config, err)
	}
}

func TestInlineArraySubsliceOwnership(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	type view []int
	var x struct {
		Data     [afterFourth]int
		Views    map[string]view
		Selected *int
	}
	x.Data = [afterFourth]int(examples.OriginalValues)
	x.Views = map[string]view{"middle": x.Data[second:third:fourth], "empty": x.Data[third:third:afterFourth]}
	x.Selected = &x.Data[third]
	if err := yamlfile.Read("sample", []byte("data: [5,6,7,bad]"), &x); err == nil || x.Data[second] != examples.OriginalValues[second] || &x.Views["middle"][first] != &x.Data[second] {
		t.Fatal(x, err)
	}
	if err := yamlfile.Read("sample", []byte("data: [5,6,7,8]"), &x); err != nil {
		t.Fatal(err)
	}
	middle, empty := x.Views["middle"], x.Views["empty"]
	if len(middle) != singleton || cap(middle) != pairSize || len(empty) != zero || cap(empty) != pairSize || &middle[first] != &x.Data[second] || &empty[:singleton][first] != x.Selected {
		t.Fatal(x)
	}
	middle[:pairSize][second] = examples.WriteThroughView
	if x.Data[third] != examples.WriteThroughView || *x.Selected != examples.WriteThroughView {
		t.Fatal(x)
	}
}

func TestMergeRetainsDistinctGoKeys(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	var mapping map[any]string
	err := yamlfile.Read("sample", []byte("'1': string\n<<: {1: integer}"), &mapping)
	if err != nil || mapping[examples.ExplicitKey] != "integer" || mapping["1"] != "string" {
		t.Fatal(mapping, err)
	}
}
