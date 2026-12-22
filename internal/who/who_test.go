// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package who_test

import (
	"testing"

	"github.com/janearc/puzzlemouth/internal/who"
)

// TestOf
//
//	tests: who.Of
//	behaviour: signer, builder and sessions are each said or said to be missing
//	ft:id=who.who.of
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-09
func TestOf(t *testing.T) {
	cases := []struct {
		who, sids, signer, want string
	}{
		{"", "", "", "gort is not signed\n" +
			"gort was built by go rather than by game: " +
			"no builder and no sessions in it"},
		{
			"sid/1a2b3c4d on box", "sid/1a2b3c4d,sid/5e6f7a8b", "",
			"gort is not signed\n" +
				"gort was built by sid/1a2b3c4d on box\n" +
				"the last sessions to commit: sid/1a2b3c4d, sid/5e6f7a8b",
		},
		{
			"no session on box", "", "ada tester",
			"gort was signed by ada tester, as gort itself checked;\n" +
				"for proof, check gort.sig with ssh-keygen -Y verify\n" +
				"gort was built by no session on box\n" +
				"no session signed the commits behind it",
		},
	}
	for _, example := range cases {
		got := who.Of("gort", example.who, example.sids, example.signer)
		if got != example.want {
			t.Errorf("Of(%q, %q, %q) =\n%s\nwant\n%s", example.who,
				example.sids, example.signer, got, example.want)
		}
	}
}

// TestUncheckedRetainsStamps
//
//	tests: who.Unchecked
//	behaviour: an unchecked signature still reports the builder and sessions
//	ft:id=who.who.unchecked_retains_stamps
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestUncheckedRetainsStamps(t *testing.T) {
	if got := who.Unchecked("demo", "Ada", "one,two"); got != "demo signature was not checked\ndemo was built by Ada\nthe last sessions to commit: one, two" {
		t.Fatal(got)
	}
}

// TestUncheckedWithNoBuilderCannotAttributeCommitSessions
//
//	tests: who.Unchecked
//	behaviour: with no builder the sessions are not reported
//	anti-test of: TestUncheckedRetainsStamps
//	ft:id=who.who.unchecked_with_no_builder_cannot_attribute_commit_sessions
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestUncheckedWithNoBuilderCannotAttributeCommitSessions(t *testing.T) {
	got := who.Unchecked("demo", "", "unattributed-session")
	want := "demo signature was not checked\ndemo was built by go rather than by game: no builder and no sessions in it"
	if got != want {
		t.Fatalf("unchecked build: %q", got)
	}
}
