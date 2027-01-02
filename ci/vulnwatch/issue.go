package main

import (
	"fmt"
	"regexp"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

const marker = "<!-- lighthouse-vulnwatch -->"

const issueTitle = "Bekende kwetsbaarheden in wat lighthouse uitbrengt"

const intro = "`govulncheck` vindt bekende kwetsbaarheden die de code van lighthouse bereikt. " +
	"De Go-database geeft geen ernst mee: beoordeel per regel of dit spoed is volgens de regel in #1308. " +
	"Dit issue wordt dagelijks bijgewerkt en sluit vanzelf als beide scans schoon zijn. " +
	"Sluit je het zelf, dan komt het pas terug als er een andere kwetsbaarheid bij komt."

const criteria = "### Acceptatiecriteria\n\n" +
	"- [ ] `main` heeft geen bereikbare bekende kwetsbaarheid meer.\n" +
	"- [ ] De laatste release heeft geen bereikbare bekende kwetsbaarheid meer.\n"

var keysRe = regexp.MustCompile(`<!-- lighthouse-vulnwatch-keys:([^>]*?)-->`)

// State is what one run knows.
type State struct {
	Findings   []Finding
	Unchecked  []string // targets with a scan that could not run
	ReleaseTag string   // "" when unknown
}

// Kind is the sort of action decide returns.
type Kind int

// The kinds of action.
const (
	None Kind = iota
	Create
	Update
	Close
)

// Action is what the run must do with the rolling issue.
type Action struct {
	Kind    Kind
	Number  int    // Update, Close
	Title   string // Create
	Body    string // Create, Update, Close
	Comment string // Update: only with new keys; Close: always
	Reason  string // one English log line, always filled
}

// ownIssues keeps the issues opened by bot (case-insensitive), newest first.
func ownIssues(found []forge.Item, bot string) []forge.Item {
	var out []forge.Item
	for _, it := range found {
		if !it.IsPR && strings.EqualFold(it.Author, bot) {
			out = append(out, it)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Number > out[j].Number })
	return out
}

// keysOf reads the keys line of a body.
func keysOf(body string) map[string]bool {
	keys := map[string]bool{}
	if m := keysRe.FindStringSubmatch(body); m != nil {
		for _, k := range strings.Fields(m[1]) {
			keys[k] = true
		}
	}
	return keys
}

// render writes the issue body for s.
func render(s State) string {
	keys := make([]string, 0, len(s.Findings))
	for _, f := range s.Findings {
		keys = append(keys, f.Key())
	}
	sort.Strings(keys)
	var b strings.Builder
	b.WriteString(marker + "\n")
	fmt.Fprintf(&b, "<!-- lighthouse-vulnwatch-keys: %s -->\n\n", strings.Join(keys, " "))
	b.WriteString(intro + "\n\n")
	if len(s.Unchecked) > 0 {
		fmt.Fprintf(&b, "Niet gecontroleerd in deze run: %s.\n\n", strings.Join(s.Unchecked, ", "))
	}
	b.WriteString("| Advisory | Samenvatting | Pakket | Waar | Gevonden | Opgelost in |\n|---|---|---|---|---|---|\n")
	for _, f := range s.Findings {
		b.WriteString(row(f, s.ReleaseTag))
	}
	b.WriteString("\n" + criteria)
	return b.String()
}

// row writes one table row.
func row(f Finding, tag string) string {
	fixed := f.Fixed
	if fixed == "" {
		fixed = "geen fix"
	}
	summary := strings.ReplaceAll(strings.Join(strings.Fields(f.Summary), " "), "|", `\|`)
	return fmt.Sprintf("| [%s](https://pkg.go.dev/vuln/%s) | %s | %s | %s | %s | %s |\n",
		f.ID, f.ID, summary, strings.Join(f.Packages, ", "), where(f, tag), f.Found, fixed)
}

// where names the place of a finding: "main" or the release tag.
func where(f Finding, tag string) string {
	if f.Target == "main" {
		return "main"
	}
	if tag == "" {
		return "release"
	}
	return tag
}

// newest returns the first issue in own (newest first) with the given state, or nil.
func newest(own []forge.Item, state string) *forge.Item {
	for i := range own {
		if own[i].State == state {
			return &own[i]
		}
	}
	return nil
}

// decide picks the one action for this run; first matching rule wins.
func decide(own []forge.Item, s State) Action {
	open, closed := newest(own, "open"), newest(own, "closed")
	if len(s.Unchecked) > 0 && (open != nil || len(s.Findings) == 0) {
		return Action{Kind: None, Reason: "a scan could not run; leave the issue as it is"}
	}
	if len(s.Findings) == 0 {
		return decideClean(open, closed, s)
	}
	if open != nil {
		return decideOpen(open, s)
	}
	return decideNoOpen(closed, s)
}

// decideClean handles a run without findings.
func decideClean(open, closed *forge.Item, s State) Action {
	body := render(s)
	switch {
	case open != nil:
		return Action{Kind: Close, Number: open.Number, Body: body, Comment: "Beide scans zijn schoon.", Reason: "both scans clean, close #" + fmt.Sprint(open.Number)}
	case closed != nil && len(keysOf(closed.Body)) > 0:
		return Action{Kind: Update, Number: closed.Number, Body: body, Reason: "both scans clean, reset keys of closed #" + fmt.Sprint(closed.Number)}
	}
	return Action{Kind: None, Reason: "both scans clean, nothing open"}
}

// decideOpen handles findings while an issue is open.
func decideOpen(open *forge.Item, s State) Action {
	body := render(s)
	if open.Body == body {
		return Action{Kind: None, Reason: fmt.Sprintf("#%d is up to date", open.Number)}
	}
	comment := ""
	if added := newFindings(keysOf(open.Body), s); len(added) > 0 {
		comment = "Nieuw: " + strings.Join(added, ", ")
	}
	return Action{Kind: Update, Number: open.Number, Body: body, Comment: comment, Reason: fmt.Sprintf("update #%d", open.Number)}
}

// newFindings names the findings of s whose key is not in known, as "<ID> (<where>)".
func newFindings(known map[string]bool, s State) []string {
	var out []string
	for _, f := range s.Findings {
		if !known[f.Key()] {
			out = append(out, fmt.Sprintf("%s (%s)", f.ID, where(f, s.ReleaseTag)))
		}
	}
	return out
}

// decideNoOpen handles findings while no issue is open.
func decideNoOpen(closed *forge.Item, s State) Action {
	if closed != nil && len(newFindings(keysOf(closed.Body), s)) == 0 {
		return Action{Kind: None, Reason: fmt.Sprintf("declined in #%d", closed.Number)}
	}
	return Action{Kind: Create, Title: issueTitle, Body: render(s), Reason: "create the rolling issue"}
}
