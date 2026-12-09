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

// CheckShares dispatches each declared heavy verb at one quarter core, and
// each delegating verb with its own process measured. A verb that runs
// until a person ends it is not run. Call from an isolated test process with
// no concurrent work. Examples includes this check. On Unix, reaped child
// processes count as well as all threads, except for a delegating verb.
func (tool *Tool) CheckShares(workloads ...CPUWorkload) error {
	if err := tool.Check(); err != nil {
		return err
	}
	byName, err := tool.workloadsByName(workloads)
	if err != nil {
		return err
	}
	for _, decl := range tool.verbs {
		name := decl.verb.Name()
		if _, ok := byName[name]; !ok && decl.measured() {
			return fmt.Errorf("heavy verb %s needs a CPUWorkload in its Examples test", name)
		}
	}
	for _, decl := range tool.verbs {
		workload, ok := byName[decl.verb.Name()]
		if !ok {
			continue
		}
		check, reading := tool.checkWorkload, cputime.Workload
		if decl.verb.Facts().Delegates() {
			check, reading = tool.checkDelegated, cputime.Own
		}
		if err := check(workload, reading); err != nil {
			return err
		}
	}
	return nil
}

// measured is whether the check runs the verb: its facts say it can be
// measured, and its tool has not left pacing out (LegacyUnpaced).
func (each declaredVerb) measured() bool {
	return !each.unpaced && measuredFacts(each.verb.Facts())
}

// measuredFacts is whether the check runs a verb with these facts: a heavy
// or delegating verb that ends without a person.
func measuredFacts(facts verb.Facts) bool {
	return (facts.Heavy() || facts.Delegates()) && !facts.RunsUntilEnded()
}

// workloadsByName keys the workloads by verb, refusing a second for one
// verb and one for a verb the check does not run.
func (tool *Tool) workloadsByName(workloads []CPUWorkload) (map[string]CPUWorkload, error) {
	byName := map[string]CPUWorkload{}
	for _, workload := range workloads {
		name := string(workload.name)
		if _, exists := byName[name]; exists {
			return nil, fmt.Errorf("duplicate CPU workload for %s", name)
		}
		index, ok := tool.plan.verbs[name]
		if !ok || index >= len(tool.verbs) {
			return nil, fmt.Errorf("CPU workload for %s has no heavy verb", name)
		}
		facts := tool.verbs[index].verb.Facts()
		if facts.RunsUntilEnded() {
			return nil, fmt.Errorf("CPU workload for %s cannot end: %s runs until a person ends it", name, name)
		}
		if !tool.verbs[index].measured() {
			return nil, fmt.Errorf("CPU workload for %s has no heavy verb", name)
		}
		byName[name] = workload
	}
	return byName, nil
}

// checkWorkload dispatches a measured invocation and counts the units its workers complete.
func (tool *Tool) checkWorkload(workload CPUWorkload, readCPU func() (time.Duration, error)) error {
	return tool.dispatchMeasured(workload, readCPU, workload.assess, "--share=0.25")
}

// checkDelegated dispatches a delegating verb with no --share and assesses
// the reading of its own process, which leaves out the children it reaps.
func (tool *Tool) checkDelegated(workload CPUWorkload, readOwn func() (time.Duration, error)) error {
	return tool.dispatchMeasured(workload, readOwn, workload.assessOwn)
}

// dispatchMeasured runs the workload's verb with pzm's arguments first and
// the workload's after, and assesses the CPU the reading gives.
func (tool *Tool) dispatchMeasured(workload CPUWorkload, readCPU func() (time.Duration, error), assess assessment, given ...string) error {
	measured := *tool
	measured.verbs = slices.Clone(tool.verbs)
	i := tool.plan.verbs[string(workload.name)]
	sample := cpuSample{workload: workload, readCPU: readCPU, do: measured.verbs[i].do, assess: assess}
	measured.verbs[i].do = sample.run

	args := slices.Concat([]string{string(workload.name)}, given, workload.args)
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

// assessment judges a handler's CPU, its elapsed time and the units its
// idlers completed.
type assessment func(cpu, elapsed time.Duration, units uint64) error

// cpuSample measures only the handler and accounts for every completed idler unit.
type cpuSample struct {
	workload CPUWorkload
	readCPU  func() (time.Duration, error)
	do       Do
	assess   assessment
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
	return sample.assess(end-start, elapsed, completed())
}

// assessOwn checks that a delegating verb's own process did no sustained
// work. Under its minimum, a start-up burst, it has done too little to
// judge, and passes; past it, more than the ceiling is heavy work done in
// its own process. Units are not asked for: it has nothing to pace.
func (workload CPUWorkload) assessOwn(cpu, elapsed time.Duration, _ uint64) error {
	ratio := float64(cpu) / float64(elapsed)
	if workload.report != nil {
		if _, err := fmt.Fprintf(workload.report, "%s: own process %s CPU in %s, %.3f cores\n", workload.name, cpu, elapsed, ratio); err != nil {
			return err
		}
	}
	minimum := time.Duration(policy.Int("cpu-check-delegated-minimum-ms")) * time.Millisecond
	ceiling := float64(policy.Int("cpu-check-ceiling-percent")) / percentPerCore
	if cpu >= minimum && ratio > ceiling {
		return fmt.Errorf("%s says its heavy work is another process's, but its own process used %.3f cores (%s CPU in %s): heavy work of its own is FullCPU or FullGPU", workload.name, ratio, cpu, elapsed)
	}
	return nil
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
