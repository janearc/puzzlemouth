// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package defaults_test

import (
	_ "embed"
	"encoding/json"
	"runtime"
	"testing"
	"weak"

	"github.com/janearc/puzzlemouth/internal/defaults"
)

//go:embed testdata/copy-allocation.json
var allocationExample []byte

// The backing store needs one element per source slot, independent of the
// element's width. Check bytes rather than allocation count, which stays fixed
// even when an incorrectly sized backing array is much too large.
//
//	tests: defaults.Copy
//	behaviour: copying a string slice stays within a byte limit on allocation
//	ft:id=defaults.storage.copy_allocates_in_elements
//	ft:role=regression
//	ft:inputs=fixture:testdata/copy-allocation.json
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestCopyAllocatesInElements(t *testing.T) {
	var example struct {
		Elements              int    `json:"elements"`
		MaximumAllocatedBytes uint64 `json:"maximumAllocatedBytes"`
	}
	if err := json.Unmarshal(allocationExample, &example); err != nil {
		t.Fatal(err)
	}
	original := make([]string, example.Elements)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	copy, err := defaults.Copy(original)
	runtime.ReadMemStats(&after)
	if err != nil || len(copy) != len(original) {
		t.Fatal(err, len(copy))
	}
	if used := after.TotalAlloc - before.TotalAlloc; used > example.MaximumAllocatedBytes {
		t.Fatalf("copy allocated %d bytes for %d strings; limit %d", used, len(original), example.MaximumAllocatedBytes)
	}
}

// A retained disjoint view must not pin values assigned to a dropped sibling.
//
//	tests: defaults.Copy
//	behaviour: a value held only by a dropped view is collected while its neighbour is kept
//	ft:id=defaults.storage.adjacent_disjoint_views_release_independently
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestAdjacentDisjointViewsReleaseIndependently(t *testing.T) {
	kept, unused := adjacentViews(t)
	runtime.GC()
	if unused.Value() != nil {
		t.Fatal("a disjoint view retained the discarded sibling")
	}
	runtime.KeepAlive(kept)
}

type stored struct{ Payload [pairSize]string }

// Keeping the allocation and its strong references inside this function avoids
// extending the lifetime of the value under test in the caller's stack frame.
func adjacentViews(t *testing.T) ([]*stored, weak.Pointer[stored]) {
	t.Helper()
	original := make([]*stored, pairSize)
	pair := struct{ Kept, Dropped []*stored }{original[:singleton:singleton], original[second:]}
	copied, err := defaults.Copy(pair)
	if err != nil {
		t.Fatal(err)
	}
	value := &stored{}
	copied.Dropped[first] = value
	return copied.Kept, weak.Make(value)
}

// Slice headers span several machine words. Their addresses are word aligned
// but need not be multiples of their size, so offsets must be measured from the
// start of the particular backing store.
//
//	tests: defaults.Copy
//	behaviour: a pointer to a slice header element follows it into the copy
//	ft:id=defaults.storage.slice_header_pointers_use_relative_offsets
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestSliceHeaderPointersUseRelativeOffsets(t *testing.T) {
	var backing struct {
		Left      [pairSize][]string
		Separator uintptr
		Right     [pairSize][]string
	}
	for _, values := range [][][]string{backing.Left[:], backing.Right[:]} {
		record := struct {
			Values   [][]string
			Selected *[]string
		}{values, &values[first]}
		clone, err := defaults.Copy(record)
		if err != nil || clone.Selected != &clone.Values[first] || clone.Selected == record.Selected {
			t.Fatal(err, clone)
		}
	}
}
