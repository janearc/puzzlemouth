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

func TestFullSharePerformsNoTimerWait(t *testing.T) {
	clock := bracketWork(t, time.Second)
	paced(t, grant(t, all).idlerOn(clock))
}

func TestZeroDurationPerformsNoTimerWait(t *testing.T) {
	clock := bracketWork(t, none)
	paced(t, grant(t, half).idlerOn(clock))
}

// Even when the float rounds 2^63-1 up to 2^63, conversion must never wrap.
func TestTheHoldBeginsAtTheEdge(t *testing.T) {
	limit := float64(math.MaxInt64)
	below := time.Duration(math.Nextafter(limit, none))
	for _, worked := range []time.Duration{math.MaxInt64, below} {
		clock := bracketWork(t, worked)
		clock.EXPECT().Wait(t.Context(), worked).Return(nil)
		paced(t, grant(t, half).idlerOn(clock))
	}
}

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

func TestWaitAtDurationLimit(t *testing.T) {
	const halfRange = (time.Duration(math.MaxInt64) / 2) + 1 // Defined as half of the positive duration range, rounded up.
	const third = 1.0 / 3                                    // Defined as one third of a core.
	for cores, want := range map[float64]time.Duration{third: math.MaxInt64, half: halfRange} {
		clock := bracketWork(t, halfRange)
		clock.EXPECT().Wait(t.Context(), want).Return(nil)
		paced(t, grant(t, cores).idlerOn(clock))
	}
}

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
