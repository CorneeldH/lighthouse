package kpi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
)

var slashCommandRE = regexp.MustCompile(`<command-name>/([^<\s]+)</command-name>`)

// SkillLoads counts, per skill name, the turns in which that skill loaded: through a Skill
// tool call or through a slash command in the user prompt. A name counts once per turn.
// Directories that do not exist are skipped; when none exists the error wraps fs.ErrNotExist.
func SkillLoads(dirs []string, since *string) (map[string]int, error) {
	counts := map[string]int{}
	found := false
	for _, dir := range dirs {
		if _, err := os.Stat(dir); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return nil, err
		}
		found = true
		err := eachTurnIn(dir, false, since, func(t Turn) {
			seen := map[string]bool{}
			for _, name := range loadedSkills(t) {
				seen[name] = true
			}
			for _, m := range slashCommandRE.FindAllStringSubmatch(t.Prompt, -1) {
				seen[m[1]] = true
			}
			for name := range seen {
				counts[name]++
			}
		})
		if err != nil {
			return nil, err
		}
	}
	if !found {
		return nil, fmt.Errorf("no transcript directory exists among %v: %w", dirs, fs.ErrNotExist)
	}
	return counts, nil
}
