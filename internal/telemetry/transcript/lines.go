package transcript

import (
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
)

var (
	commandArgsRe = regexp.MustCompile(`(?s)<command-args>(.*?)</command-args>`)
	ignoreMarkRe  = regexp.MustCompile(`(?i)\bpre-?existing\b|\bpre existing\b|\balready (broken|failing)\b|\bunrelated\b|\bbestond al\b|\bbestaande (fout|storing|probleem)\b|\bniet door (deze|mijn) wijziging\b`)
	leadingNum    = regexp.MustCompile(`^\s*#?(\d+)(?:\s|$)`)
)

// leadingIssue returns the number at the very start of args, 0 when there is none.
func leadingIssue(args string) int {
	m := leadingNum.FindStringSubmatch(args)
	if m == nil {
		return 0
	}
	n, err := strconv.Atoi(m[1])
	if err != nil || n < 1 {
		return 0
	}
	return n
}

// issueOf reads the issue number from the ARGUMENTS tail of a loaded skill or
// from the <command-args> of a slash command. A number in free text is ignored.
func issueOf(typ string, content json.RawMessage) int {
	if typ != "user" {
		return 0
	}
	for _, b := range contentBlocks(content) {
		if b.Type != "text" {
			continue
		}
		if strings.Contains(b.Text, skillMarker) {
			for _, ln := range strings.Split(b.Text, "\n") {
				if rest, ok := strings.CutPrefix(ln, "ARGUMENTS:"); ok {
					if n := leadingIssue(rest); n > 0 {
						return n
					}
				}
			}
		}
		if m := commandArgsRe.FindStringSubmatch(b.Text); m != nil {
			if n := leadingIssue(m[1]); n > 0 {
				return n
			}
		}
	}
	return 0
}

// toolTraffic collects the paths of Write and Edit tool uses, the ids of
// AskUserQuestion tool uses and the ids of tool results. Nothing else is kept.
func toolTraffic(content json.RawMessage) (writes, asks, results []string) {
	for _, b := range contentBlocks(content) {
		switch {
		case b.Type == "tool_use" && (b.Name == "Write" || b.Name == "Edit") && b.Input.FilePath != "":
			writes = append(writes, b.Input.FilePath)
		case b.Type == "tool_use" && b.Name == "AskUserQuestion" && b.ID != "":
			asks = append(asks, b.ID)
		case b.Type == "tool_result" && b.ToolUseID != "":
			results = append(results, b.ToolUseID)
		}
	}
	return writes, asks, results
}

const (
	handoffSkill = "lighthouse-write-handoff"
	blockToolUse = "tool_use"
	blockText    = "text"
	toolSkill    = "Skill"
	toolBash     = "Bash"
)

func isHandoff(b blockJSON) bool {
	return b.Type == blockToolUse && b.Name == toolSkill && strings.TrimPrefix(b.Input.Skill, "/") == handoffSkill
}

func isNewIssue(b blockJSON) bool {
	if b.Type != blockToolUse || b.Name != toolBash {
		return false
	}
	return strings.Contains(b.Input.Command, "lighthouse forge issue create") || strings.Contains(b.Input.Command, "gh issue create")
}

func isIgnoreMark(b blockJSON) bool {
	return b.Type == blockText && ignoreMarkRe.MatchString(b.Text)
}

// scopeSignals counts handoff skill uses, issue-create commands and text blocks
// that mark a failure as pre-existing, on an assistant line. Only numbers are kept.
func scopeSignals(typ string, content json.RawMessage) reading.ScopeSignals {
	var s reading.ScopeSignals
	if typ != "assistant" {
		return s
	}
	for _, b := range contentBlocks(content) {
		if isHandoff(b) {
			s.Handoffs++
		}
		if isNewIssue(b) {
			s.NewIssues++
		}
		if isIgnoreMark(b) {
			s.IgnoreMarks++
		}
	}
	return s
}
