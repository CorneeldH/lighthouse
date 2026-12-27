package triage

import (
	"bytes"
	_ "embed" // Schema
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/dirglob"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// Version is the version of prompt and schema together; raise it when either changes.
const Version = 1

// invalidEstimateReason is the fixed reason of a clock whose estimate the model got wrong.
const invalidEstimateReason = "invalid estimate from the model"

// Model is the model of the judgment (spec: the builder section).
const Model = "opus"

// JudgmentTimeout bounds one judgment; a timeout is an invalid judgment (spec: the builder section).
const JudgmentTimeout = 300 * time.Second

// ClosedWindow is how far back closed milestone issues are handed to the judgment (spec: the
// facts Go passes as data).
const ClosedWindow = 30 * 24 * time.Hour

// Schema is the JSON schema of the judgment, passed to claude --json-schema.
//
//go:embed schema.json
var Schema string

// Question is one design question of gate 4c.
type Question struct {
	Text        string
	Options     []string
	Recommended int // index into Options
}

// Judgment is a validated judgment.
type Judgment struct {
	RouteLine          string
	Gate               int    // 0, 1, 2 or 4
	Sub                string // "a", "b", "c"; "" unless Gate is 4
	Redundancy         string // "none", "duplicate" or "done"
	RedundancyIssue    int
	RedundancyEvidence string
	Headless           bool
	HeadlessReason     string
	Questions          []Question // only at 4c
	// Estimate holds one entry per clock, in the order of ClockKinds, after Validate.
	Estimate Estimate
	// Notes are the corrections Validate made instead of rejecting the judgment; the caller
	// reports them.
	Notes []string
}

// Skill is one entry of the skill catalog.
type Skill struct{ Name, Description string }

// Context is what the judgment needs besides the facts of one issue.
type Context struct {
	Language string // [project] language
	Labels   repoconfig.Labels
	Catalog  []Skill
	Gate0    *Gate0 // nil: Go found no block
}

// inside reports whether path, with symlinks resolved, lies under root (also resolved). A path
// that cannot be resolved is not inside.
func inside(root, path string) bool {
	r, err := filepath.EvalSymlinks(root)
	if err != nil {
		return false
	}
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		return false
	}
	rel, err := filepath.Rel(r, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// CheckRouteSkill fails when dir/.claude/skills/lighthouse-route-issue/SKILL.md is missing, is not
// a regular file, or resolves (through symlinks) to a path outside dir.
func CheckRouteSkill(dir string) error {
	path := filepath.Join(dir, ".claude", "skills", "lighthouse-route-issue", "SKILL.md")
	if _, err := os.Lstat(path); err != nil {
		return fmt.Errorf("route skill missing: %w", err)
	}
	if !inside(dir, path) {
		return fmt.Errorf("route skill %s does not resolve inside %s", path, dir)
	}
	info, err := os.Stat(path)
	if err != nil {
		return fmt.Errorf("route skill %s: %w", path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("route skill %s is not a regular file", path)
	}
	return nil
}

// Catalog reads name and description from the frontmatter of skillDir/.claude/skills/*/SKILL.md
// (a SKILL.md that resolves outside skillDir is left out), then the superpowers:* skills of the
// installed plugin, whose project entry matches projectDir. warning is non-empty when the plugin
// is missing; the result never fails on one unreadable SKILL.md (it is left out).
func Catalog(skillDir, projectDir, pluginsFile string) (skills []Skill, warning string, err error) {
	repoPaths, err := dirglob.Glob(skillDir, ".claude/skills/*/SKILL.md")
	if err != nil {
		return nil, "", err
	}
	for _, p := range repoPaths {
		if !inside(skillDir, p) {
			continue
		}
		if s, ok := readSkill(p, ""); ok {
			skills = append(skills, s)
		}
	}
	install, warning := pluginInstall(projectDir, pluginsFile)
	if install == "" {
		return skills, warning, nil
	}
	pluginPaths, err := dirglob.Glob(install, "skills/*/SKILL.md")
	if err != nil {
		return nil, "", err
	}
	for _, p := range pluginPaths {
		if s, ok := readSkill(p, "superpowers:"); ok {
			skills = append(skills, s)
		}
	}
	return skills, "", nil
}

// pluginInstall finds the install path of the superpowers plugin: the project entry for projectDir,
// else the user entry. install is "" and warning set when there is none.
func pluginInstall(projectDir, pluginsFile string) (install, warning string) {
	data, err := os.ReadFile(pluginsFile)
	if err != nil {
		return "", "superpowers plugin not found: " + err.Error()
	}
	var file struct {
		Plugins map[string][]struct {
			Scope       string `json:"scope"`
			ProjectPath string `json:"projectPath"`
			InstallPath string `json:"installPath"`
		} `json:"plugins"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return "", "superpowers plugin not found: " + pluginsFile + " is not readable: " + err.Error()
	}
	for _, key := range slices.Sorted(func(yield func(string) bool) {
		for k := range file.Plugins {
			if !yield(k) {
				return
			}
		}
	}) {
		if !strings.HasPrefix(key, "superpowers@") {
			continue
		}
		entries := file.Plugins[key]
		for _, e := range entries {
			if e.ProjectPath != "" && e.ProjectPath == projectDir && e.InstallPath != "" {
				return e.InstallPath, ""
			}
		}
		for _, e := range entries {
			if e.Scope == "user" && e.InstallPath != "" {
				return e.InstallPath, ""
			}
		}
	}
	return "", "superpowers plugin not found in " + pluginsFile
}

// readSkill reads name and description from the frontmatter between the first two --- lines.
// A skill without a name is left out.
func readSkill(path, prefix string) (Skill, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Skill{}, false
	}
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return Skill{}, false
	}
	var s Skill
	for _, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, "name:"); ok {
			s.Name = unquote(v)
		} else if v, ok := strings.CutPrefix(line, "description:"); ok {
			s.Description = unquote(v)
		}
	}
	if s.Name == "" {
		return Skill{}, false
	}
	s.Name = prefix + s.Name
	return s, true
}

func unquote(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && v[0] == '\'' && v[len(v)-1] == '\'' {
		return strings.ReplaceAll(v[1:len(v)-1], "''", "'")
	}
	if len(v) >= 2 && v[0] == '"' && v[len(v)-1] == '"' {
		if u, err := strconv.Unquote(v); err == nil {
			return u
		}
		return v[1 : len(v)-1]
	}
	return v
}

var errInvalid = errors.New("invalid judgment")

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", errInvalid, fmt.Sprintf(format, a...))
}

type rawQuestion struct {
	Question    string   `json:"question"`
	Options     []string `json:"options"`
	Recommended int      `json:"recommended"`
}

type rawEstimate struct {
	Size   string `json:"size"`
	Reason string `json:"reason"`
}

type rawJudgment struct {
	RouteLine          string        `json:"route_line"`
	Gate               int           `json:"gate"`
	Sub                string        `json:"sub"`
	Redundancy         string        `json:"redundancy"`
	RedundancyIssue    int           `json:"redundancy_issue"`
	RedundancyEvidence string        `json:"redundancy_evidence"`
	Headless           bool          `json:"headless"`
	HeadlessReason     string        `json:"headless_reason"`
	DesignQuestions    []rawQuestion `json:"design_questions"`
	EstimateDev        rawEstimate   `json:"estimate_dev"`
	EstimateAgent      rawEstimate   `json:"estimate_agent"`
	EstimateLead       rawEstimate   `json:"estimate_lead"`
}

// Validate reads the claude --output-format json envelope and checks it against the whole contract.
func Validate(envelope []byte, f Facts, c Context) (Judgment, error) {
	var env struct {
		IsError          bool            `json:"is_error"`
		StructuredOutput json.RawMessage `json:"structured_output"`
	}
	if err := json.Unmarshal(envelope, &env); err != nil {
		return Judgment{}, invalid("envelope is not JSON: %v", err)
	}
	if env.IsError {
		return Judgment{}, invalid("claude reported an error")
	}
	if len(env.StructuredOutput) == 0 || string(env.StructuredOutput) == "null" {
		return Judgment{}, invalid("no structured_output")
	}
	var raw rawJudgment
	dec := json.NewDecoder(bytes.NewReader(env.StructuredOutput))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&raw); err != nil {
		return Judgment{}, invalid("structured_output does not fit the schema: %v", err)
	}

	j := Judgment{
		Redundancy: raw.Redundancy, RedundancyIssue: raw.RedundancyIssue,
		RedundancyEvidence: strings.TrimSpace(raw.RedundancyEvidence),
		Headless:           raw.Headless, HeadlessReason: strings.TrimSpace(raw.HeadlessReason),
	}
	shortenHeadlessReason(&j)
	checkEstimate(&j, raw)
	if c.Gate0 != nil {
		j.RouteLine = gate0Line(f.Number, *c.Gate0, c.Language)
	} else if err := checkRoute(&j, raw, f, c); err != nil {
		return Judgment{}, err
	}
	if err := checkRedundancy(j, f.Number); err != nil {
		return Judgment{}, err
	}
	if err := checkPublished(j, f, c); err != nil {
		return Judgment{}, err
	}
	// a sha is lowercase in the log; case in the field would be a free bit per letter
	j.RedundancyEvidence = strings.ToLower(j.RedundancyEvidence)
	if !j.Headless && j.HeadlessReason == "" {
		return Judgment{}, invalid("headless false without headless_reason")
	}
	return j, nil
}

func gate0Line(number int, g Gate0, language string) string {
	var parts []string
	for _, n := range g.Blockers {
		parts = append(parts, "#"+strconv.Itoa(n))
	}
	if g.Label != "" {
		parts = append(parts, g.Label)
	}
	return fmt.Sprintf("#%d %s 0: stop — %s", number, protocol.Heading("gate_line", language), strings.Join(parts, ", "))
}

func checkRoute(j *Judgment, raw rawJudgment, f Facts, c Context) error {
	re := regexp.MustCompile(`^#([0-9]+) ` + regexp.QuoteMeta(protocol.Heading("gate_line", c.Language)) +
		` ([0-4])([abc])?: (\S.*?) — (\S.*)$`)
	m := re.FindStringSubmatch(raw.RouteLine)
	if m == nil {
		return invalid("route_line %q does not match #<nr> %s <n>[abc]: <route> — <reason>", raw.RouteLine, protocol.Heading("gate_line", c.Language))
	}
	if n, _ := strconv.Atoi(m[1]); n != f.Number {
		return invalid("route_line is for #%s, not #%d", m[1], f.Number)
	}
	if err := checkLen("route", m[4], MaxRouteRunes); err != nil {
		return err
	}
	if err := checkLen("reason", m[5], MaxRouteReasonRunes); err != nil {
		return err
	}
	gate, _ := strconv.Atoi(m[2])
	sub := m[3]
	if err := checkRouteGate(gate, sub, raw); err != nil {
		return err
	}
	if err := checkRouteNeedsSession(gate, sub, f, c); err != nil {
		return err
	}
	raw.RouteLine = withOpenBlockers(raw.RouteLine, m[5], f)
	qs, err := checkQuestions(raw.DesignQuestions, sub == "c")
	if err != nil {
		return err
	}
	j.RouteLine, j.Gate, j.Sub, j.Questions = raw.RouteLine, gate, sub, qs
	return nil
}

// checkRouteGate checks the gate and sub-letter of a route line against each other and against
// the gate and sub fields of the raw judgment.
func checkRouteGate(gate int, sub string, raw rawJudgment) error {
	switch {
	case gate == 3:
		return invalid("gate 3 always falls through to 4 and is no outcome")
	case gate == 0:
		return invalid("gate 0 where Go found no gate 0 stop")
	case gate == 4 && sub == "":
		return invalid("gate 4 without sub-letter")
	case gate != 4 && sub != "":
		return invalid("sub-letter %s does not belong to gate %d", sub, gate)
	case raw.Gate != gate:
		return invalid("field gate %d does not match route_line gate %d", raw.Gate, gate)
	case raw.Sub != sub:
		return invalid("field sub %q does not match route_line sub %q", raw.Sub, sub)
	}
	return nil
}

// checkRouteNeedsSession rejects a route other than 4c for an issue that carries the needs_session label.
func checkRouteNeedsSession(gate int, sub string, f Facts, c Context) error {
	for _, l := range []string{c.Labels.NeedsSession} {
		if l != "" && slices.Contains(f.Labels, l) && sub != "c" {
			return invalid("the issue carries %s, so the route must be 4c, not %d%s", l, gate, sub)
		}
	}
	return nil
}

// withOpenBlockers returns the route line; an issue with an active blocker, where Go found no gate 0 stop,
// says so whatever its route: Go adds what the model left out. reason is the reason part of the route line.
func withOpenBlockers(routeLine, reason string, f Facts) string {
	active := issuestate.ActiveBlockers(f.Blockers)
	if len(active) == 0 {
		return routeLine
	}
	refs := make([]string, len(active))
	for i, b := range active {
		refs[i] = "#" + strconv.Itoa(b.Issue)
	}
	if want := "blocker " + strings.Join(refs, ", ") + " open"; !strings.Contains(reason, want) {
		routeLine += " — " + want
	}
	return routeLine
}

func checkQuestions(rs []rawQuestion, want bool) ([]Question, error) {
	if !want {
		if len(rs) > 0 {
			return nil, invalid("design_questions only belong to 4c")
		}
		return nil, nil
	}
	if len(rs) < 1 || len(rs) > protocol.MaxQuestions {
		return nil, invalid("4c needs 1 to %d design_questions, got %d", protocol.MaxQuestions, len(rs))
	}
	out := make([]Question, len(rs))
	for i, q := range rs {
		if strings.TrimSpace(q.Question) == "" {
			return nil, invalid("design_questions[%d] has no question text", i)
		}
		if len(q.Options) < 2 || len(q.Options) > len(protocol.Letters) {
			return nil, invalid("design_questions[%d] needs 2 to %d options, got %d", i, len(protocol.Letters), len(q.Options))
		}
		if q.Recommended < 0 || q.Recommended >= len(q.Options) {
			return nil, invalid("design_questions[%d] recommended %d is outside the options", i, q.Recommended)
		}
		out[i] = Question{Text: q.Question, Options: q.Options, Recommended: q.Recommended}
	}
	return out, nil
}

// checkRedundancy checks the redundancy fields of a judgment of issue number.
func checkRedundancy(j Judgment, number int) error {
	switch j.Redundancy {
	case "none":
	case "duplicate":
		if j.RedundancyIssue <= 0 {
			return invalid("redundancy duplicate without redundancy_issue")
		}
		if j.RedundancyIssue == number {
			return invalid("redundancy duplicate of #%d itself", number)
		}
	case "done":
		if j.RedundancyEvidence == "" {
			return invalid("redundancy done without redundancy_evidence")
		}
	default:
		return invalid("redundancy %q is not none, duplicate or done", j.Redundancy)
	}
	return nil
}

// checkPublished bounds the free text fields that the row of the judgment publishes.
func checkPublished(j Judgment, f Facts, c Context) error {
	switch judgedRow(&j, c.Gate0, f, c.Labels) {
	case RowRedundant:
		return checkEvidence(j.RedundancyEvidence, f.GitShas)
	case RowDesign:
		for i, q := range j.Questions {
			if err := checkLen(fmt.Sprintf("design_questions[%d]", i), q.Text, MaxQuestionRunes); err != nil {
				return err
			}
			for k, o := range q.Options {
				if err := checkLen(fmt.Sprintf("design_questions[%d].options[%d]", i, k), o, MaxOptionRunes); err != nil {
					return err
				}
			}
		}
	case RowInteractive:
		return checkLen("headless_reason", j.HeadlessReason, MaxHeadlessReasonRunes)
	}
	return nil
}

// shortenHeadlessReason cuts a headless_reason over the limit on a word boundary, instead of
// rejecting the whole judgment, and notes it for the caller.
func shortenHeadlessReason(j *Judgment) {
	n := utf8.RuneCountInString(j.HeadlessReason)
	if n <= MaxHeadlessReasonRunes {
		return
	}
	j.HeadlessReason = truncateAtWord(j.HeadlessReason, MaxHeadlessReasonRunes)
	j.Notes = append(j.Notes, fmt.Sprintf("headless_reason was %d characters, shortened to %d", n,
		utf8.RuneCountInString(j.HeadlessReason)))
}

// checkEstimate fills j.Estimate from the raw fields. An estimate defect never rejects the
// judgment: the clock becomes unknown with a fixed reason and a note, so a defect in the
// estimate does not block the triage of the issue.
func checkEstimate(j *Judgment, raw rawJudgment) {
	raws := map[ClockKind]rawEstimate{ClockDev: raw.EstimateDev, ClockAgent: raw.EstimateAgent, ClockLead: raw.EstimateLead}
	for _, k := range ClockKinds {
		ce, note := clockEstimate(k, raws[k])
		j.Estimate = append(j.Estimate, ce)
		if note != "" {
			j.Notes = append(j.Notes, "estimate_"+string(k)+": "+note)
		}
	}
}

// clockEstimate checks one raw estimate; note is non-empty when it corrected the estimate.
func clockEstimate(k ClockKind, r rawEstimate) (ce ClockEstimate, note string) {
	ce = ClockEstimate{Clock: k}
	size, ok := ParseSize(r.Size)
	reason := strings.TrimSpace(r.Reason)
	switch {
	case !ok:
		note = fmt.Sprintf("size %q is not a known size, the clock is unknown", truncateAtWord(r.Size, 20))
	case size == SizeUnknown && reason == "":
		note = "unknown without a reason, the clock stays unknown"
	case size == SizeUnknown:
		ce.Size, ce.Reason = size, truncateAtWord(reason, MaxEstimateReasonRunes)
		if n := utf8.RuneCountInString(reason); n > MaxEstimateReasonRunes {
			note = fmt.Sprintf("reason was %d characters, shortened to %d", n, utf8.RuneCountInString(ce.Reason))
		}
		return ce, note
	default:
		ce.Size = size // the reason of a known size is dropped
		return ce, ""
	}
	ce.Size, ce.Reason = SizeUnknown, invalidEstimateReason
	return ce, note
}
