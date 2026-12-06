package mockconsumer

import (
	"fmt"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// Store is the service the local lookup command uses.
type Store interface{ Lookup(string) string }

type lookup struct{ store Store }

func (command lookup) run(call pzm.Call) error {
	_, err := fmt.Fprint(call.Out(), command.store.Lookup("key"))
	return err
}

func tool(store Store) *pzm.Tool {
	declared := pzm.New("fixture", "looks up values", "", "", "", "")
	facts := verb.NewFacts(verb.WritesNothing, verb.LeavesAlone, verb.ThisMachine, verb.NoOne, verb.Light)
	declared.Declare(pzm.NewCommand("lookup", "read a value", "# lookup", "Example_lookup", facts, lookup{store}.run))
	return declared
}
