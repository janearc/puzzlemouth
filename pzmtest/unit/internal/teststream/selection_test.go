// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package teststream_test

import (
	"bytes"
	"testing"

	"github.com/janearc/puzzlemouth/pzmtest/unit/internal/teststream"
	"pgregory.net/rapid"
)

// TestGuestMarkersAndEscapedFilters
//
//	tests: teststream.Decode
//	behaviour: escaped and control names are selected, output bytes kept, bad patterns refused
//	ft:id=teststream.selection.guest_markers_and_escaped_filters
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestGuestMarkersAndEscapedFilters(t *testing.T) {
	raw := []byte("\x16=== RUN   TestPipe/a|b\nx\x1b\x16\x1b!\x1b")
	out, ok := teststream.Decode(raw, `TestPipe/a\|b`)
	if !ok || !bytes.HasSuffix(out, []byte("x\x16\x1b!\x1b")) {
		t.Fatal(ok, out)
	}
	if _, ok := teststream.Decode([]byte("\x16=== RUN   Test/A\x01B\n"), "Test/A\x01B"); !ok {
		t.Fatal("control-character selector")
	}
	if _, ok := teststream.Decode(raw, "["); ok {
		t.Fatal("accepted invalid regexp")
	}
}

// TestSelectionRequiresCompleteFrameworkRun
//
//	tests: teststream.Decode
//	behaviour: only a whole marked RUN record can satisfy a test pattern
//	ft:id=teststream.selection.selection_requires_complete_framework_run
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestSelectionRequiresCompleteFrameworkRun(t *testing.T) {
	output := []byte("\x16=== RUN   TestParent\n=== RUN   TestParent/fake\nuser output without newline\x16=== RUN   TestParent/group/has_space\n")
	for pattern, want := range map[string]bool{
		"": true, "TestParent": true, "TestParent/fake": false, "TestOther|TestParent/group/has space": true,
		"TestParent/(group|other)/has[_/]space": true, "TestParent/group/missing": false,
		"TestOther/group|TestParent/missing": false,
	} {
		if _, ok := teststream.Decode(output, pattern); ok != want {
			t.Errorf("pattern %q selected=%v", pattern, ok)
		}
	}
}

// TestDiagnosticMarkersAndNameRecords
//
//	tests: teststream.Decode
//	behaviour: marker bytes are stripped and NAME records dropped from the output
//	ft:id=teststream.selection.diagnostic_markers_and_name_records
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestDiagnosticMarkersAndNameRecords(t *testing.T) {
	raw := []byte("\x16=== NAME  TestX\n\x16=== RUN   TestX\n\x0ereason\x0f\n\x16=== NAME  TestX")
	got, ok := teststream.Decode(raw, "TestX")
	if !ok || string(got) != "=== RUN   TestX\nreason\n" {
		t.Fatalf("%v %q", ok, got)
	}
}

// TestFrameworkSelectionRequiresUnquotedRecords pairs each recognized RUN
// with the same payload emitted as user text or as an escaped marker.
//
//	tests: teststream.Decode
//	behaviour: a RUN line counts only with a bare marker, never as user text or escaped
//	ft:id=teststream.selection.framework_selection_requires_unquoted_records
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestFrameworkSelectionRequiresUnquotedRecords(t *testing.T) { rapid.Check(t, frameworkNames) }

func frameworkNames(t *rapid.T) {
	name := rapid.StringMatching("Test[A-Z][a-z]{1,12}").Draw(t, "name")
	sub := rapid.StringMatching("[a-z]{1,12}").Draw(t, "subtest")
	raw := "=== RUN   " + name + "/" + sub + "\n"
	pattern := "^" + name + "$/^" + sub + "$"
	for _, tc := range []struct {
		prefix   string
		selected bool
	}{{"\x16", true}, {"", false}, {"\x1b\x16", false}} {
		_, selected := teststream.Decode([]byte(tc.prefix+raw), pattern)
		if selected != tc.selected {
			t.Fatal(tc.prefix, raw, selected)
		}
	}
}

// A bracket expression consumes its internal slash or vertical bar, then the
// slash after its closing bracket must start the next test path component.
// Go accepts an unmatched ']' in a regexp as a literal character.
//
//	tests: teststream.Decode
//	behaviour: a slash or bar inside brackets does not split the pattern into subtests
//	ft:id=teststream.selection.brackets_end_before_the_next_subtest
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestBracketsEndBeforeTheNextSubtest(t *testing.T) {
	for _, tc := range []struct{ pattern, name, near string }{
		{"^Test[A|B]$/^leaf$", "TestB/leaf", "TestB/missing"},
		{"^Test[/A]$/^leaf$", "TestA/leaf", "TestB/leaf"},
		{"^Test]$/^leaf$", "Test]/leaf", "Test]/missing"},
	} {
		_, yes := teststream.Decode([]byte("\x16=== RUN   "+tc.name+"\n"), tc.pattern)
		_, no := teststream.Decode([]byte("\x16=== RUN   "+tc.near+"\n"), tc.pattern)
		if !yes || no {
			t.Errorf("%q: selected expected=%v, selected near match=%v", tc.pattern, yes, no)
		}
	}
}
