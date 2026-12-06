package mockproject

import (
	"context"
	"errors"
	"fmt"
	"go/types"
	"path/filepath"
	"slices"

	"golang.org/x/tools/go/packages"
)

// CheckCalls checks consuming packages for mock expectations that relax the required call count.
func CheckCalls(ctx context.Context, dir string) error {
	pkgs, err := packages.Load(&packages.Config{Context: ctx, Dir: dir, Mode: packages.LoadSyntax, Tests: true}, "./...")
	if err != nil {
		return err
	}
	var refused []error
	seen := make(map[string]bool)
	var locations []string
	for _, pkg := range pkgs {
		for _, diagnostic := range pkg.Errors {
			refused = append(refused, diagnostic)
		}
		for id, use := range pkg.TypesInfo.Uses {
			function, ok := use.(*types.Func)
			if !ok || function.Pkg() == nil || function.Pkg().Path() != "go.uber.org/mock/gomock" {
				continue
			}
			switch function.Name() {
			case "AnyTimes", "MinTimes", "MaxTimes", "WithOverridableExpectations":
				pos := pkg.Fset.Position(id.Pos())
				if !seen[pos.String()] {
					seen[pos.String()] = true
					message := fmt.Sprintf("%s:%d: %s loosens a mock expectation; specify the exact count", filepath.Base(pos.Filename), pos.Line, function.Name())
					locations = append(locations, message)
				}
			}
		}
	}
	slices.Sort(locations)
	for _, diagnostic := range locations {
		refused = append(refused, errors.New(diagnostic))
	}

	return errors.Join(refused...)
}
