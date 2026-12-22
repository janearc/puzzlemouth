// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package verb_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/verb"
)

// TestManualReadsOnlyTopLevelTestFiles
//
//	tests: verb.ExampleSources
//	behaviour: sources come from top level test files only and an unreadable root is an error
//	ft:id=verb.example_source.manual_reads_only_top_level_test_files
//	ft:role=correctness
//	ft:inputs=inline;temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestManualReadsOnlyTopLevelTestFiles(t *testing.T) {
	files := fstest.MapFS{
		"sample_test.go":                 {Data: []byte("package fixture\nfunc Example_sample(){println(1)\n// Output: 1\n}\n")},
		"manual.md":                      {Data: []byte("# Manual")},
		"nested_test.go/invalid_test.go": {Data: []byte("not a Go file")},
	}
	got, err := verb.ExampleSources(files)
	if err != nil || len(got) != one || got["Example_sample"] == "" {
		t.Fatal(got, err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	got, err = verb.ExampleSources(os.DirFS(missing))
	if got != nil || !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("unreadable manual sources %v, %v", got, err)
	}
}
