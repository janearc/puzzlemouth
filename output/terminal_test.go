// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package output_test

import (
	"bufio"
	"os"
	"strings"
	"testing"

	"github.com/creack/pty"
	"github.com/janearc/puzzlemouth/output"
	"github.com/janearc/puzzlemouth/output/internal/accessibility"
)

type terminal struct{ tty, screen *os.File }

func openTerminal(t *testing.T) terminal {
	t.Helper()
	screen, tty, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	term := terminal{tty, screen}
	t.Cleanup(term.close)
	return term
}
func (term terminal) close() { term.tty.Close(); term.screen.Close() }

// A record-separator byte terminates one capture without closing the terminal.
const recordSeparator = '\x1e'

func (term terminal) render(t *testing.T, mode output.Mode, width uint16, label, value string) string {
	t.Helper()
	if err := pty.Setsize(term.tty, &pty.Winsize{Cols: width}); err != nil {
		t.Fatal(err)
	}
	writer, err := output.New(term.tty, mode)
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Record(label, value); err != nil {
		t.Fatal(err)
	}
	if _, err := term.tty.Write([]byte{recordSeparator}); err != nil {
		t.Fatal(err)
	}
	line, err := bufio.NewReader(term.screen).ReadString(recordSeparator)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSuffix(line, string(recordSeparator))
}

// TestTerminalSelectsWidthAndColor
//
//	tests: output.New, Writer.Record
//	behaviour: a terminal wraps to its width and bolds the label unless NO_COLOR is set
//	ft:id=output.terminal.terminal_selects_width_and_color
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTerminalSelectsWidthAndColor(t *testing.T) {
	term := openTerminal(t)
	t.Setenv("NO_COLOR", "")
	os.Unsetenv("NO_COLOR")
	width := uint16(len("two three"))
	if got := term.render(t, output.Human, width, "id", "one two three"); got != "\x1b[1mid\x1b[0m: one\r\ntwo three\r\n" {
		t.Fatal(got)
	}
	t.Setenv("NO_COLOR", "")
	if got := term.render(t, output.Human, width, "id", "one two three"); got != "id: one\r\ntwo three\r\n" {
		t.Fatal(got)
	}
}

// TestTerminalFallbackWidth
//
//	tests: output.New, Writer.Record
//	behaviour: a terminal reporting no width wraps at 80 columns
//	ft:id=output.terminal.terminal_fallback_width
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTerminalFallbackWidth(t *testing.T) {
	term := openTerminal(t)
	const noWidth = 0   // Defined terminal width reported when the PTY has no size.
	const narrow = 1    // Defined width of a single ASCII cell.
	const fallback = 80 // Defined by the documented default terminal contract.
	line := strings.Repeat("x", fallback)
	for _, width := range []uint16{noWidth, fallback} {
		if got := term.render(t, output.Human, width, "", line+"y"); got != line+"\r\ny\r\n" {
			t.Fatal(got)
		}
	}
	if got := term.render(t, output.Human, narrow, "", "xy"); got != "x\r\ny\r\n" {
		t.Fatal(got)
	}
}

// TestTerminalPreferences
//
//	tests: output.New, Writer.Record, accessibility.Active
//	behaviour: agent variables or a dumb TERM collapse spacing that a person keeps
//	ft:id=output.terminal.terminal_preferences
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestTerminalPreferences(t *testing.T) {
	term := openTerminal(t)
	for _, key := range []string{"TERM", "PZM_ASSISTIVE_OUTPUT", "AI_AGENT", "CLAUDECODE", "NO_COLOR"} {
		t.Setenv(key, "")
	}
	width := uint16(len("state: word  word"))
	if !accessibility.Active() {
		if got := term.render(t, "", width, "state", "word  word"); got != "state: word  word\r\n" {
			t.Fatal(got)
		}
		for _, key := range []string{"AI_AGENT", "CLAUDECODE"} {
			t.Setenv(key, "true")
			if got := term.render(t, "", width, "state", "word  word"); got != "state: word word\r\n" {
				t.Fatal(got)
			}
			t.Setenv(key, "")
		}
	}
	t.Setenv("TERM", "dumb")
	if got := term.render(t, "", width, "state", "word  word"); got != "state: word word\r\n" {
		t.Fatal(got)
	}
}
