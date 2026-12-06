package pzm

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/janearc/puzzlemouth/verb"
)

// kind is how a flag takes its value. Switches take none, values take one word,
// lists take one word and split on commas.
type kind int

const (
	// switchKind is on when it is given, and takes no value: --loud.
	switchKind kind = iota
	// valueKind takes one value: --name ada, or --name=ada.
	valueKind
	// listKind takes one value split on its commas: --to ada,bo.
	listKind
)

// String is the kind's name.
func (each kind) String() string {
	return [...]string{"switch", "value", "list"}[each]
}

// Flag declares one command or tool option. Use Switch, Value, OptionalValue
// or List to construct it. Tool.Check reports errors in the declaration.
type Flag struct {
	optional, legacy bool
	declared         verb.Flag
	kind             kind
	err              error
}

// Switch is a flag that is on when given, and takes no value: --loud.
func Switch(name verb.Name, short verb.Short, help verb.Help) Flag {
	return newFlag(name, short, help, switchKind)
}

// Value is a flag that takes one value: --name ada, or --name=ada.
func Value(name verb.Name, short verb.Short, help verb.Help) Flag {
	return newFlag(name, short, help, valueKind)
}

// List is a flag that takes one value split on its commas: --to ada,bo.
func List(name verb.Name, short verb.Short, help verb.Help) Flag {
	return newFlag(name, short, help, listKind)
}

// newFlag is a flag of a kind, or why it cannot be.
func newFlag(name verb.Name, short verb.Short, help verb.Help,
	how kind) Flag {
	declared, err := verb.NewFlag(verb.Unlimited, name, short, help)
	if err != nil {
		return Flag{kind: how, err: err}
	}
	return Flag{declared: *declared, kind: how}
}

// flagValue holds the option state for one invocation.
type flagValue struct {
	flag  Flag
	given bool
	text  string
	items []string
}

// errTwice reports a repeated occurrence of the same option.
var errTwice = errors.New("it is given twice")

// Set records the parsed option once. Lists split on commas and reject empty
// items. An empty list value is allowed. For a bare switch, pflag supplies
// its long spelling. That spelling is the only accepted switch value.
func (value *flagValue) Set(text string) error {
	switch {
	case value.given:
		return errTwice
	case value.flag.kind == switchKind &&
		text != value.flag.declared.Long():
		return errors.New("a switch takes no value")
	}
	value.given = true
	value.text = text
	if value.flag.kind != listKind {
		return nil
	}
	value.items = []string{}
	if text != "" {
		value.items = strings.Split(text, ",")
	}
	if slices.Contains(value.items, "") {
		return fmt.Errorf("%q has an empty item", text)
	}
	return nil
}

// String is the value as given, or nothing.
func (value *flagValue) String() string { return value.text }

// Type is the flag's kind.
func (value *flagValue) Type() string { return value.flag.kind.String() }

// On is whether the switch name was given.
func (call Call) On(name string) bool {
	return call.flag(name, switchKind).given
}

// Value is the value given to the flag name, or "" when it was not
// given; Given tells "" given from not given.
func (call Call) Value(name string) string {
	return call.flag(name, valueKind).text
}

// List returns the comma-separated items. An omitted flag yields nil and an
// explicit empty value yields an empty list. Given distinguishes the two.
func (call Call) List(name string) []string {
	return call.flag(name, listKind).items
}

// Given is whether the flag name was given, whatever its kind.
func (call Call) Given(name string) bool {
	if value, ok := call.flags[name]; ok {
		return value.given
	}
	panic(call.undeclared(name, "flag"))
}

// flag returns the declared flag of the requested kind. A handler asking for
// an undeclared flag or the wrong kind panics with the verb and flag names.
func (call Call) flag(name string, want kind) *flagValue {
	value, ok := call.flags[name]
	if !ok || value.flag.kind != want {
		asked := want.String()
		panic(call.undeclared(name, asked))
	}
	return value
}

// undeclared is what a verb gets when it asks for an undeclared flag.
func (call Call) undeclared(name, what string) string {
	return fmt.Sprintf("pzm: %s asks for --%s, which it does not declare "+
		"as a %s", call.verb, name, what)
}
