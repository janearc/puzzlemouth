package teststream_test

import (
	"bytes"
	"testing"

	"github.com/janearc/puzzlemouth/pzmtest/unit/internal/teststream"
	"pgregory.net/rapid"
)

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
func TestDiagnosticMarkersAndNameRecords(t *testing.T) {
	raw := []byte("\x16=== NAME  TestX\n\x16=== RUN   TestX\n\x0ereason\x0f\n\x16=== NAME  TestX")
	got, ok := teststream.Decode(raw, "TestX")
	if !ok || string(got) != "=== RUN   TestX\nreason\n" {
		t.Fatalf("%v %q", ok, got)
	}
}

// TestFrameworkSelectionRequiresUnquotedRecords pairs each recognized RUN
// with the same payload emitted as user text or as an escaped marker.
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
