// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package naming_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/internal/naming"
	"pgregory.net/rapid"
)

// TestDeclarationNameBoundaries
//
//	tests: naming.Valid
//	behaviour: hyphenated lowercase names pass and malformed edges, capitals and accents fail
//	ft:id=naming.name.declaration_name_boundaries
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestDeclarationNameBoundaries(t *testing.T) {
	rapid.Check(t, checkNames)
}

func checkNames(t *rapid.T) {
	first := rapid.StringMatching(`[a-z][a-z0-9]*`).Draw(t, "first")
	second := rapid.StringMatching(`[0-9a-z]+`).Draw(t, "second")
	full := first + "-" + second
	for _, valid := range []string{first, full} {
		if !naming.Valid(valid) {
			t.Fatalf("refused %q", valid)
		}
	}
	for _, invalid := range []string{"", "1" + first, "-" + full, full + "-", first + "--" + second, "A" + full, first + "é" + second, full + "\n"} {
		if naming.Valid(invalid) {
			t.Fatalf("accepted %q", invalid)
		}
	}
}
