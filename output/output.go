// Package output formats records for human, agent and assistive output.
// Raw writes preserve every byte.
package output

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/output/internal/accessibility"
	"github.com/janearc/puzzlemouth/output/internal/text"
	"golang.org/x/term"
)

// Mode selects a structured presentation. The empty mode detects the destination.
type Mode string

const (
	Human     Mode = "human"
	Agent     Mode = "agent"
	Assistive Mode = "assistive"
)

// Writer retains presentation state for one call.
type Writer struct {
	destination io.Writer
	saved       int
	mode        Mode
	color       bool
	width       int
	previous    string
	mu          sync.Mutex
}

// New builds a writer for one invocation.
func New(out io.Writer, force Mode) (*Writer, error) {
	writer := &Writer{destination: out}
	terminal := false
	if file, ok := out.(*os.File); ok {
		fd := int(file.Fd())
		terminal = term.IsTerminal(fd)
		if terminal {
			width, _, _ := term.GetSize(fd)
			writer.width = width
		}
	}
	writer.mode = force
	if force == "" {
		switch {
		case os.Getenv("PZM_ASSISTIVE_OUTPUT") == "1" || terminal && (os.Getenv("TERM") == "dumb" || accessibility.Active()):
			writer.mode = Assistive
		case !terminal || os.Getenv("CLAUDECODE") != "" || os.Getenv("AI_AGENT") != "":
			writer.mode = Agent
		default:
			writer.mode = Human
		}
	}
	switch writer.mode {
	case Human:
		if writer.width <= empty {
			writer.width = policy.Int("output-default-columns")
		}
	case Agent, Assistive:
	default:
		return nil, fmt.Errorf("output mode %q must be human, agent or assistive", force)
	}
	_, off := os.LookupEnv("NO_COLOR")
	writer.color = writer.mode == Human && terminal && !off
	return writer, nil
}

// recordBytes counts bytes in the unabridged record, including its label and newline.
func recordBytes(label, value string) int {
	size := len(value) + len("\n")
	if label != "" {
		size += len(label) + len(": ")
	}
	return size
}

// Write preserves payloads exactly.
func (writer *Writer) Write(data []byte) (int, error) {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	written, err := writer.destination.Write(data)
	if written > empty {
		writer.previous = ""
	}
	return written, err
}

// Finish reports the bytes saved by preceding records. It writes a summary
// only when the count is positive.
func (writer *Writer) Finish() error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	if writer.saved <= empty {
		return nil
	}
	unit := "bytes"
	if writer.saved == singleByte {
		unit = "byte"
	}
	_, err := fmt.Fprintf(writer.destination, "reduced by %d %s before this summary\n", writer.saved, unit)
	if err == nil {
		writer.saved = empty
		writer.previous = ""
	}
	return err
}

// Record writes a labelled value using the writer's output mode.
func (writer *Writer) Record(label, value string) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	return writer.record(label, value)
}

// record writes one record while the caller holds the writer lock.
func (writer *Writer) record(label, value string) error {
	original := recordBytes(label, value)
	label = text.Clean(label)
	label = strings.Join(strings.Fields(label), " ")
	value = text.Clean(value)
	if writer.mode != Human {
		value = strings.Join(strings.Fields(value), " ")
	}
	nextLabel := label
	if writer.mode == Agent && label == writer.previous {
		label = ""
	}
	if label != "" {
		if writer.color {
			label = "\x1b[1m" + label + "\x1b[0m"
		}
		value = label + ": " + value
	}
	if writer.mode == Human {
		value = text.Wrap(value, writer.width)
	}
	written, err := fmt.Fprintln(writer.destination, value)
	if writer.mode == Agent && err == nil {
		writer.previous = nextLabel
		writer.saved += original - written
	}
	return err
}

// Path shortens paths inside the working tree in agent output.
func (writer *Writer) Path(label, name string) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	original := name
	if writer.mode == Agent && filepath.IsAbs(name) {
		if cwd, err := os.Getwd(); err == nil {
			if rel, err := filepath.Rel(cwd, name); err == nil && filepath.IsLocal(rel) {
				name = rel
			}
		}
	}
	if err := writer.record(label, name); err != nil {
		return err
	}
	writer.saved += len(original) - len(name)
	return nil
}

// List retains order and states how many entries were folded for an agent.
func (writer *Writer) List(label string, items []string) error {
	writer.mu.Lock()
	defer writer.mu.Unlock()
	head := policy.Int("output-list-head")
	visible := items
	if writer.mode == Agent {
		visible = items[:min(head, len(items))]
	}
	for _, item := range visible {
		if err := writer.record(label, item); err != nil {
			return err
		}
	}
	hidden := items[len(visible):]
	if len(hidden) == empty {
		return nil
	}
	summary := fmt.Sprintf("and %d more", len(hidden))
	if err := writer.record(label, summary); err != nil {
		return err
	}
	writer.saved -= recordBytes(label, summary)
	for _, value := range hidden {
		writer.saved += recordBytes(label, value)
	}
	return nil
}

const empty = 0      // Defined size of an empty stream.
const singleByte = 1 // Defined byte count that takes the singular unit.
