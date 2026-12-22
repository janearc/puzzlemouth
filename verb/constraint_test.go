// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package verb_test

import (
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/verb"
)

// Check and ExampleSources say a bad build constraint as the file's own error,
// led by its name. They do not say the file is left out of go test.
//
//	tests: verb.Check, verb.ExampleSources
//	behaviour: a bad constraint is reported under the file's name, not as a file left out
//	ft:id=verb.constraint.a_bad_constraint_is_said_as_bad_not_as_left_out
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestABadConstraintIsSaidAsBadNotAsLeftOut(t *testing.T) {
	tests := fstest.MapFS{"bad_test.go": constrained("&& ||")}
	err := verb.Check(tests, declared(t))
	if err == nil || !strings.HasPrefix(err.Error(), "bad_test.go: ") ||
		strings.Contains(err.Error(), "leaves out") {
		t.Errorf("Check said %v", err)
	}
	_, err = verb.ExampleSources(tests)
	if err == nil || !strings.HasPrefix(err.Error(), "bad_test.go: ") ||
		strings.Contains(err.Error(), "leaves out") {
		t.Errorf("ExampleSources said %v", err)
	}
}

// Anti-test: a constraint that leaves the file out is said as left out.
// It is not said as bad.
//
//	tests: verb.Check
//	behaviour: an excluding constraint is reported as a file left out, not as a parse error
//	anti-test of: TestABadConstraintIsSaidAsBadNotAsLeftOut
//	ft:id=verb.constraint.a_constraint_that_leaves_the_file_out_is_said_as_left_out
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestAConstraintThatLeavesTheFileOutIsSaidAsLeftOut(t *testing.T) {
	tests := fstest.MapFS{"bad_test.go": constrained("ignore")}
	err := verb.Check(tests, declared(t))
	if err == nil || !strings.Contains(err.Error(), "leaves out") ||
		strings.HasPrefix(err.Error(), "bad_test.go: ") {
		t.Errorf("Check said %v", err)
	}
}
