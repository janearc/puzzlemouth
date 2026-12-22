// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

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

// TestModes
//
//	tests: output.New, Writer.List, Writer.Write
//	behaviour: only agent mode folds a long list and raw writes pass unchanged in every mode
//	ft:id=output.output.modes
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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

// TestModesOnPipeAndPathFormatting
//
//	tests: output.New, Writer.Record, Writer.Path
//	behaviour: off a terminal the mode decides label repeats, spacing and path shortening
//	ft:id=output.output.modes_on_pipe_and_path_formatting
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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

// TestOutputRejectsInvalidModeAndBrokenSink
//
//	tests: output.New, Writer.List
//	behaviour: an unknown mode is refused and a sink's write error is returned
//	ft:id=output.output.output_rejects_invalid_mode_and_broken_sink
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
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

// TestSummaryCountsBytesAndLeavesPayloadAlone
//
//	tests: Writer.Record, Writer.Finish, Writer.Write
//	behaviour: Finish reports bytes saved once and adds nothing after raw output
//	ft:id=output.output.summary_counts_bytes_and_leaves_payload_alone
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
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

// TestAssistiveRecordsRemoveRedrawAndAlertControls
//
//	tests: Writer.Record
//	behaviour: assistive records drop control characters and collapse whitespace
//	ft:id=output.output.assistive_records_remove_redraw_and_alert_controls
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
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

// TestReductionReportsExactSavingsForListsAndLocalPaths
//
//	tests: Writer.Path, Writer.List, Writer.Finish
//	behaviour: the savings reported equal the bytes cut from paths and folded lists
//	ft:id=output.output.reduction_reports_exact_savings_for_lists_and_local_paths
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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

// TestRawAndSummaryLinesBreakLabelRepetition
//
//	tests: Writer.Record, Writer.Finish, Writer.Write
//	behaviour: a label is printed again after a summary or raw output
//	ft:id=output.output.raw_and_summary_lines_break_label_repetition
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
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

// TestFailedWritesDoNotReportSavings
//
//	tests: Writer.List, Writer.Path, Writer.Finish
//	behaviour: records that failed to write add no savings to the summary
//	anti-test of: TestSummaryCountsBytesAndLeavesPayloadAlone
//	ft:id=output.output.failed_writes_do_not_report_savings
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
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

// TestPipeModeAndSmallReductions
//
//	tests: output.New, Writer.Record, Writer.Finish
//	behaviour: a pipe gets agent output and one saved byte is reported in the singular
//	ft:id=output.output.pipe_mode_and_small_reductions
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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

// TestRawWriteResetsLabelOnlyAfterEmission
//
//	tests: Writer.Record, Writer.Write
//	behaviour: an empty raw write keeps the label elided and a real one restores it
//	ft:id=output.output.raw_write_resets_label_only_after_emission
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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

// TestOutsidePathRetainsAbsoluteName
//
//	tests: Writer.Path
//	behaviour: a path outside the working directory is printed in full
//	ft:id=output.output.outside_path_retains_absolute_name
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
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

// TestFoldedListPropagatesSummaryError
//
//	tests: Writer.List
//	behaviour: a failure writing the more line is returned after the items
//	ft:id=output.output.folded_list_propagates_summary_error
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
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
