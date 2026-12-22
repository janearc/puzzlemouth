// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzm"
	"github.com/janearc/puzzlemouth/verb"
)

// TestSettingsArgumentsAndFilesAtDispatch
//
//	tests: Configure, Tool.Arguments, Call.Open, Call.StateDir
//	behaviour: dispatch gives a verb its config, state and input, and refuses bad calls
//	ft:id=pzm.files.settings_arguments_and_files_at_dispatch
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestSettingsArgumentsAndFilesAtDispatch(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tool := pzm.New("docs", "reads files", "", "", "", "")
	read := prefixReader(pzm.Configure(tool, defaultPrefix))
	tool.Arguments("read", pzm.Word("FILE"))
	tool.Verb("read", verb.NoShort, "reads a file", "# read", "Example_read", readsOnly, read.copyFile)
	folder := filepath.Join(home, ".config", "docs")
	if err := os.MkdirAll(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "config"), []byte("prefix loaded"), 0600); err != nil {
		t.Fatal(err)
	}
	var out, errs strings.Builder
	if code := tool.RunWith([]string{"read", "-"}, strings.NewReader("input"), &out, &errs); code != exitOK || out.String() != "loaded docs input" {
		t.Fatal(code, out.String(), errs.String())
	}
	out.Reset()
	if code := tool.RunWith([]string{"read"}, nil, &out, &errs); code != exitRefused || out.Len() != none {
		t.Fatal(code, out.String())
	}
	if err := os.WriteFile(filepath.Join(folder, "config"), []byte("unknown x"), 0600); err != nil {
		t.Fatal(err)
	}
	if code := tool.RunWith([]string{"read", "-"}, nil, &out, &errs); code != exitRefused {
		t.Fatal(code)
	}
}

// TestOmittedInvocationStreams
//
//	tests: Tool.Invoke, Call.Open
//	behaviour: an invocation with no streams dispatches and reads its input as empty
//	ft:id=pzm.files.omitted_invocation_streams
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestOmittedInvocationStreams(t *testing.T) {
	tool := pzm.NewTool("files", "read files", pzm.BuildInfo{})
	var read eofReader
	tool.Verb("read", verb.NoShort, "read input", "# read", "Example_read", readsOnly, read.copy)
	for _, tc := range []struct {
		args []string
		code int
	}{{nil, exitOK}, {[]string{"--help"}, exitOK}, {[]string{"read"}, exitOK}, {[]string{"missing"}, exitRefused}} {
		if got := tool.Invoke(tc.args, pzm.Invocation{}); got != tc.code {
			t.Fatal(tc.args, got)
		}
	}
	if !read {
		t.Fatal("handler did not receive EOF")
	}
}

// TestStateIsLazyAndErrorsReachTheCaller
//
//	tests: Call.StatePath, Call.StateDir
//	behaviour: the state directory is made only on request and failure to make it exits 1
//	ft:id=pzm.files.state_is_lazy_and_errors_reach_the_caller
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestStateIsLazyAndErrorsReachTheCaller(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	tool := pzm.NewTool("demo", "tool", pzm.BuildInfo{})
	tool.Verb("state", verb.NoShort, "state", "# state", "Example_state", readsOnly, verifyLazyState)
	var errs strings.Builder
	if got := tool.RunWith([]string{"state"}, nil, nil, &errs); got != exitOK {
		t.Fatal(got, errs.String())
	}
	dir := filepath.Join(home, ".local", "state", "demo")
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() || runtime.GOOS != "windows" && fi.Mode().Perm() != ownerDirectory {
		t.Fatal(fi, err)
	}
	bad := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(bad, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("HOME", bad)
	t.Setenv("USERPROFILE", bad)
	if rc := tool.RunWith([]string{"state"}, nil, nil, &errs); rc != exitFailed {
		t.Fatal(rc, errs.String())
	}
}

// TestMissingAndUnreadableToolConfigAtDispatch
//
//	tests: Configure, Invocation.WithConfig
//	behaviour: a missing config gives defaults and an unreadable one is refused
//	ft:id=pzm.files.missing_and_unreadable_tool_config_at_dispatch
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-05
func TestMissingAndUnreadableToolConfigAtDispatch(t *testing.T) {
	tool := pzm.NewTool("reader", "reader", pzm.BuildInfo{})
	settings := nameReader(pzm.Configure(tool, defaultName))
	tool.Verb("show", verb.NoShort, "show", "# show", "Example_show", readsOnly, settings.show)
	var out, errs strings.Builder
	args := []string{"show"}
	in := pzm.NewInvocation(nil, &out, &errs)
	if rc := tool.Invoke(args, in.WithConfig(fstest.MapFS{})); rc != exitOK || out.String() != "default" {
		t.Fatal(rc, out.String(), errs.String())
	}
	out.Reset()
	files := unreadableSource{fstest.MapFS{}, "reader/config"}
	if rc := tool.Invoke(args, in.WithConfig(files)); rc != exitRefused || out.Len() != none || !strings.Contains(errs.String(), "permission") {
		t.Fatal(rc, out.String(), errs.String())
	}
}

// TestNoHomeCannotReadProjectConfigOrCreateRelativeState
//
//	tests: Configure, Call.StatePath, Call.StateDir
//	behaviour: with no home no relative config is read and no state is made
//	ft:id=pzm.files.no_home_cannot_read_project_config_or_create_relative_state
//	ft:role=correctness
//	ft:inputs=temp-files;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestNoHomeCannotReadProjectConfigOrCreateRelativeState(t *testing.T) {
	t.Setenv("HOME", "")
	t.Setenv("USERPROFILE", "")
	_, homeErr := os.UserHomeDir()
	if homeErr == nil {
		t.Skip("this platform found a home without environment hints")
	}
	t.Chdir(t.TempDir())
	dir := filepath.Join(".config", "sample")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "config"), []byte("name accidental"), 0600); err != nil {
		t.Fatal(err)
	}
	tool := pzm.NewTool("sample", "sample", pzm.BuildInfo{})
	probe := homelessConfig{nameReader(pzm.Configure(tool, defaultName)), homeErr}
	tool.Verb("show", verb.NoShort, "show", "# show", "Example_show", readsOnly, probe.check)
	var errs strings.Builder
	if rc := tool.RunWith([]string{"show"}, nil, nil, &errs); rc != exitOK {
		t.Fatal(rc, errs.String())
	}
	if _, err := os.Stat(".local"); !os.IsNotExist(err) {
		t.Fatal("state created in working directory", err)
	}
}

// TestInvalidConfigurationDeclarations
//
//	tests: Configure, Tool.Check
//	behaviour: Check refuses a bad schema, a nil constructor and a second config
//	ft:id=pzm.files.invalid_configuration_declarations
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-06
func TestInvalidConfigurationDeclarations(t *testing.T) {
	for mode, want := range map[string]string{"schema": "int is not one", "constructor": "config needs a defaults constructor", "duplicate": "config already declared"} {
		tool := pzm.New("demo", "demo", "", "", "", "")
		switch mode {
		case "schema":
			pzm.Configure(tool, integerDefaults)
		case "constructor":
			pzm.Configure[prefixSettings](tool, nil)
		case "duplicate":
			for range duplicateCount {
				pzm.Configure(tool, defaultPrefix)
			}
		}
		if err := tool.Check(); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: want %q, got %v", mode, want, err)
		}
	}
}

// TestUnboundCall
//
//	tests: Call.StatePath, Call.Open, Call.Words
//	behaviour: an unbound call opens files, has no state path and panics on a word
//	ft:id=pzm.files.unbound_call
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestUnboundCall(t *testing.T) {
	var call pzm.Call
	if _, err := call.StatePath(); err == nil {
		t.Fatal("unbound state path")
	}
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := call.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	raw, err := io.ReadAll(input)
	if err != nil || string(raw) != "file" {
		t.Fatal(string(raw), err)
	}
	defer expectMissingArgument(t)
	call.Words("missing")
}

func verifyLazyState(call pzm.Call) error {
	dir, err := call.StatePath()
	if err != nil {
		return err
	}
	if _, err = os.Stat(dir); err == nil {
		return fmt.Errorf("state already exists")
	}
	_, err = call.StateDir()
	return err
}

func integerDefaults() int { return none }

// The consuming tool owns both its settings type and its defaults.
type prefixSettings struct {
	Prefix string `config:"prefix,1" help:"prefix"`
}
type nameSettings struct {
	Name string `config:"name,1" help:"name"`
}

func defaultPrefix() prefixSettings { return prefixSettings{"default"} }
func defaultName() nameSettings     { return nameSettings{"default"} }

type prefixReader func(pzm.Call) prefixSettings
type nameReader func(pzm.Call) nameSettings
type eofReader bool
type homelessConfig struct {
	read    nameReader
	homeErr error
}

func (read nameReader) show(call pzm.Call) error {
	_, err := fmt.Fprint(call.Out(), read(call).Name)
	return err
}
func (read prefixReader) copyFile(call pzm.Call) error {
	in, err := call.Open(call.Words("FILE")[firstWord])
	if err != nil {
		return err
	}
	defer in.Close()
	dir, err := call.StateDir()
	if err != nil {
		return err
	}
	fmt.Fprintf(call.Out(), "%s %s ", read(call).Prefix, filepath.Base(dir))
	_, err = io.Copy(call.Out(), in)
	return err
}

func (probe homelessConfig) check(call pzm.Call) error {
	if probe.read(call).Name != "default" {
		return fmt.Errorf("read config relative to current directory")
	}
	for _, path := range []func() (string, error){call.StatePath, call.StateDir} {
		if name, err := path(); name != "" || err == nil || err.Error() != probe.homeErr.Error() {
			return fmt.Errorf("unexpected state result %q %v", name, err)
		}
	}
	return nil
}

func (read *eofReader) copy(call pzm.Call) error {
	input, err := call.Open("-")
	if err != nil {
		return err
	}
	defer input.Close()
	raw, err := io.ReadAll(input)
	if err != nil {
		return err
	}
	*read = len(raw) == none
	_, err = fmt.Fprintln(call.Out(), "ok")
	return err
}

func expectMissingArgument(t *testing.T) {
	t.Helper()
	if recovered := recover(); recovered == nil || !strings.Contains(fmt.Sprint(recovered), "no argument missing") {
		t.Errorf("panic = %v", recovered)
	}
}

// A handler borrowing "-" must leave the caller's real file open and positioned
// at the next byte after closing its view.
//
//	tests: Call.Open, Tool.RunWith
//	behaviour: closing the view of standard input leaves the caller's file open
//	ft:id=pzm.files.closing_borrowed_input_leaves_caller_file_usable
//	ft:role=correctness
//	ft:inputs=temp-files
//	ft:constraints=deterministic
//	ft:objective=none
//	added: 2026-12-06
func TestClosingBorrowedInputLeavesCallerFileUsable(t *testing.T) {
	path := filepath.Join(t.TempDir(), "input")
	if err := os.WriteFile(path, []byte("a payload"), 0600); err != nil {
		t.Fatal(err)
	}
	input, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer input.Close()
	tool := pzm.NewTool("borrow", "borrow", pzm.BuildInfo{})
	tool.Declare(pzm.NewCommand("first", "read first byte", "# first", "Example_first", readsOnly, readAndCloseFirstByte))
	var out, errs strings.Builder
	if code := tool.RunWith([]string{"first"}, input, &out, &errs); code != exitOK || out.String() != "a" {
		t.Fatal(code, out.String(), errs.String())
	}
	rest, err := io.ReadAll(input)
	if err != nil || string(rest) != " payload" {
		t.Fatal(string(rest), err)
	}
}

func readAndCloseFirstByte(call pzm.Call) error {
	input, err := call.Open("-")
	if err != nil {
		return err
	}
	if _, err := io.CopyN(call.Out(), input, one); err != nil {
		return err
	}
	return input.Close()
}
