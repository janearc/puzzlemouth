// Package text formats user-provided records for terminal display.
package text

import (
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/clipperhouse/displaywidth"
)

// Treat each ECMA-48 control sequence as one cluster, including hyperlinks.
var cells = displaywidth.Options{ControlSequences: true, ControlSequences8Bit: true}

// needsCleanup identifies a code point that requires grapheme inspection.
func needsCleanup(char rune) bool { return unicode.IsControl(char) || char == utf8.RuneError }

// Clean removes terminal controls and preserves user text.
func Clean(src string) string {
	if strings.IndexFunc(src, needsCleanup) < empty {
		return src
	}
	var clean strings.Builder
	clusters := cells.StringGraphemes(src)
	for clusters.Next() {
		cluster := clusters.Value()
		if cluster == "\r\n" {
			clean.WriteByte('\n')
			continue
		}
		char, size := utf8.DecodeRuneInString(cluster)
		if size == singleByte {
			char = rune(cluster[firstByte])
		}
		if !unicode.IsControl(char) || char == '\t' || char == '\n' {
			clean.WriteString(cluster)
		}
	}
	return clean.String()
}

// Wrap keeps words together when possible and splits long words at grapheme
// boundaries. It drops leading spaces after a soft break.
func Wrap(src string, width int) string {
	if width <= empty {
		return src
	}
	pane := lineWriter{width: width}
	first := true
	for line := range strings.SplitSeq(src, "\n") {
		if !first {
			pane.newline()
		}
		first = false
		pane.line(line)
	}
	return pane.buffer.String()
}

type lineWriter struct {
	buffer        strings.Builder
	width, column int
}

// line counts the spaces before each word so they can wrap with the word.
func (pane *lineWriter) line(line string) {
	var spaces int
	first := true
	for word := range strings.SplitSeq(line, " ") {
		if !first {
			spaces++
		}
		first = false
		if word != "" {
			pane.word(spaces, word)
			spaces = empty
		}
	}
	if spaces > empty {
		pane.word(spaces, "")
	}
}

// word writes one word and its preceding spaces at grapheme boundaries.
func (pane *lineWriter) word(spaces int, word string) {
	if pane.column > empty && pane.column+spaces+cells.String(word) > pane.width {
		pane.newline()
		spaces = empty
	}
	for range spaces {
		if pane.column == pane.width {
			pane.newline()
		}
		pane.buffer.WriteByte(' ')
		pane.column++
	}
	clusters := cells.StringGraphemes(word)
	for clusters.Next() {
		width := clusters.Width()
		if width > empty && pane.column > empty && pane.column+width > pane.width {
			pane.newline()
		}
		pane.buffer.WriteString(clusters.Value())
		pane.column += width
	}
}

// newline starts the next terminal line at the left edge.
func (pane *lineWriter) newline() { pane.buffer.WriteByte('\n'); pane.column = empty }

const (
	empty      = 0 // Defined length of an empty line or string.
	singleByte = 1 // Defined length of an undecodable stand-alone byte returned by utf8.DecodeRuneInString.
	firstByte  = 0 // Defined offset of the first byte in a Go string.
)
