package pzm

// The numbers here are true by definition.
const (
	// none is the count of nothing. It's defined.
	none = 0
	// one is a count of one, and the step from a length to the last
	// place. It's defined.
	one = 1
	// statusRan is the successful exit status defined by the shell convention.
	statusRan = 0
	// statusFailed is the exit status defined by Puzzlemouth for a handler failure.
	statusFailed = 1
	// statusUnread is the exit status defined by Puzzlemouth for a refused invocation.
	statusUnread = 2
)
