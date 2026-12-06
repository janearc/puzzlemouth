package pzm

import (
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/janearc/puzzlemouth/internal/cputime"
	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/verb"
)

// percentPerCore is defined by the percentage scale for a single CPU core.
const percentPerCore = 100

// CPUWorkload supplies repeatable inputs for a heavy verb. Its arguments follow
// the verb name. The checker adds --share. Give writing handlers a disposable workspace.
type CPUWorkload struct {
	name           verb.Name
	args           []string
	input          io.Reader
	output, report io.Writer
}

// NewCPUWorkload selects a heavy command and its repeatable arguments.
func NewCPUWorkload(name verb.Name, args ...string) CPUWorkload {
	return CPUWorkload{name: name, args: slices.Clone(args)}
}

// WithStreams supplies disposable input and output for the handler under test.
func (workload CPUWorkload) WithStreams(input io.Reader, output io.Writer) CPUWorkload {
	workload.input = input
	workload.output = output
	return workload
}

// WithReport sends elapsed time, CPU use and completed unit counts to the writer.
func (workload CPUWorkload) WithReport(report io.Writer) CPUWorkload {
	workload.report = report
	return workload
}

// CheckShares dispatches each declared heavy verb at one quarter core. Call
// from an isolated test process with no concurrent work. Examples includes
// this check. On Unix, reaped child processes count as well as all threads.
func (tool *Tool) CheckShares(workloads ...CPUWorkload) error {
	if err := tool.Check(); err != nil {
		return err
	}
	byName := map[string]CPUWorkload{}
	for _, workload := range workloads {
		name := string(workload.name)
		if _, exists := byName[name]; exists {
			return fmt.Errorf("duplicate CPU workload for %s", name)
		}
		index, ok := tool.plan.verbs[name]
		if !ok || index >= len(tool.verbs) || !tool.verbs[index].verb.Facts().Heavy() {
			return fmt.Errorf("CPU workload for %s has no heavy verb", name)
		}
		byName[name] = workload
	}
	for _, decl := range tool.verbs {
		if !decl.verb.Facts().Heavy() {
			continue
		}
		name := decl.verb.Name()
		if _, ok := byName[name]; !ok {
			return fmt.Errorf("heavy verb %s needs a CPUWorkload in its Examples test", name)
		}
	}
	for _, decl := range tool.verbs {
		if workload, ok := byName[decl.verb.Name()]; ok {
			if err := tool.checkWorkload(workload, cputime.Workload); err != nil {
				return err
			}
		}
	}
	return nil
}

// checkWorkload dispatches a measured invocation and counts the units its workers complete.
func (tool *Tool) checkWorkload(workload CPUWorkload, readCPU func() (time.Duration, error)) error {
	measured := *tool
	measured.verbs = slices.Clone(tool.verbs)
	i := tool.plan.verbs[string(workload.name)]
	sample := cpuSample{workload: workload, readCPU: readCPU, do: measured.verbs[i].do}
	measured.verbs[i].do = sample.run

	args := append([]string{string(workload.name), "--share=0.25"}, workload.args...)
	var errs strings.Builder
	if code := measured.RunWith(args, workload.input, workload.output, &errs); code != statusRan {
		message := strings.TrimSpace(errs.String())
		return errors.New(message)
	}
	if !sample.ran {
		return fmt.Errorf("CPU workload did not dispatch %s", workload.name)
	}
	return nil
}

// cpuSample measures only the handler and accounts for every completed idler unit.
type cpuSample struct {
	workload CPUWorkload
	readCPU  func() (time.Duration, error)
	do       Do
	ran      bool
}

// run brackets the verb's work with process CPU and wall-clock readings.
func (sample *cpuSample) run(call Call) error {
	sample.ran = true
	var completed func() uint64
	call.share, completed = call.share.CountUnits()
	start, err := sample.readCPU()
	if err != nil {
		return err
	}
	began := time.Now()
	if err := sample.do(call); err != nil {
		return err
	}
	elapsed := time.Since(began)
	end, err := sample.readCPU()
	if err != nil {
		return err
	}
	return sample.workload.assess(end-start, elapsed, completed())
}

// assess checks completed units, minimum CPU time and average cores used.
func (workload CPUWorkload) assess(cpu, elapsed time.Duration, units uint64) error {
	ratio := float64(cpu) / float64(elapsed)
	if workload.report != nil {
		if _, err := fmt.Fprintf(workload.report, "%s: %d units, %s CPU in %s, %.3f cores\n", workload.name, units, cpu, elapsed, ratio); err != nil {
			return err
		}
	}
	if units == none {
		return errors.New("workload completed no units with its assigned idler")
	}
	// A small fixture is dominated by scheduler and accounting resolution.
	minimum := time.Duration(policy.Int("cpu-check-minimum-ms")) * time.Millisecond
	if cpu < minimum {
		return fmt.Errorf("workload used %s CPU; use at least %s", cpu, minimum)
	}
	// Allow 0.05 core for process-wide runtime activity and accounting jitter.
	if ratio > float64(policy.Int("cpu-check-ceiling-percent"))/percentPerCore {
		return fmt.Errorf("share 0.25 used %.3f cores (%s CPU in %s)", ratio, cpu, elapsed)
	}
	return nil
}
