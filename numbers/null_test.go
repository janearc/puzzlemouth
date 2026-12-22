// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package numbers_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
)

// TestNullCannotBeZero
//
//	tests: numbers.Read, Numbers.Get
//	behaviour: a null value is refused while a written zero is read as zero
//	ft:id=numbers.null.null_cannot_be_zero
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestNullCannotBeZero(t *testing.T) {
	for _, token := range []string{"null", "0"} {
		parsed, err := numbers.Read("test", []byte("numbers:\n- name: sample\n  says: test\n  kind: picked\n  by: ada\n  value: "+token))
		if token == "null" {
			if err == nil {
				t.Fatal("accepted a null value")
			}
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		entry, err := parsed.Get("sample")
		const zeroValue = 0 // Defined by the literal zero in the input.
		if err != nil || entry.Value() != zeroValue {
			t.Fatal(token, parsed, err)
		}
	}
}
