// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

//go:build darwin || linux || freebsd || netbsd || openbsd || dragonfly

package cputime

import (
	"testing"

	"golang.org/x/sys/unix"
)

const invalidScope = 1000 // Defined as an unsupported resource selector for the fault probe.

// TestInvalidUsageScopeCannotReturnPartialWorkload
//
//	tests: totalUsage
//	behaviour: one bad usage scope gives an error and zero time in either order
//	ft:id=cputime.fault_unix.invalid_usage_scope_cannot_return_partial_workload
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic;build-tags:darwin,linux,freebsd,netbsd,openbsd,dragonfly
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestInvalidUsageScopeCannotReturnPartialWorkload(t *testing.T) {
	const emptyDuration = 0 // Defined zero CPU time returned after an accounting failure.
	for _, scopes := range [][]int{{invalidScope, unix.RUSAGE_SELF}, {unix.RUSAGE_SELF, invalidScope}} {
		used, err := totalUsage(scopes...)
		if err == nil || used != emptyDuration {
			t.Fatalf("scopes %v returned %v and %v", scopes, used, err)
		}
	}
}
