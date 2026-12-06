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

func TestSeededRawNodeRetainsNullSyntax(t *testing.T) {
	var root struct{ Raw yaml.Node }
	if err := yamlfile.Read("node", []byte("<<: {}\nraw: null"), &root); err != nil {
		t.Fatal(err)
	}
	if root.Raw.Kind != yaml.ScalarNode || root.Raw.ShortTag() != "!!null" {
		t.Fatal(root.Raw)
	}
}

func TestPointerSeedValidatesDynamicKeyAndValueTypes(t *testing.T) {
	type settings struct{ Entries any }
	original := map[int]int{singleton: singleton}
	cfg := struct{ Settings *settings }{&settings{Entries: original}}
	err := yamlfile.Read("settings", []byte("settings: {entries: {1: 1.5}}"), &cfg)
	if err == nil || !strings.Contains(err.Error(), "cannot be represented exactly") || cfg.Settings.Entries.(map[int]int)[singleton] != singleton {
		t.Fatal(cfg, err)
	}
}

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

func TestExplicitValueOverridesNestedMerge(t *testing.T) {
	var cfg map[bool]int
	example := fixture[valueExamples](t, "values.json")
	if err := yamlfile.Read("flags", []byte("yes: 7\n<<: {<<: {true: 1.9}}"), &cfg); err != nil || cfg[true] != example.ExplicitFlag {
		t.Fatal(cfg, err)
	}
}

// yaml.v3 captures syntax in a yaml.Node value. A pointer-shaped field is
// decoded as an ordinary Go struct and must refuse unknown YAML keys.
func TestNodePointerRejectsUnknownKeysWithAndWithoutMerge(t *testing.T) {
	for _, doc := range []string{"raw: {custom: true}", "<<: {}\nraw: {custom: true}"} {
		var settings struct{ Raw *yaml.Node }
		err := yamlfile.Read("settings", []byte(doc), &settings)
		if err == nil || !strings.Contains(err.Error(), "custom") || settings.Raw != nil {
			t.Errorf("%q returned %+v, %v", doc, settings.Raw, err)
		}
	}
}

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

func TestNormalizedStructHonorsLegacyBareTag(t *testing.T) {
	typ := reflect.StructOf([]reflect.StructField{{Name: "Public", Type: reflect.TypeFor[string](), Tag: reflect.StructTag("legacy")}})
	var settings any = reflect.New(typ).Interface()
	if err := yamlfile.Read("settings", []byte("<<: {}\nlegacy: present"), &settings); err != nil || reflect.ValueOf(settings).Elem().FieldByName("Public").String() != "present" {
		t.Fatal(settings, err)
	}
}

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

func TestNormalizationDelegatesLegacyMappings(t *testing.T) {
	var cfg struct{ Record legacyRecord }
	if err := yamlfile.Read("settings", []byte("<<: {}\nrecord: {external: accepted}"), &cfg); err != nil || cfg.Record.Captured != "accepted" {
		t.Fatal(cfg, err)
	}
}

func TestQuotedMergeSpellingIsAnOrdinaryKey(t *testing.T) {
	values := map[string]string{"original": "keep"}
	if err := yamlfile.Read("settings", []byte("'<<': ordinary"), &values); err != nil || values["<<"] != "ordinary" || values["original"] != "keep" {
		t.Fatal(values, err)
	}
}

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

func TestMergeTagNeedsItsDefinedSpelling(t *testing.T) {
	original := map[string]string{"keep": "old"}
	err := yamlfile.Read("settings", []byte("!!merge other: ordinary"), &original)
	if err != nil || original["other"] != "ordinary" || original["keep"] != "old" {
		t.Fatal(original, err)
	}
}
