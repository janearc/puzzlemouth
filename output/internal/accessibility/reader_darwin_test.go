// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package accessibility_test

import (
	"bufio"
	"bytes"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/unix"

	"github.com/janearc/puzzlemouth/output/internal/accessibility"
)

// TestVoiceOverProcessName exercises the current-user sysctl query with an
// actual process, including a differently named executable with the same prefix.
//
//	tests: accessibility.Active
//	behaviour: only a process named exactly VoiceOver turns Active on
//	ft:id=accessibility.reader_darwin.voice_over_process_name
//	ft:role=correctness
//	ft:inputs=env;temp-files;child-process
//	ft:constraints=deterministic;build-tags:darwin
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestVoiceOverProcessName(t *testing.T) {
	const child = "PZM_ACCESSIBILITY_NAME_PROBE"
	if os.Getenv(child) != "" {
		os.Stdout.WriteString("ready\n")
		io.Copy(io.Discard, os.Stdin)
		return
	}
	processes, err := unix.SysctlKinfoProcSlice("kern.proc.uid", os.Getuid())
	if err != nil {
		t.Fatal(err)
	}
	already := false
	for _, proc := range processes {
		name, _, _ := bytes.Cut(proc.Proc.P_comm[:], []byte("\x00"))
		if string(name) == "VoiceOver" {
			already = true
			break
		}
	}
	if got := accessibility.Active(); got != already {
		t.Fatalf("Active()=%v for observed session VoiceOver=%v", got, already)
	}
	for _, name := range []string{"VoiceOverTools", "VoiceOver"} {
		funcName := filepath.Join(t.TempDir(), name)
		copyTestBinary(t, funcName)
		cmd := exec.CommandContext(t.Context(), funcName, "-test.run=^TestVoiceOverProcessName$")
		cmd.Env = append(os.Environ(), child+"=true")
		in, err := cmd.StdinPipe()
		if err != nil {
			t.Fatal(err)
		}
		out, err := cmd.StdoutPipe()
		if err != nil {
			t.Fatal(err)
		}
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		line, readErr := bufio.NewReader(out).ReadString('\n')
		got := accessibility.Active()
		in.Close()
		waitErr := cmd.Wait()
		if readErr != nil || waitErr != nil || line != "ready\n" {
			t.Fatal(line, readErr, waitErr)
		}
		if want := already || name == "VoiceOver"; got != want {
			t.Errorf("%s: Active()=%v want %v", name, got, want)
		}
	}
}

// copyTestBinary gives this signed test executable a different Darwin process name.
func copyTestBinary(t *testing.T, dst string) {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	file, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0700)
	if err != nil {
		t.Fatal(err)
	}
	_, copyErr := io.Copy(out, file)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		t.Fatal(copyErr, closeErr)
	}
}
