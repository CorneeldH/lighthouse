package citestduration

import (
	"regexp"
	"strings"
)

var (
	// timestampPrefix is the time GitHub puts before every line of a job log.
	timestampPrefix = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\S+Z `)
	durationsHeader = regexp.MustCompile(`(?i)slowest.*durations`)
	durationLine    = regexp.MustCompile(`^\s*\d+(\.\d+)?s\s+(call|setup|teardown)\s+\S`)
)

// ParseSlowest returns the first n lines of the pytest "slowest durations" block of a job log,
// as "<secs>s <phase> <test-id>"; empty when the log has no such block.
func ParseSlowest(log string, n int) []string {
	var out []string
	inBlock := false
	for _, line := range strings.Split(log, "\n") {
		line = strings.TrimSuffix(timestampPrefix.ReplaceAllString(line, ""), "\r")
		switch {
		case durationsHeader.MatchString(line):
			inBlock = true
		case !inBlock:
		case durationLine.MatchString(line):
			if len(out) < n {
				out = append(out, strings.Join(strings.Fields(line), " "))
			}
		default:
			return out
		}
	}
	return out
}
