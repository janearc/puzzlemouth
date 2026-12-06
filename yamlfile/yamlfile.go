// Package yamlfile reads YAML data files into Go values. Struct fields and
// their yaml tags describe the expected shape. Package config reads tool
// settings.
//
// Read applies a file as one update. Unknown fields, duplicate mapping keys,
// invalid syntax and values that would lose information cause the complete
// update to fail. Integer fields require an exact conversion, and null needs
// a destination that can represent it. Errors identify the file and include
// source lines when the YAML parser supplies them.
package yamlfile

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"reflect"
	"strings"

	"github.com/janearc/puzzlemouth/internal/defaults"
	"github.com/janearc/puzzlemouth/internal/policy"
	"gopkg.in/yaml.v3"
)

// Read applies one YAML document in raw to into. The name identifies the source
// in diagnostics. The caller supplies the bytes and any defaults. Empty and
// comment-only streams leave the destination untouched. A nil destination or a
// second document, including an empty or malformed one, is an error.
//
// Struct fields use their yaml tags or, by default, their lowercase Go names.
// The "-" tag excludes a field. An unknown field, duplicate mapping key,
// incompatible value or syntax error rejects the update. Read reports multiple
// errors when the YAML decoder can continue. It names the file once and gives
// source lines when available. The destination stays unchanged on failure.
//
// An omitted key retains its default, including inside an existing map entry.
// String fields preserve scalar spellings such as yes and 010. Integer fields
// require an exact conversion. Null is accepted only where the destination can
// represent it.
//
// Read detaches mutable defaults before decoding. Shared references keep their
// relationships, including overlapping slice views with distinct lengths and
// capacities. An opaque mutable default that cannot be detached is refused.
func Read[File any](name string, raw []byte, into *File) error {
	if into == nil {
		return fmt.Errorf("%s: there is nowhere to read the file into",
			name)
	}
	if len(raw) == emptyCount {
		return nil
	}
	tree, err := readDocument(name, raw)
	if tree == nil {
		return err
	}
	work, commit, err := defaults.Stage(into)
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	if dst, ok := any(work).(*yaml.Node); ok {
		*dst = *tree
	} else if err := decodeDocument(tree, raw, work); err != nil {
		return &refused{name: name, why: reasons(err), err: err}
	}
	commit()
	return nil
}

// first is the first place in a list. It's defined.
const first = 0

// Extract individual YAML diagnostics, preserving source lines when available.
func reasons(err error) []string {
	var typed *yaml.TypeError
	if errors.As(err, &typed) {
		return typed.Errors
	}
	return []string{strings.TrimPrefix(err.Error(), "yaml: ")}
}

// Group diagnostics under the file name. A decoder failure keeps its cause
// so callers can recover a yaml.TypeError with errors.As.
type refused struct {
	name string
	why  []string
	err  error // the library's error, or nil
}

// Error is the file's name, then each reason indented under it.
func (file *refused) Error() string {
	return file.name + ":\n  " + strings.Join(file.why, "\n  ")
}

// Unwrap is the YAML library's error, or nil for a refusal of Read's own.
//
//ninja:vow waste errors.Unwrap and errors.As dispatch this standard method through an interface.
func (file *refused) Unwrap() error { return file.err }

// Parse a single document and preserve the source position of an unwanted second document.
func readDocument(name string, raw []byte) (*yaml.Node, error) {
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var tree yaml.Node
	err := decoder.Decode(&tree)
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, &refused{name: name, why: reasons(err), err: err}
	}
	var second yaml.Node
	err = decoder.Decode(&second)
	if err == nil {
		why := fmt.Sprintf("line %d: a second document; a file holds "+
			"one", second.Content[first].Line)
		return nil, &refused{name: name, why: []string{why}}
	}
	if !errors.Is(err, io.EOF) {
		return nil, &refused{name: name, why: reasons(err), err: err}
	}
	return &tree, nil
}

// Use the normal typed decoder unless merges or staged map entries require a common effective tree.
func decodeDocument[File any](tree *yaml.Node, raw []byte, work *File) error {
	check := typeCheck{fields: make(map[reflect.Type]map[string]yamlField)}
	root := tree.Content[first]
	size, merged := mergeSize(root)
	dst := reflect.ValueOf(work).Elem()
	seeded := hasMapDefaults(dst, make(map[any]bool))
	var err error
	if merged || seeded {
		err = check.decodeEffective(root, dst, seeded, size)
	} else {
		typed := yaml.NewDecoder(bytes.NewReader(raw))
		typed.KnownFields(true)
		err = typed.Decode(work)
		if err == nil {
			check.value(root, reflect.TypeFor[File](), reflect.Value{})
		}
	}
	if len(check.errors) != emptyCount {
		return &yaml.TypeError{Errors: check.errors}
	}
	return err
}

// Validate and decode the same effective mapping so key collisions follow the destination Go type.
func (check *typeCheck) decodeEffective(root *yaml.Node, dst reflect.Value, seeded bool, size int) error {
	// Resolve merge precedence in the declared Go key type so validation and
	// decoding use the same effective entries and source lines.
	check.normalize = true
	check.budget = max(policy.Int("yaml-normalization-minimum-steps"), size*policy.Int("yaml-normalization-steps-per-node"))
	root = check.value(root, dst.Type(), dst)
	if len(check.errors) != emptyCount {
		return nil
	}
	if seeded {
		return check.decodeSeeded(root, dst)
	}
	return root.Decode(dst.Addr().Interface())
}
