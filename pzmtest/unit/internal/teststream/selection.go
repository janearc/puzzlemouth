// Package teststream decodes Go framework records and verifies test selection.
package teststream

import (
	"bytes"

	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// These bytes are defined by testing's -test.v=test2json protocol.
const (
	framework       = '\x16'
	startDiagnostic = '\x0f'
	endDiagnostic   = '\x0e'
	escapeMarker    = '\x1b'
	markers         = "\x16\x0f\x0e\x1b"
)

// Decode strips framework markers and verifies a complete test match.
// Go runs ancestors while looking for a matching descendant. Require a
// framework RUN event whose name satisfies a complete -test.run alternative.
func Decode(raw []byte, pattern string) ([]byte, bool) {
	filters := runFilters(pattern)
	var log bytes.Buffer
	log.Grow(len(raw))
	selected := false
	var offset int
	for offset < len(raw) {
		symbol := raw[offset]
		offset++
		switch symbol {
		case framework:
			line, _, _ := bytes.Cut(raw[offset:], []byte("\n"))
			if bytes.HasPrefix(line, []byte("=== NAME  ")) {
				offset += len(line) + len("\n")
			} else if !selected {
				if name, ok := bytes.CutPrefix(line, []byte("=== RUN   ")); ok {
					selected = fullySelected(string(name), filters)
				}
			}
		case startDiagnostic, endDiagnostic:
		case escapeMarker:
			if offset < len(raw) && strings.IndexByte(markers, raw[offset]) >= empty {
				symbol = raw[offset]
				offset++
			}
			log.WriteByte(symbol)
		default:
			log.WriteByte(symbol)
		}
	}
	return log.Bytes(), selected
}

const empty = 0 // Defined length of an empty buffer or unmatched nesting stack.

// fullySelected follows testing.alternationMatch.matches: the first
// matching alternative determines whether a match is partial.
func fullySelected(name string, filters [][]*regexp.Regexp) bool {
	path := strings.Split(name, "/")
	for _, filter := range filters {
		match := true
		for i := range min(len(path), len(filter)) {
			if !filter[i].MatchString(path[i]) {
				match = false
				break
			}
		}
		if match {
			return len(path) >= len(filter)
		}
	}
	return false
}

// runFilters splits on '/' and '|' outside brackets, parentheses and escapes.
// Each component is an independent, unanchored regular expression.
func runFilters(pattern string) [][]*regexp.Regexp {
	var alternatives [][]*regexp.Regexp
	var parts []*regexp.Regexp
	for {
		i := separator(pattern)
		re, err := regexp.Compile(rewrite(pattern[:i]))
		if err != nil {
			return nil
		}
		parts = append(parts, re)
		if i == len(pattern) {
			return append(alternatives, parts)
		}
		if pattern[i] == '|' {
			alternatives = append(alternatives, parts)
			parts = nil
		}
		tail := pattern[i:]
		pattern = tail[len("/"):]
	}
}

// separator returns the next component or alternative boundary.
func separator(pattern string) int {
	var brackets, parens int
	var escaped bool
	for i, char := range pattern {
		if escaped {
			escaped = false
			continue
		}
		switch char {
		case '\\':
			escaped = true
		case '[':
			brackets++
		case ']':
			if brackets > empty {
				brackets--
			}
		case '(':
			if brackets == empty {
				parens++
			}
		case ')':
			if brackets == empty {
				parens--
			}
		case '/', '|':
			if brackets == empty && parens == empty {
				return i
			}
		}
	}
	return len(pattern)
}

// rewrite applies testing's subtest name whitespace and quoting rules.
func rewrite(component string) string {
	var part strings.Builder
	for _, char := range component {
		switch {
		case unicode.IsSpace(char):
			part.WriteByte('_')
		case !strconv.IsPrint(char):
			quoted := strconv.QuoteRune(char)
			part.WriteString(quoted[len("'") : len(quoted)-len("'")])
		default:
			part.WriteRune(char)
		}
	}
	return part.String()
}
