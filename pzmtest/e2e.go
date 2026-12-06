package pzmtest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// BuildE2E compiles pkg in dir and returns a runner for the native binary.
// Call it from a test whose name starts with TestE2E.
func BuildE2E(test testing.TB, dir, pkg string) func(context.Context, []string, string) Result {
	test.Helper()
	if !strings.HasPrefix(test.Name(), "TestE2E") {
		test.Fatalf("native CLI test %s must start with TestE2E", test.Name())
	}
	if pkg == "" || strings.HasPrefix(pkg, "-") {
		test.Fatalf("invalid command package %q", pkg)
	}
	exe := filepath.Join(test.TempDir(), "tool.exe")
	build := exec.CommandContext(test.Context(), "go", "build", "-o", exe, pkg)
	build.Dir = dir
	if raw, err := build.CombinedOutput(); err != nil {
		test.Fatalf("build %s: %v: %s", pkg, err, raw)
	}
	return nativeCommand{test, dir, exe, pkg}.run
}

type nativeCommand struct {
	test          testing.TB
	dir, exe, pkg string
}

// run executes one invocation with the same directory as the build.
func (runner nativeCommand) run(ctx context.Context, words []string, input string) Result {
	test, dir, exe, pkg := runner.test, runner.dir, runner.exe, runner.pkg
	test.Helper()
	cmd := exec.CommandContext(ctx, exe, words...)
	cmd.Dir = dir
	cmd.Stdin = strings.NewReader(input)
	var out, errs bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errs
	err := cmd.Run()
	var exited *exec.ExitError
	if ctx.Err() != nil {
		test.Fatal(ctx.Err())
	}
	if err != nil && !errors.As(err, &exited) {
		test.Fatal(fmt.Errorf("run %s: %w", pkg, err))
	}
	return Result{code: cmd.ProcessState.ExitCode(), output: out.String(), errors: errs.String()}
}
