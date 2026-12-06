package yamlfile

import (
	"bytes"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"github.com/santhosh-tekuri/jsonschema/v6"
	"gopkg.in/yaml.v3"
)

// Schema holds a compiled JSON Schema for validating YAML documents. References
// within the supplied schema are supported. External references are refused
// without reading a file or making a network request.
//
//ninja:vow practice Consumers can store their compiled validation schema and reuse it across YAML documents.
type Schema struct{ compiled *jsonschema.Schema }

// NewSchema compiles a JSON Schema from raw. The name identifies the schema
// in diagnostics and supplies the base for resolving its local references.
//
//ninja:vow practice Downstream programs compile their application-specific schema through this public constructor.
func NewSchema(name string, raw []byte) (*Schema, error) {
	document, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	compiler := jsonschema.NewCompiler()
	// Register no URL schemes so external references yield UnsupportedURLSchemeError
	// without performing I/O.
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

// Read validates one YAML document and returns its syntax tree with source
// positions intact. It refuses duplicate keys, non-JSON values and additional
// documents, and leaves the input untouched.
//
//ninja:vow practice Downstream validators read their YAML files through the compiled schema.
func (schema *Schema) Read(name string, raw []byte) (*yaml.Node, error) {
	if schema == nil || schema.compiled == nil {
		return nil, fmt.Errorf("%s: no compiled schema", name)
	}
	var node yaml.Node
	if err := Read(name, raw, &node); err != nil {
		return nil, err
	}
	if len(node.Content) != rootsPerDocument {
		return nil, fmt.Errorf("%s: expected one document", name)
	}
	if err := plainKeys(name, node.Content[first]); err != nil {
		return nil, err
	}
	var value any
	if err := node.Decode(&value); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	value, err := exactValues(node.Content[first], value)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	if err = schema.compiled.Validate(value); err != nil {
		return nil, schemaRefusal(name, node.Content[first], err)
	}
	return &node, nil
}

// Check keys on the syntax tree, before decoding can collapse duplicates or
// expand merges. Schema object keys must be explicit strings. The spelling
// "<<" is reserved even when quoted. Report a refusal at the key itself.
func plainKeys(name string, node *yaml.Node) error {
	if node.Kind == yaml.MappingNode {
		seen := map[string]bool{}
		for i := first; i < len(node.Content); i += nodesPerEntry {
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

// Find the source line and column for the first validation failure. When its
// instance path extends beyond the YAML tree, report the closest node and
// include the missing path. Other errors carry only the document name.
func schemaRefusal(name string, root *yaml.Node, err error) error {
	var invalid *jsonschema.ValidationError
	if !errors.As(err, &invalid) {
		return fmt.Errorf("%s: %w", name, err)
	}
	leaf := invalid
	for len(leaf.Causes) > emptyCount {
		leaf = leaf.Causes[first]
	}
	path := leaf.InstanceLocation
	at, whole := nodeAt(root, path)
	if !whole {
		where := "/" + strings.Join(path, "/")
		return fmt.Errorf("%s:%d:%d: the nearest the file has to "+
			"%s: %w", name, at.Line, at.Column, where, err)
	}
	return fmt.Errorf("%s:%d:%d: %w", name, at.Line, at.Column, err)
}

// Follow mapping keys and sequence indexes. Return the deepest node reached
// and whether the complete path exists.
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

// Look up one mapping key or sequence index. Return nil and false when it is absent.
func child(node *yaml.Node, piece string) (*yaml.Node, bool) {
	switch node.Kind {
	case yaml.MappingNode:
		for i := first; i < len(node.Content); i += nodesPerEntry {
			if node.Content[i].Value == piece {
				return node.Content[i+valueOffset], true
			}
		}
	case yaml.SequenceNode:
		index, err := strconv.Atoi(piece)
		if err == nil && index >= first && index < len(node.Content) {
			return node.Content[index], true
		}
	}
	return nil, false
}
