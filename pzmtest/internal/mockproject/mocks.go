// Package mockproject checks typed Go packages and regenerates their interface mocks.
package mockproject

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"go/parser"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/janearc/puzzlemouth/pzmtest/internal/mockfile"
	"golang.org/x/tools/go/packages"
)

const mockPrefix = "pzm_mocks_"

// Sync generates a test mock for each interface source file. The generated
// filename keeps the platform suffix and its header keeps the build tags.
func Sync(ctx context.Context, pkg *packages.Package, update bool) error {
	folder := pkg.Dir
	sources := interfacesBySource(pkg)
	keep := map[string]bool{}
	for _, source := range pkg.IgnoredFiles {
		keep[mockPath(folder, source)] = true
	}
	var problems []error
	for _, source := range pkg.GoFiles {
		names := sources[source]
		if len(names) == empty {
			continue
		}
		path := mockPath(folder, source)
		keep[path] = true
		data, err := generateMocks(ctx, pkg, source, names)
		if err != nil {
			return err
		}
		if err := mockfile.Sync(path, data, update); err != nil {
			problems = append(problems, err)
		}
	}
	entries, err := os.ReadDir(folder)
	if err != nil {
		return err
	}
	for _, entry := range entries {
		name := entry.Name()
		if !strings.HasPrefix(name, mockPrefix) || !strings.HasSuffix(name, "_test.go") {
			continue
		}
		path := filepath.Join(folder, name)
		if !keep[path] {
			if err := mockfile.Sync(path, nil, update); err != nil {
				problems = append(problems, err)
			}
		}
	}
	return errors.Join(problems...)
}

// interfacesBySource groups concrete non-constraint interfaces by their original filename.
func interfacesBySource(pkg *packages.Package) map[string][]string {
	sources := map[string][]string{}
	for _, name := range pkg.Types.Scope().Names() {
		obj, ok := pkg.Types.Scope().Lookup(name).(*types.TypeName)
		if !ok || obj.IsAlias() {
			continue
		}
		iface, ok := obj.Type().Underlying().(*types.Interface)
		if !ok || !iface.IsMethodSet() {
			continue
		}
		source := pkg.Fset.PositionFor(obj.Pos(), false).Filename
		sources[source] = append(sources[source], name)
	}
	return sources
}

// mockPath preserves any platform constraint in the source filename.
func mockPath(folder, source string) string {
	base := filepath.Base(source)
	name := strings.TrimSuffix(base, ".go")
	return filepath.Join(folder, mockPrefix+name+"_test.go")
}

// generateMocks asks the consumer's pinned mockgen to render the declared interfaces.
func generateMocks(ctx context.Context, pkg *packages.Package, source string, names []string) ([]byte, error) {
	file, err := parser.ParseFile(token.NewFileSet(), source, nil, parser.ImportsOnly|parser.ParseComments)
	if err != nil {
		return nil, err
	}
	header, err := mockfile.Header(file)
	if err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "go", "tool", "mockgen", "-package", pkg.Name, "-self_package", pkg.PkgPath, "-write_command_comment=false", pkg.PkgPath, strings.Join(names, ","))
	cmd.Dir = pkg.Dir
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	raw, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("generate %s mocks: %w: %s", pkg.PkgPath, err, stderr.String())
	}
	return append(header, raw...), nil
}

const empty = 0 // Defined length of an empty sequence.
