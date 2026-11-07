package yamlfile_test

import (
	"errors"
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
	node, err := schema.Read("forest.yaml", []byte("scene:\n  count: 5000\n"))
	if err != nil {
		t.Fatal(err)
	}
	if node.Content[0].Content[1].Line != 2 {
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
