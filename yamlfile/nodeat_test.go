// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//ninja:vow dojo Malformed library nodes, direct conversion failures, and precise expansion-step boundaries require adapter-level inputs.
package yamlfile

import (
	_ "embed"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"gopkg.in/yaml.v3"
)

// nodeAt follows keys and indexes to the node a path names, and says
// whether it got there; where it did not, it gives the deepest node it
// reached, which is where an error points.
//
//	tests: nodeAt
//	behaviour: a path gives its node, or the deepest node reached and false
//	ft:id=yamlfile.nodeat.node_at_says_whether_it_found_the_path
//	ft:role=correctness
//	ft:inputs=fixture:testdata/diagnostic-paths.json;inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-11-07
func TestNodeAtSaysWhetherItFoundThePath(t *testing.T) {
	var doc yaml.Node
	raw := "scene:\n  count: 1\n  stars:\n    - a\n    - b\n"
	if err := yaml.Unmarshal([]byte(raw), &doc); err != nil {
		t.Fatal(err)
	}
	root := doc.Content[first]
	var cases []struct {
		Path  []string
		Line  int
		Value string
		Whole bool
	}
	if err := json.Unmarshal(diagnosticPaths, &cases); err != nil {
		t.Fatal(err)
	}
	for _, each := range cases {
		at, whole := nodeAt(root, each.Path)
		if whole != each.Whole || at.Line != each.Line ||
			at.Value != each.Value {
			t.Errorf("%q: line %d %q %v", each.Path, at.Line, at.Value,
				whole)
		}
	}
}

// TestSchemaDiagnosticAnchorsAndWrappedErrors
//
//	tests: schemaRefusal
//	behaviour: a refusal is anchored at the nearest node and still wraps its cause
//	ft:id=yamlfile.nodeat.schema_diagnostic_anchors_and_wrapped_errors
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestSchemaDiagnosticAnchorsAndWrappedErrors(t *testing.T) {
	var document yaml.Node
	if err := yaml.Unmarshal([]byte("\n\n\n  key: value"), &document); err != nil {
		t.Fatal(err)
	}
	node := document.Content[first]
	cause := errors.New("input unavailable")
	if err := schemaRefusal("sample", node, cause); !errors.Is(err, cause) || err.Error() != "sample: input unavailable" {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path []string
		want string
	}{{nil, "sample:4:3:"}, {[]string{"missing", "leaf"}, "sample:4:3: the nearest the file has to /missing/leaf:"}} {
		invalid := &jsonschema.ValidationError{SchemaURL: "urn:test", InstanceLocation: tc.path, ErrorKind: &kind.FalseSchema{}}
		err := schemaRefusal("sample", node, invalid)
		if !strings.HasPrefix(err.Error(), tc.want) || !errors.Is(err, invalid) || tc.path == nil && strings.Contains(err.Error(), "nearest") {
			t.Fatal(tc, err)
		}
	}
}

//go:embed testdata/diagnostic-paths.json
var diagnosticPaths []byte

// TestSeededDecoderReportsUnconvertibleKeys
//
//	tests: typeCheck.decodeStruct, typeCheck.decodeEntries
//	behaviour: a key that cannot be decoded is returned as an error
//	ft:id=yamlfile.nodeat.seeded_decoder_reports_unconvertible_keys
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestSeededDecoderReportsUnconvertibleKeys(t *testing.T) {
	var tree yaml.Node
	if err := yaml.Unmarshal([]byte("? [a,b]\n: 1"), &tree); err != nil {
		t.Fatal(err)
	}
	check := typeCheck{fields: make(map[reflect.Type]map[string]yamlField)}
	value := struct {
		Fields map[string]int `yaml:",inline"`
	}{map[string]int{}}
	if err := check.decodeStruct(tree.Content[first], reflect.ValueOf(&value).Elem()); err == nil || !strings.Contains(err.Error(), "invalid field name") {
		t.Fatal(err)
	}
	mapping := map[int]int{}
	if err := check.decodeEntries(tree.Content[first], reflect.ValueOf(mapping)); err == nil || !strings.Contains(err.Error(), "cannot unmarshal") {
		t.Fatal(err)
	}
}

// TestMergeBudgetStopsAtEveryBoundary
//
//	tests: typeCheck.value
//	behaviour: every budget short of the need reports exhaustion exactly once
//	ft:id=yamlfile.nodeat.merge_budget_stops_at_every_boundary
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestMergeBudgetStopsAtEveryBoundary(t *testing.T) {
	var tree yaml.Node
	if err := yaml.Unmarshal([]byte("explicit: 1\n<<: {other: 2}"), &tree); err != nil {
		t.Fatal(err)
	}
	// Each explicit scalar pair visits its key and value in addition to the mapping pass.
	const neededSteps = 7   // defined by traversing this specific two-entry merge
	const singleRefusal = 1 // defined by the contract to report exhaustion only once
	for budget := range neededSteps {
		check := typeCheck{normalize: true, budget: budget}
		check.value(tree.Content[first], reflect.TypeFor[map[string]int](), reflect.Value{})
		if len(check.errors) != singleRefusal || !strings.Contains(check.errors[first], "excessive YAML alias expansion") {
			t.Errorf("budget %d: %v", budget, check.errors)
		}
	}
}

// TestNormalizationRefusesNonJSONLeaf
//
//	tests: exactValues
//	behaviour: a decoded value with no JSON form is an error
//	ft:id=yamlfile.nodeat.normalization_refuses_non_json_leaf
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestNormalizationRefusesNonJSONLeaf(t *testing.T) {
	if _, err := exactValues(&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str"}, map[int]int{}); err == nil {
		t.Fatal("non-JSON mapping accepted")
	}
}

// TestExhaustedBudgetStopsBeforeConversion
//
//	tests: typeCheck.value
//	behaviour: with no budget left, only exhaustion is reported, not the bad conversion
//	ft:id=yamlfile.nodeat.exhausted_budget_stops_before_conversion
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestExhaustedBudgetStopsBeforeConversion(t *testing.T) {
	checker := typeCheck{normalize: true, budget: exhausted}
	node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!float", Value: "1.9"}
	checker.value(node, reflect.TypeFor[int](), reflect.Value{})
	if strings.Join(checker.errors, "\n") != "line 0: excessive YAML alias expansion" {
		t.Fatal(checker.errors)
	}
}

// TestExhaustedBudgetStopsBeforeMappingKey
//
//	tests: typeCheck.mapping
//	behaviour: with no budget left, no mapping key is read or kept
//	ft:id=yamlfile.nodeat.exhausted_budget_stops_before_mapping_key
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestExhaustedBudgetStopsBeforeMappingKey(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("bad: text"), &doc); err != nil {
		t.Fatal(err)
	}
	checker := typeCheck{normalize: true, budget: exhausted}
	var content []*yaml.Node
	checker.mapping(doc.Content[first], reflect.TypeFor[map[int]int](), reflect.Value{}, nil, &content)
	if strings.Join(checker.errors, "\n") != "line 1: excessive YAML alias expansion" || content != nil {
		t.Fatal(checker.errors, content)
	}
}

// TestMergeSizeCountsSyntaxAndLooksOnlyAtMapKeys
//
//	tests: mergeSize
//	behaviour: every syntax node is counted and a merge is seen only in key position
//	ft:id=yamlfile.nodeat.merge_size_counts_syntax_and_looks_only_at_map_keys
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestMergeSizeCountsSyntaxAndLooksOnlyAtMapKeys(t *testing.T) {
	for _, example := range []struct {
		doc    string
		nodes  []string
		merged bool
	}{
		{"outer: [<<]", []string{"root", "key", "sequence", "scalar"}, false},
		{"outer: {value: <<}", []string{"root", "key", "map", "key", "scalar"}, false},
		{"outer: {<<: {key: value}}", []string{"root", "key", "map", "merge", "map", "key", "value"}, true},
	} {
		var tree yaml.Node
		if err := yaml.Unmarshal([]byte(example.doc), &tree); err != nil {
			t.Fatal(err)
		}
		count, merged := mergeSize(tree.Content[first])
		if count != len(example.nodes) || merged != example.merged {
			t.Fatal(example.doc, count, merged)
		}
	}
}

// TestExhaustedBudgetSkipsInvalidMergeSource
//
//	tests: typeCheck.merge
//	behaviour: with no budget left, an invalid merge source adds no second error
//	ft:id=yamlfile.nodeat.exhausted_budget_skips_invalid_merge_source
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestExhaustedBudgetSkipsInvalidMergeSource(t *testing.T) {
	var tree yaml.Node
	if err := yaml.Unmarshal([]byte("not a mapping"), &tree); err != nil {
		t.Fatal(err)
	}
	check := typeCheck{normalize: true, budget: exhausted}
	var content []*yaml.Node
	check.merge(tree.Content[first], reflect.TypeFor[map[string]int](), reflect.Value{}, nil, &content)
	if strings.Join(check.errors, "\n") != "line 1: excessive YAML alias expansion" || content != nil {
		t.Fatal(check.errors, content)
	}
}

// TestOnlyOverlappingKeySpellingsReceiveAliases
//
//	tests: distinguishKeys
//	behaviour: only the second of two keys with one spelling becomes an alias
//	ft:id=yamlfile.nodeat.only_overlapping_key_spellings_receive_aliases
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestOnlyOverlappingKeySpellingsReceiveAliases(t *testing.T) {
	var doc yaml.Node
	if err := yaml.Unmarshal([]byte("'1': first\n1: second\nother: third"), &doc); err != nil {
		t.Fatal(err)
	}
	content := doc.Content[first].Content
	textKey := content[first]
	numericKey := content[nodesPerEntry]
	otherKeyIndex := len(content) - nodesPerEntry
	otherKey := content[otherKeyIndex]
	distinguishKeys(content)
	alias := content[nodesPerEntry]
	if content[first] != textKey || content[otherKeyIndex] != otherKey || alias.Kind != yaml.AliasNode || alias.Alias != numericKey || alias.Line != numericKey.Line || alias.Column != numericKey.Column {
		t.Fatal(content)
	}
}

type fieldKeyProbe struct {
	key  yaml.Node
	text string
	err  error
}

// Record the result so the complete text-key path remains observable in the allocation check.
func (probe *fieldKeyProbe) read() { probe.text, probe.err = stringKey(&probe.key) }

// TestPlainFieldKeyReusesItsText
//
//	tests: stringKey
//	behaviour: a plain string key is returned without allocating
//	ft:id=yamlfile.nodeat.plain_field_key_reuses_its_text
//	ft:role=hot-path
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestPlainFieldKeyReusesItsText(t *testing.T) {
	var probe fieldKeyProbe
	probe.key = yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "service"}
	const measurementRuns = 1 // defined by the allocation test's single measured call after warm-up
	if allocated := testing.AllocsPerRun(measurementRuns, probe.read); allocated != emptyCount || probe.text != probe.key.Value || probe.err != nil {
		t.Fatalf("%q %v; %.0f allocations", probe.text, probe.err, allocated)
	}
}
