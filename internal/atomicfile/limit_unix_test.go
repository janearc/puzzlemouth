// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux

package atomicfile_test

import (
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/janearc/puzzlemouth/internal/atomicfile"
)

// TestPartialWritePreservesPreviousFile
//
//	tests: atomicfile.Write
//	behaviour: a write cut off by the file size limit keeps the old file and leaves no temporary
//	ft:id=atomicfile.limit_unix.partial_write_preserves_previous_file
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=deterministic;build-tags:darwin,linux
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestPartialWritePreservesPreviousFile(t *testing.T) {
	const key = "PZM_TEST_ATOMIC_FILE_LIMIT"
	if path := os.Getenv(key); path != "" {
		signal.Ignore(syscall.SIGXFSZ)
		var lim syscall.Rlimit
		if err := syscall.Getrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
			t.Fatal(err)
		}
		original := lim
		// The fault is defined to occur after the first byte of the replacement.
		const partialBytes = 1
		lim.Cur = partialBytes
		if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &lim); err != nil {
			t.Fatal(err)
		}
		// The test binary writes coverage files after this test returns.
		defer restoreSizeLimit(t, original)
		if err := atomicfile.Write(path, strings.NewReader("replacement")); !errors.Is(err, syscall.EFBIG) {
			t.Fatalf("expected file size limit, got %v", err)
		}
		return
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "existing")
	if err := os.WriteFile(path, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestPartialWritePreservesPreviousFile$")
	cmd.Env = append(os.Environ(), key+"="+path)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != "old" {
		t.Fatalf("%q %v", got, err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil || len(entries) != onlyTarget {
		t.Fatal(entries, err)
	}
}

func restoreSizeLimit(t *testing.T, original syscall.Rlimit) {
	t.Helper()
	if err := syscall.Setrlimit(syscall.RLIMIT_FSIZE, &original); err != nil {
		t.Errorf("restore file size limit: %v", err)
	}
}
