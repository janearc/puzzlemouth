// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package share

import (
	"errors"
	"math"
	"testing"
	"time"

	"go.uber.org/mock/gomock"
)

const half = 0.5 // Defined as half of one core.

func grant(t *testing.T, cores float64) *Share {
	t.Helper()
	budget, err := New(cores)
	if err != nil {
		t.Fatal(err)
	}
	return budget
}

// bracketWork requires one clock sample at Begin and a second sample at Idle.
func bracketWork(t *testing.T, worked time.Duration) *Mockclock {
	t.Helper()
	clock := NewMockclock(gomock.NewController(t))
	var start time.Time
	end := start.Add(worked)
	gomock.InOrder(clock.EXPECT().Now().Return(start), clock.EXPECT().Now().Return(end))
	return clock
}

func paced(t *testing.T, idler *Idler) {
	t.Helper()
	if err := idler.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := idler.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
}

// TestFullSharePerformsNoTimerWait
//
//	tests: Share.idlerOn, Idler.Idle
//	behaviour: a whole core finishes a unit without asking the clock to wait
//	ft:id=share.clock.full_share_performs_no_timer_wait
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestFullSharePerformsNoTimerWait(t *testing.T) {
	clock := bracketWork(t, time.Second)
	paced(t, grant(t, all).idlerOn(clock))
}

// TestZeroDurationPerformsNoTimerWait
//
//	tests: Share.idlerOn, Idler.Idle
//	behaviour: work that took no time asks for no wait
//	ft:id=share.clock.zero_duration_performs_no_timer_wait
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestZeroDurationPerformsNoTimerWait(t *testing.T) {
	clock := bracketWork(t, none)
	paced(t, grant(t, half).idlerOn(clock))
}

// Even when the float rounds 2^63-1 up to 2^63, conversion must never wrap.
//
//	tests: Idler.Idle
//	behaviour: a wait at or just under the largest duration does not wrap around
//	ft:id=share.clock.the_hold_begins_at_the_edge
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestTheHoldBeginsAtTheEdge(t *testing.T) {
	limit := float64(math.MaxInt64)
	below := time.Duration(math.Nextafter(limit, none))
	for _, worked := range []time.Duration{math.MaxInt64, below} {
		clock := bracketWork(t, worked)
		clock.EXPECT().Wait(t.Context(), worked).Return(nil)
		paced(t, grant(t, half).idlerOn(clock))
	}
}

// TestAWaitPastTheLongestDurationIsHeldAtIt
//
//	tests: Idler.Idle
//	behaviour: a tiny share's overlong wait is capped at the largest duration
//	ft:id=share.clock.a_wait_past_the_longest_duration_is_held_at_it
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-08
func TestAWaitPastTheLongestDurationIsHeldAtIt(t *testing.T) {
	const small = 1e-12 // Defined by the trillionth-core limit case.
	for _, cores := range []float64{small, math.SmallestNonzeroFloat64} {
		clock := bracketWork(t, time.Second)
		clock.EXPECT().Wait(t.Context(), time.Duration(math.MaxInt64)).Return(nil)
		paced(t, grant(t, cores).idlerOn(clock))
	}
	clock := bracketWork(t, time.Millisecond)
	// One millisecond at a trillionth of a core owes a trillion milliseconds
	// less the millisecond already worked. Permit one float ULP at that scale.
	const trillion = 1e12 // Defined as the reciprocal of small.
	want := time.Duration(trillion*time.Millisecond - time.Millisecond)
	expected := durationWindow{want}
	clock.EXPECT().Wait(t.Context(), expected).Return(nil)
	paced(t, grant(t, small).idlerOn(clock))
}

type durationWindow struct{ center time.Duration }

func (window durationWindow) Matches(value any) bool {
	delay, ok := value.(time.Duration)
	center := float64(window.center)
	ulp := math.Nextafter(center, math.MaxFloat64) - center
	return ok && math.Abs(float64(delay-window.center)) <= ulp
}
func (window durationWindow) String() string {
	return window.center.String() + " within one floating-point step"
}

// TestWaitAtDurationLimit
//
//	tests: Idler.Idle
//	behaviour: a third core's wait is capped while a half core's stays exact
//	ft:id=share.clock.wait_at_duration_limit
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestWaitAtDurationLimit(t *testing.T) {
	const halfRange = (time.Duration(math.MaxInt64) / 2) + 1 // Defined as half of the positive duration range, rounded up.
	const third = 1.0 / 3                                    // Defined as one third of a core.
	for cores, want := range map[float64]time.Duration{third: math.MaxInt64, half: halfRange} {
		clock := bracketWork(t, halfRange)
		clock.EXPECT().Wait(t.Context(), want).Return(nil)
		paced(t, grant(t, cores).idlerOn(clock))
	}
}

// TestFailedTimerDoesNotCountACompletedUnit
//
//	tests: Idler.Idle, Share.CountUnits
//	behaviour: a clock wait error is returned and the unit is not counted
//	ft:id=share.clock.failed_timer_does_not_count_a_completed_unit
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestFailedTimerDoesNotCountACompletedUnit(t *testing.T) {
	clock := bracketWork(t, time.Second)
	failure := errors.New("timer failed")
	clock.EXPECT().Wait(t.Context(), time.Second).Return(failure)
	budget, count := grant(t, half).CountUnits()
	idler := budget.idlerOn(clock)
	if err := idler.Begin(); err != nil {
		t.Fatal(err)
	}
	if err := idler.Idle(t.Context()); !errors.Is(err, failure) || count() != none {
		t.Fatal(err, count())
	}
}
