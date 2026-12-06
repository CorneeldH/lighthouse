package telemetry

import (
	"regexp"
	"strings"
)

var (
	taskHeadingRe = regexp.MustCompile(`^ {0,3}#{2,3}[ \t]+(?:Task|Taak)[ \t]+\d+\b`)
	fenceRe       = regexp.MustCompile("^ {0,3}(`{3,}|~{3,})")
)

// CountPlanTasks counts the headings "## Task <n>", "### Task <n>", "## Taak <n>" and
// "### Taak <n>" outside fenced code blocks (``` or ~~~).
func CountPlanTasks(markdown string) int {
	n := 0
	var fence string // the opening fence; empty outside a block
	for _, line := range strings.Split(markdown, "\n") {
		line = strings.TrimRight(line, "\r")
		if m := fenceRe.FindStringSubmatch(line); m != nil {
			switch {
			case fence == "":
				fence = m[1]
				continue
			case m[1][0] == fence[0] && len(m[1]) >= len(fence) && strings.TrimSpace(line) == m[1]:
				fence = ""
				continue
			}
		}
		if fence == "" && taskHeadingRe.MatchString(line) {
			n++
		}
	}
	return n
}
