package issuecontradictions

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// The candidate types of the result format (pack/core/skills/issue-contradictions/SKILL.md).
const (
	typeMissingRelation = "missing-relation"
	typeOpposite        = "opposite"
	typeSuperseded      = "superseded"
	typeDuplicate       = "duplicate"
)

var candidateTypes = []string{typeMissingRelation, typeOpposite, typeSuperseded, typeDuplicate}

// quoted is one issue of a candidate with its literal quote.
type quoted struct {
	Number int    `json:"number"`
	Quote  string `json:"quote"`
}

// candidate is one reported contradiction.
type candidate struct {
	Type    string   `json:"type"`
	Issues  []quoted `json:"issues"`
	Summary string   `json:"summary"`
}

// result is the result file the agent writes.
type result struct {
	Candidates []candidate `json:"candidates"`
}

// key is "<sorted numbers, comma separated>|<type>": the same pair of issues with the same type
// is the same candidate, in whatever order the agent names them.
func (c candidate) key() string {
	nums := make([]int, len(c.Issues))
	for i, q := range c.Issues {
		nums[i] = q.Number
	}
	slices.Sort(nums)
	parts := make([]string, len(nums))
	for i, n := range nums {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ",") + "|" + c.Type
}

// parseResult decodes the result file strictly (no other keys, no trailing data) and checks the
// shape of every candidate. It does not read the forge: quoteErrors does.
func parseResult(b []byte) (result, error) {
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.DisallowUnknownFields()
	var r result
	if err := dec.Decode(&r); err != nil {
		return result{}, fmt.Errorf("%s: %w", resultPath, err)
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return result{}, fmt.Errorf("%s: data after the JSON object", resultPath)
	}
	if r.Candidates == nil {
		return result{}, fmt.Errorf("%s: no candidates list", resultPath)
	}
	var errs []error
	seen := map[string]bool{}
	for i, c := range r.Candidates {
		errs = append(errs, shapeErrors(i, c)...)
		if k := c.key(); seen[k] {
			errs = append(errs, fmt.Errorf("candidate %d: duplicate key %s", i+1, k))
		}
		seen[c.key()] = true
	}
	return r, errors.Join(errs...)
}

// shapeErrors are the problems of candidate i that need no forge: type, at least two distinct
// issue numbers, a quote per issue and a summary.
func shapeErrors(i int, c candidate) []error {
	var errs []error
	bad := func(format string, a ...any) {
		errs = append(errs, fmt.Errorf("candidate %d: %s", i+1, fmt.Sprintf(format, a...)))
	}
	if !slices.Contains(candidateTypes, c.Type) {
		bad("type %q is not one of %s", c.Type, strings.Join(candidateTypes, ", "))
	}
	if len(c.Issues) < 2 {
		bad("names %d issues, want at least 2", len(c.Issues))
	}
	seen := map[int]bool{}
	for _, q := range c.Issues {
		switch {
		case q.Number <= 0:
			bad("issue without a number")
		case seen[q.Number]:
			bad("names #%d twice", q.Number)
		case strings.TrimSpace(q.Quote) == "":
			bad("#%d has no quote", q.Number)
		}
		seen[q.Number] = true
	}
	if strings.TrimSpace(c.Summary) == "" {
		bad("has no summary")
	}
	return errs
}

// quoteIn reports whether quote is literally in the title, the body or a comment of ci.
func quoteIn(ci corpusIssue, quote string) bool {
	return slices.ContainsFunc(append([]string{ci.Title, ci.Body}, ci.Comments...), func(s string) bool {
		return strings.Contains(s, quote)
	})
}

// fingerprints is the machine block of the decision issue: per candidate key, the
// IssueFingerprint of every issue it names, when it was published.
type fingerprints map[string]map[int]string

// The decision issue body. It is an artefact in the language of this repo.
const (
	checkboxLabel   = "Afgewezen" // lighthouse: allow-language
	checkboxOpen    = "- [ ] " + checkboxLabel
	candidateLevel  = "### "
	fingerprintLead = "<!-- lighthouse-fingerprints: "
	fingerprintTail = " -->"
	intro           = "Tegenspraken tussen open issues, gevonden door een model dat de issues las. " + // lighthouse: allow-language
		"Vink **" + checkboxLabel + "** aan bij een kandidaat die geen tegenspraak is: " + // lighthouse: allow-language
		"hij komt pas terug als een van zijn issues verandert." // lighthouse: allow-language
	noneLine = "Geen open kandidaten." // lighthouse: allow-language
)

// rejectedRE reads a ticked checkbox line; GitHub writes x, a human may write X.
var (
	rejectedRE = regexp.MustCompile(`^- \[[xX]\] ` + checkboxLabel)
	headingRE  = regexp.MustCompile("^### .+ \\(`([^`]+)`\\)\\s*$")
)

// oneLine makes s safe for one markdown line: no line break, no HTML comment.
func oneLine(s string) string {
	return strings.NewReplacer("\r\n", " ", "\n", " ", "\r", " ", "<", "&lt;").Replace(strings.TrimSpace(s))
}

// renderCandidate is the block of c in the decision issue, its box not ticked.
func renderCandidate(c candidate) string {
	refs := make([]string, len(c.Issues))
	lines := []string{checkboxOpen}
	for i, q := range c.Issues {
		refs[i] = "#" + strconv.Itoa(q.Number)
		lines = append(lines, "- "+refs[i]+": "+oneLine(q.Quote))
	}
	head := candidateLevel + c.Type + ": " + strings.Join(refs, ", ") + " (`" + c.key() + "`)"
	return head + "\n\n" + strings.Join(lines, "\n") + "\n\n> " + oneLine(c.Summary)
}

// block is one candidate block of a published body.
type block struct {
	key, raw string
	rejected bool
}

// blocks are the candidate blocks of body, in order. A block runs from its heading to the next
// heading or the machine block.
func blocks(body string) []block {
	var out []block
	var cur *block
	var raw []string
	flush := func() {
		if cur != nil {
			cur.raw = strings.TrimRight(strings.Join(raw, "\n"), "\n ")
			out = append(out, *cur)
		}
		cur, raw = nil, nil
	}
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if m := headingRE.FindStringSubmatch(l); m != nil {
			flush()
			cur, raw = &block{key: m[1]}, []string{l}
			continue
		}
		if strings.HasPrefix(l, "#") || strings.HasPrefix(l, fingerprintLead) {
			flush()
			continue
		}
		if cur != nil {
			raw = append(raw, l)
			cur.rejected = cur.rejected || rejectedRE.MatchString(l)
		}
	}
	flush()
	return out
}

// parseFingerprints reads the machine block of body; a missing or broken one is empty.
func parseFingerprints(body string) fingerprints {
	out := fingerprints{}
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if strings.HasPrefix(l, fingerprintLead) && strings.HasSuffix(l, fingerprintTail) {
			raw := strings.TrimSuffix(strings.TrimPrefix(l, fingerprintLead), fingerprintTail)
			if err := json.Unmarshal([]byte(raw), &out); err != nil {
				return fingerprints{}
			}
		}
	}
	return out
}

// String is the machine block line.
func (f fingerprints) String() string {
	// A map of string keys to maps of int keys to strings always encodes.
	b, _ := json.Marshal(f)
	return fingerprintLead + string(b) + fingerprintTail
}

// numbers are the issue numbers the machine block names, sorted.
func (f fingerprints) numbers() []int {
	set := map[int]bool{}
	for _, issues := range f {
		for n := range issues {
			set[n] = true
		}
	}
	return slices.Sorted(maps.Keys(set))
}

// unchanged reports whether every issue of stored has the same fingerprint in current; an
// issue missing from current counts as changed.
func unchanged(stored, current map[int]string) bool {
	if len(stored) == 0 {
		return false
	}
	for n, fp := range stored {
		if current[n] != fp {
			return false
		}
	}
	return true
}

// compose is the content of the decision issue (below its header): the candidates of res, then
// every rejected block of live whose issues all kept their fingerprint, still ticked, then the
// machine block. A candidate of res with the key of such a block is left out: it does not come
// back. fresh counts the candidates of res that are in the content.
func compose(res result, live string, current map[int]string) (content string, fresh int) {
	stored := parseFingerprints(live)
	kept := fingerprints{}
	var carried []string
	for _, b := range blocks(live) {
		if b.rejected && unchanged(stored[b.key], current) && kept[b.key] == nil {
			kept[b.key] = stored[b.key]
			carried = append(carried, b.raw)
		}
	}
	var parts []string
	for _, c := range res.Candidates {
		k := c.key()
		if kept[k] != nil {
			continue
		}
		fps := map[int]string{}
		for _, q := range c.Issues {
			fps[q.Number] = current[q.Number]
		}
		kept[k] = fps
		parts = append(parts, renderCandidate(c))
		fresh++
	}
	parts = append(parts, carried...)
	if len(parts) == 0 {
		parts = []string{noneLine}
	}
	return intro + "\n\n" + strings.Join(parts, "\n\n") + "\n\n" + kept.String() + "\n", fresh
}
