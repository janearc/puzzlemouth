package defaults

import "reflect"

// Stage returns an isolated working copy and a commit function. Commit
// redirects references into inline fields and arrays to their final addresses.
func Stage[Value any](into *Value) (*Value, func(), error) {
	work := new(Value)
	state := copier{root: reflect.ValueOf(into).Elem(), dest: reflect.ValueOf(work).Elem(),
		seen: make(map[reference]reflect.Value), moves: make(map[reference]reflect.Value)}
	if err := state.copyValue(state.dest, state.root); err != nil {
		return nil, nil, err
	}
	staged := stagedValue[Value]{work: work, into: into, moves: state.moves}
	return work, staged.commit, nil
}

type stagedValue[Value any] struct {
	work, into *Value
	moves      map[reference]reflect.Value
}

// Rebase interior references to the final root before publishing the staged value.
func (staged stagedValue[Value]) commit() {
	if len(staged.moves) != noStorage {
		relocate(reflect.ValueOf(staged.work).Elem(), staged.moves, make(map[reference]bool))
	}
	*staged.into = *staged.work
}

// Rebase references into the working root. Write updated map entries and
// interface values back to their containers.
func relocate(value reflect.Value, moves map[reference]reflect.Value, visited map[reference]bool) {
	switch value.Kind() {
	case reflect.Pointer, reflect.Map, reflect.Slice:
		if !value.IsNil() {
			relocateReference(value, moves, visited)
		}
	case reflect.Array:
		relocateElements(value, moves, visited)
	case reflect.Interface:
		if !value.IsNil() {
			elem := reflect.New(value.Elem().Type()).Elem()
			elem.Set(value.Elem())
			relocate(elem, moves, visited)
			value.Set(elem)
		}
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Field(i).CanSet() {
				relocate(value.Field(i), moves, visited)
			}
		}
	}
}

// relocateElements rebases references inside an array or slice before commit.
func relocateElements(value reflect.Value, moves map[reference]reflect.Value, visited map[reference]bool) {
	if !scalarElements(value.Type().Elem()) {
		for i := range value.Len() {
			relocate(value.Index(i), moves, visited)
		}
	}
}

// Rebuild entries with rebased values while preserving the map shared by other fields.
func relocateMap(value reflect.Value, moves map[reference]reflect.Value, visited map[reference]bool) {
	// Rebuild in place to preserve shared map identity. Updating by key
	// during iteration would insert a second entry for a NaN key.
	type entry struct{ key, value reflect.Value }
	entries := make([]entry, firstElement, value.Len())
	it := value.MapRange()
	for it.Next() {
		k, elem := reflect.New(value.Type().Key()).Elem(), reflect.New(value.Type().Elem()).Elem()
		k.Set(it.Key())
		elem.Set(it.Value())
		relocate(k, moves, visited)
		relocate(elem, moves, visited)
		entries = append(entries, entry{k, elem})
	}
	value.Clear()
	for _, item := range entries {
		value.SetMapIndex(item.key, item.value)
	}
}

// Follow a reference once, rebasing it first if it points into the staged root.
func relocateReference(value reflect.Value, moves map[reference]reflect.Value, visited map[reference]bool) {
	key := referenceOf(value)
	if dst, ok := moves[key]; ok {
		value.Set(dst)
		return
	}
	if visited[key] {
		return
	}
	visited[key] = true
	switch value.Kind() {
	case reflect.Pointer:
		relocate(value.Elem(), moves, visited)
	case reflect.Map:
		if !scalarElements(value.Type().Elem()) || !scalarElements(value.Type().Key()) {
			relocateMap(value, moves, visited)
		}
	case reflect.Slice:
		backing := value.Slice(firstElement, value.Cap())
		relocateElements(backing, moves, visited)
	}
}
