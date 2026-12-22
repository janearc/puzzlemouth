// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package unit_test

import (
	"errors"

	"github.com/janearc/puzzlemouth/pzmtest/unit"

	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestUnitIsolation
//
//	tests: unit.Run
//	behaviour: a selected test runs and passes, and a pattern matching nothing is an error
//	ft:id=unit.unit.unit_isolation
//	ft:role=correctness
//	ft:inputs=fixture:testdata/isolation;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestUnitIsolation(t *testing.T) {
	dir := filepath.Join("testdata", "isolation")
	ctx := t.Context()
	var log strings.Builder
	if err := unit.Run(ctx, dir, ".", "TestClock|TestClock/missing", &log); err != nil {
		t.Fatal(err, log.String())
	}
	if !strings.Contains(log.String(), "--- PASS: TestClock") {
		t.Fatal(log.String())
	}
	if err := unit.Run(ctx, dir, ".", "TestClock/missing|TestClock", nil); err == nil || err.Error() != "no unit tests ran" {
		t.Fatal(err)
	}

}

// TestInvalidPackagesAndFailedBuild
//
//	tests: unit.Run
//	behaviour: a bad package argument or a failed build is returned as an error
//	ft:id=unit.unit.invalid_packages_and_failed_build
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestInvalidPackagesAndFailedBuild(t *testing.T) {
	dir := t.TempDir()
	for _, pkg := range []string{"", "-args"} {
		if err := unit.Run(t.Context(), dir, pkg, ".", nil); err == nil || !strings.Contains(err.Error(), "invalid test package") {
			t.Fatal(err)
		}
	}
	if err := unit.Run(t.Context(), dir, "./missing", ".", nil); err == nil || !strings.Contains(err.Error(), "build WASI tests") {
		t.Fatal(err)
	}
}

// TestTemporaryBuildDirectoryAndMissingTestBinaryErrors
//
//	tests: unit.Run
//	behaviour: a missing test binary or temporary directory is reported as not existing
//	ft:id=unit.unit.temporary_build_directory_and_missing_test_binary_errors
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestTemporaryBuildDirectoryAndMissingTestBinaryErrors(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module no.tests\ngo 1.27.3\n", "nothing.go": "package nothing\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := unit.Run(t.Context(), dir, ".", ".", nil); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing test executable: %v", err)
	}
	for _, key := range []string{"TMPDIR", "TMP", "TEMP"} {
		t.Setenv(key, filepath.Join(dir, "missing"))
	}
	if err := unit.Run(t.Context(), dir, ".", ".", nil); !errors.Is(err, os.ErrNotExist) || !strings.Contains(err.Error(), filepath.Join(dir, "missing")) {
		t.Fatalf("missing temp directory: %v", err)
	}
}
