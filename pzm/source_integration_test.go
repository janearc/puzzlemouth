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
func TestImportGatePreservesSourceReadErrors(t *testing.T) {
	files := fstest.MapFS{"pkg/source.go": {Data: []byte("package demo")}}
	for _, path := range []string{"pkg", "pkg/source.go"} {
		err := pzm.CheckParserImports(unreadableSource{files, path})
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("%s: %v", path, err)
		}
	}
}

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
