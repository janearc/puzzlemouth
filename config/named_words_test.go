// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package config_test

import (
	"slices"
	"testing"

	"github.com/janearc/puzzlemouth/config"
)

// TestNamedWords
//
//	tests: config.NewSchema, Schema.Read
//	behaviour: the words of one line fill a slice of a named string type
//	ft:id=config.named_words.named_words
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestNamedWords(t *testing.T) {
	type word string
	type file struct {
		Names []word `config:"names,1+" help:"names"`
	}
	schema, err := config.NewSchema[file]()
	if err != nil {
		t.Fatal(err)
	}
	var dst file
	if err := schema.Read("config", []byte("names one two"), &dst); err != nil || !slices.Equal(dst.Names, []word{"one", "two"}) {
		t.Fatal(dst, err)
	}
}

type mutableSetting struct{ Values map[string]string }

func (setting *mutableSetting) SetLine(line config.Line) error {
	setting.Values["value"] = line.Words()[onlyWord]
	return nil
}

// TestLaterErrorPreservesSetterDefaults
//
//	tests: config.NewSchema, Schema.Read
//	behaviour: a later bad line leaves a map changed by an earlier setter as the caller had it
//	ft:id=config.named_words.later_error_preserves_setter_defaults
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestLaterErrorPreservesSetterDefaults(t *testing.T) {
	type file struct {
		Option mutableSetting `config:"option,1" help:"option"`
	}
	opts := map[string]string{"value": "old"}
	settings := file{mutableSetting{opts}}
	schema, err := config.NewSchema[file]()
	if err != nil {
		t.Fatal(err)
	}
	if err := schema.Read("config", []byte("option new\nunknown bad"), &settings); err == nil || opts["value"] != "old" || settings.Option.Values["value"] != "old" {
		t.Fatal(settings, err)
	}
}
