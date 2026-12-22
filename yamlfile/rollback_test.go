// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package yamlfile_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/yamlfile"
)

// TestRollbackMutableDefaults
//
//	tests: yamlfile.Read
//	behaviour: a refused update leaves default maps and pointed values unchanged
//	ft:id=yamlfile.rollback.rollback_mutable_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestRollbackMutableDefaults(t *testing.T) {
	x := "original"
	config := struct {
		Entries map[string]string `yaml:"m"`
		Pointer *string           `yaml:"p"`
	}{map[string]string{"x": x}, &x}
	if err := yamlfile.Read("file", []byte("m: {x: changed}\np: changed\nbad: true"), &config); err == nil || config.Entries["x"] != "original" || x != "original" {
		t.Fatal(config, x, err)
	}
}

// TestDocumentFreeInputPreservesOpaqueDefaults
//
//	tests: yamlfile.Read
//	behaviour: input with no document leaves opaque defaults, while a document is refused
//	ft:id=yamlfile.rollback.document_free_input_preserves_opaque_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestDocumentFreeInputPreservesOpaqueDefaults(t *testing.T) {
	value := struct{ private map[string]string }{map[string]string{"keep": "opaque"}}
	for _, text := range []string{"", "#", "#first\n\n # second\n", "\ufeff# only comments\n"} {
		if err := yamlfile.Read("empty.yml", []byte(text), &value); err != nil {
			t.Errorf("%q: %v", text, err)
		}
	}
	for _, text := range []string{"# heading\n1", "# heading\n{}"} {
		if err := yamlfile.Read("real.yml", []byte(text), &value); err == nil {
			t.Errorf("opaque defaults reached by %q", text)
		}
	}
}

// TestUTF16CommentOnlyStreamPreservesDefaults
//
//	tests: yamlfile.Read
//	behaviour: a UTF-16 stream of comments leaves the value untouched
//	ft:id=yamlfile.rollback.utf16_comment_only_stream_preserves_defaults
//	ft:role=correctness
//	ft:inputs=fixture:testdata/comment-only-utf16.yml
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestUTF16CommentOnlyStreamPreservesDefaults(t *testing.T) {
	value := struct{ private chan int }{make(chan int)}
	original := value
	raw, err := examplesFS.ReadFile("testdata/comment-only-utf16.yml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yamlfile.Read("settings.yaml", raw, &value); err != nil || value != original {
		t.Fatalf("%v, %v", value, err)
	}
}

// TestSettingsAfterComment
//
//	tests: yamlfile.Read
//	behaviour: settings after a comment are read with every YAML line ending
//	ft:id=yamlfile.rollback.settings_after_comment
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestSettingsAfterComment(t *testing.T) {
	for _, end := range []string{"\n", "\r", "\r\n", "\u0085", "\u2028", "\u2029"} {
		value := struct{ Name string }{"default"}

		if err := yamlfile.Read("settings.yaml", []byte("# heading"+end+"name: new"+end), &value); err != nil || value.Name != "new" {
			t.Errorf("line ending %q: read %q, error %v", end, value.Name, err)
		}
		if err := yamlfile.Read("settings.yaml", []byte("# heading"+end+"unknown: true"+end), &value); err == nil || value.Name != "new" {
			t.Errorf("line ending %q: unknown key, value %q, error %v", end, value.Name, err)
		}
	}
}

// TestReadPreservesOverlappingDefaults
//
//	tests: yamlfile.Read
//	behaviour: overlapping default slices stay shared, with their capacity, apart from the original
//	ft:id=yamlfile.rollback.read_preserves_overlapping_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestReadPreservesOverlappingDefaults(t *testing.T) {
	base := []string{"first", "second", "third", "last"}
	type view []string
	initial := struct {
		Name   string
		Values []string
		Views  map[string]view
	}{Values: base[:third:fourth], Views: map[string]view{"tail": base[second:fourth]}}
	if err := yamlfile.Read("settings.yaml", []byte("name: changed"), &initial); err != nil {
		t.Fatal(err)
	}
	tail := initial.Views["tail"]
	initial.Values[second] = "updated"
	if initial.Name != "changed" || tail[first] != "updated" || base[second] != "second" || cap(initial.Values) != len(base[second:]) || cap(tail) != len(base[second:]) || tail[:cap(tail)][third] != "last" {
		t.Fatalf("read %+v, original %v", initial, base)
	}
	grown := append(initial.Values, "appended")
	if grown[third] != "appended" || tail[second] != "appended" || base[third] != "third" {
		t.Fatalf("append lost shared capacity: %v %v %v", grown, tail, base)
	}
}
