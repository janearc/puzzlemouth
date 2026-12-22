// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package pzm_test

import (
	"bytes"
	"io"
	"os"
	"testing"

	"github.com/creack/pty"
	"github.com/janearc/puzzlemouth/pzm"
)

// TestBareStartupRequiresBothTerminalEnds
//
//	tests: Tool.Bare, Tool.Run
//	behaviour: the bare verb runs only when both input and output are terminals
//	ft:id=pzm.tty_unix.bare_startup_requires_both_terminal_ends
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestBareStartupRequiresBothTerminalEnds(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer slave.Close()
	input, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	defer restoreInput(os.Stdin)
	tool := pzm.NewTool("test", "test", pzm.BuildInfo{})
	var calls callCount
	tool.Declare(pzm.NewCommand("show", "show", "# show", "Example_show", readsOnly, calls.record))
	tool.Bare("show")
	for _, inTTY := range []bool{false, true} {
		for _, outTTY := range []bool{false, true} {
			var out io.Writer = new(bytes.Buffer)
			os.Stdin = input
			if inTTY {
				os.Stdin = slave
			}
			if outTTY {
				out = slave
			}
			calls = none
			var diag bytes.Buffer
			code := tool.Run(nil, out, &diag)
			if code != exitOK || (calls == one) != (inTTY && outTTY) {
				t.Errorf("in=%v out=%v calls=%d code=%d: %s", inTTY, outTTY, calls, code, diag.String())
			}
		}
	}
}

// restoreInput returns ownership of standard input to the test process.
func restoreInput(file *os.File) { os.Stdin = file }
