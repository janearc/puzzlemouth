// Package guest runs a compiled WASI test module with isolated capabilities.
package guest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"

	"strings"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzmtest/unit/internal/teststream"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/api"
	"github.com/tetratelabs/wazero/experimental"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

// Run executes the guest tests with restricted host access and checks which tests actually ran.
func Run(ctx context.Context, runtime wazero.Runtime, wasm []byte, pattern string, log io.Writer) error {
	guard := new(hostGuard)
	ctx = experimental.WithFunctionListenerFactory(ctx, guard)
	var stream bytes.Buffer
	err := runGuest(ctx, runtime, wasm, pattern, &stream)
	// -test.v=test2json marks framework records with a synchronization byte.
	// Keep the public log in its familiar human-readable form.
	output, selected := teststream.Decode(stream.Bytes(), pattern)
	if log != nil {
		if _, werr := io.Copy(log, bytes.NewReader(output)); werr != nil {
			return werr
		}
	}
	if guard.denied != "" {
		return fmt.Errorf("unit test attempted host operation %s", guard.denied)
	}
	var exit *sys.ExitError
	if err != nil && !(errors.As(err, &exit) && exit.ExitCode() == wasiExitSuccess) {
		return fmt.Errorf("unit tests: %w: %s", err, output)
	}
	if !selected {
		return errors.New("no unit tests ran")
	}
	return nil
}

// runGuest installs the WASI host API and runs the compiled Go test module.
func runGuest(ctx context.Context, runtime wazero.Runtime, wasm []byte, pattern string, stream *bytes.Buffer) error {
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, runtime); err != nil {
		return fmt.Errorf("initialize WASI: %w", err)
	}
	config := wazero.NewModuleConfig().WithWalltime(guestClock, clockResolution).WithFS(fstest.MapFS{}).WithArgs("unit.test", "-test.v=test2json", "-test.run", pattern).WithStdout(stream).WithStderr(stream)
	_, err := runtime.InstantiateWithConfig(ctx, wasm, config)
	return err
}

// The WASI clock reports the first instant of 2000 UTC, with nanosecond resolution.
const guestSeconds = 946684800 // Defined Unix timestamp of 2000-01-01T00:00:00Z.
const wholeSecond = 0          // Defined nanosecond offset on the second.
const clockResolution = 1      // Defined number of nanoseconds in one nanosecond.
const wasiExitSuccess = 0      // Defined WASI exit code for success.
// guestClock returns the fixed time exposed to guest tests.
func guestClock() (int64, int32) { return guestSeconds, wholeSecond }

// hostGuard records the first forbidden operation, even if the test ignores its error.
type hostGuard struct{ denied string }

// NewFunctionListener instruments host-effect boundaries in each loaded module.
func (guard *hostGuard) NewFunctionListener(fn api.FunctionDefinition) experimental.FunctionListener {
	name := fn.Name()
	hostEffect := fn.ModuleName() == wasi_snapshot_preview1.ModuleName && (strings.HasPrefix(name, "path_") || strings.HasPrefix(name, "sock_"))
	// WASI rejects native process creation before reaching a host import.
	process := name == "os.StartProcess" || name == "syscall.StartProcess" || name == "os_exec.__Cmd_.Start"
	network := name == "net.__Dialer_.DialContext" || name == "net.__ListenConfig_.Listen" || name == "net.__ListenConfig_.ListenPacket" || name == "net.internetSocket"
	if !hostEffect && !process && !network {
		return nil
	}
	return experimental.FunctionListenerFunc(guard.attempt)
}

// attempt remembers the first blocked operation for the test diagnostic.
func (guard *hostGuard) attempt(_ context.Context, _ api.Module, fn api.FunctionDefinition, _ []uint64, _ experimental.StackIterator) {
	if guard.denied == "" {
		guard.denied = fn.Name()
	}
}
