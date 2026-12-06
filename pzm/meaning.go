package pzm

import (
	"fmt"
)

// whose says whose a flag is, to read it before the verb.
type whose int

const (
	// nobodys is a flag nothing declares.
	nobodys whose = iota
	// toolsOwn is a flag of the tool's, which every verb answers to.
	toolsOwn
	// asksVerb is the flag that asks for a verb: --look, or -l.
	asksVerb
	// verbsOwn is a flag that one verb or more declare.
	verbsOwn
	// parsers is help, which the parser answers.
	parsers
)

// meaning records how a flag before the command consumes an argument and
// which commands declare it. A command selector names the verb it selects.
type meaning struct {
	whose    whose
	long     string
	takes    bool
	optional bool
	verb     string
	owners   []string
	err      error
}

// meaning looks up a flag spelling in the compiled command index.
func (tool *Tool) meaning(name string) meaning {
	return tool.plan.meanings[name]
}

// differs reports when a shared spelling maps to different long options or
// disagrees about taking a value.
func (found meaning) differs(other Flag, takes bool) bool {
	return found.takes != takes || found.long != other.declared.Long()
}

// disagreement is the refusal of a flag the verbs declare differently.
func disagreement(name string) error {
	return fmt.Errorf("%s is not the same flag to every verb: put it "+
		"after the verb", name)
}

// isVerb checks a command name in the validated dispatch index.
func (tool *Tool) isVerb(name string) bool { _, ok := tool.plan.verbs[name]; return ok }
