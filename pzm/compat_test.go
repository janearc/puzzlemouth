// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// TestLegacyAliasLeavesCommandSelectorIndependent
//
//	tests: Flag.LegacyLongAs, Tool.RunWith
//	behaviour: a legacy one-dash flag alias does not capture the verb spelled by the same word
//	ft:id=pzm.compat.legacy_alias_leaves_command_selector_independent
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-07
func TestLegacyAliasLeavesCommandSelectorIndependent(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("prove", "verify a file", "# prove", "Example_prove",
		readsOnly, doNothing).WithArguments())
	tool.Declare(pzm.NewCommand("render", "render a set", "# render", "Example_render",
		readsOnly, writeProofPath).WithArguments(pzm.Word("FILE")).
		WithFlags(pzm.Value("prove-raw", verb.NoShort, "proof payload path").
			LegacyLongAs("prove")))
	for _, args := range [][]string{
		{"render", "set", "-prove", "raw"},
		{"render", "set", "-prove=raw"},
		{"render", "--prove-raw", "raw", "set"},
		{"-prove", "raw", "render", "set"},
	} {
		if code, out, errs := run(tool, args...); code != exitOK || out != "raw" || errs != "" {
			t.Errorf("%v: %d, out %q, err %q", args, code, out, errs)
		}
	}
	for _, args := range [][]string{{"prove"}, {"--prove"}} {
		if code, out, errs := run(tool, args...); code != exitOK || out != "" || errs != "" {
			t.Errorf("%v: %d, out %q, err %q", args, code, out, errs)
		}
	}
	if code, out, _ := run(tool, "render", "-prove", "--", "set"); code != exitOK || out != "--" {
		t.Errorf("literal delimiter as value: %d, %q", code, out)
	}
	if code, out, _ := run(tool, "render", "--", "-prove"); code != exitOK || out != "" {
		t.Errorf("literal alias as argument: %d, %q", code, out)
	}
	if code, out, _ := run(tool, "render", "--help"); code != exitOK ||
		!strings.Contains(out, "--prove-raw, -prove VALUE") {
		t.Errorf("alias help: %d, %q", code, out)
	}
}

// TestLegacyAliasCollisionRefused
//
//	tests: Flag.LegacyLongAs, Tool.Flags, Tool.Check
//	behaviour: Check refuses two flags that claim one legacy alias
//	anti-test of: TestLegacyAliasLeavesCommandSelectorIndependent
//	ft:id=pzm.compat.legacy_alias_collision_refused
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-07
func TestLegacyAliasCollisionRefused(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Flags(pzm.Value("previous-proof", verb.NoShort, "previous payload").LegacyLongAs("prove"))
	tool.Declare(forbiddenCommand("render").WithFlags(
		pzm.Value("prove-raw", verb.NoShort, "proof payload path").LegacyLongAs("prove")))
	if err := tool.Check(); err == nil || !strings.Contains(err.Error(), "-prove is declared twice") {
		t.Fatalf("duplicate alias: %v", err)
	}
}

func writeProofPath(call pzm.Call) error {
	_, err := fmt.Fprint(call.Out(), call.Value("prove-raw"))
	return err
}

// TestGameCompatibility
//
//	tests: pzm.New, Tool.Alias, Flag.LegacyLong, Tool.RunWith
//	behaviour: legacy one-dash flags, optional values, aliases and old help spellings still parse
//	ft:id=pzm.compat.game_compatibility
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestGameCompatibility(t *testing.T) {
	tool := pzm.New("game", "checks arguments", "", "", "", "")
	tool.Verb("history", verb.NoShort, "history", "# history", "Example_history", readsOnly, showHistory)
	tool.Alias("who", "history")
	tool.Verb("mutants", verb.NoShort, "test arguments", "# mutants", "Example_mutants", readsOnly, writeMutantsArguments, pzm.OptionalValue("again", verb.NoShort, "previous report").LegacyLong(), pzm.Value("report", verb.NoShort, "report"), pzm.Value("from", verb.NoShort, "source").LegacyLong())
	for input, want := range map[string]string{
		"who": "history", "mutants": `false "" "" "" []`,
		"mutants --again": `true "" "" "" []`, "--mutants -again r.txt": `true "r.txt" "" "" []`,
		"mutants --again=-path":          `true "-path" "" "" []`,
		"mutants -again -from=road":      `true "" "" "road" []`,
		"mutants --again --report file":  `true "" "file" "" []`,
		"-from=road mutants":             `false "" "" "road" []`,
		"mutants -- -from=road --again":  `false "" "" "" ["-from=road" "--again"]`,
		"mutants --report --help":        `false "" "--help" "" []`,
		"--report --help mutants":        `false "" "--help" "" []`,
		"mutants -- --help":              `false "" "" "" ["--help"]`,
		"mutants --report --again":       `false "" "--again" "" []`,
		"mutants --report -from=road":    `false "" "-from=road" "" []`,
		"mutants --report -- -from=road": `false "" "--" "road" []`,
		"--report --again mutants":       `false "" "--again" "" []`,
	} {
		var out, errs strings.Builder
		code := tool.RunWith(strings.Fields(input), nil, &out, &errs)
		if code != exitOK || out.String() != want {
			t.Errorf("%s: %d %q %s", input, code, out.String(), errs.String())
		}
	}
	var provenance strings.Builder
	if code := tool.RunWith([]string{"--who"}, nil, &provenance, nil); code != exitOK || !strings.Contains(provenance.String(), "game was built by go") {
		t.Fatal(code, provenance.String())
	}
	var pages [helpSpellings]strings.Builder
	for i, spelling := range []string{"--agent-help", "--help-claude"} {
		if tool.RunWith([]string{spelling}, nil, &pages[i], &pages[i]) != exitOK {
			t.Fatal(spelling)
		}
	}
	if pages[firstWord].String() != pages[one].String() {
		t.Fatal("help aliases disagree")
	}
}

// TestCompatibilityRefusalsAndFlagOwnership
//
//	tests: Flag.LegacyLong, Tool.Check, Tool.RunWith
//	behaviour: ambiguous legacy names are refused, and each legacy flag belongs only to its own verb
//	ft:id=pzm.compat.compatibility_refusals_and_flag_ownership
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestCompatibilityRefusalsAndFlagOwnership(t *testing.T) {
	for _, tc := range []struct {
		name  string
		flags []pzm.Flag
		want  string
	}{
		{"cluster", []pzm.Flag{pzm.Switch("wide", 'w', "wide"), pzm.Value("mode", 'm', "mode"), pzm.Value("wmood", verb.NoShort, "old").LegacyLong()}, "overlaps shorthand -w"},
		{"single", []pzm.Flag{pzm.Switch("a", verb.NoShort, "old").LegacyLong()}, "legacy -a"},
		{"two", []pzm.Flag{pzm.OptionalValue("ax", verb.NoShort, "old").LegacyLong()}, ""},
		{"no collision", []pzm.Flag{pzm.Switch("wide", 'w', "wide"), pzm.Value("word", verb.NoShort, "old").LegacyLong()}, ""},
	} {
		tool := pzm.New("test", "test", "", "", "", "")
		tool.Verb("read", verb.NoShort, "read", "# read", "Example_read", readsOnly, doNothing, tc.flags...)
		err := tool.Check()
		if tc.want == "" && err != nil || tc.want != "" && (err == nil || !strings.Contains(err.Error(), tc.want)) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}
	tool := pzm.New("sample", "sample", "", "", "", "")
	do := writeOwnedOptions
	tool.Verb("one", verb.NoShort, "first", "# one", "Example_one", readsOnly, do, pzm.OptionalValue("path", 'x', "path").LegacyLong(), pzm.Switch("quick", 'q', "quick"))
	tool.Verb("two", verb.NoShort, "second", "# two", "Example_two", readsOnly, do, pzm.Value("path", 'y', "path"))
	for _, tc := range []struct {
		in   string
		code int
		out  string
	}{
		{"-path one", exitOK, `true "" []`}, {"-path=two one", exitOK, `true "two" []`}, {"-path=x two", exitRefused, ""},
		{"--path=x two", exitRefused, ""}, {"one -qx", exitOK, `true "" []`}, {"one -qx rest", exitOK, `true "rest" []`},
		{"one -qx -q", exitRefused, ""}, {"one -qx=file", exitOK, `true "file" []`}, {"two -path=x", exitRefused, ""},
	} {
		var stdout, stderr strings.Builder
		code := tool.RunWith(strings.Fields(tc.in), nil, &stdout, &stderr)
		if code != tc.code || stdout.String() != tc.out {
			t.Errorf("%s => %d %q %q", tc.in, code, stdout.String(), stderr.String())
		}
	}
}

// TestBareAliasesAndTheirHelp
//
//	tests: Command.WithAliases, Tool.Alias, Tool.RunWith, Tool.Check
//	behaviour: a verb alias runs its target and shows in help, and an invalid alias fails Check
//	ft:id=pzm.compat.bare_aliases_and_their_help
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestBareAliasesAndTheirHelp(t *testing.T) {
	tool := pzm.NewTool("game", "game", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("history", "show history", "# history", "Example_history", readsOnly, writeAliasOptions).WithFlags(pzm.OptionalValue("again", verb.NoShort, "repeat").LegacyLong()).WithAliases("who", "past"))
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"--again", "who"}, `again true ""`}, {[]string{"--again=past", "past"}, `again true "past"`},
		{[]string{"--again", "value", "past"}, `again true "value"`}, {[]string{"who", "--again", "past"}, `again true "past"`},
		{[]string{"--help"}, "past    alias for history"}, {[]string{"--agent-help"}, "alias who: history"},
		{[]string{"history", "--help"}, "--again, -again [VALUE]"},
	} {
		var out, errs strings.Builder
		if code := tool.RunWith(tc.args, nil, &out, &errs); code != exitOK || !strings.Contains(out.String(), tc.want) {
			t.Errorf("%q: %d %q %q", tc.args, code, out.String(), errs.String())
		}
	}
	for _, tc := range []struct{ name, target verb.Name }{{"", "history"}, {"again!", "history"}, {"past", "history"}, {"history", "history"}, {"help", "history"}, {"agent-help", "history"}, {"help-claude", "history"}, {"seal", "history"}, {"old", "missing"}} {
		sample := pzm.NewTool("game", "game", pzm.BuildInfo{})
		sample.Verb("history", verb.NoShort, "show history", "# history", "Example_history", readsOnly, doNothing)
		sample.Alias("past", "history")
		sample.Alias(tc.name, tc.target)
		if err := sample.Check(); err == nil {
			t.Errorf("accepted %q => %q", tc.name, tc.target)
		}
	}
}

// TestTextAndClustersWithCompatibilityOptions
//
//	tests: pzm.Text, pzm.OptionalValue, Tool.RunWith, Tool.Check
//	behaviour: clusters expand and text stays literal while legacy and optional-value flags are declared
//	ft:id=pzm.compat.text_and_clusters_with_compatibility_options
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestTextAndClustersWithCompatibilityOptions(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	for _, text := range []bool{true, false} {
		name := verb.Name("normal")
		argument := pzm.Rest("WORDS")
		if text {
			name = "text"
			argument = pzm.Text("WORDS")
		}
		cmd := pzm.NewCommand(name, "read", "# read", "Example_read", readsOnly, writeClusterAndWords)
		cmd = cmd.WithFlags(pzm.OptionalValue("again", 'a', "repeat"), pzm.Switch("quiet", 'q', "quiet"), pzm.Switch("deep", 'd', "deep"), pzm.Value("from", verb.NoShort, "source").LegacyLong()).WithArguments(argument.Optional())
		tool.Declare(cmd)
	}
	for _, tc := range []struct{ in, want string }{
		{"text words -from=unchanged --again", `false false "" "" ["words" "-from=unchanged" "--again"]`},
		{"text - --again", `false false "" "" ["-" "--again"]`},
		{"normal words -from=changed --again", `false true "" "changed" ["words"]`},
		{"normal -qd xx", `true false "" "" ["xx"]`},
		{"normal -qav -from=src", `true true "v" "src" []`},
		{"normal -aq --deep", `false true "q" "" []`},
		{"-qa normal", `true true "" "" []`},
		{"-qaX normal", `true true "X" "" []`},
		{"normal -a --deep", `false true "" "" []`},
	} {
		var out, errs strings.Builder
		if got := tool.RunWith(strings.Fields(tc.in), nil, &out, &errs); got != exitOK || out.String() != tc.want {
			t.Errorf("%s -> %d %q %s", tc.in, got, out.String(), errs.String())
		}
	}
	// Taking a single shorthand for the selector also reserves it in a cluster.
	x := pzm.NewTool("example", "tool", pzm.BuildInfo{})
	x.Verb("read", 'z', "read", "# read", "Example_read", readsOnly, doNothing, pzm.Switch("quiet", 'q', "quiet"), pzm.Switch("zq", verb.NoShort, "legacy").LegacyLong())
	if err := x.Check(); err == nil || !strings.Contains(err.Error(), "overlaps shorthand") {
		t.Fatal(err)
	}
}

// TestGlobalCompatibilityTableFollowsRedeclaration
//
//	tests: Tool.Flags, Flag.LegacyLong, Tool.RunWith
//	behaviour: legacy flags declared after the tool has already run are honoured on the next call
//	ft:id=pzm.compat.global_compatibility_table_follows_redeclaration
//	ft:role=regression
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestGlobalCompatibilityTableFollowsRedeclaration(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Verb("read", verb.NoShort, "read", "# read", "Example_read", readsOnly, writeRequestedReport)
	tool.Flags(pzm.OptionalValue("again", verb.NoShort, "repeat").LegacyLong())
	for _, args := range [][]string{{"-again=one", "read"}, {"read", "-again", "one"}} {
		var out, errs strings.Builder
		if got := tool.RunWith(args, nil, &out, &errs); got != exitOK || out.String() != "one" {
			t.Fatal(args, got, out.String(), errs.String())
		}
	}
	tool.Flags(pzm.Value("format", verb.NoShort, "format").LegacyLong())
	for _, args := range [][]string{{"-format=json", "read", "-again=two"}, {"read", "-format=json", "-again=two"}} {
		var out, errs strings.Builder
		if got := tool.RunWith(args, nil, &out, &errs); got != exitOK || out.String() != "two" {
			t.Fatal(args, got, out.String(), errs.String())
		}
	}
	var errs strings.Builder
	if got := tool.RunWith([]string{"read", "--format"}, nil, nil, &errs); got != exitRefused || !strings.Contains(errs.String(), "argument") {
		t.Fatal(got, errs.String())
	}
}

// Compare shorthand clusters against their explicitly expanded declaration.
// Switches can precede an attached value. Once a value begins, every
// following letter belongs to it, including a letter that is also a short.
//
//	tests: pzm.OptionalValue, Flag.LegacyLong, Tool.RunWith
//	behaviour: a short flag cluster gives a verb exactly what its spelled-out long form gives
//	ft:id=pzm.compat.compatibility_clusters_match_expanded_invocations
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestCompatibilityClustersMatchExpandedInvocations(t *testing.T) {
	tool := pzm.NewTool("cluster", "cluster", pzm.BuildInfo{})
	cmd := pzm.NewCommand("read", "read", "# read", "Example_read", readsOnly, writeClusterOptions)
	cmd = cmd.WithFlags(pzm.Switch("quiet", 'q', "quiet"), pzm.Switch("silent", 's', "silent"), pzm.Value("report", 'r', "report"), pzm.OptionalValue("again", 'a', "again"), pzm.Value("from", verb.NoShort, "source").LegacyLong())
	tool.Declare(cmd)
	fixture := clusterCheck{tool, t}
	for prefix, switches := range map[string][]string{"": nil, "q": {"--quiet"}, "s": {"--silent"}, "qs": {"--quiet", "--silent"}} {
		for short, name := range map[string]string{"r": "--report", "a": "--again"} {
			for _, value := range []string{"q", "r", "a", "qr", "sa", "word", "-file"} {
				compact := []string{"-" + prefix + short + value, "-from=road", "--", "--again"}
				expanded := append(append([]string{}, switches...), name+"="+value, "--from=road", "--", "--again")
				if got, want := fixture.run(compact), fixture.run(expanded); got != want {
					t.Errorf("%q gives %q, %q gives %q", compact, got, expanded, want)
				}
			}
		}
	}
	// Bare optional before the selector must leave a following option in play.
	before := []string{"--again", "-from=road", "read"}
	var stdout, stderr strings.Builder
	if got := tool.RunWith(before, nil, &stdout, &stderr); got != exitOK || stdout.String() != fixture.run([]string{"--again=", "--from=road"}) {
		t.Fatal(before, got, stdout.String(), stderr.String())
	}
}

// TestBothAgentHelpSpellingsSharePflagBooleanValues
//
//	tests: Tool.RunWith
//	behaviour: --agent-help and --help-claude read a boolean value the same way
//	ft:id=pzm.compat.both_agent_help_spellings_share_pflag_boolean_values
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestBothAgentHelpSpellingsSharePflagBooleanValues(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	for _, value := range []string{"false", "t"} {
		var current, compat, errs strings.Builder
		for flag, out := range map[string]*strings.Builder{"--agent-help": &current, "--help-claude": &compat} {
			if rc := tool.RunWith([]string{flag + "=" + value}, nil, out, &errs); rc != exitOK {
				t.Fatalf("%s=%s: %d %s", flag, value, rc, errs.String())
			}
		}
		if current.String() != compat.String() || strings.HasPrefix(compat.String(), "tool sample:") != (value == "t") {
			t.Fatal(value, compat.String(), current.String())
		}
	}
}

// TestBuiltinsWithCompatibilityFlags
//
//	tests: Tool.Flags, Flag.LegacyLong, Tool.RunWith
//	behaviour: the age built-in still runs when a legacy tool flag is given beside it
//	ft:id=pzm.compat.builtins_with_compatibility_flags
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestBuiltinsWithCompatibilityFlags(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Flags(pzm.OptionalValue("again", verb.NoShort, "repeat").LegacyLong())
	for _, args := range [][]string{{"age", "-again"}, {"--again", "age"}, {"--age", "--again="}} {
		var out, errs strings.Builder
		if code := tool.RunWith(args, nil, &out, &errs); code != exitOK || !strings.Contains(out.String(), "sample") {
			t.Fatalf("%q: %d %q %q", args, code, out.String(), errs.String())
		}
	}
}

// TestHelpTopicResolution
//
//	tests: Tool.RunWith, Command.WithAliases
//	behaviour: help by topic matches --help for verbs and aliases, and an unknown topic is refused
//	ft:id=pzm.compat.help_topic_resolution
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestHelpTopicResolution(t *testing.T) {
	tool := pzm.NewTool("game", "game", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("history", "show history", "# history", "Example_history", readsOnly, unexpectedDispatch).WithAliases("who", "past"))
	for _, topic := range []string{"past", "who", "history", "--who", "age"} {
		var first string
		for i, args := range [][]string{{topic, "--help"}, {"help", topic}} {
			var out, errs strings.Builder
			want := "show history"
			switch topic {
			case "--who":
				want = "who built this"
			case "age":
				want = "which commit"
			}
			if code := tool.RunWith(args, nil, &out, &errs); code != exitOK || !strings.Contains(out.String(), want) || (i == one && out.String() != first) {
				t.Errorf("%q: exit %d, stdout %q, stderr %q", args, code, out.String(), errs.String())
			}
			first = out.String()
		}
	}
	for _, args := range [][]string{{"help", "missing"}, {"missing", "--help"}, {"missing", "-h"}, {"missing", "--help=true"}, {"missing", "word", "--help"}, {"help", "missing", "--help"}} {
		var out, errs strings.Builder
		if code := tool.RunWith(args, nil, &out, &errs); code != exitRefused || out.Len() != none || !strings.Contains(errs.String(), "unknown help topic \"missing\"") {
			t.Errorf("%q: exit %d stdout %q stderr %q", args, code, out.String(), errs.String())
		}
	}

	for _, args := range [][]string{{"missing", "--", "--help"}, {"missing", "--agent-help"}} {
		var out, errs strings.Builder
		if code := tool.RunWith(args, nil, &out, &errs); code != exitRefused || out.Len() != none || !strings.Contains(errs.String(), "no verb missing") {
			t.Error(args, code, out.String(), errs.String())
		}
	}

	var page strings.Builder
	if code := tool.RunWith([]string{"help", "past", "--help"}, nil, &page, nil); code != exitOK || !strings.Contains(page.String(), "show history") {
		t.Fatal(code, page.String())
	}

}

func showHistory(call pzm.Call) error { _, err := fmt.Fprint(call.Out(), "history"); return err }

func writeMutantsArguments(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "%t %q %q %q %q", call.Given("again"), call.Value("again"), call.Value("report"), call.Value("from"), call.Args())
	return err
}

func writeOwnedOptions(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "%t %q %q", call.Given("path"), call.Value("path"), call.Args())
	return err
}

func writeAliasOptions(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "again %t %q", call.Given("again"), call.Value("again"))
	return err
}

func writeClusterAndWords(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "%t %t %q %q %q", call.Given("quiet"), call.Given("again"), call.Value("again"), call.Value("from"), call.Args())
	return err
}

func writeRequestedReport(call pzm.Call) error {
	if call.Given("again") {
		_, err := fmt.Fprint(call.Out(), call.Value("again"))
		return err
	}
	return nil
}

func writeClusterOptions(call pzm.Call) error {
	_, err := fmt.Fprintf(call.Out(), "%v %v %v %q %v %q %q %q", call.On("quiet"), call.On("silent"), call.Given("report"), call.Value("report"), call.Given("again"), call.Value("again"), call.Value("from"), call.Args())
	return err
}

// clusterCheck observes a command's expansion through the public runner.
type clusterCheck struct {
	tool *pzm.Tool
	t    *testing.T
}

// run records the arguments observed by the consumer.
func (fixture clusterCheck) run(args []string) string {

	var out, errs strings.Builder
	if code := fixture.tool.RunWith(append([]string{"read"}, args...), nil, &out, &errs); code != exitOK {
		fixture.t.Fatalf("%q: %d %s", args, code, errs.String())
	}
	return out.String()
}

// A dashed help topic identifies a verb selector, even when a regular option
// with a similar name is valid for the declared tool.
//
//	tests: Tool.RunWith, Command.WithShort
//	behaviour: a dashed help topic resolves only when it selects a verb, not when it names a flag
//	ft:id=pzm.compat.dashed_help_topics_require_a_command_selector
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-06
func TestDashedHelpTopicsRequireACommandSelector(t *testing.T) {
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	tool.Flags(pzm.Switch("verbose", 'v', "say more"))
	command := pzm.NewCommand("view", "show results", "# view", "Example_view", readsOnly, unexpectedDispatch)
	tool.Declare(command.WithShort('s'))
	for _, topic := range []string{"--view", "-s", "--verbose", "-v", "--absent"} {
		var out, errs strings.Builder
		code := tool.RunWith([]string{"help", "--", topic}, nil, &out, &errs)
		if topic == "--view" || topic == "-s" {
			if code != exitOK || !strings.Contains(out.String(), "show results") || errs.Len() != none {
				t.Fatal(topic, code, out.String(), errs.String())
			}
			continue
		}
		if code != exitRefused || out.Len() != none || errs.String() != fmt.Sprintf("sample: unknown help topic %q\n", topic) {
			t.Fatal(topic, code, out.String(), errs.String())
		}
	}
}

// A consumer can compare complete joined diagnostics across independently
// built declarations. The order of invalid map entries is stable.
//
//	tests: Tool.Alias, Tool.Arguments, Tool.Check
//	behaviour: alias and argument errors are listed by name whatever order they were declared in
//	ft:id=pzm.compat.declaration_diagnostics_use_stable_name_order
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestDeclarationDiagnosticsUseStableNameOrder(t *testing.T) {
	for _, names := range [][]verb.Name{{"west", "east", "north"}, {"north", "east", "west"}} {
		tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
		for _, name := range names {
			tool.Alias(name, "absent")
			tool.Arguments(name, pzm.Word("FILE"))
		}
		want := "invalid alias east for absent\ninvalid alias north for absent\ninvalid alias west for absent\narguments for unknown verb east\narguments for unknown verb north\narguments for unknown verb west"
		if err := tool.Check(); err == nil || err.Error() != want {
			t.Fatalf("joined diagnostics for %q: %v", names, err)
		}
	}
}
