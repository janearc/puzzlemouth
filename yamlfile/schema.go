package yamlfile

import (
	"bytes"
	"encoding/json/v2"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// Schema is a compiled JSON Schema for YAML documents. NewSchema checks it.
// Local references are supported; external references are refused without IO.
type Schema struct{ compiled *jsonschema.Schema }

// NewSchema compiles raw JSON once. name identifies it in diagnostics and
// resolves local references; it does not name a file to open or a URL to fetch.
func NewSchema(name string, raw []byte) (*Schema, error) {
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	// a loader for no scheme: a reference out of the schema is refused
	// as jsonschema's UnsupportedURLSchemeError, and nothing is read.
	compiler.UseLoader(jsonschema.SchemeURLLoader{})
	if err = compiler.AddResource(name, document); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	compiled, err := compiler.Compile(name)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	return &Schema{compiled}, nil
}

// Read checks one YAML document against the schema and returns its syntax
// tree, retaining lines for domain-specific checks. It refuses duplicate keys,
// non-JSON values, and additional documents. No input or output is mutated.
func (schema *Schema) Read(name string, raw []byte) (*yaml.Node, error) {
	if schema == nil || schema.compiled == nil {
		return nil, fmt.Errorf("%s: no compiled schema", name)
	}
	var node yaml.Node
	if err := Read(name, raw, &node); err != nil {
		return nil, err
	}
	if len(node.Content) != 1 {
		return nil, fmt.Errorf("%s: expected one document", name)
	}
	if err := plainKeys(name, node.Content[0]); err != nil {
		return nil, err
	}
	var value any
	if err := node.Decode(&value); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	encoded, err := json.Marshal(value)
	if err != nil {
		return nil, fmt.Errorf("%s: YAML must contain JSON-compatible "+
			"values: %w", name, err)
	}
	value, err = jsonschema.UnmarshalJSON(bytes.NewReader(encoded))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err = schema.compiled.Validate(value); err != nil {
		return nil, schemaRefusal(name, node.Content[0], err)
	}
	return &node, nil
}

// plainKeys refuses, at its line, a mapping key in the YAML that would not
// be the same member in the JSON the schema checks: one that is not a
// plain string, YAML's merge key <<, or a key written twice.
//
// Decoding keeps one of two keys and drops the other without a word,
// and a merge key brings in keys the file does not show. So the keys are
// checked on the syntax tree, before anything is decoded.
func plainKeys(name string, node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := 0; i+1 < len(node.Content); i += 2 {
			key := node.Content[i]
			plain := key.Kind == yaml.ScalarNode &&
				key.Tag == "!!str" && key.Value != "<<"
			if !plain {
				return fmt.Errorf("%s:%d: keys must be "+
					"explicit strings", name, key.Line)
			}
			if seen[key.Value] {
				return fmt.Errorf("%s:%d: key %q is repeated",
					name, key.Line, key.Value)
			}
			seen[key.Value] = true
		}
	}
	for _, child := range node.Content {
		if err := plainKeys(name, child); err != nil {
			return err
		}
	}
	return nil
}

// schemaRefusal is a failed validation as file:line:column: err, at the
// first value that failed. jsonschema says where as a path through the
// JSON it was given, which a person cannot find in the YAML they wrote.
//
// Where the YAML has no node at the whole path, it is the nearest one it
// has, and the error says so. An error that is not a validation's is
// file: err.
func schemaRefusal(name string, root *yaml.Node, err error) error {
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return fmt.Errorf("%s: %w", name, err)
	}
	first := invalid
	for len(first.Causes) > 0 {
		first = first.Causes[0]
	}
	path := first.InstanceLocation
	at, whole := nodeAt(root, path)
	if !whole {
		where := "/" + strings.Join(path, "/")
		return fmt.Errorf("%s:%d:%d: the nearest the file has to "+
			"%s: %w", name, at.Line, at.Column, where, err)
	}
	return fmt.Errorf("%s:%d:%d: %w", name, at.Line, at.Column, err)
}

// nodeAt is the node at path under node, and true. Where some piece of
// path is not there, it is the deepest node on the way that is, and
// false. A piece is a mapping's key or a sequence's index.
func nodeAt(node *yaml.Node, path []string) (*yaml.Node, bool) {
	for _, piece := range path {
		next, found := child(node, piece)
		if !found {
			return node, false
		}
		node = next
	}
	return node, true
}

// child is the node under piece, and whether there is one: a mapping's
// value for the key piece, or a sequence's item at the index piece.
func child(node *yaml.Node, piece string) (*yaml.Node, bool) {
	switch node.Kind {
	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i].Value == piece {
				return node.Content[i+1], true
			}
		}
	case yaml.SequenceNode:
		index, err := strconv.Atoi(piece)
		if err == nil && index >= 0 && index < len(node.Content) {
			return node.Content[index], true
		}
	}
	return nil, false
}
