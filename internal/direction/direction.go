// Package direction checks the shape of the direction documents of a repo: the strategy, the
// tenets and one area file per area label. It checks form only, never whether the content is wise.
package direction

import (
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/labels"
)

var (
	notNowID    = regexp.MustCompile(`^\*\*N(\d+)\*\*`)
	strategyID  = regexp.MustCompile(`^\*\*S(\d+)\*\*`)
	openID      = regexp.MustCompile(`^\*\*O(\d+)\*\*`)
	anyNotNowID = regexp.MustCompile(`\*\*N\d+[a-z]*\*\*`)
	anyStratID  = regexp.MustCompile(`\*\*S\d+[a-z]*\*\*`)
	anyOpenID   = regexp.MustCompile(`\*\*O\d+[a-z]*\*\*`)
	tenetHead   = regexp.MustCompile(`^## ([A-Z])\. (.+)$`)
	linkRe      = regexp.MustCompile(`\]\(([^)#]+)(#[^)]*)?\)`)
	targetRe    = regexp.MustCompile(`→ ([a-z][a-z0-9-]*)`)
)

// Heading keys of .lighthouse/headings.toml, in the order a document wants them.
var (
	areaKeys     = []string{"area_crux", "policy", "not_now"}
	strategyKeys = []string{"strategy_diagnosis", "strategy_audience", "policy", "not_now", "strategy_open", "strategy_roadmap"}
)

// vocab is the headings table of the repo plus the language of [project] language; it turns a
// key into its variants. Reading accepts every variant.
type vocab struct {
	table    *config.HeadingsTable
	language string
	err      error // first lookup error, reported once
}

func (v *vocab) variants(key string) []string {
	out, err := v.table.Variants(key)
	if err != nil && v.err == nil {
		v.err = err
	}
	return out
}

// matches is whether text equals a variant of key.
func (v *vocab) matches(key, text string) bool {
	for _, w := range v.variants(key) {
		if text == w {
			return true
		}
	}
	return false
}

// names is the variants of key as "a / b", for a message.
func (v *vocab) names(key string) string { return strings.Join(v.variants(key), " / ") }

type finding struct {
	path string
	line int
	msg  string
}

type heading struct {
	text string
	line int
}

// doc is a markdown file split into lines; fenced code is blanked so no rule reads it.
type doc struct {
	path  string
	lines []string
}

func (d doc) heads() []heading {
	var hs []heading
	for i, l := range d.lines {
		if strings.HasPrefix(l, "## ") {
			hs = append(hs, heading{strings.TrimSpace(l[3:]), i + 1})
		}
	}
	return hs
}

// section returns the line numbers (1-based) of the lines after the "## name" heading up to the next one.
func (d doc) section(v *vocab, key string) (from, to int, ok bool) {
	for i, l := range d.lines {
		if ok && strings.HasPrefix(l, "## ") {
			return from, i, true
		}
		if strings.HasPrefix(l, "## ") && v.matches(key, strings.TrimSpace(l[3:])) {
			from, ok = i+2, true
		}
	}
	return from, len(d.lines), ok
}

// bullet is a top-level "- " line with its continuation lines.
type bullet struct {
	line int
	text string
}

func (d doc) bullets(from, to int) []bullet {
	return d.items(from, to, func(l string) (string, bool) { return strings.CutPrefix(l, "- ") })
}

// numbered is the top-level "1. " lines of the lines from..to with their continuation lines.
func (d doc) numbered(from, to int) []bullet {
	return d.items(from, to, func(l string) (string, bool) {
		i := 0
		for i < len(l) && l[i] >= '0' && l[i] <= '9' {
			i++
		}
		if i == 0 || !strings.HasPrefix(l[i:], ". ") {
			return "", false
		}
		return l[i+2:], true
	})
}

// items collects the lines that start a list item (start says so and returns the text after the
// marker) with their continuation lines; a blank line or a heading closes the open item.
func (d doc) items(from, to int, start func(string) (string, bool)) []bullet {
	var bs []bullet
	for n := from; n <= to; n++ {
		l := d.lines[n-1]
		if text, ok := start(l); ok {
			bs = append(bs, bullet{n, text})
			continue
		}
		switch {
		case strings.TrimSpace(l) == "" || strings.HasPrefix(l, "#"):
			bs = append(bs, bullet{}) // closes the open bullet
		case len(bs) > 0 && bs[len(bs)-1].line != 0:
			bs[len(bs)-1].text += " " + strings.TrimSpace(l)
		}
	}
	var out []bullet
	for _, b := range bs {
		if b.line != 0 {
			out = append(out, b)
		}
	}
	return out
}

func readDoc(root, rel string) (doc, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return doc{}, err
	}
	lines := strings.Split(string(b), "\n")
	fenced := false
	for i, l := range lines {
		if strings.HasPrefix(strings.TrimSpace(l), "```") {
			fenced = !fenced
			lines[i] = ""
			continue
		}
		if fenced {
			lines[i] = ""
		}
	}
	return doc{rel, lines}, nil
}

// repoPaths is the part of lighthouse.toml this package reads: [paths], [labels] area_prefix and
// [project] language, and [forge] default_branch.
type repoPaths struct {
	Language string
	Paths    struct{ Labels, Tenets, Areas, Strategy, TasteStrategy, ContextStrategy string }
	Labels   struct{ AreaPrefix string }
	Forge    struct{ DefaultBranch string }
}

// readPaths decodes lighthouse.toml of root; a missing file is an empty config.
func readPaths(root string) (repoPaths, error) {
	var raw struct {
		Project struct {
			Language string `toml:"language"`
		} `toml:"project"`
		Paths struct {
			Labels          string `toml:"labels"`
			Tenets          string `toml:"tenets"`
			Areas           string `toml:"areas"`
			Strategy        string `toml:"strategy"`
			TasteStrategy   string `toml:"taste_strategy"`
			ContextStrategy string `toml:"context_strategy"`
		} `toml:"paths"`
		Labels struct {
			AreaPrefix string `toml:"area_prefix"`
		} `toml:"labels"`
		Forge struct {
			DefaultBranch string `toml:"default_branch"`
		} `toml:"forge"`
	}
	var out repoPaths
	if _, err := toml.DecodeFile(filepath.Join(root, "lighthouse.toml"), &raw); err != nil && !errors.Is(err, os.ErrNotExist) {
		return out, err
	}
	out.Language = raw.Project.Language
	if out.Language == "" {
		out.Language = "en"
	}
	out.Paths.Labels, out.Paths.Tenets, out.Paths.Areas, out.Paths.Strategy = raw.Paths.Labels, raw.Paths.Tenets, raw.Paths.Areas, raw.Paths.Strategy
	out.Paths.TasteStrategy, out.Paths.ContextStrategy = raw.Paths.TasteStrategy, raw.Paths.ContextStrategy
	out.Labels.AreaPrefix = raw.Labels.AreaPrefix
	out.Forge.DefaultBranch = raw.Forge.DefaultBranch
	return out, nil
}

// CheckConfig reports a lighthouse.toml of root that cannot be parsed; a missing one is fine.
func CheckConfig(root string) error {
	_, err := readPaths(root)
	return err
}

// run is the state of one Check: the findings so far, the documents read and the vocabulary.
type run struct {
	root string
	cfg  repoPaths
	v    *vocab
	fs   []finding
	docs []doc
}

// add records a finding; it is the add callback of the check functions.
func (r *run) add(p string, line int, format string, a ...any) {
	r.fs = append(r.fs, finding{p, line, fmt.Sprintf(format, a...)})
}

// read reads the document at rel, or records why it cannot be read.
func (r *run) read(key, rel string) (doc, bool) {
	if rel == "" {
		r.add("lighthouse.toml", 1, "%s is niet gezet", key)
		return doc{}, false
	}
	d, err := readDoc(r.root, rel)
	if err != nil {
		r.add(rel, 1, "%s: kan niet lezen: %v", key, err)
		return doc{}, false
	}
	r.docs = append(r.docs, d)
	return d, true
}

// Check checks the direction documents named in the lighthouse.toml of root and returns every
// error at once as "path:line: message", sorted; empty means the shape is right.
func Check(root string) []string {
	r := &run{root: root}
	cfg, err := readPaths(root)
	if err != nil {
		r.add("lighthouse.toml", 1, "kan niet laden: %v", err)
		return render(r.fs)
	}
	if cfg.Paths.Strategy == "" && cfg.Paths.Tenets == "" && cfg.Paths.Areas == "" {
		return nil // opt-out: the repo wants no direction documents
	}
	table, err := config.LoadHeadingsFile(filepath.Join(root, ".lighthouse", "headings.toml"))
	if err != nil {
		r.add(".lighthouse/headings.toml", 1, "kan niet laden: %v", err)
		return render(r.fs)
	}
	r.cfg = cfg
	r.v = &vocab{table: table, language: cfg.Language}

	r.checkStrategies()
	if d, ok := r.read("paths.tenets", cfg.Paths.Tenets); ok {
		checkTenets(d, r.v, r.add)
	}
	r.checkAreas()
	checkColumns(r)
	for _, d := range r.docs {
		checkLinks(root, d, r.add)
	}
	if r.v.err != nil {
		r.add(".lighthouse/headings.toml", 1, "kop-sleutel ontbreekt: %v", r.v.err)
	}
	return render(r.fs)
}

// checkStrategies checks the strategy and, when set, the taste and context strategy.
func (r *run) checkStrategies() {
	r.checkStrategy("paths.strategy", r.cfg.Paths.Strategy)
	for _, k := range []struct{ key, rel string }{{"paths.taste_strategy", r.cfg.Paths.TasteStrategy}, {"paths.context_strategy", r.cfg.Paths.ContextStrategy}} {
		if k.rel != "" {
			r.checkStrategy(k.key, k.rel)
		}
	}
}

// checkStrategy reads the strategy document at rel and checks its headings and its S and O IDs.
func (r *run) checkStrategy(key, rel string) {
	d, ok := r.read(key, rel)
	if !ok {
		return
	}
	checkHeadings(d, r.v, strategyKeys, r.add)
	checkNotNow(d, r.v, "not_now", strategyID, anyStratID, "S", nil, r.add)
	checkNotNow(d, r.v, "strategy_open", openID, anyOpenID, "O", nil, r.add)
}

// checkAreas checks the area files against the label taxonomy, in the order of the directory.
func (r *run) checkAreas() {
	cfg := r.cfg
	if cfg.Paths.Areas == "" {
		r.add("lighthouse.toml", 1, "paths.areas is niet gezet")
		return
	}
	entries, err := os.ReadDir(filepath.Join(r.root, filepath.FromSlash(cfg.Paths.Areas)))
	if err != nil {
		r.add(cfg.Paths.Areas, 1, "paths.areas: kan niet lezen: %v", err)
	}
	// No taxonomy is no error while there are no area files to compare with it.
	var areaNames []string
	labelsOK := false
	if hasAreaFile(entries) || (cfg.Paths.Labels != "" && cfg.Labels.AreaPrefix != "") {
		areaNames, labelsOK = areaLabels(r.root, cfg, r.add)
	}
	known := map[string]bool{}
	for _, n := range areaNames {
		known[n] = true
	}
	onDisk := r.checkAreaFiles(entries, known, labelsOK)
	if err != nil {
		return
	}
	for _, n := range areaNames {
		if !onDisk[n] {
			r.add(path.Join(cfg.Paths.Areas, n+".md"), 1, "geen bestand voor arealabel %s%s", cfg.Labels.AreaPrefix, n)
		}
	}
}

// hasAreaFile reports whether entries holds a markdown file.
func hasAreaFile(entries []os.DirEntry) bool {
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			return true
		}
	}
	return false
}

// checkAreaFiles checks each markdown file of entries and returns the names it found on disk.
func (r *run) checkAreaFiles(entries []os.DirEntry, known map[string]bool, labelsOK bool) map[string]bool {
	onDisk := map[string]bool{}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		onDisk[name] = true
		rel := path.Join(r.cfg.Paths.Areas, e.Name())
		if labelsOK && !known[name] {
			r.add(rel, 1, "geen arealabel %s%s voor dit bestand", r.cfg.Labels.AreaPrefix, name)
		}
		if d, ok := r.read("paths.areas", rel); ok {
			checkHeadings(d, r.v, areaKeys, r.add)
			checkNotNow(d, r.v, "not_now", notNowID, anyNotNowID, "N", known, r.add)
		}
	}
	return onDisk
}

// areaLabels returns the area names of the label taxonomy, and false when it cannot be read.
func areaLabels(root string, cfg repoPaths, add func(string, int, string, ...any)) ([]string, bool) {
	if cfg.Paths.Labels == "" {
		add("lighthouse.toml", 1, "paths.labels is niet gezet")
		return nil, false
	}
	if cfg.Labels.AreaPrefix == "" {
		add("lighthouse.toml", 1, "labels.area_prefix is niet gezet")
		return nil, false
	}
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(cfg.Paths.Labels)))
	if err != nil {
		add(cfg.Paths.Labels, 1, "paths.labels: kan niet lezen: %v", err)
		return nil, false
	}
	var names []string
	for _, l := range labels.ParseTaxonomy(string(b)) {
		if n, ok := strings.CutPrefix(l.Name, cfg.Labels.AreaPrefix); ok {
			names = append(names, n)
		}
	}
	return names, true
}

// checkHeadings wants exactly the ## headings of keys, in that order, each in any variant.
func checkHeadings(d doc, v *vocab, keys []string, add func(string, int, string, ...any)) {
	got := d.heads()
	for i, k := range keys {
		if i >= len(got) {
			add(d.path, len(d.lines), "kop ## %s ontbreekt%s", v.names(k), missingHint(v, k))
			return
		}
		if k == "strategy_open" && v.matches("strategy_roadmap", got[i].text) {
			add(d.path, got[i].line, "kop ## %s ontbreekt%s", v.names(k), missingHint(v, k))
			return
		}
		if !v.matches(k, got[i].text) {
			add(d.path, got[i].line, "kop ## %s waar ## %s verwacht wordt", got[i].text, v.names(k))
			return
		}
	}
	if len(got) > len(keys) {
		add(d.path, got[len(keys)].line, "extra kop ## %s", got[len(keys)].text)
	}
}

// missingHint is the text after a missing-heading finding: a heading that an existing document
// gained later says how to add it; every other key has none.
func missingHint(v *vocab, key string) string {
	if key != "strategy_open" {
		return ""
	}
	return fmt.Sprintf(" (nieuw: voeg de kop toe na ## %s; zie docs/richting.md, sectie Transition)", v.names("not_now"))
}

// checkNotNow checks the bullets of the section key (the not-now or the deliberately-open section):
// one unique ID each and, with known set, a "→ <area>" that exists.
func checkNotNow(d doc, v *vocab, key string, idRe, anyRe *regexp.Regexp, letter string, known map[string]bool, add func(string, int, string, ...any)) {
	from, to, ok := d.section(v, key)
	if !ok {
		return
	}
	seen := map[string]bool{}
	for _, b := range d.bullets(from, to) {
		m := idRe.FindStringSubmatch(b.text)
		switch {
		case m == nil:
			add(d.path, b.line, "bullet zonder ID van de vorm **%s<n>**", letter)
		case len(anyRe.FindAllString(b.text, -1)) > 1:
			add(d.path, b.line, "bullet met twee ID's")
		case seen[m[1]]:
			add(d.path, b.line, "dubbel ID %s%s", letter, m[1])
		default:
			seen[m[1]] = true
		}
		if known != nil {
			for _, t := range targetRe.FindAllStringSubmatch(b.text, -1) {
				if !known[t[1]] {
					add(d.path, b.line, "→ %s is geen area", t[1])
				}
			}
		}
	}
}

// checkTenets checks the "## <letter>. X over Y" headings and their evidence.
func checkTenets(d doc, v *vocab, add func(string, int, string, ...any)) {
	letters := map[byte]int{}
	for _, h := range d.heads() {
		m := tenetHead.FindStringSubmatch("## " + h.text)
		if m == nil {
			add(d.path, h.line, "kop ## %s heeft niet de vorm ## <letter>. X boven Y", h.text)
			continue
		}
		letter, title := m[1][0], m[2]
		if first, dup := letters[letter]; dup {
			add(d.path, h.line, "dubbele letter %c (eerst op regel %d)", letter, first)
		} else {
			letters[letter] = h.line
		}
		if n := separators(v, title); n != 1 {
			add(d.path, h.line, "kop heeft %d keer ' %s ', precies 1 verwacht", n, v.names("tenet_over"))
		}
		if strings.Contains(title, "(vervallen)") {
			continue
		}
		if links := evidenceLinks(d, v, h.line); links < 2 {
			add(d.path, h.line, "geen *%s*-regel met minstens 2 links (gevonden: %d)", v.names("tenet_evidence"), links)
		}
	}
	var max byte
	for l := range letters {
		if l > max {
			max = l
		}
	}
	for l := byte('A'); l <= max; l++ {
		if _, ok := letters[l]; !ok {
			add(d.path, 1, "letter %c ontbreekt tussen A en %c (een vervallen uitgangspunt houdt zijn letter)", l, max)
		}
	}
}

// separators counts the " <over> " separators of a tenet title: the occurrences of all variants
// together, or, when that is more than one, those of the variant of [project] language.
func separators(v *vocab, title string) int {
	all := 0
	for _, w := range v.variants("tenet_over") {
		all += strings.Count(title, " "+w+" ")
	}
	if all <= 1 {
		return all
	}
	if w, err := v.table.Heading("tenet_over", v.language); err == nil {
		return strings.Count(title, " "+w+" ")
	}
	return all
}

// evidenceLinks counts the links of the evidence line (and its continuation) of the section at line.
func evidenceLinks(d doc, v *vocab, line int) int {
	for i := line; i < len(d.lines) && !strings.HasPrefix(d.lines[i], "## "); i++ {
		for _, w := range v.variants("tenet_evidence") {
			if !strings.HasPrefix(d.lines[i], "*"+w+"*") {
				continue
			}
			n := 0
			for ; i < len(d.lines) && strings.TrimSpace(d.lines[i]) != ""; i++ {
				n += strings.Count(d.lines[i], "](")
			}
			return n
		}
	}
	return 0
}

// checkLinks wants every relative link of d to exist.
func checkLinks(root string, d doc, add func(string, int, string, ...any)) {
	dir := path.Dir(d.path)
	for i, l := range d.lines {
		for _, m := range linkRe.FindAllStringSubmatch(l, -1) {
			target := m[1]
			if strings.Contains(target, "://") || strings.HasPrefix(target, "mailto:") || path.IsAbs(target) {
				continue
			}
			if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(path.Join(dir, target)))); err != nil {
				add(d.path, i+1, "link %s wijst nergens heen", target)
			}
		}
	}
}

func render(fs []finding) []string {
	sort.SliceStable(fs, func(i, j int) bool {
		if fs[i].path != fs[j].path {
			return fs[i].path < fs[j].path
		}
		return fs[i].line < fs[j].line
	})
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		out = append(out, f.path+":"+strconv.Itoa(f.line)+": "+f.msg)
	}
	return out
}
