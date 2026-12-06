package defaults

import (
	"cmp"
	"reflect"
	"slices"
)

type viewPlan struct {
	state                                     *copier
	containers, compoundSlices, arrayPointers []reflect.Value
	hasArrays                                 bool
	targets                                   map[reference][]reference
	groups, pointers                          map[reflect.Type][]reference
	visited                                   map[reference]bool
	views                                     map[reference]reflect.Value
}

// planViews reserves storage for overlapping views before copying their
// elements. Later views can extend either end of a range already seen.
func (state *copier) planViews() map[reference]reflect.Value {
	plan := viewPlan{
		state:    state,
		targets:  make(map[reference][]reference),
		groups:   make(map[reflect.Type][]reference),
		pointers: make(map[reflect.Type][]reference),
		visited:  make(map[reference]bool),
		views:    make(map[reference]reflect.Value),
	}
	plan.visit(state.root)
	for elem, group := range plan.groups {
		plan.allocateGroup(elem, group)
	}
	if len(plan.targets) != noStorage || plan.hasArrays {
		plan.bindOwners()
	}
	return plan.views
}

// Order a reference by its source address for binary searches inside a backing array.
func compareAddress(key reference, target uintptr) int { return cmp.Compare(uintptr(key.ptr), target) }

// Sort views by the first address they expose.
func addressOrder(left, right reference) int { return compareAddress(left, uintptr(right.ptr)) }

// Collect each reachable reference once before allocating overlapping views.
func (plan *viewPlan) visit(value reflect.Value) {
	switch value.Kind() {
	case reflect.Map, reflect.Pointer, reflect.Slice:
		if value.IsNil() {
			return
		}
		key := referenceOf(value)
		if plan.visited[key] {
			return
		}
		plan.visited[key] = true
		switch value.Kind() {
		case reflect.Slice:
			plan.visitSlice(value, key)
		case reflect.Pointer:
			plan.visitPointer(value, key)
		case reflect.Map:
			it := value.MapRange()
			for it.Next() {
				plan.visit(it.Value())
			}
		}
	case reflect.Struct:
		for i := range value.NumField() {
			if value.Type().Field(i).IsExported() {
				plan.visit(value.Field(i))
			}
		}
	case reflect.Array:
		plan.hasArrays = true
		plan.visitElements(value)
	case reflect.Interface:
		plan.visit(value.Elem())
	}
}

// Index the backing region and visit elements that may themselves contain references.
func (plan *viewPlan) visitSlice(value reflect.Value, key reference) {
	elem := value.Type().Elem()
	if key.cap == noStorage || elem.Size() == noStorage {
		return
	}
	plan.groups[elem] = append(plan.groups[elem], key)
	if aggregate(elem) {
		plan.compoundSlices = append(plan.compoundSlices, value)
	}
	backing := value.Slice(firstElement, value.Cap())
	plan.visitElements(backing)
}

// Record the pointee address and arrays that may also be visible through slices.
func (plan *viewPlan) visitPointer(value reflect.Value, key reference) {
	canonical := reference{typ: value.Type().Elem(), ptr: key.ptr}
	plan.targets[canonical] = append(plan.targets[canonical], key)
	if array := value.Elem(); array.Kind() == reflect.Array && array.Len() > noStorage && array.Type().Elem().Size() > noStorage {
		// An array pointer converted from a slice shares the slice’s storage.
		plan.arrayPointers = append(plan.arrayPointers, value)
		view := array.Slice(firstElement, array.Len())
		plan.visit(view)
	} else if aggregate(value.Type().Elem()) {
		plan.containers = append(plan.containers, value)
	}
	plan.pointers[value.Type().Elem()] = append(plan.pointers[value.Type().Elem()], key)
	plan.visit(value.Elem())
}

// Assign each overlapping address interval one backing allocation shared by its views.
func (plan *viewPlan) allocateGroup(elem reflect.Type, group []reference) {
	slices.SortFunc(group, addressOrder)
	ptrs := plan.pointers[elem]
	slices.SortFunc(ptrs, addressOrder)
	size := elem.Size()
	for len(group) > noStorage {
		base := uintptr(group[firstElement].ptr)
		end := base + uintptr(group[firstElement].cap)*size
		groupSize := consumed
		for groupSize < len(group) && uintptr(group[groupSize].ptr) < end {
			end = max(end, uintptr(group[groupSize].ptr)+uintptr(group[groupSize].cap)*size)
			groupSize++
		}
		count := int((end - base) / size)
		array := reflect.MakeSlice(reflect.SliceOf(elem), count, count)
		for _, key := range group[:groupSize] {
			start := int((uintptr(key.ptr) - base) / size)
			plan.views[key] = array.Slice3(start, start+key.len, start+key.cap).Convert(key.typ)
		}
		// Keep pointers into the original array at the same offset in the copy.
		for len(ptrs) > noStorage && uintptr(ptrs[firstElement].ptr) < end {
			key := ptrs[firstElement]
			addr := uintptr(key.ptr)
			if addr >= base && (addr-base)%size == aligned {
				plan.views[key] = array.Index(int((addr - base) / size)).Addr().Convert(key.typ)
			}
			ptrs = ptrs[consumed:]
		}
		group = group[groupSize:]
	}
}

// Bind pointers targeting an addressable member and descend into its inline storage.
func (plan *viewPlan) bind(src, dst, final reflect.Value) {
	for _, key := range plan.targets[reference{typ: src.Type(), ptr: src.Addr().UnsafePointer()}] {
		pointer := dst.Addr().Convert(key.typ)
		plan.views[key] = pointer
		if final.IsValid() {
			plan.state.moves[referenceOf(pointer)] = final.Addr().Convert(key.typ)
		}
	}
	switch src.Kind() {
	case reflect.Struct:
		plan.bindStruct(src, dst, final)
	case reflect.Array:
		plan.bindArray(src, dst, final)
	}
}

// Pair exported fields of a staged struct with the corresponding source and final fields.
func (plan *viewPlan) bindStruct(src, dst, final reflect.Value) {
	for i := range src.NumField() {
		if src.Type().Field(i).IsExported() {
			var finalField reflect.Value
			if final.IsValid() {
				finalField = final.Field(i)
			}
			plan.bind(src.Field(i), dst.Field(i), finalField)
		}
	}
}

// Reserve inline storage for overlapping slices and any pointers to array members.
func (plan *viewPlan) bindArray(src, dst, final reflect.Value) {
	// Give each view the part of the copied array it owns, including spare capacity.
	elem := src.Type().Elem()
	plan.bindArrayViews(src, dst, final)
	if !scalarElements(elem) || len(plan.pointers[elem]) != noStorage {
		for i := range src.Len() {
			var finalElement reflect.Value
			if final.IsValid() {
				finalElement = final.Index(i)
			}
			plan.bind(src.Index(i), dst.Index(i), finalElement)
		}
	}
}

// Bind each slice contained in this array at its original offset, length and capacity.
func (plan *viewPlan) bindArrayViews(src, dst, final reflect.Value) {
	elem := src.Type().Elem()
	group := plan.groups[elem]
	base := src.Addr().Pointer()
	end := base + src.Type().Size()
	first, _ := slices.BinarySearchFunc(group, base, compareAddress)
	last, _ := slices.BinarySearchFunc(group, end, compareAddress)
	for _, key := range group[first:last] {
		start := uintptr(key.ptr)
		offset := int((start - base) / elem.Size())
		if key.cap > src.Len()-offset {
			continue
		}
		view := dst.Slice3(offset, offset+key.len, offset+key.cap).Convert(key.typ)
		plan.views[key] = view
		if final.IsValid() {
			plan.state.moves[referenceOf(view)] = final.Slice3(offset, offset+key.len, offset+key.cap).Convert(key.typ)
		}
	}
}

// Replace provisional addresses with the slots owned by the root and its reachable aggregates.
func (plan *viewPlan) bindOwners() {
	var final reflect.Value
	if plan.state.moves != nil {
		final = plan.state.root
	}
	plan.bind(plan.state.root, plan.state.dest, final)
	for _, src := range plan.compoundSlices {
		dst := plan.views[referenceOf(src)]
		src, dst = src.Slice(firstElement, src.Cap()), dst.Slice(firstElement, dst.Cap())
		for i := range src.Len() {
			plan.bind(src.Index(i), dst.Index(i), reflect.Value{})
		}
	}
	// An enclosing allocation supplies the final storage for its nested members.
	for _, ptr := range plan.containers {
		key := referenceOf(ptr)
		if _, bound := plan.views[key]; bound {
			continue
		}
		plan.bind(ptr.Elem(), reflect.New(ptr.Type().Elem()).Elem(), reflect.Value{})
	}
	for _, ptr := range plan.arrayPointers {
		array := ptr.Elem()
		source := array.Slice(firstElement, array.Len())
		view := plan.views[referenceOf(source)]
		dst := view.Convert(ptr.Type())
		var final reflect.Value
		if moved, ok := plan.state.moves[referenceOf(view)]; ok {
			final = moved.Convert(ptr.Type()).Elem()
		}
		plan.bind(array, dst.Elem(), final)
	}
}

// scalarElements identifies values whose copies need no reference relocation.
func scalarElements(elem reflect.Type) bool {
	switch elem.Kind() {
	case reflect.Bool, reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64, reflect.Complex64, reflect.Complex128, reflect.String:
		return true
	}
	return false
}

// aggregate reports whether an address can own inline fields or array elements.
func aggregate(typ reflect.Type) bool {
	return typ.Kind() == reflect.Struct || typ.Kind() == reflect.Array
}

// consumed is the single leading reference already examined, as defined by the group scan.
const consumed = 1

// An element-aligned address has zero remainder, as defined by modular arithmetic.
const aligned = 0

// Visit references in compound elements while skipping scalar elements as a group.
func (plan *viewPlan) visitElements(value reflect.Value) {
	if !scalarElements(value.Type().Elem()) {
		for i := range value.Len() {
			plan.visit(value.Index(i))
		}
	}
}
