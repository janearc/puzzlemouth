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
)

// TestMockGenerationAndDrift
//
//	tests: pzmtest.Mocks
//	behaviour: checks catch missing, stale and obsolete mocks and updates fix them
//	ft:id=mockproject.integration.mock_generation_and_drift
//	ft:role=correctness
//	ft:inputs=temp-files;env;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestMockGenerationAndDrift(t *testing.T) {
	module := newModule(t)
	dir := module.dir
	put := module.write
	put("store.go", "package store\n//line synthetic.go:100\ntype Store interface{Get(string)error}\ntype Alias = Store\ntype Scalar int\ntype Constraint interface{~int}\nconst N = 1\n")
	// Use go's cached, pinned tool. A real consumer module has its go.sum.
	t.Setenv("GOFLAGS", "-mod=mod -p=1")
	ctx := context.Background()
	if err := pzmtest.Mocks(ctx, dir, false); err == nil || !strings.Contains(err.Error(), "missing") {
		t.Fatalf("missing: %v", err)
	}
	if err := pzmtest.Mocks(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	if err := pzmtest.Mocks(ctx, dir, false); err != nil {
		t.Fatal(err)
	}
	mainMock, err := os.ReadFile(filepath.Join(dir, "pzm_mocks_store_test.go"))
	if err != nil || !strings.Contains(string(mainMock), "type MockStore struct") || strings.Contains(string(mainMock), "MockAlias") || strings.Contains(string(mainMock), "MockScalar") || strings.Contains(string(mainMock), "MockConstraint") {
		t.Fatalf("unexpected generated types: %v\n%s", err, mainMock)
	}
	module.checkTaggedDevice()
	put("store.go", "package store\ntype Store interface{Get(string)error;Put(string)error}\n")
	if err := pzmtest.Mocks(ctx, dir, false); err == nil || !strings.Contains(err.Error(), "stale") {
		t.Fatalf("stale: %v", err)
	}
	put("store.go", "package store\n")
	if err := pzmtest.Mocks(ctx, dir, false); err == nil || !strings.Contains(err.Error(), "obsolete mock") {
		t.Fatalf("missing obsolete-file diagnostic: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pzm_mocks_store_test.go")); err != nil {
		t.Fatal("check removed obsolete mock", err)
	}

	if err := pzmtest.Mocks(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "pzm_mocks_store_test.go")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
}

// TestMockCheckReportsMissingGoTool
//
//	tests: pzmtest.Mocks
//	behaviour: a module without mockgen pinned gets an error naming the module and tool
//	ft:id=mockproject.integration.mock_check_reports_missing_go_tool
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestMockCheckReportsMissingGoTool(t *testing.T) {
	dir := t.TempDir()
	for name, body := range map[string]string{"go.mod": "module unpinned.local\ngo 1.27.3\n", "store.go": "package sample\ntype Store interface{Read() error}\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := pzmtest.Mocks(t.Context(), dir, true); err == nil || !strings.Contains(err.Error(), "generate unpinned.local mocks:") || !strings.Contains(err.Error(), "mockgen") {
		t.Fatal(err)
	}
}

func (module moduleFixture) checkTaggedDevice() {
	t, dir, put, ctx := module.t, module.dir, module.write, module.t.Context()
	put("device.go", "//go:build mockdevice\n\npackage store\ntype Device interface{ Open() error }\n")
	t.Setenv("GOFLAGS", "-mod=mod -p=1 -tags=mockdevice")
	if err := pzmtest.Mocks(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	device := filepath.Join(dir, "pzm_mocks_device_test.go")
	generated, err := os.ReadFile(device)
	if err != nil || !strings.HasPrefix(string(generated), "//go:build mockdevice\n\n") {
		t.Fatal(string(generated), err)
	}
	t.Setenv("GOFLAGS", "-mod=mod -p=1")
	if err := pzmtest.Mocks(ctx, dir, true); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(device); err != nil {
		t.Fatal("inactive mock lost", err)
	}
}

type moduleFixture struct {
	t   *testing.T
	dir string
}

func (module moduleFixture) write(file, body string) {
	module.t.Helper()
	if err := os.WriteFile(filepath.Join(module.dir, file), []byte(body), 0600); err != nil {
		module.t.Fatal(err)
	}
}

func newModule(t *testing.T) moduleFixture {
	t.Helper()
	module := moduleFixture{t, t.TempDir()}
	for _, file := range []string{"go.mod", "go.sum"} {
		raw, err := os.ReadFile(filepath.Join("..", "..", "..", file))
		if err != nil {
			t.Fatal(err)
		}
		body := strings.ReplaceAll(string(raw), "module github.com/janearc/puzzlemouth", "module mockfixture.local")
		module.write(file, body)
	}
	return module
}

// TestAllRelaxedCallsReportOnceInSourceOrder
//
//	tests: mockproject.CheckCalls
//	behaviour: every relaxed expectation is reported once, in the order written
//	ft:id=mockproject.integration.all_relaxed_calls_report_once_in_source_order
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestAllRelaxedCallsReportOnceInSourceOrder(t *testing.T) {
	module := newModule(t)
	module.write("example.go", "package fixture\n")
	module.write("expect_test.go", "package fixture\nimport \"go.uber.org/mock/gomock\"\nfunc relax(c *gomock.Call){\n c.AnyTimes()\n c.MinTimes(1)\n c.MaxTimes(2)\n _=gomock.WithOverridableExpectations()\n}\n")
	err := mockproject.CheckCalls(t.Context(), module.dir)
	if err == nil {
		t.Fatal("accepted relaxed expectations")
	}
	lines := strings.Split(err.Error(), "\n")
	expected := []string{"AnyTimes", "MinTimes", "MaxTimes", "WithOverridableExpectations"}
	if len(lines) != len(expected) {
		t.Fatal(lines)
	}
	for i, want := range expected {
		if !strings.Contains(lines[i], want) {
			t.Fatal(lines)
		}
	}
}

// A generated marker on its own grants no ownership to this generator.
// Both the filename prefix and the test-file suffix must match.
//
//	tests: pzmtest.Mocks
//	behaviour: only files with both the mock prefix and test suffix are removed
//	ft:id=mockproject.integration.obsolete_sweep_leaves_similar_filenames_alone
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestObsoleteSweepLeavesSimilarFilenamesAlone(t *testing.T) {
	mod := newModule(t)
	mod.write("store.go", "package store\n")
	const contents = "// Code generated by MockGen. DO NOT EDIT.\n\npackage store\n"
	unowned := []string{"pzm_mocks_helper.go", "different_test.go"}
	for _, file := range unowned {
		mod.write(file, contents)
	}
	mod.write("pzm_mocks_obsolete_test.go", contents)
	if err := pzmtest.Mocks(t.Context(), mod.dir, true); err != nil {
		t.Fatal(err)
	}
	for _, file := range unowned {
		raw, err := os.ReadFile(filepath.Join(mod.dir, file))
		if err != nil || string(raw) != contents {
			t.Fatalf("unowned %s changed: %q %v", file, raw, err)
		}
	}
	_, err := os.Stat(filepath.Join(mod.dir, "pzm_mocks_obsolete_test.go"))
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatal(err)
	}
}
