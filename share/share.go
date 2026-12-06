// Package share paces workers against a CPU budget measured in cores.
// See doc/share.md.
package share

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"sync/atomic"
	"time"
)

// What a share is measured against. Both are defined.
const (
	none          = 0   // Defined as no workers, cores or elapsed time.
	all           = 1.0 // Defined as the entire time available to one worker.
	completedUnit = 1   // Defined as a single successfully paced unit.
)

// Share is a CPU budget measured in cores. Use New to obtain a valid share.
type Share struct {
	completed *atomic.Uint64
	cores     float64
	workers   int
}

// New accepts a finite, positive core count up to the machine's available cores.
func New(cores float64) (*Share, error) {
	most := float64(runtime.NumCPU())
	if !(cores > none) || cores > most {
		return nil, fmt.Errorf("a share of %v cores cannot be: a "+
			"share is above none and at most this machine's %v",
			cores, most)
	}
	return &Share{cores: cores, workers: int(math.Ceil(cores))}, nil
}

// CountUnits returns a copy whose idlers count successfully completed units.
func (budget Share) CountUnits() (Share, func() uint64) {
	budget.completed = new(atomic.Uint64)
	return budget, budget.completed.Load
}

// Workers is how many workers the share allows: its cores, rounded up.
// It is no reason to raise the Go scheduler’s parallelism limit; a lower cap only slows the work.
func (share Share) Workers() int { return share.workers }

// Each is the part of one core each worker takes.
func (share Share) Each() float64 {
	if share.workers == none {
		return none
	}
	return share.cores / float64(share.workers)
}

// clock is the time an idler reads and the waits it takes.
type clock interface {
	Now() time.Time
	// Wait waits so long, or until the context is done, when it gives
	// the context's error.
	Wait(ctx context.Context, wait time.Duration) error
}

// wall is the clock on the wall.
type wall struct{}

// Now is the time now.
func (wall) Now() time.Time { return time.Now() }

// Wait waits so long, or until the context is done.
func (wall) Wait(ctx context.Context, wait time.Duration) error {
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// Idler paces a single worker. Each worker needs its own Idler.
type Idler struct {
	share   Share
	clock   clock
	began   time.Time
	working bool
}

// Idler is an idler for one worker of the share, on the wall's clock.
func (share Share) Idler() *Idler { return share.idlerOn(wall{}) }

// idlerOn is an idler on a clock.
func (share Share) idlerOn(on clock) *Idler {
	return &Idler{share: share, clock: on}
}

// errNoShare is an idler whose share New did not make.
var errNoShare = errors.New("share: this idler's share was not made by " +
	"New, so no work runs under it")

// Begin records the start of a unit of work. It returns an error for an
// invalid share or if the worker has yet to call Idle for its previous unit.
func (idler *Idler) Begin() error {
	if idler.share.workers == none {
		return errNoShare
	}
	if idler.working {
		return errors.New("share: a unit has begun and was not idled " +
			"for")
	}
	idler.began = idler.clock.Now()
	idler.working = true
	return nil
}

// Idle is called after each unit of work. It waits the unit's time
// times (1 - part) / part, so the unit and the wait keep the worker's
// part, and ends the unit whether the wait finishes or the context is
// done first, when it gives the context's error. Nothing carries to
// the next unit. Idle with no Begin before it is refused.
func (idler *Idler) Idle(ctx context.Context) error {
	if idler.share.workers == none {
		return errNoShare
	}
	if !idler.working {
		return errors.New("share: no unit has begun to idle for")
	}
	idler.working = false
	if err := ctx.Err(); err != nil {
		return err
	}
	part := idler.share.Each()
	worked := idler.clock.Now().Sub(idler.began)
	if part < all && worked > none {
		if err := idler.clock.Wait(ctx, owed(worked, part)); err != nil {
			return err
		}
	}
	if idler.share.completed != nil {
		idler.share.completed.Add(completedUnit)
	}
	return nil
}

// longest is the longest wait a Duration holds, as a float: 2^63
// nanoseconds, some 292 years. It's defined by time.Duration.
const longest = float64(math.MaxInt64)

// owed is the wait a unit owes for its part: worked times (1 - part) /
// part. A wait that would pass the longest Duration is held at it, so a
// share too small to be of use waits until its context is done; it never
// wraps to a wait that ends at once.
func owed(worked time.Duration, part float64) time.Duration {
	wait := float64(worked) * (all - part) / part
	if wait >= longest {
		return time.Duration(math.MaxInt64)
	}
	return time.Duration(wait)
}
