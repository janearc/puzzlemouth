// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm

import (
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/verb"
)

// endReading is the second of two readings, as defined by a workload CPU interval.
const endReading = 2

// A percent of a second is defined as ten milliseconds. Use a time fixture
// independent of the implementation's conversion from percent to cores.
const onePercentOfSecond = 10 * time.Millisecond

// TestShareMeasurementThresholds
//
//	tests: CPUWorkload.assess, Tool.CheckShares
//	behaviour: a reading passes only with units, the minimum CPU time and cores at or under the ceiling
//	ft:id=pzm.cpu_limits.share_measurement_thresholds
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestShareMeasurementThresholds(t *testing.T) {
	minimum := time.Duration(policy.Int("cpu-check-minimum-ms")) * time.Millisecond
	ceiling := onePercentOfSecond * time.Duration(policy.Int("cpu-check-ceiling-percent"))
	for _, tc := range []struct {
		cpu, elapsed time.Duration
		units        uint64
		want         string
	}{
		{time.Second, time.Second, none, "no units"},
		{minimum - one, time.Second, one, "at least 100ms"},
		{minimum, time.Second, one, ""},
		{ceiling, time.Second, one, ""},
		{ceiling + one, time.Second, one, "cores"},
	} {
		var report strings.Builder
		err := (NewCPUWorkload("work").WithReport(&report)).assess(tc.cpu, tc.elapsed, tc.units)
		if !strings.HasPrefix(report.String(), "work: ") || (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Fatal(tc, err, report.String())
		}
	}
	reader, writer := io.Pipe()
	reader.Close()
	if err := NewCPUWorkload("work").WithReport(writer).assess(time.Second, time.Second, one); !errors.Is(err, io.ErrClosedPipe) {
		t.Fatal(err)
	}
	if err := new(Tool).CheckShares(); err == nil {
		t.Fatal("uninitialized tool checked")
	}
}

// A delegating verb's own process passes under its minimum, a start-up
// burst at a whole core among them, and at the ceiling; past the ceiling,
// once it has used the minimum, it is doing sustained heavy work itself
// and is refused.
//
//	tests: CPUWorkload.assessOwn
//	behaviour: own-process CPU is refused only once it reaches the minimum and exceeds the ceiling
//	ft:id=pzm.cpu_limits.own_measurement_thresholds
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-09
func TestOwnMeasurementThresholds(t *testing.T) {
	minimum := time.Duration(policy.Int("cpu-check-delegated-minimum-ms")) * time.Millisecond
	// The elapsed time at which the minimum is just over the ceiling.
	over := minimum * percentPerCore / time.Duration(policy.Int("cpu-check-ceiling-percent"))
	for _, tc := range []struct {
		cpu, elapsed time.Duration
		want         string
	}{
		{minimum - one, minimum - one, ""},
		{minimum, over + one, ""},
		{minimum, over, "its own process"},
		{minimum, minimum, "its own process"},
	} {
		var report strings.Builder
		err := NewCPUWorkload("hand").WithReport(&report).assessOwn(tc.cpu, tc.elapsed, none)
		if !strings.HasPrefix(report.String(), "hand: own process ") || (err == nil) != (tc.want == "") || (err != nil && !strings.Contains(err.Error(), tc.want)) {
			t.Fatal(tc, err, report.String())
		}
	}
}

// TestCPUAccountingFailureFailsTheConsumingWorkload
//
//	tests: Tool.checkWorkload
//	behaviour: a failed CPU reading fails the workload, and a failed first reading stops the handler
//	ft:id=pzm.cpu_limits.cpu_accounting_failure_fails_the_consuming_workload
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestCPUAccountingFailureFailsTheConsumingWorkload(t *testing.T) {
	for failOn := one; failOn <= endReading; failOn++ {
		tool := NewTool("sample", "sample", BuildInfo{})
		counter := failingCounter{failOn: failOn}
		facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.FullCPU)
		tool.Declare(NewCommand("work", "work", "# work", "Example_work", facts, counter.work))

		if err := tool.Check(); err != nil {
			t.Fatal(err)
		}
		err := tool.checkWorkload(NewCPUWorkload("work"), counter.read)
		if err == nil || !strings.Contains(err.Error(), "CPU counter unavailable") || counter.reads != failOn || counter.ran != (failOn == endReading) {
			t.Fatalf("failure at read %d: reads=%d handler ran=%t err=%v", failOn, counter.reads, counter.ran, err)
		}
	}
}

// failingCounter controls which side of a handler loses CPU accounting.
type failingCounter struct {
	failOn, reads int
	ran           bool
}

// work records whether accounting allowed the handler to start.
func (counter *failingCounter) work(Call) error { counter.ran = true; return nil }

// read fails only at the selected boundary.
func (counter *failingCounter) read() (time.Duration, error) {
	counter.reads++
	if counter.reads == counter.failOn {
		return none, errors.New("CPU counter unavailable")
	}
	return time.Second, nil
}
