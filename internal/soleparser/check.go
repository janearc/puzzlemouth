// Package soleparser checks the process flag registry at the dispatch edge.
package soleparser

import (
	"flag"
	"fmt"
)

// Check applies in a tool process. A Go test process owns its flag registry,
// including flags registered by external test frameworks such as rapid.
func Check(testingProcess bool) error {
	if testingProcess {
		return nil
	}
	set := flag.CommandLine
	if set.Parsed() {
		return fmt.Errorf("flag.CommandLine was parsed before pzm dispatch")
	}
	var first firstFlag
	set.VisitAll(first.remember)
	if first.entry != nil {
		return fmt.Errorf("flag.CommandLine defines %q; declare flags through pzm", first.entry.Name)
	}
	return nil
}

// firstFlag retains the first registry entry even if its name is empty.
type firstFlag struct{ entry *flag.Flag }

// remember records the first flag in flag.FlagSet's lexical order.
func (first *firstFlag) remember(setting *flag.Flag) {
	if first.entry == nil {
		first.entry = setting
	}
}
