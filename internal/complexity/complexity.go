// Package complexity measures the per-function complexity of the code in a repository.
package complexity

// Lang is a measured language.
type Lang string // lighthouse: allow-language

// Measured languages.
const (
	LangGo   Lang = "go" // lighthouse: allow-language
	LangNode Lang = "node"
)

// Axis is a complexity measure.
type Axis string

// Complexity axes.
const (
	Cyclomatic Axis = "cyclomatic"
	Cognitive  Axis = "cognitive"
	// RepeatedStrings counts the string values repeated three or more times in one file. Its
	// Score is the number of occurrences; it has no hard limit.
	RepeatedStrings Axis = "repeated-strings"
)

// Hard limits and counter thresholds. Equal to a limit is green; only strictly above counts.
const (
	HardCyclomatic    = 20
	HardCognitive     = 25
	CounterCyclomatic = 10
	CounterCognitive  = 15
)

// Score is the score of one function on one axis. File is relative to the root and slash-separated.
type Score struct {
	Lang  Lang // lighthouse: allow-language
	File  string
	Line  int
	Func  string
	Axis  Axis
	Score int
}
