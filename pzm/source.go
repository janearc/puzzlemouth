package pzm

import (
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"io/fs"
	"path"
	"strconv"
	"strings"
)

// CheckParserImports rejects production Go files that import the standard
// flag package. It skips tests, nested modules, vendored sources, and
// directories the Go tool ignores.
func CheckParserImports(source fs.FS) error {
	scan := importCheck{source: source}
	err := fs.WalkDir(source, ".", scan.visit)
	return errors.Join(append(scan.refusals, err)...)
}

// importCheck accumulates references to the standard library flag parser.
type importCheck struct {
	source   fs.FS
	refusals []error
}

// visit checks the imports of buildable sources belonging to this module.
func (scan *importCheck) visit(name string, entry fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if entry.IsDir() {
		return scan.directory(name, entry.Name())
	}
	if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
		return nil
	}
	raw, err := fs.ReadFile(scan.source, name)
	if err != nil {
		return err
	}
	file, err := parser.ParseFile(token.NewFileSet(), name, raw, parser.ImportsOnly)
	if err != nil {
		return err
	}
	for _, imp := range file.Imports {
		// ParseFile validated the literal and its escapes.
		pkg, _ := strconv.Unquote(imp.Path.Value)
		if pkg == "flag" {
			scan.refusals = append(scan.refusals, fmt.Errorf("%s imports flag; declare command-line flags with pzm", name))
		}
	}
	return nil
}

// directory skips generated fixtures, vendored code, and nested modules.
func (scan *importCheck) directory(name, base string) error {
	if name == "." {
		return nil
	}
	if strings.HasPrefix(base, ".") || strings.HasPrefix(base, "_") || base == "testdata" || base == "vendor" {
		return fs.SkipDir
	}
	if _, err := fs.Stat(scan.source, path.Join(name, "go.mod")); err == nil {
		return fs.SkipDir
	}
	return nil
}
