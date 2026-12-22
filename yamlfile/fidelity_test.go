// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package yamlfile_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
	"github.com/janearc/puzzlemouth/yamlfile"
)

// TestTypedLosses
//
//	tests: yamlfile.Read, numbers.Read
//	behaviour: values that would lose information are refused and the defaults stay
//	ft:id=yamlfile.fidelity.typed_losses
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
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

// TestExactSchemaNumbers
//
//	tests: yamlfile.NewSchema, Schema.Read
//	behaviour: schema checks compare numbers by their written digits, without rounding
//	ft:id=yamlfile.fidelity.exact_schema_numbers
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestPointerDefaultIntoSlice
//
//	tests: yamlfile.Read
//	behaviour: a default pointer into a slice stays inside the copied slice, not the original
//	ft:id=yamlfile.fidelity.pointer_default_into_slice
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestTypedNullableAndExactValues
//
//	tests: yamlfile.Read
//	behaviour: nil pointers and whole floats are accepted, fractions and null ints refused
//	ft:id=yamlfile.fidelity.typed_nullable_and_exact_values
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestPointerIntoSpareCapacity
//
//	tests: yamlfile.Read
//	behaviour: a default pointer into a slice's spare capacity follows the copied array
//	ft:id=yamlfile.fidelity.pointer_into_spare_capacity
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestEquivalentMapKeysRefused
//
//	tests: yamlfile.Read
//	behaviour: keys that decode to one int are refused with both positions, but a merge may repeat one
//	ft:id=yamlfile.fidelity.equivalent_map_keys_refused
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestDefaultPointerToStructField
//
//	tests: yamlfile.Read
//	behaviour: a default pointer to a struct field still points at it after commit or rollback
//	ft:id=yamlfile.fidelity.default_pointer_to_struct_field
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestNestedDefaultOwnersAndReferencesInContainers
//
//	tests: yamlfile.Read
//	behaviour: self references and interior pointers in defaults survive an update
//	ft:id=yamlfile.fidelity.nested_default_owners_and_references_in_containers
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestMapKeyCollisionsUseGoEquality
//
//	tests: yamlfile.Read
//	behaviour: keys collide when the destination type makes them equal, not when spelled alike
//	ft:id=yamlfile.fidelity.map_key_collisions_use_go_equality
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestTypedMergeUsesEffectiveValues
//
//	tests: yamlfile.Read
//	behaviour: merged entries are validated by the values that take effect under typed keys
//	ft:id=yamlfile.fidelity.typed_merge_uses_effective_values
//	ft:role=correctness
//	ft:inputs=fixture:testdata/merged-flags.json
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestDefaultSliceIntoInlineArray
//
//	tests: yamlfile.Read
//	behaviour: a default slice of an array still views the array after an update
//	ft:id=yamlfile.fidelity.default_slice_into_inline_array
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestTypedMergeAliasesAndRefusals
//
//	tests: yamlfile.Read
//	behaviour: bad merges leave defaults, and a good alias merge converts values per destination
//	ft:id=yamlfile.fidelity.typed_merge_aliases_and_refusals
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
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

// TestInlineArraySubsliceOwnership
//
//	tests: yamlfile.Read
//	behaviour: default subslices and pointers keep their length, capacity and shared array
//	ft:id=yamlfile.fidelity.inline_array_subslice_ownership
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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

// TestMergeRetainsDistinctGoKeys
//
//	tests: yamlfile.Read
//	behaviour: a string key and an int key with one spelling both survive a merge
//	ft:id=yamlfile.fidelity.merge_retains_distinct_go_keys
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestMergeRetainsDistinctGoKeys(t *testing.T) {
	examples := fixture[valueExamples](t, "values.json")
	var mapping map[any]string
	err := yamlfile.Read("sample", []byte("'1': string\n<<: {1: integer}"), &mapping)
	if err != nil || mapping[examples.ExplicitKey] != "integer" || mapping["1"] != "string" {
		t.Fatal(mapping, err)
	}
}
