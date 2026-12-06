package pzm

import (
	"fmt"
	"strconv"

	"github.com/janearc/puzzlemouth/share"
	"github.com/janearc/puzzlemouth/verb"
)

// shareFlag declares the CPU grant option automatically added to heavy verbs.
var shareFlag = newFlag("share", verb.NoShort,
	"the part of the machine's cores the verb may take, as 0.5 or 2",
	valueKind)

// oneCore is the share a heavy verb runs at when no --share is given:
// one core, within game's cap of two. It's defined.
const oneCore = 1.0

// floatBits is the width --share is read at. It's defined by strconv.
const floatBits = 64

// share gives heavy verbs their requested CPU budget or the one-core default.
// Light verbs receive no grant. Invalid requests stop dispatch.
func (named verbRun) share() (*share.Share, error) {
	if !named.each.verb.Facts().Heavy() {
		return nil, nil
	}
	value, ok := named.values["share"]
	cores := oneCore
	if ok && value.given {
		parsed, err := strconv.ParseFloat(value.text, floatBits)
		if err != nil {
			return nil, fmt.Errorf("--share %q is no number of cores", value.text)
		}
		cores = parsed
	}
	made, err := share.New(cores)
	if err != nil {
		return nil, fmt.Errorf("--share %q: %w", value.text, err)
	}
	return made, nil
}

// Share returns the grant for this invocation. A heavy command defaults to one
// core. A light command receives a zero grant, which permits no work.
func (call Call) Share() share.Share { return call.share }
