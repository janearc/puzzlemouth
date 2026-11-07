package pzm

import (
	"errors"
	"testing"
)

// Regression, 2026-11-07: a verb's failure keeps the verb's own error.
// failed said its text and held it, but had no Unwrap, so errors.Is
// stopped at it.
func TestAFailedVerbKeepsItsError(t *testing.T) {
	own := errors.New("the verb's own")
	failing := failed{name: "demo", err: own}
	if !errors.Is(failing, own) || failing.Error() != own.Error() {
		t.Errorf("not kept: %v", failing)
	}
}
