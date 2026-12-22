// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package yamlfile_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/yamlfile"
	"gopkg.in/yaml.v3"
)

// TestGenericMappingWideningAndInitialization
//
//	tests: yamlfile.Read
//	behaviour: string maps widen for other key types, and nil maps are made
//	ft:id=yamlfile.overlay_edges.generic_mapping_widening_and_initialization
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestGenericMappingWideningAndInitialization(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	cfg := map[string]any{"env": map[string]any{"keep": "original"}, "empty": map[string]any(nil)}
	err := yamlfile.Read("settings", []byte("env: {2: two, null: none}\nempty: {key: new}"), &cfg)
	if err != nil {
		t.Fatal(err)
	}
	wide := cfg["env"].(map[any]any)
	if wide["keep"] != "original" || wide[example.InheritedKey] != "two" || wide[nil] != "none" || cfg["empty"].(map[string]any)["key"] != "new" {
		t.Fatal(cfg)
	}
	ptrMap := map[any]any{"keep": "old"}
	if err := yamlfile.Read("settings", []byte("null: retained"), &ptrMap); err != nil || ptrMap[nil] != "retained" {
		t.Fatal(ptrMap, err)
	}
}

type recursiveDefault *recursiveDefault

// TestMappingSeedTerminatesOnRecursivePointerType
//
//	tests: yamlfile.Read
//	behaviour: a self referring pointer type in an interface is replaced without looping
//	ft:id=yamlfile.overlay_edges.mapping_seed_terminates_on_recursive_pointer_type
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestMappingSeedTerminatesOnRecursivePointerType(t *testing.T) {
	var ptr recursiveDefault
	var settings any = ptr
	if err := yamlfile.Read("recursive", []byte("key: overwritten"), &settings); err != nil {
		t.Fatal(err)
	}
	if got, ok := settings.(map[string]any); !ok || got["key"] != "overwritten" {
		t.Fatal(settings)
	}
}

type inlineFields struct {
	Value int
	Extra map[string]int `yaml:",inline"`
}
type rejectingReader struct{}

var errReader = errors.New("reader refused")

func (*rejectingReader) UnmarshalYAML(*yaml.Node) error { return errReader }

type nestedObserver struct {
	Observer rejectingReader `yaml:",inline"`
}

// TestSeededInlineAndExplicitFields
//
//	tests: yamlfile.Read
//	behaviour: inline structs, maps and readers are honoured when defaults are overlaid
//	ft:id=yamlfile.overlay_edges.seeded_inline_and_explicit_fields
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestSeededInlineAndExplicitFields(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	type cfg struct {
		Fields *inlineFields `yaml:",inline"`
		Other  map[string]int
	}
	x := cfg{Other: map[string]int{"keep": example.OriginalCount}}
	if err := yamlfile.Read("settings", []byte("value: 3"), &x); err != nil || x.Fields == nil || x.Fields.Value != example.InlineValue {
		t.Fatal(x, err)
	}
	type open struct {
		Extra map[string]int `yaml:",inline"`
		Other map[string]int
	}
	settings := open{Other: map[string]int{"keep": example.OriginalCount}}
	if err := yamlfile.Read("settings", []byte("'': 3\nnew: 7"), &settings); err != nil || settings.Extra[""] != example.InlineValue || settings.Extra["new"] != example.OriginalCount {
		t.Fatal(settings, err)
	}
	type nested struct {
		Reader nestedObserver `yaml:",inline"`
		Other  map[string]int
	}
	observed := nested{Other: x.Other}
	if err := yamlfile.Read("settings", []byte("other: {new: 2}"), &observed); !errors.Is(err, errReader) || len(observed.Other) != singleton {
		t.Fatal(observed, err)
	}
}

// TestSeededFailuresKeepOriginal
//
//	tests: yamlfile.Read
//	behaviour: a failed update inside an interface value leaves the original value
//	ft:id=yamlfile.overlay_edges.seeded_failures_keep_original
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSeededFailuresKeepOriginal(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	type fields struct {
		Value any
		Extra map[string]int
	}
	for _, tc := range []struct {
		value     any
		raw, want string
	}{
		{map[string]int{"keep": example.OriginalCount}, "{bad: text}", "cannot unmarshal"},
		{map[string]rejectingReader{"keep": {}}, "{bad: {}}", "reader refused"},
	} {
		x := fields{Value: tc.value, Extra: map[string]int{"keep": example.OriginalCount}}
		err := yamlfile.Read("settings", []byte("value: "+tc.raw), &x)
		if err == nil || !strings.Contains(err.Error(), tc.want) || (!reflect.DeepEqual(tc.value, x.Value) || reflect.ValueOf(x.Value).Len() != singleton) {
			t.Errorf("%s: %#v %v", tc.raw, x, err)
		}
	}
}

// TestTypedMergeDiagnostics
//
//	tests: yamlfile.Read
//	behaviour: bad merge documents are refused with a message naming the fault
//	ft:id=yamlfile.overlay_edges.typed_merge_diagnostics
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTypedMergeDiagnostics(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	type fields struct {
		Count  uint
		Node   *yaml.Node
		Raw    yaml.Node
		hidden string
		Skip   int `yaml:"-"`
	}
	x := fields{hidden: "original"}
	if err := yamlfile.Read("settings", []byte("<<: {}\ncount: 7.0\nraw: yes"), &x); err != nil || x.hidden != "original" || x.Count != uint(example.OriginalCount) || x.Raw.Value != "yes" {
		t.Fatal(x, err)
	}
	if err := yamlfile.Read("settings", []byte("<<: {}\nnode: [1]"), &x); err == nil || !strings.Contains(err.Error(), "yaml.Node") {
		t.Fatal(err)
	}
	for _, tc := range []struct{ raw, want string }{
		{"<<: {}\n<<: {}", "merge key already defined"},
		{"<<: [1]", "expected a map"},
		{"<<: {}\n? [a,b]\n: 1", "invalid field name"},
		{"<<: {}\nx: &loop {x: *loop}", "not found"},
	} {
		if err := yamlfile.Read("settings", []byte(tc.raw), &x); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
	for _, tc := range []struct{ raw, want string }{
		{"<<: {}\n? [a,b]\n: 1", "not comparable"},
		{"<<: {}\nx: &loop {x: *loop}", "recursive YAML alias"},
	} {
		var x map[any]any
		if err := yamlfile.Read("settings", []byte(tc.raw), &x); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.raw, err)
		}
	}
	var ints map[int]string
	if err := yamlfile.Read("settings", []byte("<<: {}\ntext: nope"), &ints); err == nil || !strings.Contains(err.Error(), "cannot decode map key") {
		t.Fatal(err)
	}
}

// TestNumericSchemaLeaves
//
//	tests: yamlfile.NewSchema, Schema.Read
//	behaviour: a timestamp validates as a string and a NaN is refused
//	ft:id=yamlfile.overlay_edges.numeric_schema_leaves
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestNumericSchemaLeaves(t *testing.T) {
	schema, err := yamlfile.NewSchema("config.json", []byte(`{"type":"array","items":{"type":"string"}}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Read("time", []byte("[2024-02-29]")); err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Read("nan", []byte("[.nan]")); err == nil || !strings.Contains(err.Error(), "JSON-compatible") {
		t.Fatal(err)
	}

}

// TestSeededArrayErrorPropagation
//
//	tests: yamlfile.Read
//	behaviour: errors inside seeded array elements are returned and the elements stay
//	ft:id=yamlfile.overlay_edges.seeded_array_error_propagation
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSeededArrayErrorPropagation(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	bad := [singleton]map[string]int{{"keep": example.OriginalCount}}
	if err := yamlfile.Read("rows", []byte("[{bad: text}]"), &bad); err == nil || !strings.Contains(err.Error(), "cannot unmarshal") || bad[first]["keep"] != example.OriginalCount {
		t.Fatal(bad, err)
	}
	refused := [singleton]map[string]rejectingReader{{"keep": {}}}
	if err := yamlfile.Read("rows", []byte("[{bad: {}}]"), &refused); !errors.Is(err, errReader) || len(refused[first]) != singleton {
		t.Fatal(refused, err)
	}
}

// TestSeededArrayLengthMustMatch
//
//	tests: yamlfile.Read
//	behaviour: a sequence of the wrong length for an array is refused
//	ft:id=yamlfile.overlay_edges.seeded_array_length_must_match
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSeededArrayLengthMustMatch(t *testing.T) {
	example := fixture[valueExamples](t, "values.json")
	rows := [singleton]map[string]int{{"keep": example.OriginalCount}}
	err := yamlfile.Read("rows", []byte("[]"), &rows)
	if err == nil || !strings.Contains(err.Error(), "array") || rows[first]["keep"] != example.OriginalCount {
		t.Fatal(rows, err)
	}
}
