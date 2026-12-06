package yamlfile_test

import (
	"embed"
	"encoding/json"
	"path"
	"testing"
)

//go:embed testdata/*
var examplesFS embed.FS

func fixture[Fixture any](test testing.TB, name string) Fixture {
	test.Helper()
	raw, err := examplesFS.ReadFile(path.Join("testdata", name))
	if err != nil {
		test.Fatal(err)
	}
	var value Fixture
	if err := json.Unmarshal(raw, &value); err != nil {
		test.Fatal(err)
	}
	return value
}

// These names describe sequence and document positions in the consumer fixtures.
const (
	first = iota
	second
	third
	fourth
	afterFourth
)

// A singleton sequence is defined to hold one element.
const singleton = 1

// A pair is defined to hold two elements.
const pairSize = 2

// Go defines the integer zero value at declaration.
const zero = 0 // defined by the Go integer zero value

type serviceExamples struct {
	OriginalPort, UpdatedPort, DefaultTimeout, NewServicePort  int
	OriginalPeers, UpdatedPeers                                []int
	InheritedFalse, ExplicitTrue                               int
	FirstKey, SecondKey, FirstValue, SecondValue, UpdatedValue int
}

type valueExamples struct {
	OriginalCount, UpdatedCount, InlineValue, InlineCount      int
	OriginalPorts                                              []int
	NullablePorts                                              []*int
	OriginalValues                                             []int
	UpdatedValues                                              [pairSize]int
	WriteThroughView, StandaloneKey, ExplicitKey, InheritedKey int
	OriginalFlag, ExplicitFlag, InheritedFlag                  int
	UntypedFlag                                                float64
}
