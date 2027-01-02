package direction

import (
	"path"
	"regexp"
	"strings"
	"unicode/utf8"
)

// columnValues are the columns a direction point can stand in.
var columnValues = []string{"intent", "taste", "context"}

// columnField is one "*Kolom: <value>*" field and the line it stands on.
type columnField struct {
	line  int
	value string
}

// point is one direction point: a bullet, a tenet or an area, with the column fields it holds.
type point struct {
	path   string
	line   int
	name   string
	fields []columnField
	anchor bool // a field stands at the start of the point
}

var idPrefix = regexp.MustCompile(`^\*\*[A-Z]\d+\*\* ?`)

// fieldPattern is the field with the label alternation of the vocabulary, optionally anchored.
func fieldPattern(v *vocab, anchored bool) *regexp.Regexp {
	alts := make([]string, 0, 2)
	for _, w := range v.variants("column") {
		alts = append(alts, regexp.QuoteMeta(w))
	}
	p := `\*(?:` + strings.Join(alts, "|") + `): ([^*]+)\*`
	if anchored {
		p = "^" + p
	}
	return regexp.MustCompile(p)
}

// columnFields returns the fields that stand at the start of a line of lines from..to (1-based).
func (d doc) columnFields(v *vocab, from, to int) []columnField {
	re := fieldPattern(v, true)
	var out []columnField
	for n := from; n <= to && n <= len(d.lines); n++ {
		if m := re.FindStringSubmatch(d.lines[n-1]); m != nil {
			out = append(out, columnField{n, m[1]})
		}
	}
	return out
}

// bulletPoint makes a point of a bullet; its fields are all fields in the text, anchor tells
// whether one stands right after the optional ID.
func bulletPoint(d doc, v *vocab, b bullet, name string) point {
	p := point{path: d.path, line: b.line, name: name}
	for _, m := range fieldPattern(v, false).FindAllStringSubmatch(b.text, -1) {
		p.fields = append(p.fields, columnField{b.line, m[1]})
	}
	p.anchor = fieldPattern(v, true).MatchString(idPrefix.ReplaceAllString(b.text, ""))
	return p
}

// strategyPoints lists the bullets of the policy, not-now and open sections.
func strategyPoints(d doc, v *vocab) []point {
	var ps []point
	for _, key := range []string{"policy", "not_now", "strategy_open"} {
		from, to, ok := d.section(v, key)
		if !ok {
			continue
		}
		for _, b := range d.bullets(from, to) {
			name := `beleidspunt "` + firstRunes(b.text, 40) + `"`
			if m := idPrefix.FindString(b.text); m != "" {
				name = strings.Trim(strings.TrimSpace(m), "*")
			}
			ps = append(ps, bulletPoint(d, v, b, name))
		}
	}
	return ps
}

func firstRunes(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// tenetPoints lists every tenet that has not lapsed; its field stands on a line of its section.
func tenetPoints(d doc, v *vocab) []point {
	var ps []point
	hs := d.heads()
	for i, h := range hs {
		m := tenetHead.FindStringSubmatch("## " + h.text)
		if m == nil || strings.Contains(m[2], "(vervallen)") {
			continue
		}
		to := len(d.lines)
		if i+1 < len(hs) {
			to = hs[i+1].line - 1
		}
		fs := d.columnFields(v, h.line+1, to)
		ps = append(ps, point{path: d.path, line: h.line, name: "uitgangspunt " + m[1], fields: fs, anchor: len(fs) > 0})
	}
	return ps
}

// areaPoint is the area file as one point; its field stands before the first ## heading.
func areaPoint(d doc, v *vocab) point {
	to := len(d.lines)
	if hs := d.heads(); len(hs) > 0 {
		to = hs[0].line - 1
	}
	fs := d.columnFields(v, 1, to)
	return point{path: d.path, line: 1, name: "area " + strings.TrimSuffix(path.Base(d.path), ".md"), fields: fs, anchor: len(fs) > 0}
}

// collectPoints lists the points of every direction document.
func collectPoints(r *run) []point {
	var ps []point
	for _, d := range r.docs {
		switch d.path {
		case r.cfg.Paths.Strategy:
			ps = append(ps, strategyPoints(d, r.v)...)
		case r.cfg.Paths.Tenets:
			ps = append(ps, tenetPoints(d, r.v)...)
		case r.cfg.Paths.TasteStrategy, r.cfg.Paths.ContextStrategy:
			// Outside the column check: these strategies name no column of their own.
		default:
			ps = append(ps, areaPoint(d, r.v))
		}
	}
	return ps
}

// checkColumns wants a valid column on every direction point, but only once any document
// carries a field; a repo without fields is not checked.
func checkColumns(r *run) {
	ps := collectPoints(r)
	carries := false
	for _, p := range ps {
		carries = carries || len(p.fields) > 0
	}
	if !carries {
		return
	}
	for _, p := range ps {
		if msg := columnProblem(p); msg != "" {
			r.add(p.path, p.line, "%s %s", p.name, msg)
		}
	}
}

// columnProblem says what is wrong with the column of p, or "" when nothing is.
func columnProblem(p point) string {
	switch {
	case len(p.fields) > 1:
		return "heeft twee kolommen"
	case len(p.fields) == 0 || !p.anchor:
		return "heeft geen kolom"
	case !isColumn(p.fields[0].value):
		return "heeft een onbekende kolom " + p.fields[0].value + " (intent, taste of context)"
	}
	return ""
}

func isColumn(s string) bool {
	for _, c := range columnValues {
		if s == c {
			return true
		}
	}
	return false
}
