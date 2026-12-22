// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package defaults_test

import (
	"slices"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/defaults"
)

// The copy and staging fixtures use successive array positions for overlapping
// views. Sizes follow from the last position included in each layout.
const (
	first = iota
	second
	third
	fourth
	fifth
	afterFifth
)

const (
	singleton  = second
	pairSize   = third
	tripleSize = fourth
)

// An opaque callback has identity and cannot be detached by copying.
func callback() {}

// TestCopyIsolatesCyclesMapsAndInterfaces
//
//	tests: defaults.Copy
//	behaviour: a copy keeps cycles and shared references and does not reach the original
//	ft:id=defaults.copy.copy_isolates_cycles_maps_and_interfaces
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestCopyIsolatesCyclesMapsAndInterfaces(t *testing.T) {
	type node struct {
		Next   *node
		Values []string
		Link   any
	}
	root := &node{Values: []string{"original", "last"}}
	root.Next = root
	entries := map[string]*node{"first": root, "second": root}
	root.Link = entries
	out, err := defaults.Copy(entries)
	if err != nil {
		t.Fatal(err)
	}
	x := out["first"]
	if x == nil || x == root || x.Next != x || out["second"] != x || x.Link.(map[string]*node)["first"] != x {
		t.Fatal("copy lost a shared reference or cycle")
	}
	x.Values[first] = "changed"
	delete(out, "second")
	if root.Values[first] != "original" || entries["second"] != root {
		t.Fatal("copy mutated default")
	}
}

// TestOpaqueDefaults
//
//	tests: defaults.Copy
//	behaviour: channels, funcs, private references and pointer keys are refused but times copy
//	ft:id=defaults.copy.opaque_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestOpaqueDefaults(t *testing.T) {
	for _, value := range []any{make(chan int), callback, struct{ secret []string }{[]string{"private"}}, map[*int]string{new(int): "id"}} {
		if _, err := defaults.Copy(value); err == nil {
			t.Errorf("accepted %T", value)
		}
	}
	now := time.Now()
	got, err := defaults.Copy(now)
	if err != nil || got != now {
		t.Fatal(got, err)
	}
}

// TestNestedMutableDefaults
//
//	tests: defaults.Copy
//	behaviour: nested mutable or opaque values are refused or copied and nil fields stay nil
//	ft:id=defaults.copy.nested_mutable_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestNestedMutableDefaults(t *testing.T) {
	type private struct{ hidden any }
	fixed, err := time.Parse(time.RFC3339, "2026-01-01T00:00:00+01:00")
	if err != nil {
		t.Fatal(err)
	}
	for _, good := range []any{private{}, private{"literal"}, private{[pairSize]string{"low", "high"}}, private{struct{ When time.Time }{fixed}}, map[time.Time]bool{fixed: true}} {
		if _, err := defaults.Copy(good); err != nil {
			t.Fatalf("%T: %v", good, err)
		}
	}
	for _, bad := range []any{private{struct{ Payload [pairSize][]string }{[pairSize][]string{nil, {"private"}}}}, struct{ Payload any }{make(chan int)}, [pairSize]any{nil, callback}, []any{nil, callback}, map[string]any{"callback": callback}} {
		if _, err := defaults.Copy(bad); err == nil {
			t.Errorf("accepted %T", bad)
		}
	}
	original := [pairSize][]string{{"left"}, {"right"}}
	copied, err := defaults.Copy(original)
	if err != nil {
		t.Fatal(err)
	}
	copied[first][first] = "changed left"
	copied[second][first] = "changed right"
	if original[first][first] != "left" || original[second][first] != "right" {
		t.Fatal("array elements still share storage")
	}
	type nested struct {
		List    []int
		Mapping map[string]int
		Pointer *int
	}
	zero, err := defaults.Copy(nested{})
	if err != nil || zero.List != nil || zero.Mapping != nil || zero.Pointer != nil {
		t.Fatal(zero, err)
	}
}

// TestSliceViewsKeepTheirLengthsAndValues
//
//	tests: defaults.Copy
//	behaviour: overlapping views keep their lengths and a private array of pointers is refused
//	ft:id=defaults.copy.slice_views_keep_their_lengths_and_values
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestSliceViewsKeepTheirLengthsAndValues(t *testing.T) {
	base := []string{"first", "middle", "last"}
	type views struct{ Short, Long []string }
	want := views{base[:singleton], base[:]}
	got, err := defaults.Copy(want)
	if err != nil || !slices.Equal(got.Short, want.Short) || !slices.Equal(got.Long, want.Long) {
		t.Fatal(got, err)
	}
	if _, err := defaults.Copy(struct{ hidden [pairSize]*int }{[pairSize]*int{new(int), nil}}); err == nil {
		t.Fatal("mutable first private array element accepted")
	}
}

// TestTransitiveOverlapThroughEmptyViewAndCycle
//
//	tests: defaults.Copy
//	behaviour: views joined through spare capacity and a cycle still share storage after copy
//	ft:id=defaults.copy.transitive_overlap_through_empty_view_and_cycle
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestTransitiveOverlapThroughEmptyViewAndCycle(t *testing.T) {
	base := make([]any, afterFifth)
	left, bridge, right := base[:second:third], base[second:second:fifth], base[fourth:fifth:afterFifth]
	base[first], base[fifth] = right, left
	type views struct{ Right, Bridge, Left []any }
	got, err := defaults.Copy(views{right, bridge, left})
	if err != nil {
		t.Fatal(err)
	}
	middle := got.Bridge[:cap(got.Bridge)]
	got.Left[:cap(got.Left)][second] = "left"
	got.Right[first] = "right"
	if middle[first] != "left" || middle[third] != "right" || got.Left[first].([]any)[first] != "right" || base[second] != nil || base[fourth] != nil {
		t.Fatal("copied views lost shared storage or changed original")
	}
	if &got.Right[:cap(got.Right)][second].([]any)[first] != &got.Left[first] {
		t.Fatal("cycle through spare capacity does not point to the copy")
	}
}
