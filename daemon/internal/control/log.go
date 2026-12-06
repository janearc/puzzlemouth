package control

import (
	"encoding/json"
	"slices"
	"sync"

	"github.com/janearc/puzzlemouth/internal/policy"
)

const firstRecord = 0 // Defined index of the oldest log entry.
const afterFirst = 1  // Defined half-open upper bound for deleting the oldest entry.

// Records is the bounded shared log for a running daemon.
type Records struct {
	mu    sync.Mutex
	lines []json.RawMessage
}

// Write retains the most recent 128 Records for the logs endpoint.
func (logbook *Records) Write(data []byte) (int, error) {
	logbook.mu.Lock()
	defer logbook.mu.Unlock()
	keep := policy.Int("daemon-log-capacity")
	if len(logbook.lines) == keep {
		logbook.lines = slices.Delete(logbook.lines, firstRecord, afterFirst)
	}
	line := slices.Clone(json.RawMessage(data))
	logbook.lines = append(logbook.lines, line)
	return len(data), nil
}

// snapshot copies the record list so the caller can encode it after unlocking.
func (logbook *Records) Snapshot() []json.RawMessage {
	logbook.mu.Lock()
	defer logbook.mu.Unlock()
	return append([]json.RawMessage{}, logbook.lines...)
}
