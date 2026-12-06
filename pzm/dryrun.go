package pzm

import (
	"slices"

	"github.com/janearc/puzzlemouth/verb"
)

// dryRun is the switch added to commands that declare writes. The handler must
// honor Call.DryRun and demonstrate its behavior in an executable example.
var dryRun = newFlag("dry-run", verb.NoShort,
	"asks the verb to say what it would do, and do none of it",
	switchKind)

// allFlags are the verb's own flags and those pzm gives it: --dry-run,
// when its facts say it writes, and --share, when they say it is heavy.
func (each declaredVerb) allFlags() []Flag {
	flags := slices.Clone(each.flags)
	if each.verb.Facts().WritesAnything() {
		flags = append(flags, dryRun)
	}
	if each.verb.Facts().Heavy() {
		flags = append(flags, shareFlag)
	}
	return flags
}

// DryRun is whether the verb was asked to say what it would do and do
// none of it. It is always false for a verb that writes nothing.
func (call Call) DryRun() bool {
	value, ok := call.flags["dry-run"]
	return ok && value.given
}
