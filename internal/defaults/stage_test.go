package defaults_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/internal/defaults"
)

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

func TestStageRefusesOpaqueDefault(t *testing.T) {
	value := make(chan int)
	work, commit, err := defaults.Stage(&value)
	if err == nil || work != nil || commit != nil {
		t.Fatal("staged channel")
	}
}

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
