// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package defaults_test

import (
	"slices"
	"testing"

	"github.com/janearc/puzzlemouth/internal/defaults"
	"pgregory.net/rapid"
)

// A slice as the sole view of an inline array must stay tied to the array
// after both the staged update and the commit, at every valid offset.
//
//	tests: defaults.Stage
//	behaviour: a view of an inline array stays tied to it at any offset through stage and commit
//	ft:id=defaults.properties.stage_inline_array_offsets
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageInlineArrayOffsets(t *testing.T) { rapid.Check(t, stageOffset) }
func stageOffset(trial *rapid.T) {
	var owner struct {
		Data [afterFifth]string
		View []string
	}
	start := rapid.IntRange(first, len(owner.Data)-singleton).Draw(trial, "start")
	end := rapid.IntRange(start, len(owner.Data)).Draw(trial, "end")
	limit := rapid.IntRange(end, len(owner.Data)).Draw(trial, "capacity")
	owner.View = owner.Data[start:end:limit]
	staged, commit, err := defaults.Stage(&owner)
	if err != nil {
		trial.Fatal(err)
	}
	if len(staged.View) != end-start || cap(staged.View) != limit-start {
		trial.Fatal("staged bounds changed")
	}
	if limit > start {
		backing := staged.View[:cap(staged.View)]
		backing[first] = "staged"
		if &backing[first] != &staged.Data[start] || staged.Data[start] != "staged" || owner.Data[start] != "" {
			trial.Fatal("staged view lost isolation or shared storage")
		}
	}
	commit()
	if len(owner.View) != end-start || cap(owner.View) != limit-start {
		trial.Fatal("committed bounds changed")
	}
	if limit > start && &owner.View[:cap(owner.View)][first] != &owner.Data[start] {
		trial.Fatal("commit detached the array view")
	}
}

// A pointer to an inline field remains a reference even in a struct that has
// no slice or array elsewhere to trigger view planning.
//
//	tests: defaults.Stage
//	behaviour: a pointer to an inline field follows the field through stage and commit
//	ft:id=defaults.properties.stage_pointer_to_inline_field_without_views
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStagePointerToInlineFieldWithoutViews(t *testing.T) {
	var whole struct {
		Field    string
		Selected *string
	}
	whole.Selected = &whole.Field
	work, commit, err := defaults.Stage(&whole)
	if err != nil {
		t.Fatal(err)
	}
	*work.Selected = "updated"
	if work.Field != "updated" || whole.Field != "" {
		t.Fatal("staging lost field identity or isolation")
	}
	commit()
	if whole.Selected != &whole.Field || whole.Field != "updated" {
		t.Fatal("committed pointer no longer selects the field")
	}
}

// Pointers can select fields in a heap object and in the spare capacity of a
// struct slice. Both should share the corresponding allocation in the result.
//
//	tests: defaults.Stage
//	behaviour: pointers into heap structs and spare capacity share storage after stage and commit
//	ft:id=defaults.properties.stage_interior_pointers_in_heap_and_spare_capacity
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageInteriorPointersInHeapAndSpareCapacity(t *testing.T) {
	type cell struct{ Mark string }
	heap := new(cell)
	backing := []cell{{"first"}, {"spare"}}
	root := struct {
		Heap      *cell
		HeapMark  *string
		Slice     []cell
		SpareMark *string
		Absent    *cell
	}{Heap: heap, HeapMark: &heap.Mark, Slice: backing[:singleton], SpareMark: &backing[second].Mark}
	work, commit, err := defaults.Stage(&root)
	if err != nil {
		t.Fatal(err)
	}
	*work.HeapMark = "updated heap"
	*work.SpareMark = "updated spare"
	if work.Heap.Mark != "updated heap" || work.Slice[:cap(work.Slice)][second].Mark != "updated spare" || heap.Mark != "" || backing[second].Mark != "spare" {
		t.Fatal("stage lost interior references or modified the original")
	}
	commit()
	if root.HeapMark != &root.Heap.Mark || root.SpareMark != &root.Slice[:cap(root.Slice)][second].Mark || root.Absent != nil {
		t.Fatal("commit lost heap or spare storage")
	}
}

// TestStageArraysOfZeroStorage
//
//	tests: defaults.Stage
//	behaviour: pointers to zero sized arrays stay non-nil and nil ones stay nil
//	ft:id=defaults.properties.stage_arrays_of_zero_storage
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageArraysOfZeroStorage(t *testing.T) {
	var root struct {
		Empty    *[zeroLength]string
		Absent   *[zeroLength]string
		ZeroSize *[pairSize]struct{}
		Inline   [zeroLength]string
		Values   []string
	}
	root.Empty = &root.Inline
	root.ZeroSize = new([pairSize]struct{})
	root.Values = []string{"real allocation"}
	work, commit, err := defaults.Stage(&root)
	if err != nil {
		t.Fatal(err)
	}
	if work.Empty != &work.Inline || work.ZeroSize == nil || work.Absent != nil {
		t.Fatal("lost zero-storage array pointer")
	}
	commit()
	if root.Empty != &root.Inline || root.ZeroSize == nil || root.Absent != nil {
		t.Fatal("lost committed zero-storage pointers")
	}
}

// Zero is the defined length of an empty array.
const zeroLength = 0

// Disjoint views can be adjacent in memory while pointing at independent
// source regions. A pointer to the first element of either must follow it.
//
//	tests: defaults.Copy
//	behaviour: pointers to the first element of adjacent views each follow their own view
//	ft:id=defaults.properties.copy_selects_first_element_of_adjacent_views
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestCopySelectsFirstElementOfAdjacentViews(t *testing.T) {
	backing := []string{"left", "right"}
	src := struct {
		Left, Right         []string
		PickLeft, PickRight *string
	}{
		backing[:singleton:singleton], backing[second:], &backing[first], &backing[second],
	}
	out, err := defaults.Copy(src)
	if err != nil {
		t.Fatal(err)
	}
	if out.PickLeft != &out.Left[first] || out.PickRight != &out.Right[first] || out.PickLeft == src.PickLeft || out.PickRight == src.PickRight {
		t.Fatal("pointer selected the wrong backing storage")
	}
}

// A pointer to the prefix array can start inside a longer source slice even
// when the slice extends past the original array's declared end.
//
//	tests: defaults.Stage
//	behaviour: an array pointer and a slice reaching past its end share one staged backing
//	ft:id=defaults.properties.array_prefix_inside_longer_slice
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestArrayPrefixInsideLongerSlice(t *testing.T) {
	src := []string{"first", "array head", "array tail", "last"}
	owner := struct {
		Prefix *[pairSize]string
		Long   []string
	}{(*[pairSize]string)(src), src[second:]}
	work, _, err := defaults.Stage(&owner)
	if err != nil {
		t.Fatal(err)
	}
	if &work.Long[first] != &work.Prefix[second] || !slices.Equal(work.Long, owner.Long) || &work.Long[first] == &src[second] {
		t.Fatal("prefix failed to share backing storage")
	}
}

// TestStageRebasesEachReferenceInSequence
//
//	tests: defaults.Stage
//	behaviour: every reference in a list points back into the original after commit
//	ft:id=defaults.properties.stage_rebases_each_reference_in_sequence
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageRebasesEachReferenceInSequence(t *testing.T) {
	type data struct {
		Label    string
		Slots    [pairSize]*string
		Pointers []any
	}
	var owner data
	owner.Slots[first] = &owner.Label
	owner.Pointers = []any{&owner.Label, owner.Slots[:], &owner.Slots[second]}
	work, commit, err := defaults.Stage(&owner)
	if err != nil {
		t.Fatal(err)
	}
	*work.Slots[first] = "committed"
	if owner.Label != "" {
		t.Fatal("uncommitted stage changed the source")
	}
	commit()
	if owner.Slots[first] != &owner.Label || owner.Pointers[first].(*string) != &owner.Label || &owner.Pointers[second].([]*string)[first] != &owner.Slots[first] || owner.Pointers[third].(**string) != &owner.Slots[second] {
		t.Fatal("sequence contains a reference to the expired stage")
	}
}

// TestCopyPreservesViewIntoArraySliceElement
//
//	tests: defaults.Copy
//	behaviour: a view into an array held in a slice points at the copied element
//	ft:id=defaults.properties.copy_preserves_view_into_array_slice_element
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestCopyPreservesViewIntoArraySliceElement(t *testing.T) {
	backing := [][pairSize]string{{"left", "right"}}
	source := struct {
		Rows [][pairSize]string
		Row  []string
	}{backing, backing[first][:]}
	copy, err := defaults.Copy(source)
	if err != nil || &copy.Row[first] != &copy.Rows[first][first] || &copy.Row[first] == &backing[first][first] {
		t.Fatal(copy, err)
	}
}
