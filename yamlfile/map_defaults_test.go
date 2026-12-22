// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package yamlfile_test

import (
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/yamlfile"
	"gopkg.in/yaml.v3"
)

// TestPartialMappingKeepsEntryDefaults
//
//	tests: yamlfile.Read
//	behaviour: updating one field of a map entry keeps its other fields, with or without a merge
//	ft:id=yamlfile.map_defaults.partial_mapping_keeps_entry_defaults
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestPartialMappingKeepsEntryDefaults(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type endpoint struct{ Port, Timeout int }
	for _, input := range []string{"prod: {port: 8443}", "prod: {<<: {port: 8443}}"} {
		cfg := map[string]endpoint{"prod": {example.OriginalPort, example.DefaultTimeout}}
		if err := yamlfile.Read("service.yaml", []byte(input), &cfg); err != nil || cfg["prod"] != (endpoint{example.UpdatedPort, example.DefaultTimeout}) {
			t.Errorf("%s: %+v, %v", input, cfg, err)
		}
	}
}

// TestMapDefaultsRollbackAndOwnership
//
//	tests: yamlfile.Read
//	behaviour: nested map entries roll back on error and update copies that keep shared pointers
//	ft:id=yamlfile.map_defaults.map_defaults_rollback_and_ownership
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestMapDefaultsRollbackAndOwnership(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type endpoint struct {
		Port   int
		Labels map[string]string
		Peers  []int
	}
	type config struct {
		Envs map[string]map[string]*endpoint
	}
	original := &endpoint{example.OriginalPort, map[string]string{"zone": "west"}, slices.Clone(example.OriginalPeers)}
	x := config{map[string]map[string]*endpoint{"dev": {"a": original, "b": original}}}
	bad := "envs: {dev: {a: {port: 8443}, b: {unknown: 1}}}"
	if err := yamlfile.Read("settings", []byte(bad), &x); err == nil || x.Envs["dev"]["a"] != original || original.Port != example.OriginalPort {
		t.Fatal(x, err)
	}
	raw := "envs: {dev: {a: {port: 0, labels: {color: red}, peers: [3]}, new: {port: 80}}}"
	if err := yamlfile.Read("settings", []byte(raw), &x); err != nil {
		t.Fatal(err)
	}
	got := x.Envs["dev"]["a"]
	if got == original || got != x.Envs["dev"]["b"] || got.Port != zero || got.Labels["zone"] != "west" || got.Labels["color"] != "red" || !slices.Equal(got.Peers, example.UpdatedPeers) || x.Envs["dev"]["new"].Port != example.NewServicePort || original.Port != example.OriginalPort || len(original.Labels) != singleton {
		t.Fatalf("got %+v original %+v", got, original)
	}
	if err := yamlfile.Read("settings", []byte("envs: {dev: {a: null}}"), &x); err != nil || x.Envs["dev"]["a"] != nil || x.Envs["dev"]["b"] == nil {
		t.Fatal(x, err)
	}
}

// TestInlineAndUntypedMapDefaults
//
//	tests: yamlfile.Read
//	behaviour: inline and untyped maps keep the fields an update leaves out
//	ft:id=yamlfile.map_defaults.inline_and_untyped_map_defaults
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestInlineAndUntypedMapDefaults(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type endpoint struct{ Port, Timeout int }
	type config struct {
		Services map[string]endpoint `yaml:",inline"`
	}
	x := config{map[string]endpoint{"prod": {example.OriginalPort, example.DefaultTimeout}}}
	if err := yamlfile.Read("settings", []byte("prod: {port: 8443}"), &x); err != nil || x.Services["prod"] != (endpoint{example.UpdatedPort, example.DefaultTimeout}) {
		t.Fatal(x, err)
	}
	settings := map[string]any{"prod": map[string]any{"port": example.OriginalPort, "timeout": example.DefaultTimeout}}
	if err := yamlfile.Read("settings", []byte("prod: {port: 8443}"), &settings); err != nil {
		t.Fatal(err)
	}
	prod := settings["prod"].(map[string]any)
	if prod["port"] != example.UpdatedPort || prod["timeout"] != example.DefaultTimeout {
		t.Fatal(settings)
	}
}

type inlineRecorder struct {
	Calls int
	Keys  int
}

func (recorder *inlineRecorder) UnmarshalYAML(node *yaml.Node) error {
	recorder.Calls++
	recorder.Keys = len(node.Content) / pairSize
	return nil
}

// TestMapOverlayCallsInlineReaderOnce
//
//	tests: yamlfile.Read
//	behaviour: an inline unmarshaler is called once with the whole mapping during an overlay
//	ft:id=yamlfile.map_defaults.map_overlay_calls_inline_reader_once
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestMapOverlayCallsInlineReaderOnce(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type config struct {
		Observer      inlineRecorder `yaml:",inline"`
		Before, After string
		Env           map[string]struct{ Port, Timeout int }
	}
	var x config
	x.Env = map[string]struct{ Port, Timeout int }{"prod": {example.OriginalPort, example.DefaultTimeout}}
	if err := yamlfile.Read("settings", []byte("before: a\nenv: {prod: {port: 8443}}\nafter: z"), &x); err != nil || x.Observer.Calls != singleton || x.Observer.Keys != len([]string{"before", "env", "after"}) || x.Env["prod"].Timeout != example.DefaultTimeout || x.After != "z" {
		t.Fatal(x, err)
	}
}

// TestConcreteMapBehindInterface
//
//	tests: yamlfile.Read
//	behaviour: a named map held in an interface keeps its type, defaults and sharing
//	ft:id=yamlfile.map_defaults.concrete_map_behind_interface
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestConcreteMapBehindInterface(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type settings map[string]int
	for _, raw := range []string{"prod: {port: 8443}", "prod: {<<: {port: 8443}}"} {
		original := settings{"port": example.OriginalPort, "timeout": example.DefaultTimeout}
		cfg := map[string]any{"prod": original, "same": original}
		if err := yamlfile.Read("service.yaml", []byte(raw), &cfg); err != nil {
			t.Fatal(err)
		}
		got, ok := cfg["prod"].(settings)
		if !ok || got["port"] != example.UpdatedPort || got["timeout"] != example.DefaultTimeout || cfg["same"].(settings)["port"] != example.UpdatedPort || original["port"] != example.OriginalPort {
			t.Fatalf("%s: %#v, original %v", raw, cfg, original)
		}
	}
}

// TestConcreteMapChecksItsKeyAndValueTypes
//
//	tests: yamlfile.Read
//	behaviour: a typed map held in an interface refuses values its own types cannot take
//	ft:id=yamlfile.map_defaults.concrete_map_checks_its_key_and_value_types
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestConcreteMapChecksItsKeyAndValueTypes(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type doc struct{ Flags any }
	for _, defaults := range []map[bool]int{nil, {}, {false: example.InheritedFalse}} {
		x := doc{defaults}
		if err := yamlfile.Read("flags", []byte("flags: {yes: 7, <<: {true: 2.5}}"), &x); err != nil {
			t.Fatal(err)
		}
		got, ok := x.Flags.(map[bool]int)
		if !ok || got[true] != example.ExplicitTrue || got[false] != defaults[false] {
			t.Fatalf("%#v", x.Flags)
		}
		for _, bad := range []string{"flags: {true: 1.5}", "flags: {true: null}", "flags: {yes: 1, true: 2}"} {
			if err := yamlfile.Read("flags", []byte(bad), &x); err == nil || x.Flags.(map[bool]int)[true] != example.ExplicitTrue {
				t.Fatalf("%s: %#v %v", bad, x, err)
			}
		}
	}
}

// TestConcreteStructBehindInterface
//
//	tests: yamlfile.Read
//	behaviour: struct values and pointers in interfaces keep defaults and refuse unknown keys
//	ft:id=yamlfile.map_defaults.concrete_struct_behind_interface
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestConcreteStructBehindInterface(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type endpoint struct{ Port, Timeout int }
	original := &endpoint{example.OriginalPort, example.DefaultTimeout}
	cfg := map[string]any{"value": *original, "pointer": original}
	if err := yamlfile.Read("service", []byte("value: {port: 8443}\npointer: {port: 8443}"), &cfg); err != nil {
		t.Fatal(err)
	}
	want := endpoint{example.UpdatedPort, example.DefaultTimeout}
	if cfg["value"] != want || *cfg["pointer"].(*endpoint) != want || cfg["pointer"] == original || original.Port != example.OriginalPort {
		t.Fatal(cfg, original)
	}
	if err := yamlfile.Read("service", []byte("pointer: {unknown: 1}"), &cfg); err == nil || *cfg["pointer"].(*endpoint) != want {
		t.Fatal(cfg, err)
	}
}

// TestConcreteMapNestedUnderArrayAndInlineField
//
//	tests: yamlfile.Read
//	behaviour: a map inside an array in an inline map is updated without changing the original
//	ft:id=yamlfile.map_defaults.concrete_map_nested_under_array_and_inline_field
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestConcreteMapNestedUnderArrayAndInlineField(t *testing.T) {
	example := fixture[serviceExamples](t, "services.json")
	type config struct {
		Envs map[string][singleton]any `yaml:",inline"`
	}
	previous := map[int]int{example.FirstKey: example.FirstValue, example.SecondKey: example.SecondValue}
	cfg := config{map[string][singleton]any{"envs": {previous}}}
	// A sequence supplies the array. Its existing element is the destination
	// for the nested mapping update.
	err := yamlfile.Read("service", []byte("envs: [{1: 300}]"), &cfg)
	got, ok := cfg.Envs["envs"][first].(map[int]int)
	if err != nil || !ok || got[example.FirstKey] != example.UpdatedValue || got[example.SecondKey] != example.SecondValue || previous[example.FirstKey] != example.FirstValue {
		t.Fatal(cfg, err)
	}
}

// A cyclic pointer encountered before a map must not hide the map defaults.
//
//	tests: yamlfile.Read
//	behaviour: a self pointer before a map does not hide the map's defaults
//	ft:id=yamlfile.map_defaults.seeded_reader_follows_cyclic_owner_once
//	ft:role=correctness
//	ft:inputs=fixture:testdata/services.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestSeededReaderFollowsCyclicOwnerOnce(t *testing.T) {
	type endpoint struct{ Port, Timeout int }
	type config struct {
		Self     *config
		Services map[string]endpoint
	}
	example := fixture[serviceExamples](t, "services.json")
	original := config{Services: map[string]endpoint{"prod": {example.OriginalPort, example.DefaultTimeout}}}
	original.Self = &original
	if err := yamlfile.Read("service", []byte("services: {prod: {port: 8443}}"), &original); err != nil {
		t.Fatal(err)
	}
	if original.Self != &original || original.Services["prod"] != (endpoint{example.UpdatedPort, example.DefaultTimeout}) {
		t.Fatal(original.Services)
	}
}

// TestNamedPointerKeepsExistingMapDefaults
//
//	tests: yamlfile.Read
//	behaviour: a named pointer to a map in an interface keeps entries and leaves the original
//	ft:id=yamlfile.map_defaults.named_pointer_keeps_existing_map_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestNamedPointerKeepsExistingMapDefaults(t *testing.T) {
	type settings map[string]string
	type named *settings
	original := settings{"keep": "old"}
	var pointer named = &original
	var dynamic any = pointer
	if err := yamlfile.Read("settings", []byte("new: added"), &dynamic); err != nil {
		t.Fatal(err)
	}
	got, ok := dynamic.(named)
	if !ok || (*got)["keep"] != "old" || (*got)["new"] != "added" || original["new"] != "" {
		t.Fatal(dynamic)
	}
}

// TestSeededContainersRejectMismatchedShape
//
//	tests: yamlfile.Read
//	behaviour: a sequence or mapping of the wrong shape is refused and defaults stay
//	ft:id=yamlfile.map_defaults.seeded_containers_reject_mismatched_shape
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestSeededContainersRejectMismatchedShape(t *testing.T) {
	settings := struct{ Fields map[string]string }{map[string]string{"keep": "old"}}
	if err := yamlfile.Read("settings", []byte("[{fields: {keep: overwrite}}]"), &settings); err == nil || settings.Fields["keep"] != "old" {
		t.Fatal(settings, err)
	}
	rows := [singleton]map[string]string{{"keep": "old"}}
	if err := yamlfile.Read("settings", []byte("{unexpected: value}"), &rows); err == nil || rows[first]["keep"] != "old" {
		t.Fatal(rows, err)
	}
	if err := yamlfile.Read("settings", []byte("[{new: accepted}]"), &rows); err != nil || rows[first]["keep"] != "old" || rows[first]["new"] != "accepted" {
		t.Fatal(rows, err)
	}
}

// Independent leaf conversion errors are collected from a seeded mapping by a
// single public read. All pre-existing entries survive the rejected update.
//
//	tests: yamlfile.Read
//	behaviour: every bad value in a seeded mapping is reported and no entry changes
//	ft:id=yamlfile.map_defaults.seeded_read_reports_every_bad_value
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSeededReadReportsEveryBadValue(t *testing.T) {
	original := map[string]int{"keep": singleton}
	err := yamlfile.Read("settings", []byte("first: first-bad\nsecond: second-bad"), &original)
	var diagnoses *yaml.TypeError
	if !errors.As(err, &diagnoses) || len(diagnoses.Errors) != pairSize || !strings.Contains(err.Error(), "first-bad") || !strings.Contains(err.Error(), "second-bad") {
		t.Fatal(err)
	}
	if len(original) != singleton || original["keep"] != singleton {
		t.Fatal(original)
	}
}

// TestSeededRawNodeRetainsNullSyntax
//
//	tests: yamlfile.Read
//	behaviour: a yaml.Node field keeps a null as a null scalar through a merge document
//	ft:id=yamlfile.map_defaults.seeded_raw_node_retains_null_syntax
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestSeededRawNodeRetainsNullSyntax(t *testing.T) {
	var root struct{ Raw yaml.Node }
	if err := yamlfile.Read("node", []byte("<<: {}\nraw: null"), &root); err != nil {
		t.Fatal(err)
	}
	if root.Raw.Kind != yaml.ScalarNode || root.Raw.ShortTag() != "!!null" {
		t.Fatal(root.Raw)
	}
}

// TestPointerSeedValidatesDynamicKeyAndValueTypes
//
//	tests: yamlfile.Read
//	behaviour: a map behind a pointer and interface refuses a fraction for an int value
//	ft:id=yamlfile.map_defaults.pointer_seed_validates_dynamic_key_and_value_types
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestPointerSeedValidatesDynamicKeyAndValueTypes(t *testing.T) {
	type settings struct{ Entries any }
	original := map[int]int{singleton: singleton}
	cfg := struct{ Settings *settings }{&settings{Entries: original}}
	err := yamlfile.Read("settings", []byte("settings: {entries: {1: 1.5}}"), &cfg)
	if err == nil || !strings.Contains(err.Error(), "cannot be represented exactly") || cfg.Settings.Entries.(map[int]int)[singleton] != singleton {
		t.Fatal(cfg, err)
	}
}

// TestRecursiveAliasProducesOneDiagnostic
//
//	tests: yamlfile.Read
//	behaviour: a self referring alias is reported exactly once
//	ft:id=yamlfile.map_defaults.recursive_alias_produces_one_diagnostic
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestRecursiveAliasProducesOneDiagnostic(t *testing.T) {
	var values map[string]any
	err := yamlfile.Read("mapping", []byte("<<: {}\nowner: &owner {again: *owner}"), &values)
	var diagnostics *yaml.TypeError
	if !errors.As(err, &diagnostics) || len(diagnostics.Errors) != singleton || !strings.Contains(diagnostics.Errors[first], "recursive YAML alias") {
		t.Fatal(err)
	}
}

type customRecord struct{ Captured string }

// Keep the source spelling from a key handled by this dynamic reader.
func (record *customRecord) UnmarshalYAML(node *yaml.Node) error {
	record.Captured = node.Content[first].Value
	return nil
}

// TestNormalizationDelegatesCustomMappings
//
//	tests: yamlfile.Read
//	behaviour: yaml.Node and custom unmarshaler fields receive their mappings in a merge document
//	ft:id=yamlfile.map_defaults.normalization_delegates_custom_mappings
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestNormalizationDelegatesCustomMappings(t *testing.T) {
	var settings struct {
		Raw   yaml.Node
		Input customRecord
	}
	if err := yamlfile.Read("settings", []byte("<<: {}\nraw: {custom: true}\ninput: {dynamic: accepted}"), &settings); err != nil {
		t.Fatal(err)
	}
	if settings.Raw.Kind != yaml.MappingNode || settings.Raw.Content[first].Value != "custom" || settings.Input.Captured != "dynamic" {
		t.Fatal(settings)
	}
}

// TestExplicitValueOverridesNestedMerge
//
//	tests: yamlfile.Read
//	behaviour: an explicit key hides a bad value two merges deep
//	ft:id=yamlfile.map_defaults.explicit_value_overrides_nested_merge
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestExplicitValueOverridesNestedMerge(t *testing.T) {
	var cfg map[bool]int
	example := fixture[valueExamples](t, "values.json")
	if err := yamlfile.Read("flags", []byte("yes: 7\n<<: {<<: {true: 1.9}}"), &cfg); err != nil || cfg[true] != example.ExplicitFlag {
		t.Fatal(cfg, err)
	}
}

// yaml.v3 captures syntax in a yaml.Node value. A pointer-shaped field is
// decoded as an ordinary Go struct and must refuse unknown YAML keys.
//
//	tests: yamlfile.Read
//	behaviour: a pointer to yaml.Node is decoded as a struct and refuses unknown keys
//	ft:id=yamlfile.map_defaults.node_pointer_rejects_unknown_keys_with_and_without_merge
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestNodePointerRejectsUnknownKeysWithAndWithoutMerge(t *testing.T) {
	for _, doc := range []string{"raw: {custom: true}", "<<: {}\nraw: {custom: true}"} {
		var settings struct{ Raw *yaml.Node }
		err := yamlfile.Read("settings", []byte(doc), &settings)
		if err == nil || !strings.Contains(err.Error(), "custom") || settings.Raw != nil {
			t.Errorf("%q returned %+v, %v", doc, settings.Raw, err)
		}
	}
}

// TestTypedMergeRejectsEveryInvalidSource
//
//	tests: yamlfile.Read
//	behaviour: a merge of a scalar or a nested sequence is refused and fills nothing
//	ft:id=yamlfile.map_defaults.typed_merge_rejects_every_invalid_source
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestTypedMergeRejectsEveryInvalidSource(t *testing.T) {
	for _, example := range []struct{ doc, want string }{
		{"source: &scalar text\nmap: {<<: *scalar}", "expected a map for YAML merge"},
		{"map: {<<: [[{allowed: value}]]}", "expected a map in YAML merge"},
	} {
		var value map[string]any
		err := yamlfile.Read("settings", []byte(example.doc), &value)
		if err == nil || !strings.Contains(err.Error(), example.want) || value != nil {
			t.Fatal(value, err)
		}
	}
}

// TestPrivateAndIgnoredFieldsRejectUpdate
//
//	tests: yamlfile.Read
//	behaviour: private and dash tagged fields cannot be set, while other fields still can
//	ft:id=yamlfile.map_defaults.private_and_ignored_fields_reject_update
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestPrivateAndIgnoredFieldsRejectUpdate(t *testing.T) {
	for _, key := range []string{"private", "-"} {
		var cfg struct {
			private string
			Ignored string `yaml:"-"`
			Other   string `json:"elsewhere"`
		}
		err := yamlfile.Read("settings", []byte("<<: {}\n"+key+": value"), &cfg)
		if err == nil || cfg.private != "" || cfg.Ignored != "" {
			t.Fatal(key, cfg, err)
		}
		if err := yamlfile.Read("settings", []byte("<<: {}\nother: visible"), &cfg); err != nil || cfg.Other != "visible" {
			t.Fatal(cfg, err)
		}
	}
}

// TestNormalizedStructHonorsLegacyBareTag
//
//	tests: yamlfile.Read
//	behaviour: a bare struct tag names the field in a merge document
//	ft:id=yamlfile.map_defaults.normalized_struct_honors_legacy_bare_tag
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestNormalizedStructHonorsLegacyBareTag(t *testing.T) {
	typ := reflect.StructOf([]reflect.StructField{{Name: "Public", Type: reflect.TypeFor[string](), Tag: reflect.StructTag("legacy")}})
	var settings any = reflect.New(typ).Interface()
	if err := yamlfile.Read("settings", []byte("<<: {}\nlegacy: present"), &settings); err != nil || reflect.ValueOf(settings).Elem().FieldByName("Public").String() != "present" {
		t.Fatal(settings, err)
	}
}

// TestKeysDifferingOnlyByYAMLTypeFromMergeSequence
//
//	tests: yamlfile.Read
//	behaviour: merged string and int keys with one spelling stay separate
//	ft:id=yamlfile.map_defaults.keys_differing_only_by_yaml_type_from_merge_sequence
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestKeysDifferingOnlyByYAMLTypeFromMergeSequence(t *testing.T) {
	var data map[any]string
	example := fixture[valueExamples](t, "values.json")
	err := yamlfile.Read("settings", []byte("<<: [{'1': text}, {1: integer}]"), &data)
	if err != nil || data["1"] != "text" || data[example.ExplicitKey] != "integer" {
		t.Fatal(data, err)
	}
}

type legacyRecord struct{ Captured string }

// Read a mapping with yaml.v3's callback-style unmarshaler.
func (record *legacyRecord) UnmarshalYAML(decode func(any) error) error {
	var values map[string]string
	if err := decode(&values); err != nil {
		return err
	}
	record.Captured = values["external"]
	return nil
}

// TestNormalizationDelegatesLegacyMappings
//
//	tests: yamlfile.Read
//	behaviour: a callback style unmarshaler receives its mapping in a merge document
//	ft:id=yamlfile.map_defaults.normalization_delegates_legacy_mappings
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestNormalizationDelegatesLegacyMappings(t *testing.T) {
	var cfg struct{ Record legacyRecord }
	if err := yamlfile.Read("settings", []byte("<<: {}\nrecord: {external: accepted}"), &cfg); err != nil || cfg.Record.Captured != "accepted" {
		t.Fatal(cfg, err)
	}
}

// TestQuotedMergeSpellingIsAnOrdinaryKey
//
//	tests: yamlfile.Read
//	behaviour: a quoted merge operator is an ordinary key
//	ft:id=yamlfile.map_defaults.quoted_merge_spelling_is_an_ordinary_key
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestQuotedMergeSpellingIsAnOrdinaryKey(t *testing.T) {
	values := map[string]string{"original": "keep"}
	if err := yamlfile.Read("settings", []byte("'<<': ordinary"), &values); err != nil || values["<<"] != "ordinary" || values["original"] != "keep" {
		t.Fatal(values, err)
	}
}

// TestExactScalarTypesAtIntegerKindBoundaries
//
//	tests: yamlfile.Read
//	behaviour: whole floats fill signed ints and a fraction is refused for uintptr
//	ft:id=yamlfile.map_defaults.exact_scalar_types_at_integer_kind_boundaries
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestExactScalarTypesAtIntegerKindBoundaries(t *testing.T) {
	var signed struct{ Count int64 }
	if err := yamlfile.Read("number", []byte("count: -9.0"), &signed); err != nil || signed.Count != -int64(fixture[valueExamples](t, "values.json").UpdatedCount) {
		t.Fatal(signed, err)
	}
	if err := yamlfile.Read("number", []byte("count: !!float -9"), &signed); err != nil || signed.Count != -int64(fixture[valueExamples](t, "values.json").UpdatedCount) {
		t.Fatal(signed, err)
	}
	var address struct{ Value uintptr }
	if err := yamlfile.Read("number", []byte("value: 2.5"), &address); err == nil {
		t.Fatal("fraction accepted as uintptr")
	}
}

// TestSequenceNormalizesEffectiveEntriesAndChecksArraySeeds
//
//	tests: yamlfile.Read
//	behaviour: array seeds are type checked and merges inside sequences take effect
//	ft:id=yamlfile.map_defaults.sequence_normalizes_effective_entries_and_checks_array_seeds
//	ft:role=correctness
//	ft:inputs=fixture:testdata/values.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestSequenceNormalizesEffectiveEntriesAndChecksArraySeeds(t *testing.T) {
	type settings struct{ Entries any }
	var cfg struct{ Rows [singleton]settings }
	cfg.Rows[first].Entries = map[int]int{singleton: singleton}
	for _, raw := range []string{"rows: [{entries: {1: 1.5}}]", "rows: [{entries: {1: 1.0}}, {}]"} {
		err := yamlfile.Read("settings", []byte(raw), &cfg)
		if err == nil || cfg.Rows[first].Entries.(map[int]int)[singleton] != singleton {
			t.Fatal(raw, cfg, err)
		}
	}
	var result []map[bool]int
	example := fixture[valueExamples](t, "values.json")
	err := yamlfile.Read("settings", []byte("[{yes: 7, <<: {true: 2.5}}]"), &result)
	if err != nil || len(result) != singleton || result[first][true] != example.ExplicitFlag {
		t.Fatal(result, err)
	}
}

// TestAliasesAndBinaryKeysResolveToTheirDestinationNames
//
//	tests: yamlfile.Read
//	behaviour: alias and binary keys resolve to field names and collide with plain spellings
//	ft:id=yamlfile.map_defaults.aliases_and_binary_keys_resolve_to_their_destination_names
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestAliasesAndBinaryKeysResolveToTheirDestinationNames(t *testing.T) {
	for _, key := range []string{"!!binary dGFyZ2V0", "*label"} {
		raw := "<<: {}\nsource: &label target\n" + key + ": selected"
		var fields struct{ Source, Target string }
		if err := yamlfile.Read("settings", []byte(raw), &fields); err != nil || fields.Target != "selected" {
			t.Fatal(key, fields, err)
		}
		var mapping map[string]string
		if err := yamlfile.Read("settings", []byte(raw+"\ntarget: duplicate"), &mapping); err == nil || !strings.Contains(err.Error(), "same key") {
			t.Fatal(key, mapping, err)
		}
	}
}

// TestInlineMapValidatesExistingDynamicEntries
//
//	tests: yamlfile.Read
//	behaviour: an existing typed map in an inline map refuses a fraction, even under an empty key
//	ft:id=yamlfile.map_defaults.inline_map_validates_existing_dynamic_entries
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestInlineMapValidatesExistingDynamicEntries(t *testing.T) {
	type config struct {
		Extra map[string]any `yaml:",inline"`
	}
	for _, key := range []string{"", "service"} {
		existing := map[int]int{singleton: singleton}
		settings := config{Extra: map[string]any{key: existing}}
		raw := fmt.Sprintf("%q: {1: 1.5}", key)
		err := yamlfile.Read("settings", []byte(raw), &settings)
		if err == nil || !strings.Contains(err.Error(), "cannot be represented exactly") || existing[singleton] != singleton {
			t.Fatal(key, settings, err)
		}
	}
}

// TestNormalizationBudgetGrowsWithInput
//
//	tests: yamlfile.Read
//	behaviour: a merge document larger than the minimum budget is still read
//	ft:id=yamlfile.map_defaults.normalization_budget_grows_with_input
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestNormalizationBudgetGrowsWithInput(t *testing.T) {
	// Parsing this many ordinary values exceeds the small-document allowance by
	// itself. A sufficiently large document must receive its per-node allowance.
	rows := policy.Int("yaml-normalization-minimum-steps") + singleton
	raw := "<<: {}\nvalues:\n" + strings.Repeat("  - item\n", rows)
	var settings struct{ Values []string }
	if err := yamlfile.Read("settings", []byte(raw), &settings); err != nil || len(settings.Values) != rows {
		t.Fatal(len(settings.Values), err)
	}
}

// TestOnlyImmediateInlineMapOwnsUnmatchedKeys
//
//	tests: yamlfile.Read
//	behaviour: an inline map nested in an inline struct does not take unknown keys
//	ft:id=yamlfile.map_defaults.only_immediate_inline_map_owns_unmatched_keys
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestOnlyImmediateInlineMapOwnsUnmatchedKeys(t *testing.T) {
	type nested struct {
		Extra map[string]string `yaml:",inline"`
	}
	type config struct {
		Nested nested `yaml:",inline"`
	}
	for _, raw := range []string{"unknown: value", "<<: {}\nunknown: value"} {
		var cfg config
		err := yamlfile.Read("settings", []byte(raw), &cfg)
		if err == nil || !strings.Contains(err.Error(), "unknown") || cfg.Nested.Extra != nil {
			t.Fatal(raw, cfg, err)
		}
	}
}

// TestMergeTagNeedsItsDefinedSpelling
//
//	tests: yamlfile.Read
//	behaviour: a merge tag on another spelling is an ordinary key
//	ft:id=yamlfile.map_defaults.merge_tag_needs_its_defined_spelling
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestMergeTagNeedsItsDefinedSpelling(t *testing.T) {
	original := map[string]string{"keep": "old"}
	err := yamlfile.Read("settings", []byte("!!merge other: ordinary"), &original)
	if err != nil || original["other"] != "ordinary" || original["keep"] != "old" {
		t.Fatal(original, err)
	}
}
