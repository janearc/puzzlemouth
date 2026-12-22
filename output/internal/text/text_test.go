// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package text_test

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/output/internal/text"
	"pgregory.net/rapid"
)

// TestTerminalHyperlinkKeepsOnlyItsLabel
//
//	tests: text.Clean
//	behaviour: a terminal hyperlink is reduced to its link text
//	ft:id=text.text.terminal_hyperlink_keeps_only_its_label
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestTerminalHyperlinkKeepsOnlyItsLabel(t *testing.T) {
	if got := text.Clean("\x1b]8;;https://example.invalid\x07link\x1b]8;;\x07"); got != "link" {
		t.Fatal(got)
	}
}

// TestControlSequencesWhitespaceAndNarrowPanes
//
//	tests: text.Wrap, text.Clean
//	behaviour: text wraps as the fixture says and escape sequences are removed
//	ft:id=text.text.control_sequences_whitespace_and_narrow_panes
//	ft:role=correctness
//	ft:inputs=inline;fixture:testdata/wrapping.json
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestControlSequencesWhitespaceAndNarrowPanes(t *testing.T) {
	raw, err := os.ReadFile("testdata/wrapping.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Text, Want string
		Columns    int
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, tc := range cases {
		if got := text.Wrap(tc.Text, tc.Columns); got != tc.Want {
			t.Errorf("%q/%d => %q, want %q", tc.Text, tc.Columns, got, tc.Want)
		}
	}
	for _, tc := range []struct{ src, want string }{{"A😀é", "A😀é"}, {"\x1b[31mred\x1b[0m", "red"}, {"x\x9b31my", "xy"}} {
		if got := text.Clean(tc.src); got != tc.want {
			t.Errorf("%q => %q want %q", tc.src, got, tc.want)
		}
	}
}

// TestStructuredTextRetainsCRLFLineBreaks
//
//	tests: text.Clean
//	behaviour: a CRLF becomes a newline and the break is kept
//	ft:id=text.text.structured_text_retains_crlf_line_breaks
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestStructuredTextRetainsCRLFLineBreaks(t *testing.T) {
	if got := text.Clean("alpha\r\nbeta"); got != "alpha\nbeta" {
		t.Fatal(got)
	}
}

// TestPlainRecordsAvoidGraphemeAllocation
//
//	tests: text.Clean
//	behaviour: cleaning plain text returns it unchanged without allocating
//	ft:id=text.text.plain_records_avoid_grapheme_allocation
//	ft:role=hot-path
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestPlainRecordsAvoidGraphemeAllocation(t *testing.T) {
	check := allocationProbe{t}
	if allocations := testing.AllocsPerRun(policy.Int("text-allocation-samples"), check.run); allocations != noAllocation {
		t.Fatalf("plain text needs %v allocations", allocations)
	}
}

const noAllocation = 0 // Defined allocation count when cleaning reuses the input.
type allocationProbe struct{ t *testing.T }

func (probe allocationProbe) run() {
	const input = "plain text with café, spaces and 日本語"
	if got := text.Clean(input); got != input {
		probe.t.Fatal(got)
	}
}

// TestWrappedWordsPreserveContent checks exact words and the width bound for
// arbitrary mixtures of spaces, long ASCII words and narrow terminals.
//
//	tests: text.Wrap
//	behaviour: wrapped lines fit the width and keep every non-space character in order
//	ft:id=text.text.wrapped_words_preserve_content
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestWrappedWordsPreserveContent(t *testing.T) { rapid.Check(t, wrappedWords) }

func wrappedWords(t *rapid.T) {
	const sample = "wider than a pane"
	const oneCell = 1 // Defined width of one ASCII cell.
	width := rapid.IntRange(oneCell, len(sample)).Draw(t, "width")
	source := rapid.StringMatching("[ab ]{0,96}").Draw(t, "line")
	result := text.Wrap(source, width)
	for line := range strings.SplitSeq(result, "\n") {
		if len(line) > width {
			t.Fatalf("line %q wider than %d for %q", line, width, source)
		}
	}
	words := strings.ReplaceAll(source, " ", "")
	delivered := strings.NewReplacer(" ", "", "\n", "").Replace(result)
	if words != delivered {
		t.Fatalf("lost payload: %q -> %q", source, result)
	}
}
