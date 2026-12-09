package numbers_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/numbers"
)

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
