package checkinstr

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/levels"
)

// Check 15: the lists of hooks and base components in the documents equal the pack. CLAUDE.md
// names every hook of pack/core/hooks/hooks.json, docs/levels.md and docs/install.md name every
// base component of pack/core/levels.toml, and neither names one the pack does not have.
const (
	hooksJSON    = "pack/core/hooks/hooks.json"
	levelsTOML   = "pack/core/levels.toml"
	claudeMDPath = "CLAUDE.md"
)

// baseListDocs are the documents that list the base components.
var baseListDocs = []string{"docs/levels.md", "docs/install.md"}

var (
	// hookRunName is the hook a command of hooks.json runs: `run.sh <name>`.
	hookRunName = regexp.MustCompile(`run\.sh\s+([A-Za-z0-9_-]+)`)
	// claudeMDHook is a bullet of CLAUDE.md that names a hook: - `<name>` (`run.sh …
	claudeMDHook = regexp.MustCompile("(?m)^- `([A-Za-z0-9_-]+)` \\(`run\\.sh ")
	backticked   = regexp.MustCompile("`([^`]+)`")
)

// collectHookNames adds the hook name of every `command` below node to names.
func collectHookNames(node any, names map[string]bool) {
	switch n := node.(type) {
	case map[string]any:
		for key, value := range n {
			if s, ok := value.(string); ok && key == "command" {
				if m := hookRunName.FindStringSubmatch(s); m != nil {
					names[m[1]] = true
				}
				continue
			}
			collectHookNames(value, names)
		}
	case []any:
		for _, item := range n {
			collectHookNames(item, names)
		}
	}
}

// packHooks is the sorted, deduplicated hook names of a hooks.json.
func packHooks(data []byte) ([]string, error) {
	var doc any
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, err
	}
	names := map[string]bool{}
	collectHookNames(doc, names)
	return sortedKeys(names), nil
}

// claudeMDHooks is the sorted, deduplicated hook names that CLAUDE.md lists.
func claudeMDHooks(text string) []string {
	names := map[string]bool{}
	for _, m := range claudeMDHook.FindAllStringSubmatch(text, -1) {
		names[m[1]] = true
	}
	return sortedKeys(names)
}

// baseComponentList is the sorted, deduplicated backticked names inside the parentheses after
// `base components (`, wrapped lines included. Nil when the text has no such list.
func baseComponentList(text string) []string {
	_, rest, found := strings.Cut(text, "base components (")
	if !found {
		return nil
	}
	list, _, closed := strings.Cut(rest, ")")
	if !closed {
		return nil
	}
	names := map[string]bool{}
	for _, m := range backticked.FindAllStringSubmatch(list, -1) {
		names[m[1]] = true
	}
	if len(names) == 0 {
		return nil
	}
	return sortedKeys(names)
}

// diffSets is what want has and got lacks, and what got has and want lacks. Both sorted.
func diffSets(want, got []string) (missing, extra []string) {
	in := func(list []string) map[string]bool {
		m := map[string]bool{}
		for _, s := range list {
			m[s] = true
		}
		return m
	}
	haveWant, haveGot := in(want), in(got)
	for _, s := range want {
		if !haveGot[s] {
			missing = append(missing, s)
		}
	}
	for _, s := range got {
		if !haveWant[s] {
			extra = append(extra, s)
		}
	}
	sort.Strings(missing)
	sort.Strings(extra)
	return missing, extra
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func checkLists(rp *repo, r *report) {
	hooksPath, levelsPath := rp.root+"/"+hooksJSON, rp.root+"/"+levelsTOML
	for _, p := range []string{hooksJSON, levelsTOML} {
		if !isFile(rp.root + "/" + p) {
			r.skip(fmt.Sprintf("lists: %s does not exist, so the lists cannot be checked here", p))
			return
		}
	}
	hooksData, err := os.ReadFile(hooksPath)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s cannot be read: %v", hooksJSON, err))
		return
	}
	hooks, err := packHooks(hooksData)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s is not valid: %v", hooksJSON, err))
		return
	}
	levelsData, err := os.ReadFile(levelsPath)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s cannot be read: %v", levelsTOML, err))
		return
	}
	file, err := levels.Parse(levelsData)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s is not valid: %v", levelsTOML, err))
		return
	}
	base := dedupSorted(file.Base)

	listed := func(path string, extract func(string) []string) []string {
		data, err := os.ReadFile(rp.root + "/" + path)
		if err != nil {
			r.fail(fmt.Sprintf("lists: '%s' cannot be read: %v", path, err))
			return nil
		}
		names := extract(string(data))
		if len(names) == 0 {
			r.fail(fmt.Sprintf("lists: '%s' has no list to check", path))
			return nil
		}
		return names
	}
	compare := func(path, kind, source string, want, got []string) {
		if got == nil {
			return
		}
		missing, extra := diffSets(want, got)
		for _, n := range missing {
			r.fail(fmt.Sprintf("lists: '%s' does not name %s '%s' (registered in %s)", path, kind, n, source))
		}
		for _, n := range extra {
			r.fail(fmt.Sprintf("lists: '%s' names '%s', which is not registered in %s", path, n, source))
		}
		if len(missing) == 0 && len(extra) == 0 {
			r.ok(fmt.Sprintf("lists: '%s' names the %ss of %s", path, kind, source))
		}
	}
	compare(claudeMDPath, "hook", hooksJSON, hooks, listed(claudeMDPath, claudeMDHooks))
	for _, doc := range baseListDocs {
		compare(doc, "base component", levelsTOML, base, listed(doc, baseComponentList))
	}
}

func dedupSorted(list []string) []string {
	m := map[string]bool{}
	for _, s := range list {
		m[s] = true
	}
	return sortedKeys(m)
}
