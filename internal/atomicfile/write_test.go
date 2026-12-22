// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package atomicfile_test

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"testing/iotest"

	"github.com/janearc/puzzlemouth/internal/atomicfile"
)

// onlyTarget is the defined entry count after removing the failed temporary file.
const onlyTarget = 1

// TestPublishReplacesOnlyTheTarget
//
//	tests: atomicfile.Write
//	behaviour: writes replace the target and failed ones leave no other files behind
//	ft:id=atomicfile.write.publish_replaces_only_the_target
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestPublishReplacesOnlyTheTarget(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "result")
	for _, data := range []string{"previous", "next"} {
		if err := atomicfile.Write(path, strings.NewReader(data)); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(path)
		if err != nil || string(got) != data {
			t.Fatalf("%q %v", got, err)
		}
	}
	if err := atomicfile.Write(filepath.Join(dir, "missing", "result"), strings.NewReader("")); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
	blocked := filepath.Join(dir, "folder")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	if err := atomicfile.Write(blocked, strings.NewReader("x")); err == nil {
		t.Fatal("replaced directory")
	}
	entries, err := os.ReadDir(dir)
	var names []string
	for _, entry := range entries {
		names = append(names, entry.Name())
	}
	if err != nil || !slices.Equal(names, []string{"folder", "result"}) {
		t.Fatal(entries, err)
	}
}

// TestFailedStreamCannotReplaceTarget
//
//	tests: atomicfile.Write
//	behaviour: a reader that fails partway returns its error and leaves the old file alone
//	anti-test of: TestPublishReplacesOnlyTheTarget
//	ft:id=atomicfile.write.failed_stream_cannot_replace_target
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestFailedStreamCannotReplaceTarget(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	if err := os.WriteFile(target, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	// Copy a prefix before failing so the cleanup also covers partial data.
	prefix := strings.NewReader("prefix")
	failure := iotest.ErrReader(io.ErrUnexpectedEOF)
	content := io.MultiReader(prefix, failure)
	if err := atomicfile.Write(target, content); !errors.Is(err, io.ErrUnexpectedEOF) {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || string(got) != "old" {
		t.Fatal(string(got), err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != onlyTarget {
		t.Fatal(entries, err)
	}
}
