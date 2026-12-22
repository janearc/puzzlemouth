// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package mockproject_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzmtest"
	"github.com/janearc/puzzlemouth/pzmtest/internal/mockproject"
	"golang.org/x/tools/go/packages"
)

// TestProjectChecksPreserveGoLoaderErrors
//
//	tests: mockproject.CheckCalls, pzmtest.Mocks
//	behaviour: missing directories and type errors come back from the checks
//	ft:id=mockproject.discovery.project_checks_preserve_go_loader_errors
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestProjectChecksPreserveGoLoaderErrors(t *testing.T) {
	root := t.TempDir()
	for _, check := range []func(context.Context, string) error{
		checkMocks, mockproject.CheckCalls,
	} {
		if err := check(t.Context(), filepath.Join(root, "missing")); err == nil {
			t.Fatal("accepted a missing module directory")
		}
	}
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module bad.local\n\ngo 1.27.3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "broken.go"), []byte("package broken\nvar a = unknownSymbol\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := mockproject.CheckCalls(t.Context(), root); err == nil || !strings.Contains(err.Error(), "unknownSymbol") {
		t.Fatal(err)
	}
	if err := pzmtest.Mocks(t.Context(), root, true); err == nil || !strings.Contains(err.Error(), "unknownSymbol") {
		t.Fatalf("missing diagnostic for invalid package: %v", err)
	}
}

// TestMockGenerationPreservesChangesToDiscoveredSources
//
//	tests: mockproject.Sync
//	behaviour: a source broken or moved after loading makes Sync fail with the cause
//	ft:id=mockproject.discovery.mock_generation_preserves_changes_to_discovered_sources
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestMockGenerationPreservesChangesToDiscoveredSources(t *testing.T) {
	dir := t.TempDir()
	source := filepath.Join(dir, "api.go")
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module changes.local\ngo 1.27.3\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(source, []byte("package api\ntype Reader interface{Read() error}\n"), 0600); err != nil {
		t.Fatal(err)
	}
	pkg := loadPackage(t, dir)
	for _, tc := range []struct{ body, want string }{{"not go", "expected 'package'"}, {"//go:build (((\n\npackage api\n", "missing close paren"}} {
		if err := os.WriteFile(source, []byte(tc.body), 0600); err != nil {
			t.Fatal(err)
		}
		if err := mockproject.Sync(t.Context(), pkg, true); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("%q: %v", tc.body, err)
		}
	}
	// A package with no interfaces can also disappear after discovery.
	const updatedSource = "package api\nconst N = true\n"
	if err := os.WriteFile(source, []byte(updatedSource), 0600); err != nil {
		t.Fatal(err)
	}
	pkg = loadPackage(t, dir)
	removed := filepath.Join(t.TempDir(), "moved")
	if err := os.Rename(dir, removed); err != nil {
		t.Fatal(err)
	}
	if err := mockproject.Sync(t.Context(), pkg, true); !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}

func checkMocks(ctx context.Context, root string) error { return pzmtest.Mocks(ctx, root, false) }

func loadPackage(t *testing.T, dir string) *packages.Package {
	t.Helper()
	pkgs, err := packages.Load(&packages.Config{Dir: dir, Mode: packages.LoadSyntax}, ".")
	if err != nil {
		t.Fatal(err)
	}
	const expected = 1 // Defined count for this fixture's single package.
	if len(pkgs) != expected {
		t.Fatal(pkgs)
	}
	const onlyPackage = 0 // Defined index of the only loaded package after checking its count.
	pkg := pkgs[onlyPackage]
	for _, problem := range pkg.Errors {
		t.Error(problem)
	}
	if t.Failed() {
		t.FailNow()
	}
	return pkg
}
