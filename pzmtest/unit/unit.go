// Package unit runs portable Go unit tests without host files, processes,
// sockets or real time. Native end-to-end tests run separately under Go.
package unit

import (
	"context"

	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/janearc/puzzlemouth/pzmtest/unit/internal/guest"

	"github.com/tetratelabs/wazero"
)

// Run builds pkg's WASI tests in a host temporary directory and runs them with
// simulated time, an empty filesystem and no inherited environment. The Go
// -test.run pattern must match a complete test name. Output goes to log.
func Run(ctx context.Context, dir, pkg, pattern string, log io.Writer) error {
	if pkg == "" || strings.HasPrefix(pkg, "-") {
		return fmt.Errorf("invalid test package %q", pkg)
	}
	tmp, err := os.MkdirTemp("", "pzm-unit-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(tmp)
	binary := filepath.Join(tmp, "test.wasm")
	cmd := exec.CommandContext(ctx, "go", "test", "-c", "-o", binary, pkg)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if output, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("build WASI tests for %s: %w: %s", pkg, err, output)
	}
	wasm, err := os.ReadFile(binary)
	if err != nil {
		return err
	}
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter().WithCloseOnContextDone(true))
	defer runtime.Close(ctx)
	return guest.Run(ctx, runtime, wasm, pattern, log)
}
