// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package visualdocs_test

import (
	"bufio"
	"io"
	"os"
	"strings"
	"testing"

	"charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	"github.com/creack/pty"
	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/visualdocs"
)

const (
	terminalRows    = 24 // Defined height of the test terminal.
	narrowColumns   = 40 // Defined column count for the narrow terminal.
	expectedColumns = 80 // Defined by the documented fallback width.
	singleColumn    = 1  // Defined width of the smallest usable terminal.
	missingColumns  = 0  // Defined by the empty terminal size returned by the OS.
)

// TestTerminalRenderingHonorsNoColor
//
//	tests: visualdocs.Write
//	behaviour: with NO_COLOR a terminal manual has no escape sequences
//	ft:id=visualdocs.terminal.terminal_rendering_honors_no_color
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-05
func TestTerminalRenderingHonorsNoColor(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer slave.Close()
	if err := pty.Setsize(slave, &pty.Winsize{Rows: terminalRows, Cols: narrowColumns}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NO_COLOR", "1")
	tool := pzm.New("manual", "a rendering fixture", "", "", "", "")
	manual := captureManual(t, master, slave, tool)
	if !strings.Contains(manual, "manual") || !strings.Contains(manual, "a rendering fixture") || strings.Contains(manual, "\x1b[") {
		t.Fatalf("rendered manual %q", manual)
	}
}

// TestManualReportsUnusableTerminalStyles
//
//	tests: visualdocs.Write
//	behaviour: a missing or broken style is returned as an error
//	ft:id=visualdocs.terminal.manual_reports_unusable_terminal_styles
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestManualReportsUnusableTerminalStyles(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer slave.Close()
	go drain(master)
	t.Setenv("NO_COLOR", "1")
	original := styles.DefaultStyles["ascii"]
	defer restoreASCII(original)
	tool := pzm.New("manual", "a rendering fixture", "", "", "", "")
	delete(styles.DefaultStyles, "ascii")
	if err := visualdocs.Write(slave, tool, nil); err == nil || !strings.Contains(err.Error(), "style not found") {
		t.Fatalf("missing style: %v", err)
	}
	broken := *original
	broken.Text.Format = "{{"
	styles.DefaultStyles["ascii"] = &broken
	if err := visualdocs.Write(slave, tool, nil); err == nil || !strings.Contains(err.Error(), "template") {
		t.Fatalf("invalid style template: %v", err)
	}
}

func restoreASCII(style *ansi.StyleConfig) { styles.DefaultStyles["ascii"] = style }

func pageAtWidth(t *testing.T, master, slave *os.File, tool *pzm.Tool, width uint16) string {
	t.Helper()
	if err := pty.Setsize(slave, &pty.Winsize{Rows: terminalRows, Cols: width}); err != nil {
		t.Fatal(err)
	}
	return captureManual(t, master, slave, tool)
}

// TestTerminalWithNoReportedColumnsUsesEighty
//
//	tests: visualdocs.Write
//	behaviour: a terminal reporting zero columns renders as an 80 column one
//	ft:id=visualdocs.terminal.terminal_with_no_reported_columns_uses_eighty
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	added: 2026-12-05
func TestTerminalWithNoReportedColumnsUsesEighty(t *testing.T) {
	master, slave, err := pty.Open()
	if err != nil {
		t.Fatal(err)
	}
	defer master.Close()
	defer slave.Close()
	t.Setenv("NO_COLOR", "1")
	tool := pzm.New("manual", "a rendering fixture", "", "", "", "")
	want := pageAtWidth(t, master, slave, tool, expectedColumns)
	if single := pageAtWidth(t, master, slave, tool, singleColumn); single == want {
		t.Fatal("a one-column terminal rendered the 80-column layout")
	}
	if got := pageAtWidth(t, master, slave, tool, missingColumns); got != want {
		t.Fatalf("unknown width %q, expected %q", got, want)
	}
}

// recordSeparator is the ASCII record separator, defined by the terminal fixture protocol.
const recordSeparator = '\x1e'

func drain(master io.Reader) { _, _ = io.Copy(io.Discard, master) }

func writePage(slave *os.File, tool *pzm.Tool, done chan<- error) {
	err := visualdocs.Write(slave, tool, nil)
	_, markerErr := slave.Write([]byte{recordSeparator})
	if err == nil {
		err = markerErr
	}
	done <- err
}

func captureManual(t *testing.T, master, slave *os.File, tool *pzm.Tool) string {
	t.Helper()
	done := make(chan error)
	go writePage(slave, tool, done)
	page, err := bufio.NewReader(master).ReadString(recordSeparator)
	if err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	return page
}
