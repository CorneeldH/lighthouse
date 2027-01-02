package backlogjudge

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"unicode/utf8"
)

// Limits of the output contract.
const (
	maxGroups        = 25
	maxFits          = 100
	maxNewMilestones = 10
	maxObsolete      = 100
	maxReason        = 300
	maxTitle         = 120
)

// Input is what the judgment is given; Decode checks the output against it.
type Input struct {
	Issues     []IssueRef
	Milestones []MilestoneRef
	// Direction are the direction documents read for the judgment.
	Direction []Doc
	// IDs are the direction IDs a fit may name as its basis.
	IDs map[string]bool
	// Language is the language of the reasons (the project language).
	Language string
}

// Doc is one direction document: Kind is strategy, tenets or area.
type Doc struct{ Kind, Path, Text string }

// IssueRef is one backlog issue; ClosedMilestone is the title of a closed milestone it had, as context.
type IssueRef struct {
	Number          int
	Title           string
	Labels          []string
	ClosedMilestone string
}

// MilestoneRef is one open milestone with its pitch.
type MilestoneRef struct {
	Number int
	Title  string
	Pitch  string
}

// Group is a set of backlog issues that belong together.
type Group struct {
	Title  string `json:"title"`
	Issues []int  `json:"issues"`
	Reason string `json:"reason"`
}

// Fit says an issue fits an open milestone.
type Fit struct {
	Issue     int    `json:"issue"`
	Milestone int    `json:"milestone"`
	Reason    string `json:"reason"`
	Basis     string `json:"basis,omitempty"`
}

// NewMilestone proposes a milestone for a set of issues.
type NewMilestone struct {
	Title  string `json:"title"`
	Issues []int  `json:"issues"`
	Reason string `json:"reason"`
}

// Obsolete marks an issue as possibly obsolete.
type Obsolete struct {
	Issue  int    `json:"issue"`
	Reason string `json:"reason"`
}

// Result is the judgment; its lists are never nil in JSON.
type Result struct {
	Groups        []Group        `json:"groups"`
	Fits          []Fit          `json:"fits"`
	NewMilestones []NewMilestone `json:"new_milestones"`
	Obsolete      []Obsolete     `json:"obsolete"`
}

// Schema is the JSON schema handed to `claude -p --json-schema`.
const Schema = `{
  "type": "object",
  "additionalProperties": false,
  "required": ["groups", "fits", "new_milestones", "obsolete"],
  "properties": {
    "groups": {"type": "array", "maxItems": 25, "items": {
      "type": "object", "additionalProperties": false,
      "required": ["title", "issues", "reason"],
      "properties": {
        "title": {"type": "string", "maxLength": 120},
        "issues": {"type": "array", "minItems": 2, "items": {"type": "integer"}},
        "reason": {"type": "string", "maxLength": 300}}}},
    "fits": {"type": "array", "maxItems": 100, "items": {
      "type": "object", "additionalProperties": false,
      "required": ["issue", "milestone", "reason"],
      "properties": {
        "issue": {"type": "integer"},
        "milestone": {"type": "integer"},
        "reason": {"type": "string", "maxLength": 300},
        "basis": {"type": "string"}}}},
    "new_milestones": {"type": "array", "maxItems": 10, "items": {
      "type": "object", "additionalProperties": false,
      "required": ["title", "issues", "reason"],
      "properties": {
        "title": {"type": "string", "maxLength": 120},
        "issues": {"type": "array", "minItems": 2, "items": {"type": "integer"}},
        "reason": {"type": "string", "maxLength": 300}}}},
    "obsolete": {"type": "array", "maxItems": 100, "items": {
      "type": "object", "additionalProperties": false,
      "required": ["issue", "reason"],
      "properties": {
        "issue": {"type": "integer"},
        "reason": {"type": "string", "maxLength": 300}}}}
  }
}`

// Decode reads the envelope of claude's JSON output strictly (no is_error, a structured_output,
// no unknown fields) and checks the rules of the contract against in; the first violation is the error.
func Decode(out []byte, in Input) (Result, error) {
	var env struct {
		IsError          bool            `json:"is_error"`
		StructuredOutput json.RawMessage `json:"structured_output"`
	}
	if err := json.Unmarshal(out, &env); err != nil {
		return Result{}, fmt.Errorf("backlog judgment: output: %w", err)
	}
	if env.IsError {
		return Result{}, fmt.Errorf("backlog judgment: output: is_error")
	}
	if len(env.StructuredOutput) == 0 || string(env.StructuredOutput) == "null" {
		return Result{}, fmt.Errorf("backlog judgment: output: no structured_output")
	}
	var r Result
	dec := json.NewDecoder(bytes.NewReader(env.StructuredOutput))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&r); err != nil {
		return Result{}, fmt.Errorf("backlog judgment: output: %w", err)
	}
	r = nonNil(r)
	if err := newChecker(in).check(r); err != nil {
		return Result{}, fmt.Errorf("backlog judgment: %w", err)
	}
	return r, nil
}

func nonNil(r Result) Result {
	if r.Groups == nil {
		r.Groups = []Group{}
	}
	if r.Fits == nil {
		r.Fits = []Fit{}
	}
	if r.NewMilestones == nil {
		r.NewMilestones = []NewMilestone{}
	}
	if r.Obsolete == nil {
		r.Obsolete = []Obsolete{}
	}
	return r
}

type checker struct {
	issues, milestones map[int]bool
	ids                map[string]bool
}

func newChecker(in Input) checker {
	c := checker{issues: map[int]bool{}, milestones: map[int]bool{}, ids: in.IDs}
	for _, i := range in.Issues {
		c.issues[i.Number] = true
	}
	for _, m := range in.Milestones {
		c.milestones[m.Number] = true
	}
	return c
}

func (c checker) check(r Result) error {
	for _, step := range []func(Result) error{c.limits, c.checkGroups, c.checkFits, c.checkNewMilestones, c.checkObsolete} {
		if err := step(r); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) limits(r Result) error {
	for _, l := range []struct {
		what   string
		n, max int
	}{
		{"groups", len(r.Groups), maxGroups},
		{"fits", len(r.Fits), maxFits},
		{"new milestones", len(r.NewMilestones), maxNewMilestones},
		{"obsolete issues", len(r.Obsolete), maxObsolete},
	} {
		if err := limit(l.what, l.n, l.max); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) checkGroups(r Result) error {
	for i, g := range r.Groups {
		if err := c.set(fmt.Sprintf("group %d", i+1), g.Title, g.Issues, g.Reason); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) checkFits(r Result) error {
	for i, f := range r.Fits {
		if err := c.fit(fmt.Sprintf("fit %d", i+1), f); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) checkNewMilestones(r Result) error {
	for i, m := range r.NewMilestones {
		if err := c.set(fmt.Sprintf("new milestone %d", i+1), m.Title, m.Issues, m.Reason); err != nil {
			return err
		}
	}
	return nil
}

func (c checker) checkObsolete(r Result) error {
	for i, o := range r.Obsolete {
		if err := c.obsolete(fmt.Sprintf("obsolete %d", i+1), o); err != nil {
			return err
		}
	}
	return nil
}

func limit(what string, n, max int) error {
	if n > max {
		return fmt.Errorf("too many %s: %d, at most %d", what, n, max)
	}
	return nil
}

// set checks a group or new milestone: a title, a reason and at least two different backlog issues.
func (c checker) set(where, title string, issues []int, reason string) error {
	if err := line(where, "title", title, maxTitle); err != nil {
		return err
	}
	if err := line(where, "reason", reason, maxReason); err != nil {
		return err
	}
	seen := map[int]bool{}
	for _, n := range issues {
		if err := c.issue(where, n); err != nil {
			return err
		}
		seen[n] = true
	}
	if len(seen) < 2 {
		return fmt.Errorf("%s: needs at least two different issues", where)
	}
	if len(seen) != len(issues) {
		return fmt.Errorf("%s: an issue is listed twice", where)
	}
	return nil
}

func (c checker) fit(where string, f Fit) error {
	if err := c.issue(where, f.Issue); err != nil {
		return err
	}
	if !c.milestones[f.Milestone] {
		return fmt.Errorf("%s: milestone %d is not open", where, f.Milestone)
	}
	if err := line(where, "reason", f.Reason, maxReason); err != nil {
		return err
	}
	if f.Basis != "" && !c.ids[f.Basis] {
		return fmt.Errorf("%s: basis %q is not a known ID", where, f.Basis)
	}
	return nil
}

func (c checker) obsolete(where string, o Obsolete) error {
	if err := c.issue(where, o.Issue); err != nil {
		return err
	}
	return line(where, "reason", o.Reason, maxReason)
}

func (c checker) issue(where string, n int) error {
	if !c.issues[n] {
		return fmt.Errorf("%s: issue %d is not in the backlog", where, n)
	}
	return nil
}

// line checks a field that is one non-empty line of at most max characters.
func line(where, field, s string, max int) error {
	switch {
	case strings.TrimSpace(s) == "":
		return fmt.Errorf("%s: %s is empty", where, field)
	case strings.ContainsAny(s, "\r\n"):
		return fmt.Errorf("%s: %s has a newline", where, field)
	case utf8.RuneCountInString(s) > max:
		return fmt.Errorf("%s: %s is longer than %d", where, field, max)
	}
	return nil
}

// Filter drops what is gone from the backlog since the judgment: issues that are no longer in open,
// a group or new milestone left with fewer than two issues, a fit to a milestone that is no longer
// open. open is the set of backlog issue numbers of now.
func Filter(r Result, open map[int]bool, openMilestones map[int]bool) Result {
	return Result{
		Groups:        filterGroups(r.Groups, open),
		Fits:          filterFits(r.Fits, open, openMilestones),
		NewMilestones: filterNewMilestones(r.NewMilestones, open),
		Obsolete:      filterObsolete(r.Obsolete, open),
	}
}

func filterGroups(in []Group, open map[int]bool) []Group {
	out := []Group{}
	for _, g := range in {
		if kept := keep(g.Issues, open); len(kept) >= 2 {
			g.Issues = kept
			out = append(out, g)
		}
	}
	return out
}

func filterFits(in []Fit, open, openMilestones map[int]bool) []Fit {
	out := []Fit{}
	for _, f := range in {
		if open[f.Issue] && openMilestones[f.Milestone] {
			out = append(out, f)
		}
	}
	return out
}

func filterNewMilestones(in []NewMilestone, open map[int]bool) []NewMilestone {
	out := []NewMilestone{}
	for _, m := range in {
		if kept := keep(m.Issues, open); len(kept) >= 2 {
			m.Issues = kept
			out = append(out, m)
		}
	}
	return out
}

func filterObsolete(in []Obsolete, open map[int]bool) []Obsolete {
	out := []Obsolete{}
	for _, o := range in {
		if open[o.Issue] {
			out = append(out, o)
		}
	}
	return out
}

func keep(issues []int, open map[int]bool) []int {
	var kept []int
	for _, n := range issues {
		if open[n] {
			kept = append(kept, n)
		}
	}
	return kept
}
