// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzmtest_test

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzmtest"
)

// Capture the helper's fatal diagnostic while retaining the real test's
// context, temporary directory, cleanup and helper stack.
type fatalProbe struct {
	testing.TB
	name, dir string
}
type diagnostic string

func (probe fatalProbe) Name() string { return probe.name }

func (probe fatalProbe) TempDir() string { return probe.dir }

func (probe fatalProbe) Fatalf(format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	panic(diagnostic(message))
}

func (probe fatalProbe) Fatal(args ...any) {
	message := fmt.Sprint(args...)
	panic(diagnostic(message))
}

// TestE2ERunnerDiagnostics
//
//	tests: pzmtest.BuildE2E
//	behaviour: bad names, packages, builds and runs each end in a fatal message saying why
//	ft:id=pzmtest.fatal.e2_e_runner_diagnostics
//	ft:role=correctness
//	ft:inputs=temp-files;child-process
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestE2ERunnerDiagnostics(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "main.go"), []byte("package main\nfunc main(){}"), 0600); err != nil {
		t.Fatal(err)
	}
	probe := fatalProbe{t, "TestE2EFixture", dir}
	wrong := probe
	wrong.name = "TestUnit"
	failBuild(t, wrong, "main.go", "must start with TestE2E")
	failBuild(t, probe, "-x", "invalid command package")
	failBuild(t, probe, "missing.go", "build missing.go")
	run := pzmtest.BuildE2E(probe, dir, "main.go")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	failRun(t, run, ctx, "context canceled")
	if err := os.Remove(filepath.Join(dir, "tool.exe")); err != nil {
		t.Fatal(err)
	}
	failRun(t, run, t.Context(), "run main.go")
}

// failBuild observes the diagnostic using a real consuming test context.
func failBuild(t *testing.T, probe fatalProbe, pkg, want string) {
	t.Helper()
	defer verifyFatal(t, want)
	pzmtest.BuildE2E(probe, probe.dir, pkg)
}

// failRun observes an execution failure through the normal returned callback.
func failRun(t *testing.T, run func(context.Context, []string, string) pzmtest.Result, ctx context.Context, want string) {
	t.Helper()
	defer verifyFatal(t, want)
	run(ctx, nil, "")
}

// verifyFatal catches only the diagnostic delivered by the helper's testing.TB.
func verifyFatal(t *testing.T, want string) {
	t.Helper()
	recovered := recover()
	got, ok := recovered.(diagnostic)
	if !ok || !strings.Contains(string(got), want) {
		t.Errorf("wanted %q, got %v", want, recovered)
	}
}
