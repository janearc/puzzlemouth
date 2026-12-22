// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package share_test

import (
	"context"
	"errors"
	"testing"
	"testing/synctest"
	"time"

	"github.com/janearc/puzzlemouth/share"
)

// Run the public idler on the Go timer implementation under synthetic time.
//
//	tests: share.New, Share.CountUnits, Idler.Begin, Idler.Idle
//	behaviour: the real timer paces a unit and a cancel during a wait ends it uncounted
//	ft:id=share.wall.wall_wait_completes
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;wall-clock
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestWallWaitCompletes(t *testing.T) { synctest.Test(t, verifyWallWait) }

func verifyWallWait(t *testing.T) {
	const quarterCore = 0.25               // Defined as one fourth of a core.
	const threeWorkUnits = 3 * time.Second // Defined idle time for a one-second quarter-core unit.
	budget, err := share.New(quarterCore)
	if err != nil {
		t.Fatal(err)
	}
	measured, completed := budget.CountUnits()
	idler := measured.Idler()
	if err := idler.Begin(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Second)
	start := time.Now()
	if err := idler.Idle(t.Context()); err != nil {
		t.Fatal(err)
	}
	const oneUnit = 1 // Defined by the single completed unit.
	if elapsed := time.Since(start); elapsed != threeWorkUnits || completed() != oneUnit {
		t.Fatalf("paced for %s, completed %d units", elapsed, completed())
	}
	ctx, cancel := context.WithTimeout(t.Context(), time.Second)
	defer cancel()
	if err := idler.Begin(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Millisecond)
	// Cancel while the real timer is outstanding.
	time.AfterFunc(time.Millisecond, cancel)
	if err := idler.Idle(ctx); !errors.Is(err, context.Canceled) || completed() != oneUnit {
		t.Fatalf("canceled unit: %v, completed %d", err, completed())
	}
}
