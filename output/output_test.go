package output_test

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/output"
)

func TestModes(t *testing.T) {
	for _, mode := range []output.Mode{output.Agent, output.Human, output.Assistive} {
		var out strings.Builder
		writer, err := output.New(&out, mode)
		if err != nil {
			t.Fatal(err)
		}
		items := []string{"one", "two", "three", "four", "five", "six", "seven"}
		if err := writer.List("name", items); err != nil {
			t.Fatal(err)
		}
		if mode == "agent" && (strings.Count(out.String(), "name:") != singleRecord || !strings.Contains(out.String(), "and 2 more")) {
			t.Fatal(out.String())
		}
		if mode != "agent" && strings.Count(out.String(), "name:") != len(items) {
			t.Fatal(out.String())
		}
		out.Reset()
		writer.Write([]byte(" {  }\n"))
		if out.String() != " {  }\n" {
			t.Fatal("payload changed")
		}
	}
}

func TestModesOnPipeAndPathFormatting(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	local := filepath.Join(cwd, "item")
	// Use a short absolute path for literal-output cases; terminal wrapping has its own tests.
	absolute := filepath.Join(filepath.VolumeName(cwd)+string(filepath.Separator), "item")
	cases := []struct {
		force        output.Mode
		path         string
		assist, want string
	}{
		{"", local, "", "name: one two\nthree\nfile: item\n"},
		{"", absolute, "1", "name: one two\nname: three\nfile: " + absolute + "\n"},
		{"human", absolute, "1", "name: one   two\nname: three\nfile: " + absolute + "\n"},
	}
	for _, tc := range cases {
		t.Setenv("PZM_ASSISTIVE_OUTPUT", tc.assist)
		var out strings.Builder
		writer, err := output.New(&out, tc.force)
		if err != nil {
			t.Fatal(err)
		}

		if err := writer.Record("\x1b[31m name \x1b[0m", "one   two"); err != nil {
			t.Fatal(err)
		}
		if err := writer.Record("name", "three"); err != nil {
			t.Fatal(err)
		}
		if err := writer.Path("file", tc.path); err != nil {
			t.Fatal(err)
		}
		if out.String() != tc.want {
			t.Errorf("%q, %q: got %q want %q", tc.force, tc.assist, out.String(), tc.want)
		}
	}
}

func TestOutputRejectsInvalidModeAndBrokenSink(t *testing.T) {
	if _, err := output.New(io.Discard, "typo"); err == nil {
		t.Fatal("unknown mode accepted")
	}
	writer, _ := output.New(brokenWriter{}, "agent")
	if err := writer.List("list", []string{"one"}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
}

type brokenWriter struct{}

func (brokenWriter) Write([]byte) (int, error) { return unwritten, io.ErrClosedPipe }

func TestSummaryCountsBytesAndLeavesPayloadAlone(t *testing.T) {
	var out strings.Builder
	writer, _ := output.New(&out, "agent")
	if err := writer.Record("item", "abc"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Record("item", "def"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Finish(); err != nil {
		t.Fatal(err)
	}
	if want := "item: abc\ndef\nreduced by 6 bytes before this summary\n"; out.String() != want {
		t.Fatal(out.String())
	}
	out.Reset()
	writer, _ = output.New(&out, "agent")
	_, _ = writer.Write([]byte(" \x00\n"))
	if err := writer.Finish(); err != nil || out.String() != " \x00\n" {
		t.Fatal(out.String(), err)
	}
}

func TestAssistiveRecordsRemoveRedrawAndAlertControls(t *testing.T) {
	var out strings.Builder
	writer, _ := output.New(&out, "assistive")
	if err := writer.Record("state", "ready\a\b\r\x7f\tfor\nwork"); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "state: ready for work\n" {
		t.Fatal(got)
	}
}
func TestReductionReportsExactSavingsForListsAndLocalPaths(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for _, extra := range []string{"", "x", "xx"} {
		length := len("abcde" + extra)
		var out strings.Builder
		writer, _ := output.New(&out, "agent")
		items := make([]string, length)
		for i := range items {
			items[i] = "xxxxxxxxxx"
		}
		path := filepath.Join(cwd, "record")
		original := len("file: "+path+"\n") + length*len("item: xxxxxxxxxx\n")
		if err := writer.Path("file", path); err != nil {
			t.Fatal(err)
		}
		if err := writer.List("item", items); err != nil {
			t.Fatal(err)
		}
		before := out.String()
		if strings.Contains(before, "and ") != (extra != "") {
			t.Fatal(before)
		}
		if err := writer.Finish(); err != nil {
			t.Fatal(err)
		}
		if got, want := out.String()[len(before):], fmt.Sprintf("reduced by %d bytes before this summary\n", original-len(before)); got != want {
			t.Fatal(got, want)
		}
	}
}

func TestRawAndSummaryLinesBreakLabelRepetition(t *testing.T) {
	var out strings.Builder
	writer, err := output.New(&out, "agent")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range []string{"first", "second"} {
		if err := writer.Record("name", item); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Finish(); err != nil {
		t.Fatal(err)
	}
	if err := writer.Record("name", "third"); err != nil {
		t.Fatal(err)
	}
	if _, err := writer.Write([]byte("raw\n")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Record("name", "fourth"); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "name: first\nsecond\nreduced by 6 bytes before this summary\nname: third\nraw\nname: fourth\n"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestFailedWritesDoNotReportSavings(t *testing.T) {
	writer, err := output.New(brokenWriter{}, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.List("repeated", []string{"1", "2", "3", "4", "5", "6", "7"}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	path, err := filepath.Abs("long-name")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Path("path", path); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if err := writer.Finish(); err != nil {
		t.Fatalf("reported savings on unwritten records: %v", err)
	}
}

func TestPipeModeAndSmallReductions(t *testing.T) {
	t.Setenv("PZM_ASSISTIVE_OUTPUT", "")
	t.Setenv("TERM", "dumb")
	reader, pipeWriter, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer pipeWriter.Close()
	writer, err := output.New(pipeWriter, "")
	if err != nil {
		t.Fatal(writer, err)
	}
	if err := writer.Record("name", "one   two"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Record("name", "three"); err != nil {
		t.Fatal(err)
	}
	if err := pipeWriter.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := io.ReadAll(reader)
	if err != nil || string(raw) != "name: one two\nthree\n" {
		t.Fatal(string(raw), err)
	}
	var out strings.Builder
	writer, err = output.New(&out, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Record("", "a  b"); err != nil {
		t.Fatal(err)
	}
	if err := writer.Finish(); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); got != "a b\nreduced by 1 byte before this summary\n" {
		t.Fatal(got)
	}
}

func TestRawWriteResetsLabelOnlyAfterEmission(t *testing.T) {
	var out strings.Builder
	writer, err := output.New(&out, "agent")
	if err != nil {
		t.Fatal(err)
	}
	for _, raw := range []string{"", "!"} {
		if err := writer.Record("key", "one"); err != nil {
			t.Fatal(err)
		}
		if _, err := writer.Write([]byte(raw)); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Record("key", "two"); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "key: one\none\n!key: two\n"; got != want {
		t.Fatalf("%q != %q", got, want)
	}
}

func TestOutsidePathRetainsAbsoluteName(t *testing.T) {
	t.Chdir(t.TempDir())
	name := filepath.Join(t.TempDir(), "item")
	var out strings.Builder
	writer, err := output.New(&out, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.Path("file", name); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), "file: "+name+"\n"; got != want {
		t.Fatalf("%q != %q", got, want)
	}
}

type rejectSummary struct{ strings.Builder }

func (sink *rejectSummary) Write(data []byte) (int, error) {
	if strings.Contains(string(data), "more") {
		return unwritten, io.ErrClosedPipe
	}
	return sink.Builder.Write(data)
}

func TestFoldedListPropagatesSummaryError(t *testing.T) {
	dest := new(rejectSummary)
	writer, err := output.New(dest, "agent")
	if err != nil {
		t.Fatal(err)
	}
	if err := writer.List("item", []string{"a", "b", "c", "d", "e", "f"}); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if got, want := dest.String(), "item: a\nb\nc\nd\ne\n"; got != want {
		t.Fatalf("%q != %q", got, want)
	}
}

const singleRecord = 1 // Defined number of labels for a single group.
const unwritten = 0    // Defined byte count of a rejected write.
