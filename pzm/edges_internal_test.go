// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/verb"
	"pgregory.net/rapid"
)

const (
	// exitOK is the code of a call that did what it was asked. It's
	// defined by Tool.RunWith.
	exitOK = 0
	// exitRefused is the code of a tool that could not run. It's defined
	// by Tool.RunWith.
	exitRefused = 2
)

// reads are the facts of a verb that only reads.
var reads = verb.NewFacts(verb.WritesNothing, verb.LeavesAlone,
	verb.ThisMachine, verb.NoOne, verb.Light)

// saysRan is a verb that writes down that it ran.
type saysRan struct{ ran *bool }

// do is the verb. It says it ran.
func (says saysRan) do(Call) error {
	*says.ran = true
	return nil
}

// ranNothing is a verb that does nothing.
func ranNothing(Call) error { return nil }

// Anti-test: a tool that cannot tell where it is running is refused at
// the edge with exit 2, and runs nothing.
//
//	tests: Tool.start
//	behaviour: a failed executable lookup is refused with exit 2 and no verb runs
//	ft:id=pzm.edges_internal.a_tool_that_cannot_tell_where_it_is_running_is_refused_at_the_edge
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAToolThatCannotTellWhereItIsRunningIsRefusedAtTheEdge(t *testing.T) {
	tool := NewTool("demo", "testing", BuildInfo{})
	ran := new(bool)
	tool.Declare(NewCommand("look", "looks", "# look", "ExampleLook", reads, saysRan{ran}.do))
	var out, errs bytes.Buffer
	code := tool.start([]string{"look"}, &bytes.Buffer{}, &out, &errs, "",
		errors.New("no path to demo"))
	if code != exitRefused || *ran || out.Len() != none ||
		!strings.Contains(errs.String(), "demo: cannot tell where it is "+
			"running: no path to demo") {
		t.Errorf("code %d, ran %v, errs %q", code, *ran, errs.String())
	}
}

// ends is one end of a call: an open file, or something that is no file.
type ends struct{ file bool }

// Anti-test: no test here has a terminal, so no end of a call is one,
// whether it is an open file such as /dev/null or no file at all.
//
//	tests: terminals
//	behaviour: neither an open null device nor a buffer counts as a terminal
//	ft:id=pzm.edges_internal.no_end_of_a_tests_call_is_a_terminal
//	ft:role=property
//	ft:inputs=seeded-rng:rapid
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestNoEndOfATestsCallIsATerminal(t *testing.T) {
	rapid.Check(t, checkEnds)
}

// checkEnds is one draw of that property.
func checkEnds(t *rapid.T) {
	first := ends{rapid.Bool().Draw(t, "in is a file")}
	second := ends{rapid.Bool().Draw(t, "out is a file")}
	in, out := open(t, first), open(t, second)
	defer closeEnd(in)
	defer closeEnd(out)
	if terminals(in, out) {
		t.Fatalf("%+v %+v: taken for terminals", first, second)
	}
}

// open is an end of a call: a file, or a buffer.
func open(t *rapid.T, end ends) io.ReadWriter {
	if !end.file {
		return &bytes.Buffer{}
	}
	file, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	return file
}

// closeEnd closes an end that is a file.
func closeEnd(end io.ReadWriter) {
	if file, isFile := end.(*os.File); isFile {
		file.Close()
	}
}

// The declaration of pzm's own file is sound, and a refusal of one
// would stop the program.
//
//	tests: must
//	behaviour: must panics when handed a refused declaration
//	ft:id=pzm.edges_internal.must_stops_on_a_refused_declaration
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestMustStopsOnARefusedDeclaration(t *testing.T) {
	defer expectRefusalPanic(t)
	must[pzmFile](nil, errors.New("refused"))
}

// Anti-test: asked directly, with no Check before it, signedBy says a
// config that is refused and claims no signer.
//
//	tests: Tool.signedBy, Invocation.WithConfig
//	behaviour: a refused config yields an error naming its line and no signer
//	ft:id=pzm.edges_internal.signed_by_with_a_refused_config_claims_no_signer
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestSignedByWithARefusedConfigClaimsNoSigner(t *testing.T) {
	const path = "pzm/config"
	tool := NewTool("demo", "testing", BuildInfo{})
	in := NewInvocation(nil, nil, nil).WithConfig(fstest.MapFS{path: &fstest.MapFile{Data: []byte("signer ada")}})
	tool.loadSettings = in.settings
	got, err := tool.signedBy()
	if err == nil || got != nil ||
		!strings.Contains(err.Error(), path+":1:") {
		t.Errorf("got %+v, %v", got, err)
	}
}

func expectRefusalPanic(t *testing.T) {
	t.Helper()
	if recover() == nil {
		t.Error("a refused declaration did not stop the program")
	}
}

// Cobra uses these type names in its diagnostic for a rejected flag value.
//
//	tests: Switch, Value, List, Tool.root
//	behaviour: cobra reports switch, value and list as the types of the declared flags
//	ft:id=pzm.edges_internal.cobra_sees_the_declared_flag_types
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestCobraSeesTheDeclaredFlagTypes(t *testing.T) {
	tool := NewTool("demo", "testing", BuildInfo{})
	cmd := NewCommand("look", "looks", "# look", "ExampleLook", reads, ranNothing)
	options := []Flag{Switch("verbose", verb.NoShort, "say more"), Value("from", verb.NoShort, "where"), List("files", verb.NoShort, "inputs")}
	tool.Declare(cmd.WithFlags(options...))
	if err := tool.Check(); err != nil {
		t.Fatal(err)
	}
	root := tool.root(nil, io.Discard, io.Discard, new(dispatchResult), "look")
	command, _, err := root.Find([]string{"look"})
	if err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"verbose": "switch", "from": "value", "files": "list"} {
		flag := command.Flags().Lookup(name)
		if flag == nil || flag.Value.Type() != want {
			t.Fatalf("%s: got %v, want %s", name, flag, want)
		}
	}
}

// The provenance diagnostic retains the original lookup error for callers
// inside the framework that inspect its cause.
//
//	tests: Tool.settings, Tool.signedBy
//	behaviour: with no home the settings keep the lookup error and signedBy wraps it
//	ft:id=pzm.edges_internal.provenance_retains_the_home_lookup_failure
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestProvenanceRetainsTheHomeLookupFailure(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	tool := NewTool("demo", "testing", BuildInfo{})
	settings, err := tool.settings()
	if err != nil || settings.homeless == nil || settings.signers.Any() || settings.width != verb.DefaultHelpWidth {
		t.Fatal(settings, err)
	}
	got, err := tool.signedBy()
	if err != nil || got.signer != "" || !errors.Is(got.unvouched, settings.homeless) {
		t.Fatal(got, err)
	}
}
