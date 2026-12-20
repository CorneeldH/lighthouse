package checkinstr

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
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
	missing = subtract(want, got)
	extra = subtract(got, want)
	return missing, extra
}

// subtract is the sorted names of a that b lacks.
func subtract(a, b []string) []string {
	have := map[string]bool{}
	for _, s := range b {
		have[s] = true
	}
	var out []string
	for _, s := range a {
		if !have[s] {
			out = append(out, s)
		}
	}
	sort.Strings(out)
	return out
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// listsSource reads and parses the pack: its hook names and its base components. ok is false
// when it has already reported why not.
func listsSource(rp *repo, r *report) (hooks, base []string, ok bool) {
	hooksData, err := os.ReadFile(rp.root + "/" + hooksJSON)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s cannot be read: %v", hooksJSON, err))
		return nil, nil, false
	}
	if hooks, err = packHooks(hooksData); err != nil {
		r.fail(fmt.Sprintf("lists: %s is not valid: %v", hooksJSON, err))
		return nil, nil, false
	}
	levelsData, err := os.ReadFile(rp.root + "/" + levelsTOML)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s cannot be read: %v", levelsTOML, err))
		return nil, nil, false
	}
	file, err := levels.Parse(levelsData)
	if err != nil {
		r.fail(fmt.Sprintf("lists: %s is not valid: %v", levelsTOML, err))
		return nil, nil, false
	}
	return hooks, dedupSorted(file.Base), true
}

// listedNames is what the document at path lists, by extract; nil after a FAIL when it cannot
// be read or has no list.
func listedNames(rp *repo, r *report, path string, extract func(string) []string) []string {
	data, err := os.ReadFile(rp.root + "/" + path)
	if err != nil {
		r.fail(fmt.Sprintf("lists: '%s' cannot be read: %v", path, err))
		return nil
	}
	names := extract(string(data))
	if len(names) == 0 {
		r.fail(fmt.Sprintf("lists: '%s' has no list to check", path))
	}
	return names
}

// compareList reports the difference between what the pack has and what the document lists.
func compareList(r *report, path, kind, source string, want, got []string) {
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

func checkLists(rp *repo, r *report) {
	for _, p := range []string{hooksJSON, levelsTOML} {
		if !isFile(rp.root + "/" + p) {
			r.skip(fmt.Sprintf("lists: %s does not exist, so the lists cannot be checked here", p))
			return
		}
	}
	hooks, base, ok := listsSource(rp, r)
	if !ok {
		return
	}
	compareList(r, claudeMDPath, "hook", hooksJSON, hooks, listedNames(rp, r, claudeMDPath, claudeMDHooks))
	for _, doc := range baseListDocs {
		compareList(r, doc, "base component", levelsTOML, base, listedNames(rp, r, doc, baseComponentList))
	}
	checkPrevents(rp, r)
}

// levelsDoc is the document that carries the prevents texts of the packs.
const levelsDoc = "docs/levels.md"

// checkPrevents checks every pack/*/levels.toml: each component and flag has a [prevents]
// sentence, [prevents] names nothing the pack lacks, and docs/levels.md carries each sentence
// literally.
func checkPrevents(rp *repo, r *report) {
	files := packLevelsFiles(rp.root)
	if len(files) == 0 {
		r.skip("lists: there is no pack/*/levels.toml, so the prevents texts cannot be checked here")
		return
	}
	doc, err := os.ReadFile(rp.root + "/" + levelsDoc)
	if err != nil {
		r.fail(fmt.Sprintf("lists: '%s' cannot be read: %v", levelsDoc, err))
		return
	}
	sort.Strings(files)
	for _, path := range files {
		rel := strings.TrimPrefix(path, rp.root+string(filepath.Separator))
		file, err := parseLevels(path)
		if err != nil {
			r.fail(fmt.Sprintf("lists: %s cannot be parsed: %v", rel, err))
			continue
		}
		problems := preventsProblems(rel, file, string(doc))
		for _, p := range problems {
			r.fail(p)
		}
		if len(problems) == 0 {
			r.ok(fmt.Sprintf("lists: '%s' carries the prevents text of %s", levelsDoc, rel))
		}
	}
}

// packLevelsFiles lists pack/*/levels.toml under root. It reads the directory instead of using
// filepath.Glob: a root with a backslash in it (a TMPDIR like "lh link\x") is read by Glob as an
// escape and then matches nothing.
func packLevelsFiles(root string) []string {
	entries, _ := os.ReadDir(filepath.Join(root, "pack"))
	var files []string
	for _, e := range entries {
		path := filepath.Join(root, "pack", e.Name(), "levels.toml")
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			files = append(files, path)
		}
	}
	return files
}

func parseLevels(path string) (levels.File, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return levels.File{}, err
	}
	return levels.Parse(data)
}

// preventsProblems is what is wrong between the [prevents] of one pack file and the document.
func preventsProblems(rel string, file levels.File, doc string) []string {
	components, flags := file.Names()
	known := append(components, flags...)
	var out []string
	for _, name := range known {
		text, has := file.Prevents[name]
		switch {
		case !has || text == "":
			out = append(out, fmt.Sprintf("lists: '%s' has no prevents for '%s'", rel, name))
		case !strings.Contains(doc, text):
			out = append(out, fmt.Sprintf("lists: '%s' does not contain the prevents text of '%s' (%s)", levelsDoc, name, rel))
		}
	}
	for _, name := range sortedKeysOf(file.Prevents) {
		if !slices.Contains(known, name) {
			out = append(out, fmt.Sprintf("lists: '%s' has prevents for '%s', which the pack does not have", rel, name))
		}
	}
	return out
}

func sortedKeysOf(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func dedupSorted(list []string) []string {
	m := map[string]bool{}
	for _, s := range list {
		m[s] = true
	}
	return sortedKeys(m)
}
