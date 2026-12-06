package pzm

import (
	"fmt"
	"time"

	"github.com/janearc/puzzlemouth/internal/age"
	"github.com/janearc/puzzlemouth/internal/who"
	"github.com/janearc/puzzlemouth/verb"
)

// Build is the short commit game build stamps into main.build.
type Build string

// Built is that commit's time, which game build stamps into main.built.
type Built string

// Who is the session and machine that ran the build, from main.who.
type Who string

// Sessions lists contributing commit sessions, comma-separated in main.sids.
type Sessions string

// BuildInfo holds the revision, time, builder and contributing sessions.
// Its zero value describes a tool built without stamps.
type BuildInfo struct {
	build Build
	built Built
	who   Who
	sids  Sessions
}

// NewBuildInfo groups the four stamps supplied by Game at build time.
func NewBuildInfo(build Build, built Built, who Who, sessions Sessions) BuildInfo {
	return BuildInfo{build: build, built: built, who: who, sids: sessions}
}

// builtinVerbs are the verbs every tool has from pzm: --age and --who.
func (tool *Tool) builtinVerbs() []declaredVerb {
	return []declaredVerb{
		tool.builtinVerb("age", "which commit this is, and how long "+
			"ago it was made", tool.age),
		tool.builtinVerb("who",
			"who built this, and the sessions behind it", tool.who),
	}
}

// builtinVerb is one of pzm's own verbs, shown in pzm's own example.
func (tool *Tool) builtinVerb(name verb.Name, help verb.Help,
	do Do) declaredVerb {
	declared, _ := verb.New(name, verb.NoShort, help,
		"# "+verb.Page(name), "ExampleNew",
		verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
			verb.ThisMachine, verb.NoOne, verb.Light))
	return declaredVerb{verb: *declared, do: do}
}

// age is --age: the tool's commit and how long ago it was made.
func (tool *Tool) age(call Call) error {
	stamps := tool.stamps
	said := age.Of(string(tool.name), string(stamps.build),
		string(stamps.built), time.Now())
	_, err := fmt.Fprintln(call.Out(), said)
	return err
}

// who reports the builder, contributing sessions and available signature information.
func (tool *Tool) who(call Call) error {
	vouch, err := tool.signedBy()
	if err != nil {
		return err
	}
	name, builder, sessions := string(tool.name), string(tool.stamps.who), string(tool.stamps.sids)
	var said string
	if tool.executable == "" || vouch.unvouched != nil {
		said = who.Unchecked(name, builder, sessions)
	} else {
		said = who.Of(name, builder, sessions, vouch.signer)
	}
	if vouch.unvouched != nil {
		said += "\nno signer is set: no key is vouched for; " +
			vouch.unvouched.Error()
	}
	_, err = fmt.Fprintln(call.Out(), said)
	return err
}

// vouch is who signed the running binary, as far as the config vouches.
type vouch struct {
	signer    string // the name of the signer, or nobody
	unvouched error  // why no key is vouched for; nil when one may be
}

// signedBy verifies the executable's signature against configured keys.
// A missing signature yields an empty signer. With no configured keys it
// records the reason verification is unavailable. Invalid or untrusted
// signatures return an error.
func (tool *Tool) signedBy() (*vouch, error) {
	set, err := tool.settings()
	if err != nil {
		return nil, err
	}
	if set.homeless != nil {
		return &vouch{unvouched: fmt.Errorf("there is no config to "+
			"add a signer line to: %w", set.homeless)}, nil
	}
	if !set.signers.Any() {
		return &vouch{unvouched: fmt.Errorf("add a signer line to %s",
			set.path)}, nil
	}
	signer, err := who.SignedBy(tool.executable, set.signers)
	if err != nil {
		return nil, err
	}
	return &vouch{signer: signer}, nil
}
