//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package cputime

import (
	"testing"

	"golang.org/x/sys/unix"
)

const invalidScope = 1000 // Defined as an unsupported resource selector for the fault probe.

func TestInvalidUsageScopeCannotReturnPartialWorkload(t *testing.T) {
	const emptyDuration = 0 // Defined zero CPU time returned after an accounting failure.
	for _, scopes := range [][]int{{invalidScope, unix.RUSAGE_SELF}, {unix.RUSAGE_SELF, invalidScope}} {
		used, err := totalUsage(scopes...)
		if err == nil || used != emptyDuration {
			t.Fatalf("scopes %v returned %v and %v", scopes, used, err)
		}
	}
}
