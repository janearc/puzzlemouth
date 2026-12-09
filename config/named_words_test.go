package config_test

import (
	"slices"
	"testing"

	"github.com/janearc/puzzlemouth/config"
)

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
