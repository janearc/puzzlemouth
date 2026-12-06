package verb_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/verb"
)

func TestManualIncludesOnlyRunnableExamplesForThisBuild(t *testing.T) {
	fs := fstest.MapFS{
		"samples_test.go": {Data: []byte("package demo\nfunc Example_ok(){println(1)\n// Output: 1\n}\nfunc Example_missing(){println(2)}\n")},
		"unbuilt_test.go": {Data: []byte("//go:build never_pzm_test\n\npackage demo\nfunc Example_left(){println(3)\n// Output: 3\n}\n")},
	}
	sources, err := verb.ExampleSources(fs)
	if err != nil || len(sources) != one || !strings.Contains(sources["Example_ok"], "println(1)") {
		t.Fatal(sources, err)
	}
	fs["bad_test.go"] = &fstest.MapFile{Data: []byte("invalid source!")}
	if got, err := verb.ExampleSources(fs); got != nil || err == nil {
		t.Fatal(got, err)
	}
}
