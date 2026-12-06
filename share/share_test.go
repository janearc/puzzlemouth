package share_test

import (
	"context"
	"errors"
	"math"
	"runtime"
	"testing"
	"testing/synctest"
	"time"

	"github.com/janearc/puzzlemouth/share"
)

const (
	quarter    = 0.25 // Defined as one fourth of a core.
	whole      = 1    // Defined as one entire worker.
	threeWaits = 3    // Defined ratio of idle time to work for a quarter-core budget.
)

func budgetOf(t *testing.T, cores float64) *share.Share {
	t.Helper()
	budget, err := share.New(cores)
	if err != nil {
		t.Fatal(err)
	}
	return budget
}

func beginWork(t *testing.T, idler *share.Idler) {
	t.Helper()
	if err := idler.Begin(); err != nil {
		t.Fatal(err)
	}
}

func idleFor(t *testing.T, idler *share.Idler) time.Duration {
	t.Helper()
	start := time.Now()
	if err := idler.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
	return time.Since(start)
}

func TestACoreAndAHalfIsTwoWorkersAtThreeQuarters(t *testing.T) {
	const cores = 1.5 // Defined as a core and a half.
	const workers = 2 // Defined by rounding up the requested cores.
	if runtime.NumCPU() < workers {
		t.Skip("requires two available cores")
	}
	budget := budgetOf(t, cores)
	if budget.Workers() != workers || budget.Each() != cores/workers {
		t.Fatal(budget)
	}
}

func TestWhatIsNoShareIsRefused(t *testing.T) {
	const noCores = 0 // Defined empty CPU allowance.
	for _, cores := range []float64{noCores, -quarter, math.NaN(), math.Inf(whole), float64(runtime.NumCPU()) + quarter} {
		if budget, err := share.New(cores); err == nil || budget != nil {
			t.Fatalf("accepted %v cores", cores)
		}
	}
}

func TestTheZeroShareRefusesBeforeWork(t *testing.T) {
	var empty share.Share
	const noWorkers = 0 // Defined as the worker count of an uninitialized grant.
	if empty.Workers() != noWorkers || empty.Each() != noWorkers {
		t.Fatal("zero budget granted CPU")
	}
	idler := empty.Idler()
	if err := idler.Begin(); err == nil {
		t.Fatal("empty grant began work")
	}
	if err := idler.Idle(t.Context()); err == nil {
		t.Fatal("empty grant completed work")
	}
}

func TestIdleWithoutBeginIsRefused(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	if err := idler.Idle(t.Context()); err == nil {
		t.Fatal("completed a unit without Begin")
	}
}

func TestBeginTwiceIsRefused(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	beginWork(t, idler)
	if err := idler.Begin(); err == nil {
		t.Fatal("started another unit before Idle")
	}
}

func TestOnlyTheWorkSinceBeginCounts(t *testing.T) { synctest.Test(t, queuedWork) }

func queuedWork(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	time.Sleep(time.Hour)
	beginWork(t, idler)
	time.Sleep(time.Second)
	if waited := idleFor(t, idler); waited != threeWaits*time.Second {
		t.Fatalf("queue time affected wait: %v", waited)
	}
}

func TestEachUnitOwesOnlyForItself(t *testing.T) { synctest.Test(t, consecutiveUnits) }

func consecutiveUnits(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	for _, work := range []time.Duration{time.Millisecond, time.Second, time.Minute} {
		beginWork(t, idler)
		time.Sleep(work)
		if waited := idleFor(t, idler); waited != threeWaits*work {
			t.Fatalf("worked %v, waited %v", work, waited)
		}
	}
}

func TestACancelledWaitLeavesNoDebt(t *testing.T) { synctest.Test(t, canceledThenCompleted) }

func canceledThenCompleted(t *testing.T) {
	budget, count := budgetOf(t, quarter).CountUnits()
	idler := budget.Idler()
	beginWork(t, idler)
	time.Sleep(time.Minute)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := idler.Idle(ctx); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	beginWork(t, idler)
	time.Sleep(time.Second)
	if waited := idleFor(t, idler); waited != threeWaits*time.Second || count() != whole {
		t.Fatalf("waited %v, counted %d", waited, count())
	}
}

func TestAccountingTracksOnlySuccessfulUnitsAcrossWorkers(t *testing.T) {
	synctest.Test(t, countAcrossWorkers)
}

func countAcrossWorkers(t *testing.T) {
	cores := runtime.NumCPU()
	full := budgetOf(t, float64(cores))
	if full.Workers() != cores || full.Each() != whole {
		t.Fatal(full)
	}
	budget, count := full.CountUnits()
	first, second := budget.Idler(), budget.Idler()
	for index, idler := range []*share.Idler{first, second, first} {
		beginWork(t, idler)
		time.Sleep(time.Second)
		const noDelay = 0 // Defined idle time when a worker has an entire core.
		if waited := idleFor(t, idler); waited != noDelay || count() != uint64(index+whole) {
			t.Fatalf("waited %v, count %d", waited, count())
		}
	}
	before := count()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	beginWork(t, first)
	if err := first.Idle(ctx); !errors.Is(err, context.Canceled) || count() != before {
		t.Fatal(err, count())
	}
	beginWork(t, first)
	if err := first.Idle(t.Context()); err != nil || count() != before+whole {
		t.Fatal(err, count())
	}
}

// A measured copy counts its own workers. Work on the original or on a
// second measured copy must leave the first counter alone.
func TestMeasuredSharesKeepSeparateCounts(t *testing.T) {
	original := budgetOf(t, whole)
	first, firstCount := original.CountUnits()
	second, secondCount := first.CountUnits()
	for _, budget := range []*share.Share{original, &first, &second, original} {
		beforeFirst, beforeSecond := firstCount(), secondCount()
		idler := budget.Idler()
		beginWork(t, idler)
		if err := idler.Idle(t.Context()); err != nil {
			t.Fatal(err)
		}
		if budget == &first {
			beforeFirst++
		}
		if budget == &second {
			beforeSecond++
		}
		if firstCount() != beforeFirst || secondCount() != beforeSecond {
			t.Fatalf("a completed unit affected another budget: counted %d, %d; want %d, %d", firstCount(), secondCount(), beforeFirst, beforeSecond)
		}
	}
}
