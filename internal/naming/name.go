// Package naming defines the shared spelling of command names and configuration keys.
package naming

import "regexp"

var name = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

// Valid accepts lowercase ASCII letters and digits separated into words by hyphens.
// The first character must be a letter.
func Valid(text string) bool { return name.MatchString(text) }
