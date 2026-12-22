// test-schema: github.com/slayer-engine/scrith/doc/test-schema.md#v1

package pzm_test

import (
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/janearc/puzzlemouth/pzm"
)

// TestCheckImportsFindsOnlyModuleProductionFiles
//
//	tests: CheckParserImports
//	behaviour: flag imports are reported only in the module's production files
//	ft:id=pzm.source_integration.check_imports_finds_only_module_production_files
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=covered-in-table
//	added: 2026-12-05
func TestCheckImportsFindsOnlyModuleProductionFiles(t *testing.T) {
	files := fstest.MapFS{}
	for _, name := range []string{"testdata/a.go", "vendor/b/c.go", "_cache/d.go", ".git/e.go", "submodule/main.go", "also_test.go", "README.md"} {
		files[name] = &fstest.MapFile{Data: []byte("package sample\nimport alias \"flag\"\n")}
	}
	files["go.mod"] = &fstest.MapFile{Data: []byte("module app\n")}
	files["submodule/go.mod"] = &fstest.MapFile{}
	files["cmd/c/main.go"] = &fstest.MapFile{Data: []byte("package main\nimport \"fmt\"\n")}
	if err := pzm.CheckParserImports(files); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"cmd/a/main.go", "pkg/x.go"} {
		files[name] = &fstest.MapFile{Data: []byte("package sample\nimport _ \"flag\"\n")}
	}
	err := pzm.CheckParserImports(files)
	if err == nil || err.Error() != "cmd/a/main.go imports flag; declare command-line flags with pzm\npkg/x.go imports flag; declare command-line flags with pzm" {
		t.Fatal(err)
	}
	files["broken.go"] = &fstest.MapFile{Data: []byte("!")}
	if err := pzm.CheckParserImports(files); err == nil || !strings.Contains(err.Error(), "broken.go") {
		t.Fatal(err)
	}
}

// A project gate must surface an unreadable subtree or production file even
// when its parent directory can be enumerated successfully.
type unreadableSource struct {
	fstest.MapFS
	deny string
}

func (source unreadableSource) ReadFile(name string) ([]byte, error) {
	if name == source.deny {
		return nil, fs.ErrPermission
	}
	return source.MapFS.ReadFile(name)
}
func (source unreadableSource) ReadDir(name string) ([]fs.DirEntry, error) {
	if name == source.deny {
		return nil, fs.ErrPermission
	}
	return source.MapFS.ReadDir(name)
}

// TestImportGatePreservesSourceReadErrors
//
//	tests: CheckParserImports
//	behaviour: a directory or file read error is returned to the caller
//	ft:id=pzm.source_integration.import_gate_preserves_source_read_errors
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestImportGatePreservesSourceReadErrors(t *testing.T) {
	files := fstest.MapFS{"pkg/source.go": {Data: []byte("package demo")}}
	for _, path := range []string{"pkg", "pkg/source.go"} {
		err := pzm.CheckParserImports(unreadableSource{files, path})
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

// TestImportGateUsesTheDecodedGoImportPath
//
//	tests: CheckParserImports
//	behaviour: escaped and raw spellings of flag are caught and bad escapes refused
//	ft:id=pzm.source_integration.import_gate_uses_the_decoded_go_import_path
//	ft:role=correctness
//	ft:inputs=inline
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestImportGateUsesTheDecodedGoImportPath(t *testing.T) {
	for _, literal := range []string{"`flag`", `"fl\x61g"`} {
		source := fstest.MapFS{"source.go": {Data: []byte("package fixture\nimport " + literal + "\n")}}
		if err := pzm.CheckParserImports(source); err == nil || !strings.Contains(err.Error(), "source.go imports flag") {
			t.Fatalf("%s: %v", literal, err)
		}
	}
	source := fstest.MapFS{"source.go": {Data: []byte("package fixture\nimport \"bad\\q\"\n")}}
	if err := pzm.CheckParserImports(source); err == nil || !strings.Contains(err.Error(), "unknown escape") {
		t.Fatal(err)
	}
}

// The compiler uses the original toolchain cache. TestMain isolates the
// home directory used by every invocation of the consumer itself.
var compilerEnvironment = os.Environ()

// TestNativeDispatchRefusesForeignFlagsBeforeShowingHelp
//
//	tests: Tool.RunWith
//	behaviour: a built binary with a foreign flag exits 2 before any help
//	ft:id=pzm.source_integration.native_dispatch_refuses_foreign_flags_before_showing_help
//	ft:role=correctness
//	ft:inputs=fixture:../internal/soleparser/testdata/consumer;temp-files;child-process;env
//	ft:constraints=deterministic
//	ft:objective=none
//	ft:no-antitest=already-negative-case
//	added: 2026-12-05
func TestNativeDispatchRefusesForeignFlagsBeforeShowingHelp(t *testing.T) {
	exe := filepath.Join(t.TempDir(), "foreign.exe")
	build := exec.CommandContext(t.Context(), "go", "build", "-o", exe, "../internal/soleparser/testdata/consumer")
	build.Env = compilerEnvironment
	if log, err := build.CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, log)
	}
	cmd := exec.CommandContext(t.Context(), exe, "--agent-help")
	cmd.Env = append(os.Environ(), "FIXTURE_PARSER=defined")
	log, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != exitRefused || !strings.Contains(string(log), `defines "alien"`) || strings.Contains(string(log), "tool demo:") {
		t.Fatalf("expected refusal before help, got %v: %s", err, log)
	}
}
