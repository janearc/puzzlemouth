// Package policy compiles named integer choices from the YAML catalog.
// The public numbers reader checks the catalog during generation.
package policy

import "fmt"

//go:generate go test -run ^TestGeneratedCatalog$ -count=1 -update-policy

// Int looks up a positive integer in the catalog. It panics on an unknown name.
func Int(name string) int {
	value, found := picked(name)
	if !found {
		panic(fmt.Sprintf("unknown policy %q", name))
	}
	return value
}
