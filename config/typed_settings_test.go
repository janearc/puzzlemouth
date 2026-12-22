// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"slices"
	"testing"
)

type documented struct {
	Name    string `config:"name,1" help:"the project's name"`
	Hidden  string
	Stack   []quiet           `config:"stack,2-3" help:"a member: name, ref, theirs"`
	Run     []quiet           `config:"run,2,tail" help:"a command and its tail"`
	Lint    [][]string        `config:"lint,1+" help:"a lint rule and its words"`
	Project []documentedBlock `config:"project,1" help:"a project's block"`
}

type documentedBlock struct {
	Name string     `opening:"the project's name"`
	Road string     `config:"road,1" help:"where it is kept"`
	Set  [][]string `config:"set,2+" help:"a name and its value"`
}

// TestSettingsAreInFieldOrderWithTheirWordsAndHelp
//
//	tests: Schema.Settings, Setting.Key, Setting.Words, Setting.Help
//	behaviour: settings follow field order and carry each key's word range and help
//	ft:id=config.typed_settings.settings_are_in_field_order_with_their_words_and_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=census
//	added: 2026-10-30
func TestSettingsAreInFieldOrderWithTheirWordsAndHelp(t *testing.T) {
	schema := buildSchema[documented](t)
	settings := schema.Settings()
	var keys []string
	words := map[string]string{}
	help := map[string]string{}
	for _, each := range settings {
		keys = append(keys, each.Key())
		words[each.Key()] = each.Words()
		help[each.Key()] = each.Help()
	}
	wantKeys := []string{"name", "stack", "run", "lint", "project"}
	if !slices.Equal(keys, wantKeys) {
		t.Fatalf("the keys were %v", keys)
	}
	wantWords := map[string]string{"name": "1", "stack": "2-3", "run": "2",
		"lint": "1+", "project": "1"}
	for key, want := range wantWords {
		if words[key] != want {
			t.Errorf("%s takes %q, not %q", key, words[key], want)
		}
	}
	if help["stack"] != "a member: name, ref, theirs" {
		t.Errorf("stack's help was %q", help["stack"])
	}
}

// TestSettingsSayWhichKeysTakeATailAndWhichOpenABlock
//
//	tests: Schema.Settings, Setting.Tail, Setting.Block
//	behaviour: settings mark the tailed key and the block key
//	ft:id=config.typed_settings.settings_say_which_keys_take_a_tail_and_which_open_a_block
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestSettingsSayWhichKeysTakeATailAndWhichOpenABlock(t *testing.T) {
	schema := buildSchema[documented](t)
	tails := map[string]bool{}
	blocks := map[string]bool{}
	for _, each := range schema.Settings() {
		tails[each.Key()] = each.Tail()
		blocks[each.Key()] = each.Block()
	}
	if !tails["run"] || tails["name"] || tails["project"] {
		t.Errorf("tails were %v", tails)
	}
	if !blocks["project"] || blocks["lint"] || blocks["run"] {
		t.Errorf("blocks were %v", blocks)
	}
}

// TestABlocksSettingsHoldItsInnerSettingsInFieldOrder
//
//	tests: Schema.Settings, Setting.In
//	behaviour: only a block setting has inner settings, listed in field order with their help
//	ft:id=config.typed_settings.a_blocks_settings_hold_its_inner_settings_in_field_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestABlocksSettingsHoldItsInnerSettingsInFieldOrder(t *testing.T) {
	schema := buildSchema[documented](t)
	for _, each := range schema.Settings() {
		if each.Key() != "project" {
			if each.In() != nil {
				t.Errorf("%s holds %v and is no block", each.Key(), each.In())
			}
			continue
		}
		var inner []string
		help := map[string]string{}
		for _, in := range each.In() {
			inner = append(inner, in.Key())
			help[in.Key()] = in.Help()
		}
		if !slices.Equal(inner, []string{"road", "set"}) {
			t.Errorf("project holds %v", inner)
		}
		if help["road"] != "where it is kept" {
			t.Errorf("road's help was %q", help["road"])
		}
	}
}

// TestAnUntaggedFieldIsNotASetting
//
//	tests: Schema.Settings, Setting.Key
//	behaviour: a field with no config tag is not listed
//	ft:id=config.typed_settings.an_untagged_field_is_not_a_setting
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAnUntaggedFieldIsNotASetting(t *testing.T) {
	schema := buildSchema[documented](t)
	for _, each := range schema.Settings() {
		if each.Key() == "Hidden" || each.Key() == "hidden" || each.Key() == "" {
			t.Errorf("the untagged field appeared as %+v", each)
		}
	}
}
