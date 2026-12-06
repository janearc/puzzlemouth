// Package age reports the source commit and its age for --age. Game stamps
// the short commit and commit time into build and built with -ldflags.
// A plain go build leaves those values empty.
package age

import (
	"fmt"
	"time"
)

// Of is the line a command prints for --age. name is the command, build
// and built are the two stamped variables, and now is the clock to measure
// the commit's age against.
func Of(name, build, built string, now time.Time) string {
	if build == "" || build == "dev" {
		return name + ", built by go rather than by game: " +
			"no commit and no commit time in it"
	}
	if built == "" {
		return fmt.Sprintf("%s %s, with no commit time in it",
			name, build)
	}
	when, err := time.Parse(time.RFC3339, built)
	if err != nil {
		return fmt.Sprintf("%s %s, committed at %s", name, build, built)
	}
	return fmt.Sprintf("%s %s, committed %s ago",
		name, build, now.Sub(when).Round(time.Second))
}
