// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// perm is the mode the test files are made with. It's defined: the
// owner reads and writes, no one else does.
const perm = 0o600

// demo is a tool for the tests to run.
func demo() *pzm.Tool {
	return pzm.New("demo", "a tool for testing pzm", "", "", "", "")
}

// configIn makes a temporary home and gives the path pzm's config would
// be at under it. The file is not made.
func configIn(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return filepath.Join(home, ".config", "pzm", "config")
}

// on is a tool whose home is a temporary directory with no config in it.
func on(t *testing.T) *pzm.Tool {
	t.Helper()
	configIn(t)
	return demo()
}

// withConfig is a tool whose home holds a pzm config with body in it, and
// the path of that config.
func withConfig(t *testing.T, body string) (*pzm.Tool, string) {
	t.Helper()
	path := configIn(t)
	if err := os.MkdirAll(filepath.Dir(path), ownerDirectory); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), perm); err != nil {
		t.Fatal(err)
	}
	return demo(), path
}

// onSigner is a tool whose config has a signer that no signature here
// was made by.
func onSigner(t *testing.T) *pzm.Tool {
	t.Helper()
	_, public := newKey(t)
	tool, _ := withConfig(t, "signer ada :: "+public+"\n")
	return tool
}

// running is the path of the running binary, which is the test binary.
// The signature that --who reads is beside it, so a test that puts one
// there has it taken away when the test is done.
func running(t *testing.T) string {
	t.Helper()
	path, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	sidecar := testSidecar{t, path + ".sig"}
	t.Cleanup(sidecar.remove)
	return path
}

// takeAway removes a file a test made, if it is still there.
func takeAway(t *testing.T, path string) {
	t.Helper()
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		t.Error(err)
	}
}

// signatureBeside puts text beside the running binary as its signature.
func signatureBeside(t *testing.T, text string) {
	t.Helper()
	path := running(t) + ".sig"
	if err := os.WriteFile(path, []byte(text), perm); err != nil {
		t.Fatal(err)
	}
}

// runWho runs --who on the tool and gives the exit code and the streams.
func runWho(tool *pzm.Tool) (int, string, string) {
	var out, errs bytes.Buffer
	code := tool.Run([]string{"--who"}, &out, &errs)
	return code, out.String(), errs.String()
}

// Anti-test: a signature beside the binary that does not check is said,
// and --who exits 1 rather than say who built it.
//
//	tests: Tool.Run
//	behaviour: an unreadable signature makes --who exit 1 without naming a builder
//	ft:id=pzm.who.a_bad_signature_is_said
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-14
func TestABadSignatureIsSaid(t *testing.T) {
	tool := onSigner(t)
	signatureBeside(t, "not a signature")
	code, out, errs := runWho(tool)
	if code != exitFailed || out != "" || !strings.Contains(errs,
		"demo who: ") || !strings.Contains(errs, "not an ssh signature") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// With no signature beside the binary, --who says it is unsigned. It
// still says who built it.
//
//	tests: Tool.Run
//	behaviour: --who reports a binary with no signature as not signed
//	ft:id=pzm.who.a_binary_with_no_signature_is_said_unsigned
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-24
func TestABinaryWithNoSignatureIsSaidUnsigned(t *testing.T) {
	tool := onSigner(t)
	running(t)
	code, out, errs := runWho(tool)
	if code != exitOK || errs != "" ||
		!strings.Contains(out, "demo is not signed") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// The signature read is the one beside the running binary, whatever is
// beside any other.
//
//	tests: Invocation.WithExecutable, Tool.Invoke
//	behaviour: --who checks the signature beside the executable it was given
//	ft:id=pzm.who.the_signature_read_is_beside_the_running_binary
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestTheSignatureReadIsBesideTheRunningBinary(t *testing.T) {
	tool := onSigner(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "signed")
	if err := os.WriteFile(path, []byte("program"), perm); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path+".sig", []byte("invalid signature"), perm); err != nil {
		t.Fatal(err)
	}
	var out, errs bytes.Buffer
	in := pzm.NewInvocation(nil, &out, &errs).WithExecutable(path)
	if code := tool.Invoke([]string{"--who"}, in); code != exitFailed || out.Len() != none || !strings.Contains(errs.String(), "not an ssh signature") {
		t.Fatal(code, out.String(), errs.String())
	}
	errs.Reset()
	unsigned := filepath.Join(dir, "unsigned")
	if code := tool.Invoke([]string{"--who"}, in.WithExecutable(unsigned)); code != exitOK || errs.Len() != none || !strings.Contains(out.String(), "demo is not signed") {
		t.Fatal(code, out.String(), errs.String())
	}
}

// saysRan is a verb that writes down that it ran.
type saysRan struct{ ran *bool }

// do is the verb. It says it ran.
func (says saysRan) do(pzm.Call) error {
	*says.ran = true
	return nil
}

// barish is a tool whose bare call runs look. It also gives a flag that
// is set once look has run. No test here has a terminal, so it asks the
// open files and finds none.
func barish(t *testing.T) (*pzm.Tool, *bool) {
	t.Helper()
	tool := on(t)
	ran := new(bool)
	tool.Verb("look", 'l', "looks", "# look", "ExampleLook", readsOnly,
		saysRan{ran}.do)
	tool.Bare("look")
	return tool, ran
}

// null opens /dev/null for reading, and a file of the test's for
// writing. They are two open files; what is written can be read back with
// written.
func null(t *testing.T) (*os.File, *os.File) {
	t.Helper()
	in, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	where := filepath.Join(t.TempDir(), "out")
	out, err := os.Create(where)
	if err != nil {
		t.Fatal(err)
	}
	return in, out
}

// written is what has been written to a file made by null.
func written(t *testing.T, out *os.File) string {
	t.Helper()
	text, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(text)
}

// At two terminals, a bare call runs the verb Bare named.
//
//	tests: Tool.Bare, Invocation.WithTerminal, Tool.Invoke
//	behaviour: a bare call marked as at a terminal runs the bare verb
//	ft:id=pzm.who.a_bare_call_at_two_terminals_runs_the_verb
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestABareCallAtTwoTerminalsRunsTheVerb(t *testing.T) {
	tool, ran := barish(t)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	invocation := pzm.NewInvocation(in, out, &bytes.Buffer{}).WithTerminal(true)
	if code := tool.Invoke(nil, invocation); code != exitOK ||
		!*ran {
		t.Errorf("code %d, ran %v", code, *ran)
	}
}

// Anti-test: a bare call where there is no terminal prints the help and
// runs nothing.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: a bare call with no terminal prints help and runs nothing
//	anti-test of: TestABareCallAtTwoTerminalsRunsTheVerb
//	ft:id=pzm.who.a_bare_call_where_there_is_no_terminal_runs_nothing
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestABareCallWhereThereIsNoTerminalRunsNothing(t *testing.T) {
	tool, ran := barish(t)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	code := tool.RunWith(nil, in, out, &bytes.Buffer{})
	said := written(t, out)
	if code != exitOK || *ran || !strings.HasPrefix(said, "demo: ") {
		t.Errorf("code %d, ran %v, said %q", code, *ran, said)
	}
}

// With words after the tool, the verb they name runs, bare or not.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: a named verb runs on a tool that also has a bare verb
//	ft:id=pzm.who.words_after_the_tool_run_the_verb_they_name
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestWordsAfterTheToolRunTheVerbTheyName(t *testing.T) {
	tool, ran := barish(t)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	code := tool.RunWith([]string{"look"}, in, out, &bytes.Buffer{})
	if code != exitOK || !*ran {
		t.Errorf("code %d, ran %v", code, *ran)
	}
}

// Anti-test: a tool that named no bare verb runs nothing bare.
//
//	tests: Tool.RunWith
//	behaviour: a bare call to a tool with no bare verb runs nothing
//	ft:id=pzm.who.a_tool_with_no_bare_verb_runs_nothing_bare
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAToolWithNoBareVerbRunsNothingBare(t *testing.T) {
	tool := on(t)
	ran := new(bool)
	tool.Verb("look", 'l', "looks", "# look", "ExampleLook", readsOnly,
		saysRan{ran}.do)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	code := tool.RunWith(nil, in, out, &bytes.Buffer{})
	if code != exitOK || *ran {
		t.Errorf("code %d, ran %v", code, *ran)
	}
}

// Anti-test: a tool that refuses itself runs nothing.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: a refused bare declaration exits 2 and runs nothing
//	ft:id=pzm.who.a_tool_that_refuses_itself_runs_nothing
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAToolThatRefusesItselfRunsNothing(t *testing.T) {
	tool, ran := barish(t)
	tool.Bare("nowhere")
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	var errs bytes.Buffer
	code := tool.RunWith(nil, in, out, &errs)
	if code != exitRefused || *ran ||
		!strings.Contains(errs.String(), "nowhere") {
		t.Errorf("code %d, ran %v, errs %q", code, *ran, errs.String())
	}
}

// Run writes the declared build stamp even when the build supplies no commit time.
//
//	tests: NewBuildInfo, Tool.Run
//	behaviour: --age says so when the stamp has a commit and no commit time
//	ft:id=pzm.who.age_is_answered
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestAgeIsAnswered(t *testing.T) {
	configIn(t)
	tool := pzm.NewTool("demo", "demo", pzm.NewBuildInfo("abc1234", "", "", ""))
	var out, errs bytes.Buffer
	code := tool.Run([]string{"--age"}, &out, &errs)
	if code != exitOK || errs.Len() != none || out.String() != "demo abc1234, with no commit time in it\n" {
		t.Errorf("code %d, stdout %q, errs %q", code, out.String(), errs.String())
	}
}

// Anti-test: an input that is a file and no terminal means nothing runs
// bare.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: RunWith with a null device as input does not run the bare verb
//	ft:id=pzm.who.an_input_that_is_no_terminal_runs_nothing_bare
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnInputThatIsNoTerminalRunsNothingBare(t *testing.T) {
	tool, ran := barish(t)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	code := tool.RunWith(nil, in, out, &bytes.Buffer{})
	if code != exitOK || *ran {
		t.Errorf("code %d, ran %v", code, *ran)
	}
}

// Anti-test: an input that is no file means nothing runs bare.
//
//	tests: Tool.Bare, Tool.RunWith
//	behaviour: RunWith with a buffer as input does not run the bare verb
//	ft:id=pzm.who.an_input_that_is_no_file_runs_nothing_bare
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestAnInputThatIsNoFileRunsNothingBare(t *testing.T) {
	tool, ran := barish(t)
	in, out := null(t)
	defer in.Close()
	defer out.Close()
	code := tool.RunWith(nil, &bytes.Buffer{}, out, &bytes.Buffer{})
	if code != exitOK || *ran {
		t.Errorf("code %d, ran %v", code, *ran)
	}
}

// noHome is a home that is not there, so a test that does not make its own
// reads the config of no real person, and finds none.
const noHome = "/pzm-tests-have-no-home"

// TestMain gives the tests that home.
func TestMain(suite *testing.M) {
	os.Setenv("HOME", noHome)
	os.Setenv("USERPROFILE", noHome)
	os.Exit(suite.Run())
}

// newKey makes a throwaway ed25519 key with ssh-keygen, with no agent. It
// gives the key's path and its public line.
func newKey(t *testing.T) (string, string) {
	t.Helper()
	key := filepath.Join(t.TempDir(), "key")
	keygen(t, "-q", "-t", "ed25519", "-N", "", "-C", "", "-f", key)
	public, err := os.ReadFile(key + ".pub")
	if err != nil {
		t.Fatal(err)
	}
	return key, strings.TrimSpace(string(public))
}

// keygen runs ssh-keygen with no agent, so a test never reaches a real
// key.
func keygen(t *testing.T, args ...string) {
	t.Helper()
	cmd := exec.Command("ssh-keygen", args...)
	cmd.Env = append(os.Environ(), "SSH_AUTH_SOCK=")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("ssh-keygen %v: %v\n%s", args, err, out)
	}
}

// signRunning signs the running binary for a build with the key, leaving
// the signature beside it until the test is done.
func signRunning(t *testing.T, key string) {
	t.Helper()
	path := running(t)
	keygen(t, "-Y", "sign", "-n", "build", "-f", key, path)
}

// signedBy signs the running binary with a throwaway key and gives that
// key's public line.
func signedBy(t *testing.T) string {
	t.Helper()
	key, public := newKey(t)
	signRunning(t, key)
	return public
}

// A configured signer is vouched for: --who says the signature was
// checked and names the signer.
//
//	tests: Tool.Run
//	behaviour: --who names the configured signer of a good signature
//	ft:id=pzm.who.a_configured_signer_is_vouched_for
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestAConfiguredSignerIsVouchedFor(t *testing.T) {
	tool, _ := withConfig(t, "signer ada :: "+signedBy(t)+"\n")
	code, out, errs := runWho(tool)
	if code != exitOK || errs != "" ||
		!strings.Contains(out, "demo was signed by ada, as demo itself "+
			"checked;") || strings.Contains(out, "no signer is set") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// Anti-test: with no config at all, no signer is set. --who says so
// plainly, reports the signature unchecked even with a good signature
// beside it.
//
//	tests: Tool.Run
//	behaviour: with no config a signature is unchecked and no signer is claimed
//	ft:id=pzm.who.with_no_config_no_signer_is_set_and_nothing_is_claimed
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestWithNoConfigNoSignerIsSetAndNothingIsClaimed(t *testing.T) {
	path := configIn(t)
	signedBy(t)
	code, out, errs := runWho(demo())
	if code != exitOK || errs != "" ||
		!strings.Contains(out, "demo signature was not checked") ||
		!strings.Contains(out, "no signer is set: no key is vouched "+
			"for; add a signer line to "+path) ||
		strings.Contains(out, "signed by") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// Anti-test: a config with other settings and no signer is the same as
// none. A signature beside the binary is not read.
//
//	tests: Tool.Run
//	behaviour: a config without a signer leaves the signature unread
//	ft:id=pzm.who.a_config_with_no_signer_line_sets_no_signer
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestAConfigWithNoSignerLineSetsNoSigner(t *testing.T) {
	tool, _ := withConfig(t, "# nothing here\nhelp-width 60\n")
	signatureBeside(t, "not a signature")
	code, out, _ := runWho(tool)
	if code != exitOK || !strings.Contains(out, "no signer is set") {
		t.Errorf("code %d, out %q", code, out)
	}
}

// Anti-test: a stranger's key is not vouched for, as before. The
// signature stays an error that names the unknown key, with a signer
// configured.
//
//	tests: Tool.Run
//	behaviour: a signature from an unconfigured key makes --who exit 1
//	anti-test of: TestAConfiguredSignerIsVouchedFor
//	ft:id=pzm.who.a_strangers_key_is_still_refused_with_a_signer_set
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestAStrangersKeyIsStillRefusedWithASignerSet(t *testing.T) {
	signedBy(t)
	_, other := newKey(t)
	tool, _ := withConfig(t, "signer ada :: "+other+"\n")
	code, out, errs := runWho(tool)
	if code != exitFailed || out != "" ||
		!strings.Contains(errs, "does not know") {
		t.Errorf("code %d, out %q, errs %q", code, out, errs)
	}
}

// Anti-test: a signature that does not check is still said, with a
// signer configured.
//
//	tests: Tool.Run
//	behaviour: an unreadable signature is an error when a signer is configured
//	ft:id=pzm.who.a_bad_signature_is_still_said_with_a_signer_set
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestABadSignatureIsStillSaidWithASignerSet(t *testing.T) {
	_, public := newKey(t)
	tool, _ := withConfig(t, "signer ada :: "+public+"\n")
	signatureBeside(t, "not a signature")
	code, _, errs := runWho(tool)
	if code != exitFailed || !strings.Contains(errs, "not an ssh signature") {
		t.Errorf("code %d, errs %q", code, errs)
	}
}

// Anti-test: with a signer set and no signature beside the binary, the
// binary is not signed, and no line says a signer is missing.
//
//	tests: Tool.Run
//	behaviour: with a signer and no signature --who says only that it is unsigned
//	ft:id=pzm.who.a_signer_set_and_no_signature_is_unsigned
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestASignerSetAndNoSignatureIsUnsigned(t *testing.T) {
	_, public := newKey(t)
	tool, _ := withConfig(t, "signer ada :: "+public+"\n")
	running(t)
	code, out, _ := runWho(tool)
	if code != exitOK || !strings.Contains(out, "demo is not signed") ||
		strings.Contains(out, "no signer is set") {
		t.Errorf("code %d, out %q", code, out)
	}
}

// refusedByConfig is a config body that is refused, and what the
// refusal must hold after the config's path.
type refusedByConfig struct{ why, body, names string }

// Anti-test: a config that cannot be read is refused whole, and the
// refusal names the file, the line and the key.
//
//	tests: Tool.Run
//	behaviour: a bad config line is refused with its path, line and key
//	ft:id=pzm.who.a_malformed_config_is_refused_with_the_line_named
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestAMalformedConfigIsRefusedWithTheLineNamed(t *testing.T) {
	_, public := newKey(t)
	cases := []refusedByConfig{
		{"a signer line with no key", "signer ada :: ssh-ed25519",
			":1: signer: "},
		{"a signer key that is not base64",
			"# c\nsigner ada :: ssh-ed25519 !!!",
			":2: signer: the key is not base64"},
		{"a signer with no tail", "signer ada", ":1: signer: "},
		{"a signer named twice", "signer ada :: " + public +
			"\nsigner ada :: " + public,
			":2: signer: signer ada is set twice"},
		{"a line that is no setting", "signer ada :: " + public +
			"\nwho-am-i ada", ":2: who-am-i: "},
	}
	for _, each := range cases {
		tool, path := withConfig(t, each.body)
		code, out, errs := runWho(tool)
		if code != exitRefused || out != "" ||
			!strings.Contains(errs, path+each.names) {
			t.Errorf("%s: code %d, out %q, errs %q", each.why, code, out,
				errs)
		}
	}
}

// Anti-test: every refusal in a config is reported together, and the
// path is named for each.
//
//	tests: Tool.Check
//	behaviour: Check reports every duplicate signer in one error
//	ft:id=pzm.who.every_refusal_in_a_config_is_reported_together
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-30
func TestEveryRefusalInAConfigIsReportedTogether(t *testing.T) {
	_, public := newKey(t)
	body := "signer ada :: " + public + "\nsigner ada :: " + public +
		"\nsigner bo :: " + public + "\nsigner bo :: " + public + "\n"
	tool, path := withConfig(t, body)
	err := tool.Check()
	if err == nil || !strings.Contains(err.Error(), path+":2: signer: ") ||
		!strings.Contains(err.Error(), path+":4: signer: ") {
		t.Errorf("check: %v", err)
	}
}

// With no home, --who reports the missing configuration and the precise system error.
//
//	tests: Tool.Run
//	behaviour: with HOME empty or unset --who reports the lookup error
//	ft:id=pzm.who.no_home_is_no_config
//	ft:role=correctness
//	ft:inputs=env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-11-07
func TestNoHomeIsNoConfig(t *testing.T) {
	for _, unset := range []bool{false, true} {
		t.Setenv("HOME", "")
		t.Setenv("USERPROFILE", "")
		if unset {
			os.Unsetenv("HOME")
		}
		_, lookup := os.UserHomeDir()
		if lookup == nil {
			t.Fatal("a home was found with HOME empty")
		}
		tool := demo()
		code, out, errs := runWho(tool)
		lines := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		last := "no signer is set: no key is vouched for; there is no " +
			"config to add a signer line to: " + lookup.Error()
		if code != exitOK || errs != "" || lines[len(lines)-one] != last {
			t.Errorf("unset %v: code %d, out %q, errs %q", unset, code,
				out, errs)
		}
	}
}

// Anti-test: a config that is there and cannot be read is refused, and
// the refusal says why. Only a file that is not there, or no home to
// hold one, means no config.
//
//	tests: Tool.Run
//	behaviour: a config path that cannot be read as a file exits 2
//	ft:id=pzm.who.a_config_that_cannot_be_read_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-11-07
func TestAConfigThatCannotBeReadIsRefused(t *testing.T) {
	path := configIn(t)
	if err := os.MkdirAll(path, ownerDirectory); err != nil {
		t.Fatal(err)
	}
	if code, _, errs := runWho(demo()); code != exitRefused ||
		!strings.Contains(errs, "directory") {
		t.Errorf("code %d, errs %q", code, errs)
	}
}

// The config is read once: a second ask reads nothing again, so a file
// changed between the two is not read.
//
//	tests: Tool.Run
//	behaviour: a tool reuses its loaded config after the file changes
//	ft:id=pzm.who.the_config_is_read_once
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestTheConfigIsReadOnce(t *testing.T) {
	tool, path := withConfig(t, "")
	for range bothReads {
		if code, out, errs := runWho(tool); code != exitOK || !strings.Contains(out, "no signer is set") || errs != "" {
			t.Fatalf("second invocation lost the cached settings: %d %q %q", code, out, errs)
		}
		if err := os.WriteFile(path, []byte("bogus\n"), perm); err != nil {
			t.Fatal(err)
		}
	}

}

// helpOf is a line of help that long.
func helpOf(length int) verb.Help {
	return verb.Help(strings.Repeat("x", length))
}

const (
	// widest is the most characters help may have by default. It's
	// defined by verb.DefaultHelpWidth.
	widest = int(verb.DefaultHelpWidth)
	// hundred is a width a config sets, wider than the default. It's
	// defined here.
	hundred = 100
	// twenty is a width a config sets, narrower than the default. It's
	// defined here.
	twenty = 20
	// small is the length of help far inside any width. It's defined
	// here.
	small = 5
	// bothReads is how many times a test asks for the same thing. It's
	// defined here.
	bothReads = 2
)

// declaredWith is a tool with config body that declares a verb with n
// characters of help and a flag with m.
func declaredWith(t *testing.T, body string, verbHelp,
	flagHelp int) *pzm.Tool {
	t.Helper()
	tool, _ := withConfig(t, body)
	flagText, verbText := helpOf(flagHelp), helpOf(verbHelp)
	tool.Flags(pzm.Switch("everywhere", 'e', flagText))
	tool.Verb("look", 'l', verbText, "# look", "ExampleLook", readsOnly,
		doNothing, pzm.Switch("loud", 'o', flagText))
	return tool
}

// With nothing configured, help is held to the default: 70 is kept and
// 71 is refused, for a verb, for a flag of its own and for a flag of
// the tool.
//
//	tests: Tool.Check, Tool.Verb, Tool.Flags
//	behaviour: without a width, help over 70 characters is refused
//	ft:id=pzm.who.with_no_width_configured_help_is_held_to_the_default
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-27
func TestWithNoWidthConfiguredHelpIsHeldToTheDefault(t *testing.T) {
	if err := declaredWith(t, "", widest, widest).Check(); err != nil {
		t.Errorf("help of exactly the default: %v", err)
	}
	err := declaredWith(t, "", widest+one, widest).Check()
	if err == nil || !strings.Contains(err.Error(), "verb look: help: "+
		"it is over 70 characters") {
		t.Errorf("a verb over the default: %v", err)
	}
	err = declaredWith(t, "", widest, widest+one).Check()
	if err == nil || !strings.Contains(err.Error(), "flag --loud: help: ") ||
		!strings.Contains(err.Error(), "flag --everywhere: help: ") {
		t.Errorf("flags over the default: %v", err)
	}
}

// A help-width line sets the width: wider keeps what the default would
// refuse, and narrower refuses what the default would keep.
//
//	tests: Tool.Check
//	behaviour: a help-width line raises or lowers the limit Check applies
//	ft:id=pzm.who.a_help_width_line_sets_the_width
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-10-27
func TestAHelpWidthLineSetsTheWidth(t *testing.T) {
	wide := "help-width 100\n"
	if err := declaredWith(t, wide, hundred, hundred).Check(); err != nil {
		t.Errorf("help of 100 under a width of 100: %v", err)
	}
	err := declaredWith(t, wide, hundred+one, hundred).Check()
	if err == nil || !strings.Contains(err.Error(), "over 100 characters") {
		t.Errorf("101 under a width of 100: %v", err)
	}
	narrow := "# narrow\nhelp-width 20\n"
	err = declaredWith(t, narrow, twenty+one, small).Check()
	if err == nil || !strings.Contains(err.Error(), "over 20 characters") {
		t.Errorf("21 under a width of 20: %v", err)
	}
	if err := declaredWith(t, narrow, twenty, twenty).Check(); err != nil {
		t.Errorf("20 under a width of 20: %v", err)
	}
}

// Anti-test: a width that is not a positive whole number is refused with
// the line named, and so is one set twice.
//
//	tests: Tool.Check
//	behaviour: a bad or repeated help-width is refused with its line
//	ft:id=pzm.who.a_width_that_is_not_a_positive_whole_number_is_refused
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestAWidthThatIsNotAPositiveWholeNumberIsRefused(t *testing.T) {
	for _, each := range []refusedByConfig{
		{"zero", "help-width 0", ":1: help-width: "},
		{"negative", "\nhelp-width -3", ":2: help-width: "},
		{"fraction", "help-width 7.5", ":1: help-width: "},
		{"words", "help-width wide", ":1: help-width: "},
		{"too many for an int", "help-width 99999999999999999999",
			":1: help-width: "},
		{"twice", "help-width 5\nhelp-width 6", ":2: help-width: "},
	} {
		tool, path := withConfig(t, each.body)
		err := tool.Check()
		if err == nil || !strings.Contains(err.Error(), path+each.names) {
			t.Errorf("%s: %v", each.why, err)
		}
	}
}

// A refused width stops the tool: nothing runs, and it exits 2.
//
//	tests: Tool.Run
//	behaviour: a refused config width exits 2 before any verb runs
//	ft:id=pzm.who.a_refused_width_stops_the_tool
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestARefusedWidthStopsTheTool(t *testing.T) {
	tool, path := withConfig(t, "help-width 0")
	var out, errs bytes.Buffer
	if code := tool.Run([]string{"--age"}, &out, &errs); code != exitRefused ||
		out.Len() != none || !strings.Contains(errs.String(), path+":1:") {
		t.Errorf("code %d, out %q, errs %q", code, out.String(), errs.String())
	}
}

// foreign is a tool's own config as game keeps one: lines pzm does not
// know, and a help-width that would be refused if pzm read it.
const foreign = "author ada\nlint on\nproject x {\n}\nhelp-width 0\n"

// Anti-test: a tool's config under HOME full of foreign lines changes
// nothing: --who runs and Check is clean. If pzm read it, the help-width
// line would be refused.
//
//	tests: Tool.Check, Tool.Run
//	behaviour: the tool's own config under HOME is not read by pzm
//	ft:id=pzm.who.a_foreign_config_on_disk_changes_nothing
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestAForeignConfigOnDiskChangesNothing(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	dir := filepath.Join(home, ".config", "demo")
	if err := os.MkdirAll(dir, ownerDirectory); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "config")
	if err := os.WriteFile(path, []byte(foreign), perm); err != nil {
		t.Fatal(err)
	}
	tool := demo()
	if err := tool.Check(); err != nil {
		t.Errorf("check: %v", err)
	}
	code, _, errs := runWho(tool)
	if code != exitOK || errs != "" {
		t.Errorf("code %d, errs %q", code, errs)
	}
}

// pzm's own file on the real machine is ~/.config/pzm/config: a signer
// there is read, and a bad line there is refused with file and line.
//
//	tests: Tool.Check
//	behaviour: an unknown line in pzm's config on disk is refused with its line
//	ft:id=pzm.who.pzms_own_file_on_disk
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-10-27
func TestPzmsOwnFileOnDisk(t *testing.T) {
	tool, path := withConfig(t, "help-width 90\nauthor x\n")
	err := tool.Check()
	if err == nil || !strings.Contains(err.Error(), path+":2:") {
		t.Errorf("check: %v", err)
	}
}

// With no pzm file there are the defaults.
//
//	tests: Tool.Check
//	behaviour: a tool whose home has no pzm config passes Check
//	ft:id=pzm.who.with_no_pzm_file_there_are_defaults
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-27
func TestWithNoPzmFileThereAreDefaults(t *testing.T) {
	if err := on(t).Check(); err != nil {
		t.Errorf("check: %v", err)
	}
}

// TestConfiguredSignerNeedsAnExecutableToCheck
//
//	tests: Tool.Invoke
//	behaviour: with a signer but no executable path the signature is unchecked
//	ft:id=pzm.who.configured_signer_needs_an_executable_to_check
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestConfiguredSignerNeedsAnExecutableToCheck(t *testing.T) {
	_, key := newKey(t)
	tool, _ := withConfig(t, "signer ada :: "+key+"\n")
	var out, errs bytes.Buffer
	if rc := tool.Invoke([]string{"--who"}, pzm.NewInvocation(nil, &out, &errs)); rc != exitOK || !strings.HasPrefix(out.String(), "demo signature was not checked\n") || strings.Contains(out.String(), "no signer is set") {
		t.Fatal(rc, out.String(), errs.String())
	}
}

type testSidecar struct {
	t    *testing.T
	path string
}

func (file testSidecar) remove() { takeAway(file.t, file.path) }

// A Run resolves the executable only for that invocation. A subsequent
// RunWith without a path must report that the signature was unchecked.
//
//	tests: Tool.Run, Tool.RunWith
//	behaviour: the path Run finds is not kept for a later RunWith
//	ft:id=pzm.who.the_edge_hands_the_tool_the_path_it_found
//	ft:role=correctness
//	ft:inputs=temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-10-30
func TestTheEdgeHandsTheToolThePathItFound(t *testing.T) {
	tool := onSigner(t)
	running(t)
	code, out, errs := runWho(tool)
	if code != exitOK || !strings.Contains(out, "demo is not signed") || errs != "" {
		t.Fatal(code, out, errs)
	}
	var output, diagnostics bytes.Buffer
	code = tool.RunWith([]string{"--who"}, nil, &output, &diagnostics)
	if code != exitOK || !strings.Contains(output.String(), "demo signature was not checked") || diagnostics.Len() != none {
		t.Fatal(code, output.String(), diagnostics.String())
	}
}
