package roborev

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
)

var (
	rangeRe  = regexp.MustCompile(`^[0-9a-f]{7,64}\.\.[0-9a-f]{7,64}$`)
	fixedRe  = regexp.MustCompile(`(?m)^roborev: (\S+?):(\d+) \((\w+)\)\s*$`)
	outcomes = []string{"fixed", "refuted", "left"}
	// shaRe is the sha of a push record: record --done writes the short sha classify gives, so
	// an abbreviation of seven or more counts, as for the workflow pusher (recordSHA).
	shaRe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)
)

// Fixed is a finding named by a `roborev: <path>:<line> (<severity>)` line in a commit body.
type Fixed struct {
	Path     string
	Line     int
	Severity string
	Commit   string
}

// FixedFindings lists the findings fixed in the commits of `<base>..HEAD`, oldest first.
func FixedFindings(root string) ([]Fixed, error) {
	mergeBase, err := base(root)
	if err != nil {
		return nil, err
	}
	log, err := git(root, false, "log", "--reverse", "--format=%x01%H%n%B", mergeBase+"..HEAD")
	if err != nil {
		return nil, err
	}
	fixed := []Fixed{}
	entries := strings.Split(log, "\x01")
	for _, entry := range entries[1:] {
		commit, body, _ := strings.Cut(entry, "\n")
		for _, m := range fixedRe.FindAllStringSubmatch(body, -1) {
			fixed = append(fixed, Fixed{Path: m[1], Line: atoi(m[2]), Severity: m[3], Commit: strings.TrimSpace(commit)})
		}
	}
	return fixed, nil
}

// FixedJSON is the list `fixed` prints.
func FixedJSON(fixed []Fixed) []any {
	out := []any{}
	for _, f := range fixed {
		o := orderedjson.NewObject()
		o.Set("path", f.Path)
		o.Set("line", f.Line)
		o.Set("severity", f.Severity)
		o.Set("commit", f.Commit)
		out = append(out, o)
	}
	return out
}

// truthy is Python truthiness of a JSON value.
func truthy(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case string:
		return x != ""
	case bool:
		return x
	case interface{ String() string }: // json.Number
		f, _ := strconv.ParseFloat(x.String(), 64)
		return f != 0
	}
	return true
}

type triple struct {
	path     string
	line     int
	severity string
}

func (t triple) repr() string {
	return fmt.Sprintf("(%s, %d, %s)", pyRepr(t.path), t.line, pyRepr(t.severity))
}

func sortTriples(ts []triple) {
	sort.Slice(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if a.path != b.path {
			return a.path < b.path
		}
		if a.line != b.line {
			return a.line < b.line
		}
		return a.severity < b.severity
	})
}

func reprTriples(ts []triple) string {
	parts := make([]string, len(ts))
	for i, t := range ts {
		parts[i] = t.repr()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func numberOf(v any) int {
	if n, ok := v.(interface{ String() string }); ok {
		f, _ := strconv.ParseFloat(n.String(), 64)
		return int(f)
	}
	return 0
}

// validate checks every decision and, with findings, that they match one to one.
func validate(decisions []any, findings []Finding, check bool) ([]any, error) {
	clean := []any{}
	var have []triple
	for _, raw := range decisions {
		row, t, err := validateDecision(raw)
		if err != nil {
			return nil, err
		}
		clean = append(clean, row)
		have = append(have, t)
	}
	if check {
		if err := matchFindings(findings, have); err != nil {
			return nil, err
		}
	}
	return clean, nil
}

// validateDecision checks one decision and returns its clean row and the triple it answers.
func validateDecision(raw any) (*orderedjson.Object, triple, error) {
	d, ok := raw.(*orderedjson.Object)
	if !ok {
		return nil, triple{}, valuef("decision is not a JSON object: %s", pyRepr(raw))
	}
	get := func(k string) any { v, _ := d.Get(k); return v }
	outcome, commit, reason := get("uitkomst"), get("commit"), get("reden")
	where := pyStr(get("path")) + ":" + pyStr(get("line"))
	if !contains(outcomes, outcome) {
		return nil, triple{}, valuef("%s: uitkomst must be one of %s, not %s", where, strings.Join(outcomes, ", "), pyRepr(outcome))
	}
	if outcome == "fixed" && (!truthy(commit) || reason != nil) {
		return nil, triple{}, valuef("%s: fixed needs a commit and reden null", where)
	}
	if outcome != "fixed" && (!truthy(reason) || commit != nil) {
		return nil, triple{}, valuef("%s: %s needs a reden and commit null", where, outcome)
	}
	row := orderedjson.NewObject()
	for _, k := range []string{"path", "line", "severity", "uitkomst", "commit", "reden"} {
		row.Set(k, get(k))
	}
	path, _ := get("path").(string)
	sev, _ := get("severity").(string)
	return row, triple{path, numberOf(get("line")), sev}, nil
}

// matchFindings checks that the decisions answer the findings one to one.
func matchFindings(findings []Finding, have []triple) error {
	var want []triple
	for _, f := range findings {
		t := triple{severity: f.Severity}
		if f.Path != nil {
			t.path = *f.Path
		}
		if f.Line != nil {
			t.line = *f.Line
		}
		want = append(want, t)
	}
	sortTriples(want)
	sortTriples(have)
	if reprTriples(want) != reprTriples(have) {
		return valuef("decisions do not match the findings one to one: want %s, got %s", reprTriples(want), reprTriples(have))
	}
	return nil
}

func contains(list []string, v any) bool {
	s, ok := v.(string)
	if !ok {
		return false
	}
	for _, e := range list {
		if e == s {
			return true
		}
	}
	return false
}

// RecordOptions are the arguments of Record. Out and Raw are "" when not given.
type RecordOptions struct {
	Skip      *string
	Sha       *string
	Decisions []any // *orderedjson.Object each
	Out       string
	Raw       string
	Range     *string
	Security  *string // security-review outcome text; only a done record keeps it
	// ReviewRecord asks for a review record next to the state of a done review that was checked
	// against its raw review; nil writes none.
	ReviewRecord *ReviewRecordTarget
}

// Record writes the state file: a skip with its reason, or done with one decision per finding,
// and returns the path it wrote.
//
// The decisions are checked one to one against the findings of a raw review: Raw when given
// (fix-pr passes the CI comment), else the branch's local <stem>.md, but only without Out: a
// record elsewhere is not about the local review. That raw review must be a `done` with the
// same sha, so the marker never claims a failed or another review. Range is the reviewed range
// as `gate` printed it; without it the state holds `<base>..HEAD` of now.
func Record(root string, o RecordOptions) (string, error) {
	if (o.Skip == nil) == (o.Sha == nil) {
		return "", valuef("give either skip or sha")
	}
	if o.Range != nil && !rangeRe.MatchString(*o.Range) {
		return "", valuef("--range must be <base>..<head> as gate printed it, not %s", pyRepr(*o.Range))
	}
	state, local, err := StatePaths(root)
	if err != nil {
		return "", err
	}
	target := state
	if o.Out != "" {
		target = o.Out
	}
	raw, err := recordRaw(o, local)
	if err != nil {
		return "", err
	}
	data := orderedjson.NewObject()
	if err := recordRange(root, o.Range, data); err != nil {
		return "", err
	}
	var done *doneReview
	if o.Skip != nil {
		data.Set("uitkomst", "skip")
		data.Set("reden", *o.Skip)
	} else if done, err = recordDone(o, raw, data); err != nil {
		return "", err
	}
	if err := writeState(target, data); err != nil {
		return "", err
	}
	if done != nil && done.checked && o.ReviewRecord != nil {
		writeReviewRecordFor(root, o.ReviewRecord, *o.Sha, done.found, done.clean)
	}
	return target, nil
}

// doneReview is what a done record knows of its review: the findings of the raw review (when
// there was one, then checked) and the clean decisions.
type doneReview struct {
	found   []Finding
	checked bool
	clean   []any
}

// decisionsOf turns the clean rows of validate into Decisions, in the same order.
func decisionsOf(clean []any) []Decision {
	out := make([]Decision, 0, len(clean))
	for _, raw := range clean {
		row, ok := raw.(*orderedjson.Object)
		if !ok {
			continue
		}
		get := func(k string) any { v, _ := row.Get(k); return v }
		d := Decision{Severity: asString(get("severity")), Decision: asString(get("uitkomst"))}
		if p, ok := get("path").(string); ok {
			d.Path = &p
		}
		if get("line") != nil {
			n := numberOf(get("line"))
			d.Line = &n
		}
		out = append(out, d)
	}
	return out
}

// recordRaw is the raw review the decisions are checked against: Raw when given, else the local
// review, but only without Out.
func recordRaw(o RecordOptions, local string) (string, error) {
	raw := o.Raw
	if raw != "" && !isFile(raw) {
		return "", valuef("%s: no such raw review", raw)
	}
	if raw == "" && o.Out == "" {
		raw = local
	}
	return raw, nil
}

// recordRange sets the reviewed range: the one given, else `<base>..HEAD` of now.
func recordRange(root string, rng *string, data *orderedjson.Object) error {
	if rng != nil {
		data.Set("range", *rng)
		return nil
	}
	mergeBase, err := base(root)
	if err != nil {
		return err
	}
	head, err := git(root, true, "rev-parse", "HEAD")
	if err != nil {
		return err
	}
	data.Set("range", mergeBase+".."+head)
	return nil
}

// recordDone validates the decisions, against the raw review when there is one, and sets the
// done fields of data.
func recordDone(o RecordOptions, raw string, data *orderedjson.Object) (*doneReview, error) {
	var found []Finding
	checked, agent := false, ""
	if raw != "" && isFile(raw) {
		verdict, err := classifyFile(raw, *o.Sha)
		if err != nil {
			return nil, err
		}
		found, checked, agent = verdict.Findings, true, verdict.Agent
	}
	clean, err := validate(o.Decisions, found, checked)
	if err != nil {
		return nil, err
	}
	data.Set("uitkomst", "done")
	data.Set("sha", *o.Sha)
	if agent != "" {
		data.Set("agent", agent)
	}
	data.Set("bevindingen", clean)
	if o.Security != nil {
		data.Set("beveiliging", *o.Security)
	}
	return &doneReview{found: found, checked: checked, clean: clean}, nil
}

// classifyFile classifies the raw review in raw and requires a done for sha.
func classifyFile(raw, sha string) (Classification, error) {
	text, err := os.ReadFile(raw)
	if err != nil {
		return Classification{}, checkf("%s: unreadable: %v", raw, err)
	}
	verdict := Classify(string(text))
	if verdict.Verdict != "done" {
		return Classification{}, valuef("%s: no review to record as done (%s)", raw, verdict.Reason)
	}
	if verdict.Sha != sha {
		return Classification{}, valuef("--done %s is not the reviewed sha %s", sha, verdict.Sha)
	}
	return verdict, nil
}

// BodyLine is the line the PR body carries: empty when off, never silent when `local`.
func BodyLine(root string) (string, error) {
	setting, _, _, err := settings(root)
	if err != nil {
		return "", err
	}
	if setting != "local" {
		return "", nil
	}
	state, _, err := StatePaths(root)
	if err != nil {
		return "", err
	}
	recorded, err := readState(state)
	if err != nil {
		return "", err
	}
	if recorded == nil {
		return "Roborev overgeslagen: geen reviewuitkomst vastgelegd", nil
	}
	if verdict, _ := recorded.Get("verdict"); verdict == "done" {
		return doneLine(recorded), nil
	}
	reason, _ := recorded.Get("reason")
	return "Roborev overgeslagen: " + pyStr(reason), nil
}

// doneLine is the body line of a done state: the marker, then the security-review outcome on a
// line of its own when the record has one. Nothing parses the marker out of a PR body, so the
// second line breaks no reader; an older record without the field gives the marker alone.
func doneLine(recorded *orderedjson.Object) string {
	sha, _ := recorded.Get("sha")
	agent, _ := recorded.Get("agent")
	security, _ := recorded.Get("security")
	return withSecurity(marker(pyStr(sha), asString(agent)), asString(security))
}

// withSecurity appends the security-review line to line when there is a text. The text is folded
// to one line: a path from a `-z` numstat may hold a newline, and the body gets one extra line only.
func withSecurity(line, security string) string {
	security = strings.Join(strings.Fields(security), " ")
	if security == "" {
		return line
	}
	return line + "\nRoborev security-review: " + security
}

// BodyLinePush is BodyLine for the workflow route: it reads the push records, never the branch
// record. The marker names the sha of the push record that covers HEAD the way the workflow
// pusher's check 5 counts it: push-<head>.json, or the newest done push record whose sha is an
// ancestor of HEAD with every commit after it the commit of a fixed finding. A skip in
// push-<head>.json repeats its reason; no covering record is a skip.
func BodyLinePush(root string) (string, error) {
	setting, _, _, err := settings(root)
	if err != nil {
		return "", err
	}
	if setting != "local" {
		return "", nil
	}
	head, err := git(root, true, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	own, _, err := PushPaths(root, head)
	if err != nil {
		return "", err
	}
	recorded, err := readState(own)
	if err != nil {
		return "", err
	}
	if recorded != nil {
		if verdict, _ := recorded.Get("verdict"); verdict == "done" {
			return doneLine(recorded), nil
		}
		reason, _ := recorded.Get("reason")
		return "Roborev overgeslagen: " + pyStr(reason), nil
	}
	if rec := coveringPushRecord(root, filepath.Dir(own), head); rec.SHA != "" {
		return withSecurity(marker(rec.SHA, rec.Agent), rec.Security), nil
	}
	return "Roborev overgeslagen: geen reviewuitkomst vastgelegd", nil
}

// marker is the PR-body marker of a recorded review; the agent is named only when known.
func marker(sha, agent string) string {
	if agent == "" {
		return fmt.Sprintf("<!-- roborev-lokaal: %s -->", sha)
	}
	return fmt.Sprintf("<!-- roborev-lokaal: %s agent: %s -->", sha, agent)
}

// asString is a state value as a string, "" when absent or not a string.
func asString(v any) string {
	s, _ := v.(string)
	return s
}

// pushRecord is the part of a push record that decides whether it covers HEAD.
type pushRecord struct {
	Outcome   string `json:"uitkomst"`
	SHA       string `json:"sha"`
	Agent     string `json:"agent"`
	Security  string `json:"beveiliging"`
	Decisions []struct {
		Outcome string `json:"uitkomst"`
		Commit  string `json:"commit"`
	} `json:"bevindingen"`
}

// minFixPrefix is the shortest abbreviation of a fix commit that counts, as for the pusher.
const minFixPrefix = 7

// coveringPushRecord is the newest done push-*.json in dir that covers head, or a record with an
// empty SHA.
func coveringPushRecord(root, dir, head string) pushRecord {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return pushRecord{}
	}
	type candidate struct {
		path string
		mod  int64
	}
	var found []candidate
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasPrefix(name, "push-") || !strings.HasSuffix(name, ".json") {
			continue
		}
		if info, err := e.Info(); err == nil {
			found = append(found, candidate{filepath.Join(dir, name), info.ModTime().UnixNano()})
		}
	}
	sort.Slice(found, func(i, j int) bool { return found[i].mod > found[j].mod })
	for _, c := range found {
		text, err := os.ReadFile(c.path)
		if err != nil {
			continue
		}
		var rec pushRecord
		if json.Unmarshal(text, &rec) != nil || rec.Outcome != "done" || !shaRe.MatchString(rec.SHA) {
			continue
		}
		if covers(root, rec, head) {
			return rec
		}
	}
	return pushRecord{}
}

// covers reports whether rec reviewed an ancestor of head after which every commit is a fix.
func covers(root string, rec pushRecord, head string) bool {
	if _, err := git(root, true, "merge-base", "--is-ancestor", rec.SHA, head); err != nil {
		return false
	}
	out, err := git(root, true, "rev-list", rec.SHA+".."+head)
	if err != nil {
		return false
	}
	after := strings.Fields(out)
	if len(after) == 0 {
		return true
	}
	for _, c := range after {
		fixed := false
		for _, d := range rec.Decisions {
			if d.Outcome == "fixed" && len(d.Commit) >= minFixPrefix && strings.HasPrefix(c, d.Commit) {
				fixed = true
				break
			}
		}
		if !fixed {
			return false
		}
	}
	return true
}
