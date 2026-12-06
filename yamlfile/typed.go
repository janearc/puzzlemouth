package yamlfile

import (
	"encoding"
	"fmt"
	"math/big"
	"reflect"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Check conversions that could discard data. For merges, build the effective
// mapping that the decoder will consume.
type typeCheck struct {
	fields        map[reflect.Type]map[string]yamlField
	errors        []string
	inlineReaders map[reflect.Type][][]int
	normalize     bool
	active        map[*yaml.Node]bool
	budget        int
}

// value checks conversions against the destination type and normalizes merged nodes when needed.
func (check *typeCheck) value(node *yaml.Node, typ reflect.Type, seed reflect.Value) *yaml.Node {
	if check.normalize && !check.step(node) {
		return node
	}
	if typ == reflect.TypeFor[yaml.Node]() {
		return node
	}
	if node.Kind == yaml.AliasNode {
		if !check.enterAlias(node) {
			return node
		}
		defer delete(check.active, node.Alias)
		return check.value(node.Alias, typ, seed)
	}
	if node.ShortTag() == "!!null" {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Interface, reflect.Slice, reflect.Map:
		default:
			check.errors = append(check.errors, fmt.Sprintf("line %d: null cannot populate %v", node.Line, typ))
		}
		return node
	}
	for typ.Kind() == reflect.Pointer {
		typ = typ.Elem()
		if seed.IsValid() {
			seed = seed.Elem()
		}
	}
	// A mapping can update a concrete value held in an interface. Its key and
	// element types determine merge precedence and conversion checks.
	if node.Kind == yaml.MappingNode && typ.Kind() == reflect.Interface && seed.IsValid() {
		seed = seed.Elem()
		if mappingSeed(seed) && seed.Type() != reflect.TypeFor[map[string]any]() {
			return check.value(node, seed.Type(), seed)
		}
	}
	if customYAML(typ) {
		return node
	}
	switch node.Kind {
	case yaml.MappingNode:
		return check.mappingValue(node, typ, seed)
	case yaml.SequenceNode:
		return check.sequenceValue(node, typ, seed)
	case yaml.ScalarNode:
		check.scalarValue(node, typ)
	}
	return node
}

// Process explicit keys before merges and skip overridden values.
func (check *typeCheck) mapping(node *yaml.Node, typ reflect.Type, seed reflect.Value, used map[any]bool, content *[]*yaml.Node) {
	merge := check.mergeSource(node)
	if merge != nil && used == nil {
		used = make(map[any]bool)
	}
	explicit := make(map[any]*yaml.Node)
	for i := first; i < len(node.Content); i += nodesPerEntry {
		if check.normalize && !check.step(node.Content[i]) {
			return
		}
		k := node.Content[i]
		if mergeKey(k) {
			continue
		}
		entry := check.entry(k, typ, seed)
		if entry.node == nil {
			continue
		}
		k = entry.node
		key := entry.key
		if previous := explicit[key]; previous != nil {
			check.errors = append(check.errors, fmt.Sprintf("line %d, column %d: key %q decodes to the same key as %q at line %d, column %d",
				k.Line, k.Column, k.Value, previous.Value, previous.Line, previous.Column))
			continue
		}
		explicit[key] = k
		if used != nil {
			if used[key] {
				continue
			}
			used[key] = true
		}
		value := node.Content[i+valueOffset]
		if entry.elem != nil {
			value = check.value(value, entry.elem, entry.previous)
		} else if check.normalize {
			check.errors = append(check.errors, fmt.Sprintf("line %d: field %s not found in type %v", k.Line, key, typ))
		}
		if check.normalize {
			*content = append(*content, k, value)
		}
	}
	if merge != nil {
		check.merge(merge, typ, seed, used, content)
	}
}

// merge adds inherited entries in precedence order and rejects invalid merge sources.
func (check *typeCheck) merge(node *yaml.Node, typ reflect.Type, seed reflect.Value, used map[any]bool, content *[]*yaml.Node) {
	if check.normalize && !check.step(node) {
		return
	}
	switch node.Kind {
	case yaml.AliasNode:
		if node.Alias.Kind == yaml.MappingNode && check.enterAlias(node) {
			check.mapping(node.Alias, typ, seed, used, content)
			delete(check.active, node.Alias)
			return
		}
	case yaml.MappingNode:
		check.mapping(node, typ, seed, used, content)
		return
	case yaml.SequenceNode:
		for _, item := range node.Content {
			if item.Kind != yaml.MappingNode && item.Kind != yaml.AliasNode {
				check.errors = append(check.errors, fmt.Sprintf("line %d: expected a map in YAML merge", item.Line))
				return
			}
			check.merge(item, typ, seed, used, content)
		}
		return
	}
	check.errors = append(check.errors, fmt.Sprintf("line %d: expected a map for YAML merge", node.Line))
}

type yamlField struct {
	typ   reflect.Type
	index []int
}

// structFields indexes explicit and inline fields using their YAML names.
func (check *typeCheck) structFields(typ reflect.Type) map[string]yamlField {
	if cached := check.fields[typ]; cached != nil {
		return cached
	}
	fields := make(map[string]yamlField)
	check.fields[typ] = fields
	for i := range typ.NumField() {
		field := typ.Field(i)
		if !field.IsExported() && !field.Anonymous {
			continue
		}
		tag := field.Tag.Get("yaml")
		if tag == "" && !strings.Contains(string(field.Tag), ":") {
			tag = string(field.Tag)
		}
		if tag == "-" {
			continue
		}
		name, options, _ := strings.Cut(tag, ",")
		if slices.Contains(strings.Split(options, ","), "inline") {
			check.inlineField(typ, field, fields)
		} else {
			if name == "" {
				name = strings.ToLower(field.Name)
			}
			fields[name] = yamlField{field.Type, field.Index}
		}
	}
	return fields
}

// Limit alias expansion while building effective mappings. The ordinary typed
// path runs after yaml.v3 has applied its own decoder limits.
func (check *typeCheck) step(node *yaml.Node) bool {
	if check.budget == exhausted {
		check.errors = append(check.errors, fmt.Sprintf("line %d: excessive YAML alias expansion", node.Line))
	}
	if check.budget >= exhausted {
		check.budget--
	}
	return check.budget >= exhausted
}

// enterAlias detects a recursive reference on the current path through the document.
func (check *typeCheck) enterAlias(node *yaml.Node) bool {
	if check.active == nil {
		check.active = make(map[*yaml.Node]bool)
	}
	if check.active[node.Alias] {
		check.errors = append(check.errors, fmt.Sprintf("line %d: recursive YAML alias %s", node.Line, node.Value))
		return false
	}
	check.active[node.Alias] = true
	return true
}

// Count syntax nodes without following aliases; also identify merge documents.
func mergeSize(node *yaml.Node) (count int, merged bool) {
	count = currentNode
	for i, child := range node.Content {
		size, found := mergeSize(child)
		count += size
		merged = merged || found || (node.Kind == yaml.MappingNode && i%nodesPerEntry == first && mergeKey(child))
	}
	return
}

// mergeKey recognizes the tagged merge operator, leaving quoted keys alone.
func mergeKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.Value == "<<" && node.ShortTag() == "!!merge"
}

// hasMerge checks the keys of one mapping for the merge operator.
func hasMerge(node *yaml.Node) bool {
	for i := first; i < len(node.Content); i += nodesPerEntry {
		if mergeKey(node.Content[i]) {
			return true
		}
	}
	return false
}

// yaml.v3 compares node kind and text when checking for duplicate keys. After
// flattening a merge, the integer 1 and the string "1" can match both. An
// alias retains the original typed key and distinguishes its syntax.
func distinguishKeys(content []*yaml.Node) {
	type spelling struct {
		kind  yaml.Kind
		value string
	}
	entries := len(content) / nodesPerEntry
	seen := make(map[spelling]bool, entries)
	for entry := range entries {
		i := entry * nodesPerEntry
		key := content[i]
		spellingKey := spelling{key.Kind, key.Value}
		if seen[spellingKey] {
			content[i] = &yaml.Node{Kind: yaml.AliasNode, Value: fmt.Sprintf("effective key %d", entry), Alias: key, Line: key.Line, Column: key.Column}
		}
		seen[spellingKey] = true
	}
}

// customYAML identifies types that implement either supported YAML decoding interface.
func customYAML(typ reflect.Type) bool {
	ptr := reflect.PointerTo(typ)
	return ptr.Implements(reflect.TypeFor[yaml.Unmarshaler]()) ||
		ptr.Implements(reflect.TypeFor[interface{ UnmarshalYAML(func(any) error) error }]())
}

// A string-keyed map may widen to hold other key types. Only a key the
// original map could hold can supply an existing entry.
func mapDefault(mapping reflect.Value, key any) reflect.Value {
	if mapping.Kind() != reflect.Map || mapping.Len() == emptyCount {
		return reflect.Value{}
	}
	k := reflect.ValueOf(key)
	if !k.IsValid() {
		k = reflect.Zero(reflect.TypeFor[any]())
	}
	if !k.Type().AssignableTo(mapping.Type().Key()) {
		return reflect.Value{}
	}
	return mapping.MapIndex(k)
}

// Check mapping keys in the destination type and return an effective mapping when normalizing.
func (check *typeCheck) mappingValue(node *yaml.Node, typ reflect.Type, seed reflect.Value) *yaml.Node {
	if typ.Kind() == reflect.Interface && typ.NumMethod() == emptyCount {
		typ = reflect.TypeFor[map[any]any]()
	}
	if typ.Kind() == reflect.Map || typ.Kind() == reflect.Struct {
		var content []*yaml.Node
		check.mapping(node, typ, seed, nil, &content)
		if check.normalize {
			normalized := *node
			normalized.Content = content
			if hasMerge(node) {
				distinguishKeys(normalized.Content)
			}
			return &normalized
		}
	}
	return node
}

// Retain existing array slots as seeds while validating every supplied sequence element.
func (check *typeCheck) sequenceValue(node *yaml.Node, typ reflect.Type, seed reflect.Value) *yaml.Node {
	if typ.Kind() == reflect.Interface && typ.NumMethod() == emptyCount {
		typ = reflect.TypeFor[[]any]()
	}
	if typ.Kind() == reflect.Array || typ.Kind() == reflect.Slice {
		var content []*yaml.Node
		for i, item := range node.Content {
			var previous reflect.Value
			if seed.Kind() == reflect.Array && i < seed.Len() {
				previous = seed.Index(i)
			}
			item = check.value(item, typ.Elem(), previous)
			if check.normalize {
				content = append(content, item)
			}
		}
		if check.normalize {
			seq := *node
			seq.Content = content
			return &seq
		}
	}
	return node
}

// Reject numeric conversions that would give an integer different from the source number.
func (check *typeCheck) scalarValue(node *yaml.Node, typ reflect.Type) {
	ptr := reflect.PointerTo(typ)
	if node.ShortTag() == "!!float" && typ.Kind() >= reflect.Int && typ.Kind() <= reflect.Uintptr &&
		!ptr.Implements(reflect.TypeFor[encoding.TextUnmarshaler]()) {
		// Compare the exact source number with the integer the decoder stores. A
		// floating-point intermediate may already have rounded before conversion.
		out := reflect.New(typ)
		var number big.Rat
		_, err := exactNumber(node, &number)
		if err == nil && node.Decode(out.Interface()) == nil {
			var got big.Int
			if out.Elem().CanInt() {
				got.SetInt64(out.Elem().Int())
			} else {
				got.SetUint64(out.Elem().Uint())
			}
			if new(big.Rat).SetInt(&got).Cmp(&number) == equal {
				return
			}
		}
		check.errors = append(check.errors, fmt.Sprintf("line %d: %q cannot be represented exactly as %v", node.Line, node.Value, typ))
	}
}

type mappingEntry struct {
	node     *yaml.Node
	key      any
	elem     reflect.Type
	previous reflect.Value
}

// Resolve a comparable Go map key before checking duplicates or looking up its default.
func (check *typeCheck) mapEntry(k *yaml.Node, typ reflect.Type, seed reflect.Value) mappingEntry {
	var key any
	k = check.value(k, typ.Key(), reflect.Value{})

	if typ.Key() == reflect.TypeFor[string]() && plainStringKey(k) {
		key = k.Value
	} else {
		out := reflect.New(typ.Key())
		if err := k.Decode(out.Interface()); err != nil {
			check.errors = append(check.errors, fmt.Sprintf("line %d, column %d: cannot decode map key: %v", k.Line, k.Column, err))
			return mappingEntry{}
		}
		if !out.Elem().Comparable() {
			check.errors = append(check.errors, fmt.Sprintf("line %d, column %d: map key is not comparable", k.Line, k.Column))
			return mappingEntry{}
		}
		key = out.Elem().Interface()
	}
	return mappingEntry{k, key, typ.Elem(), mapDefault(seed, key)}
}

// Find the explicit or inline field and its existing value for this YAML key.
func (check *typeCheck) structEntry(k *yaml.Node, typ reflect.Type, seed reflect.Value) mappingEntry {
	var previous reflect.Value
	name, err := stringKey(k)
	if err != nil {
		check.errors = append(check.errors, fmt.Sprintf("line %d: invalid field name: %v", k.Line, err))
		return mappingEntry{}
	}
	fields := check.structFields(typ)
	field, exact := fields[name]
	if !exact {
		field = fields[""]
	}
	elem := field.typ
	if elem != nil && seed.Kind() == reflect.Struct {
		previous, _ = seed.FieldByIndexErr(field.index)
		// The empty metadata name denotes the inline map. Look up its existing
		// entry even when the YAML key itself is the empty string.
		if !exact || name == "" {
			previous = mapDefault(previous, name)
		}
	}
	return mappingEntry{k, name, elem, previous}
}

// Locate the inherited mapping and report multiple merge directives at their source lines.
func (check *typeCheck) mergeSource(node *yaml.Node) *yaml.Node {
	var merge *yaml.Node
	for i := first; i < len(node.Content); i += nodesPerEntry {
		k := node.Content[i]
		if mergeKey(k) {
			if merge != nil && check.normalize {
				check.errors = append(check.errors, fmt.Sprintf("line %d: merge key already defined", k.Line))
			}
			merge = node.Content[i+valueOffset]
		}
	}
	return merge
}

// Promote nested field paths and register readers that receive the entire mapping.
func (check *typeCheck) inlineField(typ reflect.Type, field reflect.StructField, fields map[string]yamlField) {
	ft := field.Type
	for ft.Kind() == reflect.Pointer {
		ft = ft.Elem()
	}
	if ft.Kind() == reflect.Map {
		fields[""] = yamlField{ft.Elem(), field.Index}
	} else if reflect.PointerTo(ft).Implements(reflect.TypeFor[yaml.Unmarshaler]()) {
		if check.inlineReaders == nil {
			check.inlineReaders = make(map[reflect.Type][][]int)
		}
		check.inlineReaders[typ] = append(check.inlineReaders[typ], field.Index)
	} else if ft.Kind() == reflect.Struct {
		for k, promoted := range check.structFields(ft) {
			if k == "" {
				continue
			} // yaml.v3 promotes explicit fields of an inline struct.
			fields[k] = yamlField{promoted.typ, slices.Concat(field.Index, promoted.index)}
		}
		for _, path := range check.inlineReaders[ft] {
			check.inlineReaders[typ] = append(check.inlineReaders[typ], slices.Concat(field.Index, path))
		}
	}
}

// Resolve the destination type and existing default for a map key or struct field.
func (check *typeCheck) entry(k *yaml.Node, typ reflect.Type, seed reflect.Value) mappingEntry {
	if typ.Kind() == reflect.Map {
		return check.mapEntry(k, typ, seed)
	}
	return check.structEntry(k, typ, seed)
}

// A yaml.Node mapping entry is defined as two consecutive nodes, key then value.
const nodesPerEntry = 2

// The value offset is defined by the key/value order in yaml.Node.Content.
const valueOffset = 1

// A YAML document is defined as having a single root node.
const rootsPerDocument = 1

// Counting a syntax tree includes the current node once by definition.
const currentNode = 1 // defined by the tree size
// Zero is the defined count of elements in an empty collection.
const emptyCount = 0

// The normalization budget is exhausted once no steps remain, by definition.
const exhausted = 0 // defined by the remaining-step counter
// Numeric comparison is defined to return zero on equality.
const equal = 0

// String scalars already hold their decoded text. Resolve aliases and other
// key encodings through yaml.v3.
func plainStringKey(node *yaml.Node) bool {
	return node.Kind == yaml.ScalarNode && node.ShortTag() == "!!str"
}

// Read a mapping key into a field name without allocating a decoder for text.
func stringKey(node *yaml.Node) (string, error) {
	if plainStringKey(node) {
		return node.Value, nil
	}
	var name string
	err := node.Decode(&name)
	return name, err
}
