package pzm_test

// The exit codes are defined by Tool.RunWith.
const (
	// exitOK is the code of a call that did what it was asked. It's
	// defined by Tool.RunWith.
	exitOK = 0
	// exitFailed is the code of a verb that ran and failed. It's defined
	// by Tool.RunWith.
	exitFailed = 1
	// exitRefused is the code of a tool that could not run. It's defined
	// by Tool.RunWith.
	exitRefused = 2
	// none is the count of nothing. It's defined.
	none = 0
)

// one is a count of one. It's defined.
const one = 1

const (
	// firstWord is the start of an argv or result slice, defined by zero-based indexing.
	firstWord = 0
	// helpSpellings counts the current and legacy agent help options, defined by the CLI contract.
	helpSpellings = 2
	// duplicateCount is the number of declarations in a duplicate pair, as defined by the grammar.
	duplicateCount = 2
	// ownerDirectory is the mode for owner-only directory access, defined by Unix.
	ownerDirectory = 0o700
)
