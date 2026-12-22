// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"io"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
	"go.uber.org/mock/gomock"
)

// TestDeclaredHandlerUsesOneOutputAcrossModes
//
//	tests: Call.Output, Tool.RunWith
//	behaviour: the chosen output mode shapes one handler's records
//	ft:id=pzm.output_dispatch.declared_handler_uses_one_output_across_modes
//	ft:role=correctness
//	ft:inputs=inline;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestDeclaredHandlerUsesOneOutputAcrossModes(t *testing.T) {
	t.Setenv("PZM_ASSISTIVE_OUTPUT", "")
	tool := pzm.NewTool("out", "output tests", pzm.BuildInfo{})
	tool.Verb("say", verb.NoShort, "say", "# say", "Example_say", readsOnly, writeModeRecords)
	for _, tc := range []struct {
		line string
		code int
		want string
	}{
		{"say --assistive-output", exitOK, "item: one two\nitem: three\n"},
		{"--output-mode human say", exitOK, "item: one   two\nitem: three\n"},
		{"say --output-mode agent", exitOK, "item: one two\nthree\nreduced by 8 bytes before this summary\n"},
		{"say --output-mode assistive --assistive-output", exitOK, "item: one two\nitem: three\n"},
		{"say --output-mode=", exitRefused, "needs human, agent or assistive"},
		{"say --output-mode=none", exitRefused, "must be human, agent or assistive"},
		{"say --output-mode=human --assistive-output", exitRefused, "conflicts"},
	} {
		var out, errs strings.Builder
		rc := tool.RunWith(strings.Fields(tc.line), nil, &out, &errs)
		if rc != tc.code || tc.code == exitOK && out.String() != tc.want || tc.code != exitOK && (out.Len() != none || !strings.Contains(errs.String(), tc.want)) {
			t.Errorf("%s: %d %q %q", tc.line, rc, out.String(), errs.String())
		}
	}
}

type rejectSummary struct{ strings.Builder }

func (sink *rejectSummary) Write(data []byte) (int, error) {
	if strings.HasPrefix(string(data), "reduced by") {
		return none, io.ErrClosedPipe
	}
	return sink.Builder.Write(data)
}

// TestSummaryWriteFailureReportsTheDispatchedVerb
//
//	tests: Call.Output, Tool.RunWith
//	behaviour: a failed summary write exits 1 and names the verb
//	ft:id=pzm.output_dispatch.summary_write_failure_reports_the_dispatched_verb
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestSummaryWriteFailureReportsTheDispatchedVerb(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("say", "say", "# say", "Example_say", readsOnly, writeMultiwordRecord).WithArguments())
	var out rejectSummary
	var errs strings.Builder
	if code := tool.RunWith([]string{"say", "--output-mode=agent"}, nil, &out, &errs); code != exitFailed || out.String() != "a b\n" || !strings.Contains(errs.String(), "sample say: io: read/write on closed pipe") {
		t.Fatal(code, out.String(), errs.String())
	}
}

func writeModeRecords(call pzm.Call) error {
	writer := call.Output()
	for _, item := range []string{"one   two", "three"} {
		if err := writer.Record("item", item); err != nil {
			return err
		}
	}
	return nil
}

func writeMultiwordRecord(call pzm.Call) error { return call.Output().Record("", "a  b") }

// A consumer may forward a tool's output into another presentation writer.
// Rejection of the first record must stop the handler before its next record.
//
//	tests: Call.Output, Tool.Invoke
//	behaviour: a rejected record stops the handler and exits 1
//	ft:id=pzm.output_dispatch.dispatch_stops_on_rejected_output_record
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestDispatchStopsOnRejectedOutputRecord(t *testing.T) {
	tool := pzm.NewTool("out", "output tests", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("say", "say", "# say", "Example_say", readsOnly, writeModeRecords))
	ctrl := gomock.NewController(t)
	sink := pzm.NewMockPresentation(ctrl)
	first := []byte("item: one two\n")
	sink.EXPECT().Write(first).Return(none, io.ErrClosedPipe)
	var errs strings.Builder
	in := pzm.NewInvocation(nil, sink, &errs)
	if code := tool.Invoke([]string{"say", "--output-mode=assistive"}, in); code != exitFailed || !strings.Contains(errs.String(), "out say: "+io.ErrClosedPipe.Error()) {
		t.Fatal(code, errs.String())
	}
}
