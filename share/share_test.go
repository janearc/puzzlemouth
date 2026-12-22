// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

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

// TestACoreAndAHalfIsTwoWorkersAtThreeQuarters
//
//	tests: share.New, Share.Workers, Share.Each
//	behaviour: a share of 1.5 cores is granted as two workers of 0.75 each
//	ft:id=share.share.a_core_and_a_half_is_two_workers_at_three_quarters
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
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

// TestWhatIsNoShareIsRefused
//
//	tests: share.New
//	behaviour: zero, negative, NaN, infinite and more than all cores are refused
//	anti-test of: TestACoreAndAHalfIsTwoWorkersAtThreeQuarters
//	ft:id=share.share.what_is_no_share_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestWhatIsNoShareIsRefused(t *testing.T) {
	const noCores = 0 // Defined empty CPU allowance.
	for _, cores := range []float64{noCores, -quarter, math.NaN(), math.Inf(whole), float64(runtime.NumCPU()) + quarter} {
		if budget, err := share.New(cores); err == nil || budget != nil {
			t.Fatalf("accepted %v cores", cores)
		}
	}
}

// TestTheZeroShareRefusesBeforeWork
//
//	tests: share.Share, Share.Workers, Share.Each, Share.Idler, Idler.Begin, Idler.Idle
//	behaviour: a zero Share grants nothing and its idler refuses Begin and Idle
//	ft:id=share.share.the_zero_share_refuses_before_work
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-08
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

// TestIdleWithoutBeginIsRefused
//
//	tests: Idler.Idle
//	behaviour: Idle is an error when no unit was begun
//	ft:id=share.share.idle_without_begin_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-08
func TestIdleWithoutBeginIsRefused(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	if err := idler.Idle(t.Context()); err == nil {
		t.Fatal("completed a unit without Begin")
	}
}

// TestBeginTwiceIsRefused
//
//	tests: Idler.Begin
//	behaviour: a second Begin before Idle is an error
//	ft:id=share.share.begin_twice_is_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-08
func TestBeginTwiceIsRefused(t *testing.T) {
	idler := budgetOf(t, quarter).Idler()
	beginWork(t, idler)
	if err := idler.Begin(); err == nil {
		t.Fatal("started another unit before Idle")
	}
}

// TestOnlyTheWorkSinceBeginCounts
//
//	tests: Idler.Begin, Idler.Idle
//	behaviour: time before Begin adds nothing to the wait
//	ft:id=share.share.only_the_work_since_begin_counts
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;wall-clock
//	ft:objective=none
//	added: 2026-11-08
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

// TestEachUnitOwesOnlyForItself
//
//	tests: Idler.Begin, Idler.Idle
//	behaviour: a quarter core waits three times each unit's own work
//	ft:id=share.share.each_unit_owes_only_for_itself
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;wall-clock
//	ft:objective=none
//	added: 2026-11-08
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

// TestACancelledWaitLeavesNoDebt
//
//	tests: Share.CountUnits, Idler.Begin, Idler.Idle
//	behaviour: a cancelled wait is not counted and is not added to the next unit
//	ft:id=share.share.a_cancelled_wait_leaves_no_debt
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;wall-clock
//	ft:objective=none
//	added: 2026-11-08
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

// TestAccountingTracksOnlySuccessfulUnitsAcrossWorkers
//
//	tests: share.New, Share.CountUnits, Idler.Idle
//	behaviour: idlers share one count, full cores never wait and cancelled units are left out
//	ft:id=share.share.accounting_tracks_only_successful_units_across_workers
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;wall-clock
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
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
//
//	tests: Share.CountUnits, Share.Idler, Idler.Idle
//	behaviour: each counted copy counts only the units run through itself
//	ft:id=share.share.measured_shares_keep_separate_counts
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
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
