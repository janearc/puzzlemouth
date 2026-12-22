// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"reflect"
	"strings"
	"testing"
)

const (
	// builderProjects is how many projects testdata/builder-config
	// opens. It's defined.
	builderProjects = 7
	// gameLints is how many lint lines testdata/game.game holds. It's
	// defined.
	gameLints = 10
	// gameFile and builderFile are the two copies of game's real files.
	// They are defined.
	gameFile    = "game.game"
	builderFile = "builder-config"
)

// The keys of game that the two files do not use are read as they are
// written, each with the words it takes.
//
//	tests: Schema.Read, LineSetter.SetLine
//	behaviour: the keys the real files leave unused are read with all their words and tails
//	ft:id=config.game.games_other_keys_are_read
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestGamesOtherKeysAreRead(t *testing.T) {
	file := strings.Join([]string{
		"cover 80",
		"cover allow FILE a reason in several words",
		"sweep allow FILE KIND OTHER",
		"needs CONTACT a name and email",
		"stack NAME REF theirs",
		"words PATH with spaces",
		"omit PATH",
		"run mocks . :: go generate ./...",
		"project p",
		"\tset NAME a value with spaces",
	}, "\n") + "\n"
	got, err := readInto(t, gameDeclared{}, []byte(file))
	if err != nil {
		t.Fatal(err)
	}
	want := gameDeclared{
		Cover:   [][]string{{"80"}, {"allow", "FILE", "a", "reason", "in", "several", "words"}},
		Sweep:   [][]string{{"allow", "FILE", "KIND", "OTHER"}},
		Needs:   [][]string{{"CONTACT", "a", "name", "and", "email"}},
		Stack:   []stackMember{{Name: "NAME", Ref: "REF", Theirs: true}},
		Words:   [][]string{{"PATH", "with", "spaces"}},
		Omit:    [][]string{{"PATH"}},
		Run:     []commandLine{{Name: "mocks", Dir: ".", Command: "go generate ./..."}},
		Project: []projectBlock{{Name: "p", Set: [][]string{{"NAME", "a", "value", "with", "spaces"}}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("read %+v, want %+v", got, want)
	}
}

// TestRefusedGameKeysLeaveUnrelatedDefaultsAlone
//
//	tests: Schema.Read
//	behaviour: a file with one bad line is refused by name and changes none of the caller's defaults
//	anti-test of: TestGamesOtherKeysAreRead
//	ft:id=config.game.refused_game_keys_leave_unrelated_defaults_alone
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestRefusedGameKeysLeaveUnrelatedDefaultsAlone(t *testing.T) {
	schema := buildSchema[gameDeclared](t)
	for _, line := range []string{"covers 80", "sweep allow FILE", "needs CONTACT", "stack NAME REF other", "omit", "words", "run mocks .", "project p\n set ONLY"} {
		original := gameDeclared{Name: "old", Omit: [][]string{{"keep"}}}
		got := gameDeclared{Name: "old", Omit: [][]string{{"keep"}}}
		err := schema.Read("game.config", []byte("name changed\n"+line+"\n"), &got)
		if err == nil || !strings.Contains(err.Error(), "game.config:") || !reflect.DeepEqual(got, original) {
			t.Errorf("%q produced %+v and %v", line, got, err)
		}
	}
}
