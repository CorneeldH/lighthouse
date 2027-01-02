package direction

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
)

var (
	refStrategy = regexp.MustCompile(`(?i:strategie|strategy)[ /]S(\d+)\b`)
	refNotNow   = regexp.MustCompile(`\b([A-Za-z][A-Za-z0-9_.-]*)\]?([ /])N(\d+)\b`)
	refTenet    = regexp.MustCompile(`\b(?i:uitgangspunt|tenet)\s+([A-Z])\b`)
	linkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
	bareURL     = regexp.MustCompile(`<https?://[^>]*>|https?://\S+`)
	idToken     = regexp.MustCompile(`^[A-Z]\d+$`)
)

// refTargets is what a spec can point at: S numbers, N numbers per area and tenet letters. A nil
// map means the document that holds them is not set, so that kind of reference is skipped.
type refTargets struct {
	strategy map[string]bool
	areas    map[string]map[string]bool
	tenets   map[string]bool // letter -> lapsed
}

// CheckRefs checks the direction IDs that file (relative to root, or absolute inside it) cites:
// "strategie/S<n>", "<area> N<n>" or "<area>/N<n>" and "uitgangspunt <letter>". Findings are
// "path:line: message", sorted. skipped has one line per direction path that is not set, whose
// references could not be checked. err is an unreadable lighthouse.toml, headings or file.
func CheckRefs(root, file string) (findings, skipped []string, err error) {
	rel, err := repoRelative(root, file)
	if err != nil {
		return nil, nil, err
	}
	cfg, err := readPaths(root)
	if err != nil {
		return nil, nil, fmt.Errorf("lighthouse.toml: %w", err)
	}
	table, err := config.LoadHeadingsFile(filepath.Join(root, ".lighthouse", "headings.toml"))
	if err != nil {
		return nil, nil, fmt.Errorf(".lighthouse/headings.toml: %w", err)
	}
	v := &vocab{table: table, language: cfg.Language}
	t, skipped, err := loadRefTargets(root, cfg, v)
	if err != nil {
		return nil, nil, err
	}
	d, err := readDoc(root, rel)
	if err != nil {
		return nil, nil, err
	}
	var fs []finding
	add := func(line int, format string, a ...any) {
		fs = append(fs, finding{rel, line, fmt.Sprintf(format, a...)})
	}
	for i, l := range d.lines {
		l = strings.ReplaceAll(bareURL.ReplaceAllString(linkTarget.ReplaceAllString(l, "]"), ""), "`", "")
		t.scanLine(l, func(format string, a ...any) { add(i+1, format, a...) })
	}
	if v.err != nil {
		return nil, nil, fmt.Errorf(".lighthouse/headings.toml: %w", v.err)
	}
	return render(fs), skipped, nil
}

// repoRelative makes file relative to root with forward slashes; a path outside root is an error.
func repoRelative(root, file string) (string, error) {
	rel := file
	if filepath.IsAbs(file) {
		r, err := filepath.Rel(root, file)
		if err != nil {
			return "", err
		}
		rel = r
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", fmt.Errorf("%s ligt buiten de repo %s", file, root)
	}
	return rel, nil
}

// loadRefTargets reads the documents that are set and lists one skipped line per path that is not.
func loadRefTargets(root string, cfg repoPaths, v *vocab) (t refTargets, skipped []string, err error) {
	steps := []struct {
		path, skip string
		load       func() error
	}{
		{cfg.Paths.Strategy, "paths.strategy is niet gezet: strategie/S<n> niet getoetst", func() (err error) {
			t.strategy, err = loadStrategyIDs(root, cfg.Paths.Strategy, v)
			return err
		}},
		{cfg.Paths.Areas, "paths.areas is niet gezet: <area> N<n> niet getoetst", func() (err error) {
			t.areas, err = loadAreaIDs(root, cfg.Paths.Areas, v)
			return err
		}},
		{cfg.Paths.Tenets, "paths.tenets is niet gezet: uitgangspunt <letter> niet getoetst", func() (err error) {
			t.tenets, err = loadTenets(root, cfg.Paths.Tenets)
			return err
		}},
	}
	for _, s := range steps {
		if s.path == "" {
			skipped = append(skipped, s.skip)
		} else if err := s.load(); err != nil {
			return t, nil, err
		}
	}
	return t, skipped, nil
}

func loadStrategyIDs(root, rel string, v *vocab) (map[string]bool, error) {
	d, err := readDoc(root, rel)
	if err != nil {
		return nil, err
	}
	return notNowIDs(d, v, strategyID), nil
}

// loadAreaIDs maps each area file name (without .md) to its N numbers.
func loadAreaIDs(root, dir string, v *vocab) (map[string]map[string]bool, error) {
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		return nil, err
	}
	areas := map[string]map[string]bool{}
	for _, e := range entries {
		name, ok := strings.CutSuffix(e.Name(), ".md")
		if e.IsDir() || !ok {
			continue
		}
		d, err := readDoc(root, path.Join(dir, e.Name()))
		if err != nil {
			return nil, err
		}
		areas[name] = notNowIDs(d, v, notNowID)
	}
	return areas, nil
}

// loadTenets maps each tenet letter to whether it has lapsed.
func loadTenets(root, rel string) (map[string]bool, error) {
	d, err := readDoc(root, rel)
	if err != nil {
		return nil, err
	}
	return tenetLetters(d), nil
}

// tenetLetters maps each tenet letter of d to whether it has lapsed.
func tenetLetters(d doc) map[string]bool {
	tenets := map[string]bool{}
	for _, h := range d.heads() {
		if m := tenetHead.FindStringSubmatch("## " + h.text); m != nil {
			tenets[m[1]] = strings.Contains(m[2], "(vervallen)")
		}
	}
	return tenets
}

// notNowIDs is the numbers of the bullets of the not-now section of d that start with idRe.
func notNowIDs(d doc, v *vocab, idRe *regexp.Regexp) map[string]bool {
	ids := map[string]bool{}
	from, to, ok := d.section(v, "not_now")
	if !ok {
		return ids
	}
	for _, b := range d.bullets(from, to) {
		if m := idRe.FindStringSubmatch(b.text); m != nil {
			ids[m[1]] = true
		}
	}
	return ids
}

// scanLine reports every reference of one masked line that does not hold.
func (t refTargets) scanLine(l string, report func(string, ...any)) {
	t.scanStrategy(l, report)
	t.scanAreas(l, report)
	t.scanTenets(l, report)
}

func (t refTargets) scanStrategy(l string, report func(string, ...any)) {
	if t.strategy == nil {
		return
	}
	for _, m := range refStrategy.FindAllStringSubmatch(l, -1) {
		if !t.strategy[m[1]] {
			report("verwijst naar strategie/S%s, dat niet bestaat", m[1])
		}
	}
}

func (t refTargets) scanAreas(l string, report func(string, ...any)) {
	if t.areas == nil {
		return
	}
	for _, m := range refNotNow.FindAllStringSubmatch(l, -1) {
		area, sep, n := m[1], m[2], m[3]
		ids, known := t.areas[area]
		switch {
		case !known && idToken.MatchString(area):
			// a combined ID such as S9/N5, not an area
		case !known && sep == "/":
			report("verwijst naar %s/N%s, maar %s is geen area", area, n, area)
		case known && !ids[n]:
			report("verwijst naar %s N%s, dat niet bestaat", area, n)
		}
	}
}

func (t refTargets) scanTenets(l string, report func(string, ...any)) {
	if t.tenets == nil {
		return
	}
	for _, m := range refTenet.FindAllStringSubmatch(l, -1) {
		lapsed, known := t.tenets[m[1]]
		switch {
		case !known:
			report("uitgangspunt %s bestaat niet", m[1])
		case lapsed:
			report("uitgangspunt %s is vervallen", m[1])
		}
	}
}

// DocIDs is the direction IDs that the document rel (relative to root) holds, in the form a
// reference cites them, sorted: "strategie/S<n>" for kind "strategy", "<area>/N<n>" for kind "area"
// (the area is the file name without .md) and "uitgangspunt <letter>" for kind "tenets", a lapsed
// tenet left out. The rules are those of CheckRefs. An unknown kind or an unreadable file is an error.
func DocIDs(root, kind, rel string) ([]string, error) {
	cfg, err := readPaths(root)
	if err != nil {
		return nil, fmt.Errorf("lighthouse.toml: %w", err)
	}
	table, err := config.LoadHeadingsFile(filepath.Join(root, ".lighthouse", "headings.toml"))
	if err != nil {
		return nil, fmt.Errorf(".lighthouse/headings.toml: %w", err)
	}
	v := &vocab{table: table, language: cfg.Language}
	d, err := readDoc(root, rel)
	if err != nil {
		return nil, err
	}
	var ids []string
	switch kind {
	case "strategy":
		ids = prefixed("strategie/S", notNowIDs(d, v, strategyID))
	case "area":
		ids = prefixed(strings.TrimSuffix(path.Base(rel), ".md")+"/N", notNowIDs(d, v, notNowID))
	case "tenets":
		for letter, lapsed := range tenetLetters(d) {
			if !lapsed {
				ids = append(ids, "uitgangspunt "+letter)
			}
		}
	default:
		return nil, fmt.Errorf("unknown direction document kind %q", kind)
	}
	if v.err != nil {
		return nil, fmt.Errorf(".lighthouse/headings.toml: %w", v.err)
	}
	sort.Strings(ids)
	return ids, nil
}

func prefixed(prefix string, nums map[string]bool) []string {
	var out []string
	for n := range nums {
		out = append(out, prefix+n)
	}
	return out
}
