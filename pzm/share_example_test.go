package pzm_test

import (
	"fmt"
	"os"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// heavy are the facts of a verb that can hold a cpu at full load and
// writes nothing.
var heavy = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.FullCPU)

// grind is a heavy verb. It says the share pzm handed it: how many
// workers, and each one's part of a core.
func grind(call pzm.Call) error {
	share := call.Share()
	_, err := fmt.Fprintf(call.Out(), "%d worker at %v of a core\n",
		share.Workers(), share.Each())
	return err
}

// doc/share.md's sample: a heavy verb is given --share, and with none it
// runs at one core.
func Example_grind() {
	tool := pzm.New("mill", "grinds what it is given", "", "", "", "")
	page := verb.Page("# grind\n\ngrinds, at its share of the machine.")
	tool.Verb("grind", verb.NoShort, "grinds at its share", page,
		"Example_grind", heavy, grind)
	tool.Run([]string{"grind", "--share", "0.5"}, os.Stdout, os.Stderr)
	tool.Run([]string{"grind"}, os.Stdout, os.Stderr)
	// Output:
	// 1 worker at 0.5 of a core
	// 1 worker at 1 of a core
}
