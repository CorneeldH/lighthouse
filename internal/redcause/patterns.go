// Package redcause separates red CI caused by the environment from red caused
// by code. This file holds the table of known environment patterns.
package redcause

import "regexp"

// Pattern is one known environment cause of a red run.
type Pattern struct {
	Name    string
	Re      *regexp.Regexp
	Example string
}

// Patterns is the table of known environment causes, checked in order.
// A bare "timed out" is deliberately absent: Go's "panic: test timed out" is
// mostly a code failure (deadlock, hung goroutine), so it must stay unmatched.
// Every row needs an Example that its own Re matches: the table test
// enforces one test per pattern.
var Patterns = []Pattern{
	{
		Name:    "timeout",
		Re:      regexp.MustCompile(`context deadline exceeded|i/o timeout|Client\.Timeout exceeded|exceeded the maximum execution time`),
		Example: "Get \"https://example.com\": context deadline exceeded",
	},
	{
		Name:    "network",
		Re:      regexp.MustCompile(`no such host|connection reset by peer|TLS handshake timeout`),
		Example: "dial tcp: lookup proxy.golang.org: no such host",
	},
	{
		Name:    "tmp-path",
		Re:      regexp.MustCompile(`/private/var/\S*.*?/var/folders|/var/folders\S*.*?/private/var/`),
		Example: "want /private/var/folders/ab/T/x, got /var/folders/ab/T/x",
	},
	{
		Name:    "missing-runner",
		Re:      regexp.MustCompile(`No runner matching the specified labels was found`),
		Example: "No runner matching the specified labels was found: ubuntu-x",
	},
}

// MatchPattern returns the name of the first pattern that matches log, or ""
// when none does.
func MatchPattern(log string) string {
	for _, p := range Patterns {
		if p.Re.MatchString(log) {
			return p.Name
		}
	}
	return ""
}
