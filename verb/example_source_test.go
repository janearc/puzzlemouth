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
