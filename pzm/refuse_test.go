// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"strings"
	"testing"
)

// Anti-test: a failing verb says why on one line, and does not print its
// usage after it. Nothing reaches the output.
//
//	tests: Tool.Run
//	behaviour: a failing verb writes one error line and no usage
//	ft:id=pzm.refuse.a_failing_verb_prints_no_usage
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-24
func TestAFailingVerbPrintsNoUsage(t *testing.T) {
	tool, _ := built()
	code, out, errs := run(tool, "baz")
	if code != failedCode || out != "" || errs != "demo baz: boom\n" {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// Anti-test: --age is a switch, so a value given to it is refused and
// the tool says nothing of its age.
//
//	tests: Tool.Run
//	behaviour: --age with a value is refused and prints no age
//	anti-test of: TestAgeSaysTheCommit
//	ft:id=pzm.refuse.a_switch_given_a_value_is_refused_for_age
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestASwitchGivenAValueIsRefusedForAge(t *testing.T) {
	tool, _ := built()
	code, out, errs := run(tool, "--age=now")
	if code != refusedCode || out != "" || !strings.Contains(errs, "age") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}
