// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package defaults_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/internal/defaults"
)

// TestStageRebasesSharedStorageOnCommit
//
//	tests: defaults.Stage
//	behaviour: changes stay staged until commit, which keeps aliases and private fields
//	ft:id=defaults.stage.stage_rebases_shared_storage_on_commit
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageRebasesSharedStorageOnCommit(t *testing.T) {
	type cell struct{ Number string }
	type config struct {
		Cells    [tripleSize]cell
		View     []cell
		Pick     *string
		Heap     []cell
		Choice   *cell
		Indirect *cell
		Links    [singleton]any
		Map      map[string]any
		Simple   map[string]string
		Empty    []int
		Zero     []struct{}
		Unset    *int
		Numbers  [pairSize]string
		private  string
	}
	x := config{private: "secret", Heap: make([]cell, pairSize), Indirect: &cell{"indirect"}, Empty: []int{}, Zero: make([]struct{}, pairSize), Simple: map[string]string{"x": "original"}}
	x.View = x.Cells[second:third]
	x.Pick = &x.Cells[second].Number
	x.Choice = &x.Heap[second]
	x.Map = map[string]any{"pick": x.Pick}
	x.Map["self"] = x.Map
	x.Links[first] = x.Map
	work, commit, err := defaults.Stage(&x)
	if err != nil {
		t.Fatal(err)
	}
	*work.Pick = "inline change"
	work.Choice.Number = "heap change"
	if work.View[first].Number != "inline change" || work.Heap[second].Number != "heap change" || x.Cells[second].Number != "" || x.Heap[second].Number != "" {
		t.Fatal("stage lost isolation or alias")
	}
	commit()
	if x.private != "secret" || x.Pick != &x.Cells[second].Number || &x.View[first] != &x.Cells[second] || x.Choice != &x.Heap[second] || x.Links[first].(map[string]any)["self"].(map[string]any)["pick"] != x.Pick {
		t.Fatal("commit lost ownership")
	}
}

// TestStagePointerIntoScalarSlice
//
//	tests: defaults.Stage
//	behaviour: writes through pointers into a slice and an array land on commit
//	ft:id=defaults.stage.stage_pointer_into_scalar_slice
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStagePointerIntoScalarSlice(t *testing.T) {
	data := []string{"left", "middle", "right"}
	x := struct {
		Data     []string
		Selected *string
		Array    [pairSize]string
		Slot     *string
	}{Data: data, Selected: &data[second]}
	x.Slot = &x.Array[first]
	work, commit, err := defaults.Stage(&x)
	if err != nil {
		t.Fatal(err)
	}
	*work.Selected = "data change"
	*work.Slot = "slot change"
	commit()
	if x.Data[second] != "data change" || x.Array[first] != "slot change" || x.Slot != &x.Array[first] || data[second] != "middle" {
		t.Fatal(x)
	}
}

// TestStageRefusesOpaqueDefault
//
//	tests: defaults.Stage
//	behaviour: a channel is refused with no staged value and no commit
//	ft:id=defaults.stage.stage_refuses_opaque_default
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestStageRefusesOpaqueDefault(t *testing.T) {
	value := make(chan int)
	work, commit, err := defaults.Stage(&value)
	if err == nil || work != nil || commit != nil {
		t.Fatal("staged channel")
	}
}

// TestArrayPrefixAndLongerView
//
//	tests: defaults.Stage
//	behaviour: an array pointer and a longer slice share a staged copy apart from other slices
//	ft:id=defaults.stage.array_prefix_and_longer_view
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestArrayPrefixAndLongerView(t *testing.T) {
	backing := []string{"left", "middle", "right", "end"}
	x := struct {
		Prefix   *[pairSize]string
		Long     []string
		Separate []string
	}{(*[pairSize]string)(backing), backing, []string{"separate"}}
	work, _, err := defaults.Stage(&x)
	if err != nil {
		t.Fatal(err)
	}
	if &work.Prefix[first] != &work.Long[first] || len(work.Long) != len(backing) || work.Long[fourth] != "end" || work.Separate[first] != "separate" || &work.Separate[first] == &x.Separate[first] {
		t.Fatal(work)
	}
}

// TestStageIndependentScalarPointerAndDisjointArrays
//
//	tests: defaults.Stage
//	behaviour: a lone pointer is copied and disjoint views rebind to their own arrays
//	ft:id=defaults.stage.stage_independent_scalar_pointer_and_disjoint_arrays
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestStageIndependentScalarPointerAndDisjointArrays(t *testing.T) {
	x := struct {
		Number                  *int
		FirstArray, SecondArray [pairSize]string
		First, Second           []string
	}{Number: new(int)}
	x.First = x.FirstArray[:]
	x.Second = x.SecondArray[:]
	work, commit, err := defaults.Stage(&x)
	if err != nil {
		t.Fatal(err)
	}
	if work.Number == x.Number {
		t.Fatal("shared standalone scalar")
	}
	commit()
	if &x.First[first] != &x.FirstArray[first] || &x.Second[first] != &x.SecondArray[first] {
		t.Fatal("failed to bind disjoint views")
	}
}

// TestArrayPointerToOffsetInInlineArray
//
//	tests: defaults.Stage
//	behaviour: an array pointer into the middle of an inline array keeps its offset
//	ft:id=defaults.stage.array_pointer_to_offset_in_inline_array
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestArrayPointerToOffsetInInlineArray(t *testing.T) {
	x := struct {
		Data   [afterFifth]string
		Window *[pairSize]string
	}{}
	x.Window = (*[pairSize]string)(x.Data[second:])
	work, commit, err := defaults.Stage(&x)
	if err != nil {
		t.Fatal(err)
	}
	work.Window[second] = "changed"
	if x.Data[third] != "" || work.Data[third] != "changed" {
		t.Fatal("stage lost isolation or array pointer")
	}
	commit()
	if &x.Window[first] != &x.Data[second] || x.Data[third] != "changed" {
		t.Fatal("array pointer lost its offset")
	}
}
