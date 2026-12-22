// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package soleparser_test

import (
	"flag"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/internal/soleparser"
)

func restoreRegistry(previous *flag.FlagSet) { flag.CommandLine = previous }

// TestRegistryOwnership
//
//	tests: soleparser.Check
//	behaviour: an empty global flag set passes and one with a flag or already parsed is refused
//	ft:id=soleparser.registry.registry_ownership
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestRegistryOwnership(t *testing.T) {
	previous := flag.CommandLine
	defer restoreRegistry(previous)
	set := flag.NewFlagSet("consumer", flag.ContinueOnError)
	flag.CommandLine = set
	if err := soleparser.Check(false); err != nil {
		t.Fatal(err)
	}
	set.Bool("extra", false, "")
	if err := soleparser.Check(false); err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatal(err)
	}
	if err := set.Parse(nil); err != nil {
		t.Fatal(err)
	}
	if err := soleparser.Check(false); err == nil || !strings.Contains(err.Error(), "parsed") {
		t.Fatal(err)
	}
}

// TestRefusalDoesNotParseOrRewriteForeignFlags
//
//	tests: soleparser.Check
//	behaviour: the refusal names the first flag and leaves the foreign flag set unchanged
//	ft:id=soleparser.registry.refusal_does_not_parse_or_rewrite_foreign_flags
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestRefusalDoesNotParseOrRewriteForeignFlags(t *testing.T) {
	previous := flag.CommandLine
	defer restoreRegistry(previous)
	set := flag.NewFlagSet("foreign", flag.ContinueOnError)
	flag.CommandLine = set
	later := set.String("zeta", "last", "")
	first := set.String("alpha", "first", "")
	err := soleparser.Check(false)
	if err == nil || !strings.Contains(err.Error(), `defines "alpha"`) {
		t.Fatalf("expected the first flag by name, got %v", err)
	}
	if set.Parsed() || *later != "last" || *first != "first" || flag.CommandLine != set {
		t.Fatal("refusal changed the foreign registry")
	}
}
