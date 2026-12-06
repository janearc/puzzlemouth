package yamlfile_test

import (
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/yamlfile"
	"github.com/santhosh-tekuri/jsonschema/v6"
)

const fixtureSchema = `{
 "$schema":"https://json-schema.org/draft/2020-12/schema",
 "type":"object","additionalProperties":false,"required":["scene"],
 "properties":{"scene":{"$ref":"#/$defs/scene"}},
 "$defs":{"scene":{"type":"object","additionalProperties":false,
 "required":["count"],"properties":{"count":{"type":"integer","minimum":1,"maximum":5000}}}}
}`

func TestSchemaValidatesYAMLAndRetainsItsLines(t *testing.T) {
	schema, err := yamlfile.NewSchema("https://example.test/scene.json", []byte(fixtureSchema))
	if err != nil {
		t.Fatal(err)
	}
	const document = "scene:\n  count: 5000\n"
	node, err := schema.Read("forest.yaml", []byte(document))
	if err != nil {
		t.Fatal(err)
	}
	if node.Content[first].Content[second].Line != strings.Count(document, "\n") {
		t.Errorf("lost source line")
	}
}

func TestSchemaRejectsWrongKeysValuesAndAmbiguousDocuments(t *testing.T) {
	schema, err := yamlfile.NewSchema("https://example.test/scene.json", []byte(fixtureSchema))
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{
		"scene:\n  count: 0", "scene:\n  count: 5001", "scene:\n  count: 1.5",
		"scene:\n  count: two", "scene:\n  count: 1\n  typo: 2", "other: 1",
		"scene:\n  count: 1\n  count: 2", "scene: {count: 1}\n---\nscene: {count: 2}",
		"scene: {count: .nan}", "1: one", "scene: {<<: {count: 1}}",
	} {
		if _, err := schema.Read("bad.yaml", []byte(raw)); err == nil || !strings.Contains(err.Error(), "bad.yaml") {
			t.Errorf("%q: %v", raw, err)
		}
	}
}

func TestSchemaErrorsLocateTheInvalidValue(t *testing.T) {
	schema, _ := yamlfile.NewSchema("https://example.test/scene.json", []byte(fixtureSchema))
	_, err := schema.Read("bad.yaml", []byte("scene:\n  count: 0"))
	if err == nil || !strings.Contains(err.Error(), "bad.yaml:2:") {
		t.Fatalf("%v", err)
	}
}

// a reference out of the schema is refused by jsonschema itself: loading
// that url fails as a scheme it has no loader for, and nothing is read.
// LoadURLError does not unwrap, so its Err is looked at by hand.
func TestSchemaCannotLoadExternalFilesOrURLs(t *testing.T) {
	for _, ref := range []string{"https://example.test/private.json",
		"file:///etc/passwd"} {
		_, err := yamlfile.NewSchema("https://example.test/scene.json",
			[]byte(`{"$ref":"`+ref+`"}`))
		var loading *jsonschema.LoadURLError
		var unsupported *jsonschema.UnsupportedURLSchemeError
		if !errors.As(err, &loading) || loading.URL != ref ||
			!errors.As(loading.Err, &unsupported) {
			t.Errorf("%s: %v", ref, err)
		}
	}
}

func TestMalformedSchemaIsRefused(t *testing.T) {
	for _, raw := range []string{"[", `{"type":"typo"}`} {
		if _, err := yamlfile.NewSchema("https://example.test/scene.json", []byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestSchemaRequiresACompiledSchemaAndOneCompleteDocument(t *testing.T) {
	for _, schema := range []*yamlfile.Schema{nil, {}} {
		got, err := schema.Read("empty.yaml", []byte("ok"))
		if got != nil || err == nil || !strings.Contains(err.Error(), "no compiled schema") {
			t.Fatal(got, err)
		}
	}
	schema, err := yamlfile.NewSchema("any.json", []byte("true"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ body, want string }{
		{"# comment", "expected one document"}, {"first\n---\nsecond", "second document"}, {"{", "line"}, {"a: .inf", "JSON-compatible"}, {"x: &a [*a]", "anchor"},
	} {
		got, err := schema.Read("data.yaml", []byte(tc.body))
		if got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v %v", tc.body, got, err)
		}
	}
	if _, err := yamlfile.NewSchema("not-json", []byte("{")); err == nil || !strings.Contains(err.Error(), "not-json") {
		t.Fatal(err)
	}
}

func TestSchemaPinpointsInvalidMappingKeys(t *testing.T) {
	schema, err := yamlfile.NewSchema("any.json", []byte("true"))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ src, want string }{
		{"k: 1\nx: 2\nk: 3", "positions.yml:3: key \"k\" is repeated"},
		{"first: 1\nsecond: 2\n'<<': 3", "positions.yml:3: keys must be explicit strings"},
		{"[a,b]: value", "positions.yml:1: keys must be explicit strings"},
		{"rows:\n  - ok: first\n  - 42: problem", "positions.yml:3: keys must be explicit strings"},
		{"rows:\n  - one: first\n    one: again", "positions.yml:3: key \"one\" is repeated"},
		{"ok: 1\n  # comment\n42: value", "positions.yml:3: keys must be explicit strings"},
	} {
		node, err := schema.Read("positions.yml", []byte(tc.src))
		if node != nil || err == nil || err.Error() != tc.want {
			t.Errorf("%q: got %v", tc.src, err)
		}
	}
}

func TestNewSchemaPreservesInputAndResourceDiagnostics(t *testing.T) {
	_, err := yamlfile.NewSchema("input.json", []byte("{"))
	if !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatalf("schema input error replaced: %v", err)
	}
	_, err = yamlfile.NewSchema("https://json-schema.org/draft/2020-12/schema", []byte("true"))
	var exists *jsonschema.ResourceExistsError
	if !errors.As(err, &exists) {
		t.Fatalf("reserved schema resource accepted: %v", err)
	}
}

// Schema diagnostics locate an invalid sequence element. When an alias supplies
// the mapping, the source position is the alias and the path identifies the leaf.
func TestSchemaLocatesSequenceAndAliasFailures(t *testing.T) {
	schema, err := yamlfile.NewSchema("lists.json", []byte(`{
 "properties":{"items":{"type":"array","items":{"properties":{"count":{"type":"integer"}}}}}
 }`))
	if err != nil {
		t.Fatal(err)
	}
	for _, example := range []struct{ document, location string }{
		{"items:\n  - count: 8\n  - count: bad\n", "lists.yml:3:12:"},
		{"base: &row {count: bad}\nitems: [*row]\n", "lists.yml:2:9: the nearest the file has to /items/0/count:"},
	} {
		node, err := schema.Read("lists.yml", []byte(example.document))
		var cause *jsonschema.ValidationError
		if node != nil || !errors.As(err, &cause) || !strings.HasPrefix(err.Error(), example.location) {
			t.Errorf("%s: %v", example.document, err)
		}
	}
}

func TestSchemaKeepsSignedAndTrailingPointNumbers(t *testing.T) {
	for _, example := range []struct{ schema, document string }{
		{`{"const":-0.125}`, "-.125"},
		{`{"const":2}`, "2."},
		{`{"const":-12.5}`, "-1.25e1"},
	} {
		schema, err := yamlfile.NewSchema("number.json", []byte(example.schema))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := schema.Read("number.yml", []byte(example.document)); err != nil {
			t.Errorf("%q: %v", example.document, err)
		}
	}
}

// Numeric spelling selects a JSON type only for plain scalars. A numeric-looking
// string must still validate as a string, including values beyond float64.
func TestSchemaChecksResolvedNumericTypes(t *testing.T) {
	for _, example := range []struct{ document, kind string }{
		{"0.9e400", "number"}, {"-9e400", "number"}, {"9e400", "number"},
		{"!!str 9e400", "string"}, {"'12'", "string"}, {"false", "boolean"}, {"null", "null"}, {"12monkeys", "string"},
	} {
		schema, err := yamlfile.NewSchema("type.json", []byte(`{"type":"`+example.kind+`"}`))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := schema.Read("type.yml", []byte(example.document)); err != nil {
			t.Errorf("%s: %v", example.document, err)
		}
	}
}

func TestSchemaRefusesExponentOutsideExactNumberRange(t *testing.T) {
	schema, err := yamlfile.NewSchema("number.json", []byte(`{"minimum":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := schema.Read("number.yml", []byte("1e99999999999999999999999")); err == nil || !strings.Contains(err.Error(), "JSON-compatible number") {
		t.Fatal(err)
	}
}
