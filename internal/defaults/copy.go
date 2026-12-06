// Package defaults gives a decoder an isolated copy of mutable defaults.
package defaults

import (
	"fmt"
	"reflect"
	"time"
	"unsafe"
)

type reference struct {
	typ      reflect.Type
	ptr      unsafe.Pointer
	len, cap int
}

// referenceOf distinguishes slice views by their bounds as well as their address.
func referenceOf(value reflect.Value) reference {
	key := reference{typ: value.Type(), ptr: value.UnsafePointer()}
	if value.Kind() == reflect.Slice {
		key.len, key.cap = value.Len(), value.Cap()
	}
	return key
}

type copier struct {
	root, dest reflect.Value
	moves      map[reference]reflect.Value
	seen       map[reference]reflect.Value
	views      map[reference]reflect.Value
}

// Copy detaches exported data while preserving shared references and cycles.
// It returns an error when a mutable private field cannot be copied.
func Copy[Value any](src Value) (Value, error) {
	var dst Value
	state := copier{root: reflect.ValueOf(&src).Elem(), dest: reflect.ValueOf(&dst).Elem(), seen: make(map[reference]reflect.Value)}
	err := state.copyValue(reflect.ValueOf(&dst).Elem(), state.root)
	return dst, err
}

// mutable reports whether a value contains state that cannot safely be shared with a staged copy.
func mutable(value reflect.Value) bool {
	if value.Type() == reflect.TypeFor[time.Time]() {
		return false
	}
	switch value.Kind() {
	case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Func, reflect.Chan, reflect.UnsafePointer:
		return !value.IsZero()
	case reflect.Interface:
		return !value.IsNil() && mutable(value.Elem())
	case reflect.Struct:
		for i := range value.NumField() {
			if mutable(value.Field(i)) {
				return true
			}
		}
	case reflect.Array:
		for i := range value.Len() {
			if mutable(value.Index(i)) {
				return true
			}
		}
	}
	return false
}

// copyValue detaches mutable defaults while retaining their cycles and shared references.
func (state *copier) copyValue(dst, src reflect.Value) error {
	dst.Set(src)
	// time.Time is an immutable value; its location is shared by design.
	if src.Type() == reflect.TypeFor[time.Time]() {
		return nil
	}
	switch src.Kind() {
	case reflect.Struct:
		return state.copyStruct(dst, src)
	case reflect.Array:
		return state.copyElements(dst, src)
	case reflect.Interface:
		return state.copyInterface(dst, src)
	case reflect.Pointer, reflect.Slice, reflect.Map:
		return state.copyReference(dst, src)
	case reflect.Func, reflect.Chan, reflect.UnsafePointer:
		if !src.IsZero() {
			return fmt.Errorf("cannot isolate mutable default of type %s", src.Type())
		}
	}
	return nil
}

// backingView finds the destination reserved for a source pointer or slice.
func (state *copier) backingView(key reference) reflect.Value {
	if state.views == nil {
		state.views = state.planViews()
	}
	return state.views[key]
}

// Copy exported fields individually and reject private mutable state that reflection cannot detach.
func (state *copier) copyStruct(dst, src reflect.Value) error {
	for i := range src.NumField() {
		field := src.Field(i)
		if !dst.Field(i).CanSet() {
			if mutable(field) {
				return fmt.Errorf("cannot isolate mutable default in private field %s.%s", src.Type(), src.Type().Field(i).Name)
			}
			continue
		}
		if err := state.copyValue(dst.Field(i), field); err != nil {
			return err
		}
	}
	return nil
}

// Copy elements into their reserved array or slice slots so interior pointers keep their targets.
func (state *copier) copyElements(dst, src reflect.Value) error {
	for i := range src.Len() {
		if err := state.copyValue(dst.Index(i), src.Index(i)); err != nil {
			return err
		}
	}
	return nil
}

// Give a dynamic value addressable storage before assigning the result to its interface.
func (state *copier) copyInterface(dst, src reflect.Value) error {
	if !src.IsNil() {
		value := reflect.New(src.Elem().Type()).Elem()
		if err := state.copyValue(value, src.Elem()); err != nil {
			return err
		}
		dst.Set(value)
	}
	return nil
}

// Return an existing copy before descending into a map, slice or pointer cycle.
func (state *copier) copyReference(dst, src reflect.Value) error {
	if src.IsNil() {
		return nil
	}
	key := referenceOf(src)
	if copied, ok := state.seen[key]; ok {
		dst.Set(copied)
		return nil
	}
	switch src.Kind() {
	case reflect.Pointer:
		return state.copyPointer(dst, src, key)
	case reflect.Slice:
		return state.copySlice(dst, src, key)
	default:
		return state.copyMap(dst, src, key)
	}
}

// Reuse an interior address reserved by the view plan or allocate a standalone pointee.
func (state *copier) copyPointer(dst, src reflect.Value, key reference) error {
	value := state.backingView(key)
	if !value.IsValid() {
		value = reflect.New(src.Type().Elem())
	}
	state.seen[key] = value
	dst.Set(value)
	return state.copyValue(value.Elem(), src.Elem())
}

// Copy the complete backing range so references into spare capacity remain valid.
func (state *copier) copySlice(dst, src reflect.Value, key reference) error {
	if src.Cap() == noStorage || src.Type().Elem().Size() == noStorage {
		empty := reflect.MakeSlice(src.Type(), src.Len(), src.Cap())
		dst.Set(empty)
		return nil
	}
	value := state.backingView(key)
	state.seen[key] = value
	dst.Set(value)
	src = src.Slice(firstElement, src.Cap())
	value = value.Slice(firstElement, value.Cap())
	if !scalarElements(src.Type().Elem()) {
		return state.copyElements(value, src)
	}
	reflect.Copy(value, src)
	return nil
}

// Preserve map identity before visiting values that may point back to the map.
func (state *copier) copyMap(dst, src reflect.Value, key reference) error {
	value := reflect.MakeMapWithSize(src.Type(), src.Len())
	state.seen[key] = value
	dst.Set(value)
	it := src.MapRange()
	for it.Next() {
		if mutable(it.Key()) {
			return fmt.Errorf("cannot isolate mutable map key in %s", src.Type())
		}
		elem := reflect.New(src.Type().Elem()).Elem()
		if err := state.copyValue(elem, it.Value()); err != nil {
			return err
		}
		value.SetMapIndex(it.Key(), elem)
	}
	return nil
}

// The first slice index is zero, as defined by Go.
const firstElement = 0

// Empty containers and zero-sized elements occupy no backing storage, by definition.
const noStorage = 0 // defined by len, cap and reflect.Type.Size
