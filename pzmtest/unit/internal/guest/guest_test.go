package guest_test

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzmtest/unit/internal/guest"
	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
)

func TestGuestReportsWASIInitializationFailure(t *testing.T) {
	ctx := t.Context()
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter())
	defer runtime.Close(ctx)
	if _, err := wasi_snapshot_preview1.Instantiate(ctx, runtime); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := guest.Run(ctx, runtime, nil, ".", &out); err == nil || !strings.Contains(err.Error(), "already been instantiated") || out.String() != "" {
		t.Fatal(out.String(), err)
	}
}

func TestGuestRestrictions(t *testing.T) {
	sample := compileGuest(t)
	var log strings.Builder
	for _, tc := range []struct{ test, operation string }{
		{"TestDisk", "path_open"},
		{"TestNetwork", "net.__Dialer_.DialContext"},
		{"TestListener", "net.__ListenConfig_.Listen"},
		{"TestPacket", "net.__ListenConfig_.ListenPacket"},
		{"TestProcess", "os_exec.__Cmd_.Start"},
		{"TestDirectProcess", "os.StartProcess"},
	} {
		err := sample.run(t, tc.test, &log)
		if err == nil || err.Error() != "unit test attempted host operation "+tc.operation {
			t.Fatalf("%s: %v", tc.test, err)
		}
	}
	for _, tc := range []struct{ pattern, want string }{{"TestGuestFailure", "guest failed"}, {"TestNothingMatches", "no unit tests ran"}, {"^TestOptions$/^absent$", "no unit tests ran"}, {"TestClock/missing", "no unit tests ran"}, {"TestClock/missing|TestClock", "no unit tests ran"}} {
		if err := sample.run(t, tc.pattern, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: %v", tc.pattern, err)
		}
	}
	if err := sample.run(t, "^TestOptions$/^pres.*$", &log); err != nil || !strings.Contains(log.String(), "selected present") {
		t.Fatal(err, log.String())
	}
	reader, writer := io.Pipe()
	reader.Close()
	if err := sample.run(t, "TestClock", writer); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatalf("lost test log write error: %v", err)
	}
	writer.Close()

}

type module []byte

// compileGuest builds the isolation probes once, then each run starts a fresh interpreter.
func compileGuest(t *testing.T) module {
	t.Helper()
	file := filepath.Join(t.TempDir(), "test.wasm")
	cmd := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", file, ".")
	cmd.Dir = filepath.Join("..", "..", "testdata", "isolation")
	cmd.Env = append(os.Environ(), "GOOS=wasip1", "GOARCH=wasm", "CGO_ENABLED=0")
	if raw, err := cmd.CombinedOutput(); err != nil {
		t.Fatal(err, string(raw))
	}
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func (binary module) run(t *testing.T, pattern string, log io.Writer) error {
	t.Helper()
	ctx := t.Context()
	runtime := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigInterpreter())
	defer runtime.Close(ctx)
	return guest.Run(ctx, runtime, binary, pattern, log)
}
