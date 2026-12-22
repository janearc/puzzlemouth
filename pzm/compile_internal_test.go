// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm

import (
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/internal/policy"
	"github.com/janearc/puzzlemouth/verb"
	"go.uber.org/mock/gomock"
)

// TestFailedDeclarationsNeverPublishDispatchIndexes
//
//	tests: Tool.Check
//	behaviour: a tool that fails validation is left with no dispatch plan
//	ft:id=pzm.compile_internal.failed_declarations_never_publish_dispatch_indexes
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestFailedDeclarationsNeverPublishDispatchIndexes(t *testing.T) {
	tool := NewTool("invalid name", "tool", BuildInfo{})
	if err := tool.Check(); err == nil {
		t.Fatal("invalid tool passed validation")
	}
	if tool.plan.verbs != nil || tool.plan.meanings != nil || tool.plan.toolHelp != nil {
		t.Fatal("invalid declaration published a dispatch plan")
	}
}

// TestOptionIndexOnlyContainsDeclaredSpellings
//
//	tests: Tool.Check, Tool.optionTable, canonicalOptions
//	behaviour: the option index has no empty spelling and ordinary options allocate nothing
//	ft:id=pzm.compile_internal.option_index_only_contains_declared_spellings
//	ft:role=hot-path
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestOptionIndexOnlyContainsDeclaredSpellings(t *testing.T) {
	tool := NewTool("sample", "sample", BuildInfo{})
	flag := Switch("verbose", verb.NoShort, "say more")
	cmd := NewCommand("list", "list", "# list", "Example_list", reads, ranNothing)
	tool.Declare(cmd.WithFlags(flag))
	if err := tool.Check(); err != nil {
		t.Fatal(err)
	}
	if _, ok := tool.plan.meanings[""]; ok {
		t.Fatal("published an empty option spelling")
	}
	words := []string{"--verbose", "file"}
	lookup := tool.optionTable("list")
	probe := ordinaryOptions{t, words, lookup}
	if allocations := testing.AllocsPerRun(policy.Int("pzm-canonicalization-samples"), probe.check); allocations != none {
		t.Fatalf("ordinary options allocated %.0f times before pflag", allocations)
	}
}

type ordinaryOptions struct {
	t      *testing.T
	words  []string
	lookup map[string]Flag
}

func (probe ordinaryOptions) check() {
	got := canonicalOptions(probe.words, probe.lookup, false)
	if !slices.Equal(got, probe.words) {
		probe.t.Fatal(got)
	}
}

// Manual rendering and per-command settings reads use different parts of the
// configuration contract. The settings refusal must precede the handler.
//
//	tests: Tool.Markdown, Tool.Invoke, Invocation.WithConfig
//	behaviour: the manual only lists settings, while dispatch loads them and refuses before the handler
//	ft:id=pzm.compile_internal.manual_and_dispatch_ask_configuration_for_different_things
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestManualAndDispatchAskConfigurationForDifferentThings(t *testing.T) {
	tool := NewTool("sample", "sample", BuildInfo{})
	ran := false
	tool.Declare(NewCommand("read", "read", "# read", "Example_read", reads, saysRan{&ran}.do))
	ctrl := gomock.NewController(t)
	cfg := NewMockdeclaredConfig(ctrl)
	tool.configuration = cfg
	cfg.EXPECT().Settings().Return(nil)
	if page, err := tool.Markdown(nil); err != nil || !strings.Contains(page, "## Configuration") {
		t.Fatal(page, err)
	}
	files := fstest.MapFS{}
	cfg.EXPECT().load(files).Return(nil, errors.New("settings unavailable"))
	var errs strings.Builder
	if code := tool.Invoke([]string{"read"}, NewInvocation(nil, nil, &errs).WithConfig(files)); code != exitRefused || ran || !strings.Contains(errs.String(), "settings unavailable") {
		t.Fatal(code, ran, errs.String())
	}
}

// Additional declarations must not allocate fresh indexes until a plan has
// actually been used. Once it is published, new options must be visible.
//
//	tests: Tool.Declare, Tool.Bare, Tool.Alias, Tool.Check
//	behaviour: declaring keeps an unused plan, and a later alias reaches dispatch after Check
//	ft:id=pzm.compile_internal.declarations_invalidate_only_a_published_plan
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestDeclarationsInvalidateOnlyAPublishedPlan(t *testing.T) {
	tool := NewTool("sample", "sample", BuildInfo{})
	building := tool.plan
	tool.Declare(NewCommand("read", "read", "# read", "Example_read", reads, ranNothing))
	tool.Bare("read")
	if tool.plan != building {
		t.Fatal("discarded an unused plan while declaring the tool")
	}
	if err := tool.Check(); err != nil {
		t.Fatal(err)
	}
	tool.Alias("show", "read")
	var errs strings.Builder
	if code := tool.RunWith([]string{"show"}, nil, io.Discard, &errs); code != exitOK {
		t.Fatalf("dispatch missed new alias: %d %s", code, errs.String())
	}
}

// A consumer may accumulate all declaration errors before calling Check.
// Repeated rejected batches must not grow the persistent selector index.
//
//	tests: Tool.Flags, Tool.Check
//	behaviour: a rejected flag batch adds nothing to the tool's selector index
//	ft:id=pzm.compile_internal.rejected_options_do_not_grow_the_tool_selector_index
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestRejectedOptionsDoNotGrowTheToolSelectorIndex(t *testing.T) {
	tool := NewTool("sample", "sample", BuildInfo{})
	accepted := Switch("quiet", 'q', "say less")
	tool.Flags(accepted)
	count := len(tool.flagSelectors)
	for _, name := range []verb.Name{"fresh", "extra", "another"} {
		tool.Flags(Switch(name, verb.NoShort, "extra"), accepted)
	}
	if len(tool.flagSelectors) != count || !tool.flagSelectors["quiet"] || !tool.flagSelectors["-q"] {
		t.Fatal(tool.flagSelectors)
	}
	if err := tool.Check(); err == nil {
		t.Fatal("conflicting batches passed validation")
	}
}
