package yamlfile

import (
	"errors"
	"fmt"
	"reflect"

	"gopkg.in/yaml.v3"
)

// A YAML mapping can update existing map entries inside structs and arrays.
// Sequences replace slices, so their old entries supply no defaults.
func hasMapDefaults(value reflect.Value, seen map[any]bool) bool {
	switch value.Kind() {
	case reflect.Map:
		return value.Len() != emptyCount
	case reflect.Interface:
		return mappingSeed(value.Elem())
	case reflect.Pointer:
		if value.IsNil() || seen[value.Interface()] {
			return false
		}
		seen[value.Interface()] = true
		return hasMapDefaults(value.Elem(), seen)
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() && hasMapDefaults(value.Field(i), seen) {
				return true
			}
		}
	case reflect.Array:
		switch value.Type().Elem().Kind() {
		case reflect.Array, reflect.Struct, reflect.Map, reflect.Interface, reflect.Pointer:
			for i := range value.Len() {
				if hasMapDefaults(value.Index(i), seen) {
					return true
				}
			}
		}
	}
	return false
}

// Report whether a mapping can update the concrete type already stored in an
// interface. Other types use the ordinary dynamic YAML decoder.
func mappingSeed(value reflect.Value) bool {
	if !value.IsValid() {
		return false
	}
	typ := value.Type()
	var seen map[reflect.Type]bool
	for typ.Kind() == reflect.Pointer {
		// Named pointer types can form cycles even when the value is nil.
		if typ.Name() != "" {
			if seen[typ] {
				return false
			}
			if seen == nil {
				seen = make(map[reflect.Type]bool)
			}
			seen[typ] = true
		}
		typ = typ.Elem()
	}
	return typ.Kind() == reflect.Map || typ.Kind() == reflect.Struct
}

// Start each mapping update with its staged defaults. Delegate scalar
// conversion and custom unmarshaling to yaml.v3.
func (check *typeCheck) decodeSeeded(node *yaml.Node, dst reflect.Value) error {
	switch node.Kind {
	case yaml.MappingNode, yaml.SequenceNode:
		return check.decodeContainer(node, dst)
	default:
		return node.Decode(dst.Addr().Interface())
	}
}

// Overlay mappings and sequences only where the destination has defaults to preserve.
func (check *typeCheck) decodeContainer(node *yaml.Node, dst reflect.Value) error {
	target := dst
	for target.Kind() == reflect.Pointer && !target.IsNil() {
		target = target.Elem()
	}
	if !hasMapDefaults(target, make(map[any]bool)) || customYAML(target.Type()) || target.Type() == reflect.TypeFor[yaml.Node]() {
		return node.Decode(dst.Addr().Interface())
	}
	switch {
	case node.Kind == yaml.MappingNode && target.Kind() == reflect.Interface:
		return check.decodeInterface(node, target)
	case node.Kind == yaml.MappingNode && target.Kind() == reflect.Map:
		return check.decodeEntries(node, target)
	case node.Kind == yaml.MappingNode && target.Kind() == reflect.Struct:
		return check.decodeStruct(node, target)
	case node.Kind == yaml.SequenceNode && target.Kind() == reflect.Array && target.Len() == len(node.Content):
		var problems yaml.TypeError
		for i, child := range node.Content {
			childErr := check.decodeSeeded(child, target.Index(i))
			if err := collectTypeErrors(&problems, childErr); err != nil {
				return err
			}
		}
		if len(problems.Errors) > emptyCount {
			return &problems
		}
		return nil
	}
	return node.Decode(dst.Addr().Interface())
}

// decodeStruct applies inline readers and field updates to the staged struct.
func (check *typeCheck) decodeStruct(node *yaml.Node, dst reflect.Value) error {
	fields := check.structFields(dst.Type())
	var problems yaml.TypeError
	// Call each inline YAML unmarshaler once with the whole mapping before setting
	// ordinary fields, matching yaml.v3.
	for _, index := range check.inlineReaders[dst.Type()] {
		field := writableField(dst, index)
		fieldErr := node.Decode(field.Addr().Interface())
		if err := collectTypeErrors(&problems, fieldErr); err != nil {
			return err
		}
	}
	for i := first; i < len(node.Content); i += nodesPerEntry {
		k, val := node.Content[i], node.Content[i+valueOffset]
		name, err := stringKey(k)
		if err != nil {
			return fmt.Errorf("line %d: invalid field name: %w", k.Line, err)
		}
		field, exact := fields[name]
		if exact && name != "" {
			err = check.decodeSeeded(val, writableField(dst, field.index))
		} else {
			// Validation has already refused unknown keys. The inline map owns this key.
			inlineMap := writableField(dst, fields[""].index)
			if inlineMap.IsNil() {
				emptyMap := reflect.MakeMap(inlineMap.Type())
				inlineMap.Set(emptyMap)
			}
			err = check.decodeEntry(k, val, inlineMap)
		}
		if err := collectTypeErrors(&problems, err); err != nil {
			return err
		}
	}
	if len(problems.Errors) > emptyCount {
		return &problems
	}
	return nil
}

// writableField follows an inline field path, allocating missing embedded pointers.
func writableField(value reflect.Value, index []int) reflect.Value {
	for _, i := range index {
		for value.Kind() == reflect.Pointer {
			if value.IsNil() {
				field := reflect.New(value.Type().Elem())
				value.Set(field)
			}
			value = value.Elem()
		}
		value = value.Field(i)
	}
	return value
}

// decodeEntries applies mapping updates while collecting independent type errors.
func (check *typeCheck) decodeEntries(node *yaml.Node, mapping reflect.Value) error {
	var problems yaml.TypeError
	for i := first; i < len(node.Content); i += nodesPerEntry {
		if err := collectTypeErrors(&problems, check.decodeEntry(node.Content[i], node.Content[i+valueOffset], mapping)); err != nil {
			return err
		}
	}
	if len(problems.Errors) > emptyCount {
		return &problems
	}
	return nil
}

// decodeEntry seeds one mapping value from its existing entry before applying the update.
func (check *typeCheck) decodeEntry(key, node *yaml.Node, mapping reflect.Value) error {
	k := reflect.New(mapping.Type().Key())
	if err := key.Decode(k.Interface()); err != nil {
		return err
	}
	element := reflect.New(mapping.Type().Elem()).Elem()
	if old := mapping.MapIndex(k.Elem()); old.IsValid() {
		element.Set(old)
	}
	if err := check.decodeSeeded(node, element); err != nil {
		return err
	}
	mapping.SetMapIndex(k.Elem(), element)
	return nil
}

// collectTypeErrors accumulates conversion diagnostics and returns other errors immediately.
func collectTypeErrors(list *yaml.TypeError, err error) error {
	var problems *yaml.TypeError
	if errors.As(err, &problems) {
		list.Errors = append(list.Errors, problems.Errors...)
		return nil
	}
	return err
}

// Materialize the dynamic value in writable storage before overlaying its mapping.
func (check *typeCheck) decodeInterface(node *yaml.Node, target reflect.Value) error {
	current := target.Elem()
	switch current.Type() {
	case reflect.TypeFor[map[string]any]():
		return check.decodeEntries(node, widenMapping(node, target, current))
	default:
		// An interface value needs an addressable copy so the decoder can update
		// fields, initialize a nil map or pointer, and call pointer-receiver methods.
		concrete := reflect.New(current.Type()).Elem()
		concrete.Set(current)
		if err := check.decodeSeeded(node, concrete); err != nil {
			return err
		}
		target.Set(concrete)
		return nil
	}
}

// Keep string maps for all-string keys and retain existing entries when widening to mixed keys.
func widenMapping(node *yaml.Node, target, current reflect.Value) reflect.Value {
	// Widen only when an incoming key cannot be held by a string map.
	for i := first; i < len(node.Content); i += nodesPerEntry {
		if node.Content[i].ShortTag() == "!!str" {
			continue
		}
		wide := reflect.MakeMapWithSize(reflect.TypeFor[map[any]any](), current.Len())
		it := current.MapRange()
		for it.Next() {
			wide.SetMapIndex(it.Key(), it.Value())
		}
		target.Set(wide)
		current = wide
		break
	}
	if current.IsNil() {
		current = reflect.MakeMap(current.Type())
		target.Set(current)
	}
	return current
}
