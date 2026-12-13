package direction

import (
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
)

var (
	refStrategy = regexp.MustCompile(`(?i:strategie|strategy)[ /]S(\d+)\b`)
	refNotNow   = regexp.MustCompile(`\b([a-z][a-z0-9-]*)\]?([ /])N(\d+)\b`)
	refTenet    = regexp.MustCompile(`\b(?i:uitgangspunt|tenet)\s+([A-Z])\b`)
	linkTarget  = regexp.MustCompile(`\]\([^)]*\)`)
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
		l = strings.ReplaceAll(linkTarget.ReplaceAllString(l, "]"), "`", "")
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
	if cfg.Paths.Strategy == "" {
		skipped = append(skipped, "paths.strategy is niet gezet: strategie/S<n> niet getoetst")
	} else {
		d, err := readDoc(root, cfg.Paths.Strategy)
		if err != nil {
			return t, nil, err
		}
		t.strategy = notNowIDs(d, v, strategyID)
	}
	if cfg.Paths.Areas == "" {
		skipped = append(skipped, "paths.areas is niet gezet: <area> N<n> niet getoetst")
	} else {
		entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(cfg.Paths.Areas)))
		if err != nil {
			return t, nil, err
		}
		t.areas = map[string]map[string]bool{}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			d, err := readDoc(root, path.Join(cfg.Paths.Areas, e.Name()))
			if err != nil {
				return t, nil, err
			}
			t.areas[strings.TrimSuffix(e.Name(), ".md")] = notNowIDs(d, v, notNowID)
		}
	}
	if cfg.Paths.Tenets == "" {
		skipped = append(skipped, "paths.tenets is niet gezet: uitgangspunt <letter> niet getoetst")
	} else {
		d, err := readDoc(root, cfg.Paths.Tenets)
		if err != nil {
			return t, nil, err
		}
		t.tenets = map[string]bool{}
		for _, h := range d.heads() {
			if m := tenetHead.FindStringSubmatch("## " + h.text); m != nil {
				t.tenets[m[1]] = strings.Contains(m[2], "(vervallen)")
			}
		}
	}
	return t, skipped, nil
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
	if t.strategy != nil {
		for _, m := range refStrategy.FindAllStringSubmatch(l, -1) {
			if !t.strategy[m[1]] {
				report("verwijst naar strategie/S%s, dat niet bestaat", m[1])
			}
		}
	}
	if t.areas != nil {
		for _, m := range refNotNow.FindAllStringSubmatch(l, -1) {
			area, sep, n := m[1], m[2], m[3]
			ids, known := t.areas[area]
			switch {
			case !known && sep == "/":
				report("verwijst naar %s/N%s, maar %s is geen area", area, n, area)
			case known && !ids[n]:
				report("verwijst naar %s N%s, dat niet bestaat", area, n)
			}
		}
	}
	if t.tenets != nil {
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
}
