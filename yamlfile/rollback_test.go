package yamlfile_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/yamlfile"
)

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
