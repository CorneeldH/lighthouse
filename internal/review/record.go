package review

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/datadir"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// SchemaVersion is the schema_version of the record that Write stores.
const SchemaVersion = 6

// DefaultSkillDirs is the skill directory per kind, relative to the repo root.
var DefaultSkillDirs = map[string]string{
	"plan": ".claude/skills/lighthouse-review-plan",
	"spec": ".claude/skills/lighthouse-review-spec",
}

// Kinds are the two reviews that share one record format.
var Kinds = []string{"plan", "spec"}

var (
	decisionsByKind = map[string][]string{
		"plan": {"accept", "reject", "spec", "accepted_open", "minor_yes", "minor_no"},
		"spec": {"accept", "reject", "defer", "accepted_open", "minor_yes", "minor_no"},
	}
	// closedByKind are the decisions that close a BLOCKER/MAJOR finding.
	closedByKind = map[string][]string{"plan": {"reject"}, "spec": {"reject", "defer"}}
	sourceNames  = []string{"codex", "fallback", "both"}
	severities   = []string{"BLOCKER", "MAJOR", "MINOR"}
	budgetFields = []string{"decision", "reason", "session_pct", "week_pct", "source", "thresholds"}
	// pairFiles are the files of the paired round-1 experiment that Write takes along.
	pairFiles = []string{
		"pair.json", "round-1.codex.json", "round-1.fallback.json",
		"round-1.blind-decisions.json", "round-1.sources.json",
	}
	roundFile  = regexp.MustCompile(`^round-(\d+)\.json$`)
	budgetFile = regexp.MustCompile(`^round-(\d+)\..+\.budget\.json$`)
	codexModel = regexp.MustCompile(`^(model|model_reasoning_effort)\s*=\s*"([^"]*)"`)
)

// InvalidError is a problem with the input that the operator can fix: the exit-2 class of
// Start, as ValueError was in the script.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return e.Msg }

// Deps are the seams of the record: the Codex version and the clock.
type Deps struct {
	CodexVersion func() *string
	Now          func() time.Time
}

// DefaultDeps is the production wiring.
func DefaultDeps() Deps {
	return Deps{CodexVersion: CodexVersion, Now: time.Now}
}

// CodexVersion is the output of `codex --version`, or nil when codex is not there or says nothing.
func CodexVersion() *string {
	out, err := exec.Command("codex", "--version").Output()
	if err != nil && len(out) == 0 {
		return nil
	}
	v := strings.TrimSpace(string(out))
	if v == "" {
		return nil
	}
	return &v
}

// Git runs git -C repo with args and returns its stdout.
func Git(repo string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return out, nil
}

// Sum is the hex sha256 of data.
func Sum(data []byte) string {
	h := sha256.Sum256(data)
	return hex.EncodeToString(h[:])
}

func blobSum(repo, sha, path string) (string, error) {
	blob, err := Git(repo, "show", sha+":"+path)
	if err != nil {
		return "", err
	}
	return Sum(blob), nil
}

// ChainKey is the file name of the document without directory and extension.
func ChainKey(doc string) string {
	base := doc
	if i := strings.LastIndex(base, "/"); i >= 0 {
		base = base[i+1:]
	}
	if i := strings.LastIndex(base, "."); i > 0 {
		base = base[:i]
	}
	return base
}

// RepoRelDoc makes doc relative to the repo root: a relative doc stays as it is, an absolute one
// inside the repo is made relative with filepath.Rel. A doc outside the repo is an *InvalidError
// that names the path as it was given.
func RepoRelDoc(repo, doc string) (string, error) {
	rel := doc
	if filepath.IsAbs(doc) {
		r, err := filepath.Rel(repo, doc)
		if err != nil {
			return "", &InvalidError{fmt.Sprintf("document is outside the repository root %s: %s", repo, doc)}
		}
		rel = r
	}
	rel = filepath.ToSlash(filepath.Clean(rel))
	if rel == ".." || strings.HasPrefix(rel, "../") {
		return "", &InvalidError{fmt.Sprintf("document is outside the repository root %s: %s", repo, doc)}
	}
	return rel, nil
}

// ignored reports whether git ignores doc, a path relative to repo: a work file, which has no
// commit. A tracked file is never ignored; any other answer of git (including an error) is no.
func ignored(repo, doc string) bool {
	_, err := Git(repo, "check-ignore", "-q", "--", doc)
	return err == nil
}

// checkCommitted is an *InvalidError when doc has uncommitted changes.
func checkCommitted(repo, doc, kind string) error {
	dirty, err := Git(repo, "status", "--porcelain", "--", doc)
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(dirty)) != "" {
		return &InvalidError{fmt.Sprintf("%s has uncommitted changes, commit first: %s", kind, doc)}
	}
	return nil
}

// setReviewedSums sets the sum and the artefact hash of the bytes of the work file that round 1
// reads: a work file has no commit to hash them from later.
func setReviewedSums(meta *orderedjson.Object, repo, doc, kind string) error {
	data, err := os.ReadFile(filepath.Join(repo, doc))
	if err != nil {
		return err
	}
	meta.Set(kind+"_sha256_reviewed", Sum(data))
	meta.Set(kind+"_artefact_reviewed", protocol.ArtefactHash(data))
	return nil
}

// AttemptRoot is where Start puts the attempt directories, relative to the repository root:
// inside the project, so reading a round file needs no permission rule, and below the work
// directory that init already ignores.
const AttemptRoot = ".lighthouse/work"

// Start reserves a new attempt directory under <repo>/AttemptRoot/<kind>-review/, atomically
// through mkdir, and writes attempt.json with the commit that round 1 reads. The
// <kind>-review directory carries its own .gitignore, so the attempt never dirties the work
// tree, also where the /.lighthouse/work/ rule is missing. A document that is missing or uncommitted
// is an *InvalidError, unless git ignores it: a work file needs no commit, and attempt.json then
// holds its sums.
func Start(doc, repo, kind string, deps Deps) (string, error) {
	given := doc
	doc, err := RepoRelDoc(repo, doc)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(filepath.Join(repo, doc))
	if err != nil || !info.Mode().IsRegular() {
		return "", &InvalidError{fmt.Sprintf("%s not found under the repository root: %s", kind, given)}
	}
	work := ignored(repo, doc)
	if !work {
		if err := checkCommitted(repo, doc, kind); err != nil {
			return "", err
		}
	}
	kindDir := filepath.Join(repo, filepath.FromSlash(AttemptRoot), kind+"-review")
	if err := os.MkdirAll(kindDir, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(kindDir, ".gitignore"), []byte("*\n"), 0o644); err != nil {
		return "", err
	}
	base := filepath.Join(kindDir, ChainKey(doc))
	if err := os.MkdirAll(base, 0o755); err != nil {
		return "", err
	}
	stamp := deps.Now().UTC().Format("20060102T150405Z")
	var attempt string
	for {
		var token [3]byte
		if _, err := rand.Read(token[:]); err != nil {
			return "", err
		}
		attempt = filepath.Join(base, stamp+"-"+hex.EncodeToString(token[:]))
		err := os.Mkdir(attempt, 0o755)
		if err == nil {
			break
		}
		if !errors.Is(err, fs.ErrExist) {
			return "", err
		}
	}
	head, err := Git(repo, "rev-parse", "HEAD")
	if err != nil {
		return "", err
	}
	meta := orderedjson.NewObject()
	meta.Set("kind", kind)
	meta.Set("chain_key", ChainKey(doc))
	meta.Set("attempt", filepath.Base(attempt))
	meta.Set(kind, doc)
	meta.Set("reviewed_sha", strings.TrimSpace(string(head)))
	if work {
		if err := setReviewedSums(meta, repo, doc, kind); err != nil {
			return "", err
		}
	}
	data, err := orderedjson.Marshal(meta)
	if err != nil {
		return "", err
	}
	return attempt, os.WriteFile(filepath.Join(attempt, "attempt.json"), data, 0o644)
}

// ReadMeta reads attempt.json; a missing kind (a v1/v2 attempt) is "plan".
func ReadMeta(attemptDir string) (map[string]any, error) {
	data, err := os.ReadFile(filepath.Join(attemptDir, "attempt.json"))
	if err != nil {
		return nil, err
	}
	var meta map[string]any
	if err := json.Unmarshal(data, &meta); err != nil {
		return nil, fmt.Errorf("attempt.json: %w", err)
	}
	if meta == nil {
		return nil, errors.New("attempt.json: not an object")
	}
	if _, ok := meta["kind"]; !ok {
		meta["kind"] = "plan"
	}
	return meta, nil
}

// metaString is the string at key of meta, or an error naming the key.
func metaString(meta map[string]any, key string) (string, error) {
	s, ok := meta[key].(string)
	if !ok {
		return "", fmt.Errorf("attempt.json: missing key '%s'", key)
	}
	return s, nil
}

func stagingDir(dataRoot, kind, chain, attempt string) string {
	return filepath.Join(dataRoot, kind+"-review", chain, "."+attempt+".tmp")
}

// Reserve puts the new attempt in the data directory at once: per chain the newest attempt is
// authoritative, even without a record. A failed reservation does not block the review: Write
// creates the directory after all. Every message goes to stderr.
func Reserve(attemptDir string, deps Deps, stderr io.Writer) {
	meta, err := ReadMeta(attemptDir)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "PLAN-REVIEW-RESERVATION FAILED: could not read attempt.json: %v\n", err)
		return
	}
	kind, _ := meta["kind"].(string)
	if err := reserve(attemptDir, meta, kind); err != nil {
		_, _ = fmt.Fprintf(stderr, "%s-REVIEW-RESERVATION FAILED: %v. The review carries on; "+
			"`write` creates the staging directory after all.\n", strings.ToUpper(kind), err)
	}
}

func reserve(attemptDir string, meta map[string]any, kind string) error {
	chain, err := metaString(meta, "chain_key")
	if err != nil {
		return err
	}
	attempt, err := metaString(meta, "attempt")
	if err != nil {
		return err
	}
	root, err := datadir.Dir(os.Getenv)
	if err != nil {
		return err
	}
	staging := stagingDir(root, kind, chain, attempt)
	if err := os.MkdirAll(filepath.Dir(staging), 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(staging, 0o755); err != nil {
		return err
	}
	return copyFile(filepath.Join(attemptDir, "attempt.json"), filepath.Join(staging, "attempt.json"))
}

// rounds lists the round-<n>.json files of attemptDir by round number.
func rounds(attemptDir string) (map[int]string, []int, error) {
	entries, err := os.ReadDir(attemptDir)
	if err != nil {
		return nil, nil, err
	}
	found := map[int]string{}
	for _, e := range entries {
		if m := roundFile.FindStringSubmatch(e.Name()); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, nil, err
			}
			found[n] = filepath.Join(attemptDir, e.Name())
		}
	}
	order := make([]int, 0, len(found))
	for n := range found {
		order = append(order, n)
	}
	sort.Ints(order)
	return found, order, nil
}

// budgetChecks is one entry per budget file of the runner; a file that is unreadable or not a
// JSON object becomes decision "unreadable".
func budgetChecks(attemptDir string) ([]any, error) {
	entries, err := os.ReadDir(attemptDir)
	if err != nil {
		return nil, err
	}
	type check struct {
		round int
		file  string
		obj   *orderedjson.Object
	}
	var checks []check
	for _, e := range entries {
		m := budgetFile.FindStringSubmatch(e.Name())
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			return nil, err
		}
		doc := orderedjson.NewObject()
		doc.Set("decision", "unreadable")
		if data, err := os.ReadFile(filepath.Join(attemptDir, e.Name())); err == nil {
			if parsed, err := orderedjson.Parse(data); err == nil {
				if obj, ok := parsed.(*orderedjson.Object); ok {
					doc = obj
				}
			}
		}
		checks = append(checks, check{n, e.Name(), doc})
	}
	sort.Slice(checks, func(i, j int) bool {
		if checks[i].round != checks[j].round {
			return checks[i].round < checks[j].round
		}
		return checks[i].file < checks[j].file
	})
	out := make([]any, 0, len(checks))
	for _, c := range checks {
		entry := orderedjson.NewObject()
		entry.Set("round", json.Number(strconv.Itoa(c.round)))
		entry.Set("file", c.file)
		for _, k := range budgetFields {
			v, _ := c.obj.Get(k) // a missing field is nil: null
			entry.Set(k, v)
		}
		out = append(out, entry)
	}
	return out, nil
}

// finding is one finding of a round, as the record keeps it.
type finding struct {
	id       string
	round    int
	severity string
	cat      any
	decision any // string or nil
	sameAs   any
	source   any // string or nil
	sevBySrc any // *orderedjson.Object or nil
}

func (f finding) object() *orderedjson.Object {
	o := orderedjson.NewObject()
	o.Set("finding_id", f.id)
	o.Set("round", json.Number(strconv.Itoa(f.round)))
	o.Set("severity", f.severity)
	o.Set("cat", f.cat)
	o.Set("decision", f.decision)
	o.Set("same_as", f.sameAs)
	o.Set("source", f.source)
	o.Set("severity_by_source", f.sevBySrc)
	return o
}

// roundDoc is a parsed round-<n>.json: the findings as objects, and whether it is a
// verification round (top-level key "verified").
type roundDoc struct {
	findings []map[string]any
	verified bool
}

func readRound(path string) (roundDoc, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return roundDoc{}, err
	}
	var doc map[string]any
	if err := json.Unmarshal(data, &doc); err != nil {
		return roundDoc{}, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	raw, ok := doc["findings"].([]any)
	if !ok {
		return roundDoc{}, fmt.Errorf("%s: missing key 'findings'", filepath.Base(path))
	}
	out := roundDoc{}
	_, out.verified = doc["verified"]
	for _, f := range raw {
		obj, ok := f.(map[string]any)
		if !ok {
			return roundDoc{}, fmt.Errorf("%s: a finding is not an object", filepath.Base(path))
		}
		out.findings = append(out.findings, obj)
	}
	return out, nil
}

func (r roundDoc) severity(i int) (string, error) {
	s, ok := r.findings[i]["severity"].(string)
	if !ok {
		return "", errors.New("missing key 'severity'")
	}
	return s, nil
}

func findingID(n, index int) string { return "r" + strconv.Itoa(n) + "-f" + strconv.Itoa(index) }

// pyStr quotes s the way Python's repr does for the plain strings that appear in messages.
func pyStr(v any) string {
	if s, ok := v.(string); ok {
		return "'" + s + "'"
	}
	if v == nil {
		return "None"
	}
	return fmt.Sprint(v)
}

func readJSONList(path string) ([]any, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parsed, err := orderedjson.Parse(data)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", filepath.Base(path), err)
	}
	list, ok := parsed.([]any)
	if !ok {
		return nil, fmt.Errorf("%s: expected a list, got %s", filepath.Base(path), jsonTypeName(parsed))
	}
	return list, nil
}

func jsonTypeName(v any) string {
	switch v.(type) {
	case *orderedjson.Object:
		return "dict"
	case []any:
		return "list"
	case string:
		return "str"
	case nil:
		return "NoneType"
	case bool:
		return "bool"
	default:
		return "number"
	}
}

// decisions are the decisions of round n per finding_id: every ID exists and occurs once.
func decisions(attemptDir string, n, nFindings int, kind string) (map[string]*orderedjson.Object, error) {
	name := fmt.Sprintf("round-%d.decisions.json", n)
	sidecar := filepath.Join(attemptDir, name)
	if !isFile(sidecar) {
		return map[string]*orderedjson.Object{}, nil
	}
	allowed, ok := decisionsByKind[kind]
	if !ok {
		return nil, fmt.Errorf("unknown kind %s", pyStr(kind))
	}
	rows, err := readJSONList(sidecar)
	if err != nil {
		return nil, err
	}
	byID := map[string]*orderedjson.Object{}
	for _, r := range rows {
		row, ok := r.(*orderedjson.Object)
		if !ok {
			return nil, fmt.Errorf("%s: row is no object but %s", name, jsonTypeName(r))
		}
		fid, _ := row.Get("finding_id")
		d, _ := row.Get("decision")
		if ds, isStr := d.(string); !isStr || !slices.Contains(allowed, ds) {
			return nil, fmt.Errorf("%s: unknown decision %s", name, pyStr(d))
		}
		id, isStr := fid.(string)
		if !isStr || !validFindingID(id, n, nFindings) {
			return nil, fmt.Errorf("%s: finding_id %s does not exist in round %d", name, pyStr(fid), n)
		}
		if _, dup := byID[id]; dup {
			return nil, fmt.Errorf("%s: finding_id %s occurs twice", name, pyStr(fid))
		}
		byID[id] = row
	}
	return byID, nil
}

func validFindingID(id string, n, nFindings int) bool {
	for i := 1; i <= nFindings; i++ {
		if id == findingID(n, i) {
			return true
		}
	}
	return false
}

// sourceRow is the source of one round-1 finding.
type sourceRow struct {
	source string
	bySrc  *orderedjson.Object
}

// sources is the source per round-1 finding from round-1.sources.json, nil without a pair.
func sources(attemptDir string, nFindings int) (map[string]sourceRow, error) {
	const name = "round-1.sources.json"
	sidecar := filepath.Join(attemptDir, name)
	if !isFile(sidecar) {
		return nil, nil
	}
	rows, err := readJSONList(sidecar)
	if err != nil {
		return nil, err
	}
	byID := map[string]sourceRow{}
	for _, r := range rows {
		row, ok := r.(*orderedjson.Object)
		if !ok {
			return nil, fmt.Errorf("%s: row is no object but %s", name, jsonTypeName(r))
		}
		fid, _ := row.Get("finding_id")
		src, _ := row.Get("source")
		srcName, isStr := src.(string)
		if !isStr || !slices.Contains(sourceNames, srcName) {
			return nil, fmt.Errorf("%s: unknown source %s at %s", name, pyStr(src), pyStr(fid))
		}
		bySrc, err := severityBySource(row)
		if err != nil {
			return nil, fmt.Errorf("%s: invalid severity_by_source at %s: %w", name, pyStr(fid), err)
		}
		id, isStr := fid.(string)
		if !isStr || !validFindingID(id, 1, nFindings) {
			return nil, fmt.Errorf("%s: finding_id %s does not exist in round 1", name, pyStr(fid))
		}
		if _, dup := byID[id]; dup {
			return nil, fmt.Errorf("%s: finding_id %s occurs twice", name, pyStr(fid))
		}
		byID[id] = sourceRow{srcName, bySrc}
	}
	var missing []string
	for i := 1; i <= nFindings; i++ {
		if _, ok := byID[findingID(1, i)]; !ok {
			missing = append(missing, findingID(1, i))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return nil, fmt.Errorf("%s: misses finding_id(s) %s", name, strings.Join(missing, ", "))
	}
	return byID, nil
}

// falsy is Python's truthiness for a parsed JSON value: null, false, 0, "", [] and {}.
func falsy(v any) bool {
	switch t := v.(type) {
	case nil:
		return true
	case bool:
		return !t
	case string:
		return t == ""
	case json.Number:
		f, err := t.Float64()
		return err == nil && f == 0
	case []any:
		return len(t) == 0
	case *orderedjson.Object:
		return len(t.Keys()) == 0
	}
	return false
}

// severityBySource is the severity_by_source of a sources row: a missing or falsy value is {};
// otherwise an object of codex/fallback to a severity.
func severityBySource(row *orderedjson.Object) (*orderedjson.Object, error) {
	v, _ := row.Get("severity_by_source")
	if falsy(v) {
		return orderedjson.NewObject(), nil
	}
	obj, ok := v.(*orderedjson.Object)
	if !ok {
		return nil, fmt.Errorf("%v", v)
	}
	for _, k := range obj.Keys() {
		sev, _ := obj.Get(k)
		s, isStr := sev.(string)
		if (k != "codex" && k != "fallback") || !isStr || !slices.Contains(severities, s) {
			return nil, fmt.Errorf("%s: %v", k, sev)
		}
	}
	return obj, nil
}

// buildFindings is all findings over all rounds, plus round_kinds and the round-1 sources.
func buildFindings(attemptDir string, paths map[int]string, order []int, kind string) ([]finding, []string, map[string]sourceRow, error) {
	var findings []finding
	var roundKinds []string
	var srcs map[string]sourceRow
	for _, n := range order {
		doc, err := readRound(paths[n])
		if err != nil {
			return nil, nil, nil, err
		}
		if doc.verified {
			roundKinds = append(roundKinds, "verify")
		} else {
			roundKinds = append(roundKinds, "review")
		}
		byID, err := decisions(attemptDir, n, len(doc.findings), kind)
		if err != nil {
			return nil, nil, nil, err
		}
		if n == 1 {
			if srcs, err = sources(attemptDir, len(doc.findings)); err != nil {
				return nil, nil, nil, err
			}
		}
		for i, raw := range doc.findings {
			sev, err := doc.severity(i)
			if err != nil {
				return nil, nil, nil, err
			}
			f := finding{id: findingID(n, i+1), round: n, severity: sev, cat: raw["cat"]}
			if row := byID[f.id]; row != nil {
				f.decision, _ = row.Get("decision")
				f.sameAs, _ = row.Get("same_as")
			}
			if s, ok := srcs[f.id]; ok && n == 1 {
				f.source, f.sevBySrc = s.source, s.bySrc
			}
			findings = append(findings, f)
		}
	}
	return findings, roundKinds, srcs, nil
}

func codexConfig(codexHome string) (map[string]string, error) {
	values := map[string]string{}
	path := filepath.Join(codexHome, "config.toml")
	if !isFile(path) {
		return values, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		if m := codexModel.FindStringSubmatch(line); m != nil {
			values[m[1]] = m[2]
		}
	}
	return values, nil
}

// Issue is the issue that stands in for the specs of a plan review.
type Issue struct {
	Number    int
	FetchedAt string
	Sum       string // sha256 of the issue body
}

// Trajectory is the repository and issue that a record belongs to.
type Trajectory struct {
	Repo  string
	Issue int
}

// RecordInput is what BuildRecord needs besides the attempt directory.
type RecordInput struct {
	Repo          string
	Outcome       string
	ReviewMode    string
	Specs         []string
	FinalSHA      string
	Level         string
	ReviewerModel string
	SkillDir      string // repo-relative, or absolute
	CodexHome     string
	Issue         *Issue
	ShadowModel   string
	Trajectory    *Trajectory // nil when repo or issue is unknown
	// Assignment is "standard" (or empty) or "variant:<component>=<choice>", as the prompt of the
	// run carried it; AssignmentApplied is whether the review followed it, required for a variant.
	Assignment        string
	AssignmentApplied *bool
}

// CheckAssignment is the error of an assignment the record cannot take: a form other than
// standard or variant:<component>=<choice> with a component and choice that can be assigned, or a
// variant without the note whether it was applied.
func CheckAssignment(assignment string, applied *bool) error {
	if assignment == "" || assignment == "standard" {
		return nil
	}
	if _, _, ok := repoconfig.ParseAssignment(assignment); !ok {
		return fmt.Errorf("assignment %q: want standard or variant:<component>=<choice> (component plan_review or spec_review, choice codex or opus)", assignment)
	}
	if applied == nil {
		return fmt.Errorf("assignment %q needs --assignment-applied=true or =false", assignment)
	}
	return nil
}

// checkAssignmentKind is the error of a variant of another component than the review of kind:
// such a variant does not apply here, so the skill records standard for it.
func checkAssignmentKind(assignment, kind string) error {
	component, _, ok := repoconfig.ParseAssignment(assignment)
	if ok && component != kind+"_review" {
		return fmt.Errorf("assignment %q belongs to another component than %s_review: record --assignment standard", assignment, kind)
	}
	return nil
}

func closes(kind, decision string) bool { return slices.Contains(closedByKind[kind], decision) }

// BuildRecord reads the attempt directory and returns the record, validated: every finding
// decided (unless aborted), nothing still open at converged, every open point accepted at
// round_limit.
func BuildRecord(attemptDir string, in RecordInput, deps Deps) (*orderedjson.Object, error) {
	meta, err := readRecordMeta(attemptDir)
	if err != nil {
		return nil, err
	}
	kind := meta.kind
	paths, order, err := rounds(attemptDir)
	if err != nil {
		return nil, err
	}
	last, err := lastCompleteRound(attemptDir, paths, order)
	if err != nil {
		return nil, err
	}

	findings, roundKinds, srcs, err := buildFindings(attemptDir, paths, order, kind)
	if err != nil {
		return nil, err
	}
	paired := srcs != nil
	if err := checkShadowModel(paired, in.ShadowModel); err != nil {
		return nil, err
	}
	lastOpen, err := checkDecided(findings, kind, in.Outcome, last)
	if err != nil {
		return nil, err
	}

	cfg, err := codexConfig(in.CodexHome)
	if err != nil {
		return nil, err
	}
	reviewer, err := recordReviewer(in, cfg, deps)
	if err != nil {
		return nil, err
	}

	rec := orderedjson.NewObject()
	rec.Set("schema_version", json.Number(strconv.Itoa(SchemaVersion)))
	rec.Set("kind", kind)
	rec.Set("chain_key", meta.chain)
	rec.Set("attempt", meta.attempt)
	rec.Set("review_mode", in.ReviewMode)
	rec.Set(kind, meta.docPath)
	rec.Set("reviewed_sha", meta.reviewedSHA)
	rec.Set("final_sha", in.FinalSHA)
	if err := setDocSums(rec, attemptDir, in, meta, order); err != nil {
		return nil, err
	}
	rec.Set("issue_spec", issueSpecValue(in.Issue))
	rec.Set("trajectory", trajectoryValue(in.Trajectory))
	if err := setSkillSums(rec, in.Repo, in.SkillDir); err != nil {
		return nil, err
	}
	rec.Set("reviewer", reviewer)
	rec.Set("level", recordLevel(in, cfg))
	if err := setAssignment(rec, in, kind); err != nil {
		return nil, err
	}
	rec.Set("rounds", json.Number(strconv.Itoa(len(order))))
	kinds := make([]any, len(roundKinds))
	for i, k := range roundKinds {
		kinds[i] = k
	}
	rec.Set("round_kinds", kinds)
	rec.Set("outcome", in.Outcome)
	rec.Set("paired", paired)
	rec.Set("shadow", shadowValue(paired, in.ShadowModel))
	checks, err := budgetChecks(attemptDir)
	if err != nil {
		return nil, err
	}
	rec.Set("budget_checks", checks)
	objects := make([]any, len(findings))
	for i, f := range findings {
		objects[i] = f.object()
	}
	rec.Set("findings", objects)
	rec.Set("last_round_open", lastOpen)
	rec.Set("written_at", deps.Now().UTC().Format("2006-01-02T15:04:05")+"+00:00")
	return rec, nil
}

// recordMeta is what BuildRecord takes from attempt.json.
type recordMeta struct {
	kind, docPath, reviewedSHA, chain, attempt string
	// reviewedSum is the sum of the work file at round 1; empty for a tracked document.
	reviewedSum string
}

// readRecordMeta reads attempt.json of attemptDir: a known kind and the four string keys, checked
// in that order.
func readRecordMeta(attemptDir string) (recordMeta, error) {
	meta, err := ReadMeta(attemptDir)
	if err != nil {
		return recordMeta{}, err
	}
	kind, _ := meta["kind"].(string)
	if _, ok := decisionsByKind[kind]; !ok {
		return recordMeta{}, fmt.Errorf("unknown kind %s", pyStr(meta["kind"]))
	}
	m := recordMeta{kind: kind}
	m.reviewedSum, _ = meta[kind+"_sha256_reviewed"].(string)
	for _, f := range []struct {
		key string
		to  *string
	}{{kind, &m.docPath}, {"reviewed_sha", &m.reviewedSHA}, {"chain_key", &m.chain}, {"attempt", &m.attempt}} {
		if *f.to, err = metaString(meta, f.key); err != nil {
			return recordMeta{}, err
		}
	}
	return m, nil
}

// lastCompleteRound is the last round number of order, or the error of no rounds or of a gap
// in 1..last.
func lastCompleteRound(attemptDir string, paths map[int]string, order []int) (int, error) {
	if len(order) == 0 {
		return 0, fmt.Errorf("no round-<n>.json in %s", attemptDir)
	}
	last := order[len(order)-1]
	var missing []string
	for n := 1; n <= last; n++ {
		if _, ok := paths[n]; !ok {
			missing = append(missing, strconv.Itoa(n))
		}
	}
	if len(missing) > 0 {
		return 0, fmt.Errorf("missing round(s) in %s: %s", attemptDir, strings.Join(missing, ", "))
	}
	return last, nil
}

// checkShadowModel is the error of a shadow model without a paired round 1, or the other way
// round.
func checkShadowModel(paired bool, shadowModel string) error {
	if paired && shadowModel == "" {
		return errors.New("--shadow-model is required: round-1.sources.json exists (round 1 is paired)")
	}
	if !paired && shadowModel != "" {
		return errors.New("--shadow-model belongs only to a paired round 1 (round-1.sources.json is missing)")
	}
	return nil
}

// checkDecided returns last_round_open, or the error of a finding without a decision (unless
// aborted), of a point still open at converged, or of one not accepted at round_limit.
func checkDecided(findings []finding, kind, outcome string, last int) ([]any, error) {
	var undecided []string
	for _, f := range findings {
		if f.decision == nil {
			undecided = append(undecided, f.id)
		}
	}
	if len(undecided) > 0 && outcome != "aborted" {
		return nil, fmt.Errorf("no decision for %s; at %s every finding has one (one sidecar per round, the last one too)",
			strings.Join(undecided, ", "), outcome)
	}
	lastOpen, stillOpen, unaccepted := lastRoundOpen(findings, kind, last)
	if outcome == "converged" && len(stillOpen) > 0 {
		return nil, fmt.Errorf("converged, but %s is still open: a fix after the last round is unreviewed (skill step 8, *Open*)",
			strings.Join(stillOpen, ", "))
	}
	if outcome == "round_limit" && len(unaccepted) > 0 {
		return nil, fmt.Errorf("round_limit, but %s carries no accepted_open: run 'lighthouse plan-review-record accept-open <ATTEMPT> --doc <DOC>' first",
			strings.Join(unaccepted, ", "))
	}
	return lastOpen, nil
}

// lastRoundOpen is the BLOCKER and MAJOR findings of round last as last_round_open, with the ids
// of those still open and of those still open without accepted_open.
func lastRoundOpen(findings []finding, kind string, last int) (lastOpen []any, stillOpen, unaccepted []string) {
	lastOpen = []any{}
	for _, f := range findings {
		if f.round != last || (f.severity != "BLOCKER" && f.severity != "MAJOR") {
			continue
		}
		o := orderedjson.NewObject()
		o.Set("finding_id", f.id)
		o.Set("severity", f.severity)
		o.Set("decision", f.decision)
		lastOpen = append(lastOpen, o)
		d, _ := f.decision.(string)
		if !closes(kind, d) {
			stillOpen = append(stillOpen, f.id)
			if d != "accepted_open" {
				unaccepted = append(unaccepted, f.id)
			}
		}
	}
	return lastOpen, stillOpen, unaccepted
}

// recordReviewer is the reviewer object: the given model at fallback, else the model of the
// Codex config and the Codex version.
func recordReviewer(in RecordInput, cfg map[string]string, deps Deps) (*orderedjson.Object, error) {
	reviewer := orderedjson.NewObject()
	if in.ReviewMode == "fallback" {
		if in.ReviewerModel == "" {
			return nil, errors.New("--reviewer-model is required with --review-mode fallback")
		}
		reviewer.Set("model", in.ReviewerModel)
		reviewer.Set("codex_version", nil)
		reviewer.Set("same_family", true)
		return reviewer, nil
	}
	model := "unknown"
	if m, ok := cfg["model"]; ok {
		model = m
	}
	reviewer.Set("model", model)
	var version any
	if v := deps.CodexVersion(); v != nil {
		version = *v
	}
	reviewer.Set("codex_version", version)
	reviewer.Set("same_family", in.ReviewMode == "codex_same_family")
	return reviewer, nil
}

// setDocSums sets the sums of the document at the reviewed and the final state, and the specs
// with their sums. A tracked document is hashed at the reviewed and the final commit; a work
// file has the sum of round 1 from attempt.json and is hashed as it is now, and the record also
// gets the artefact hash of every round.
func setDocSums(rec *orderedjson.Object, attemptDir string, in RecordInput, meta recordMeta, order []int) error {
	reviewed, final := meta.reviewedSum, ""
	var err error
	if meta.reviewedSum != "" {
		if final, err = stageWorkDoc(attemptDir, in.Repo, meta); err != nil {
			return err
		}
	} else if reviewed, final, err = commitSums(in, meta); err != nil {
		return err
	}
	rec.Set(meta.kind+"_sha256_reviewed", reviewed)
	rec.Set(meta.kind+"_sha256_final", final)
	specs := []any{}
	for _, s := range in.Specs {
		hash, err := specSum(in, s)
		if err != nil {
			return err
		}
		o := orderedjson.NewObject()
		o.Set("path", s)
		o.Set("sha256", hash)
		specs = append(specs, o)
	}
	rec.Set("specs", specs)
	if meta.reviewedSum == "" {
		return nil
	}
	artefacts, err := roundArtefacts(attemptDir, order)
	rec.Set("round_artefacts", artefacts)
	return err
}

// commitSums are the sums of the tracked document at the reviewed and at the final commit.
func commitSums(in RecordInput, meta recordMeta) (reviewed, final string, err error) {
	if reviewed, err = blobSum(in.Repo, meta.reviewedSHA, meta.docPath); err != nil {
		return "", "", err
	}
	final, err = blobSum(in.Repo, in.FinalSHA, meta.docPath)
	return reviewed, final, err
}

// stageWorkDoc copies the work file as it is now to <kind>.md in attemptDir, for Write to put
// next to record.json, and returns its sum.
func stageWorkDoc(attemptDir, repo string, meta recordMeta) (string, error) {
	data, err := os.ReadFile(filepath.Join(repo, meta.docPath))
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(attemptDir, meta.kind+".md"), data, 0o644); err != nil {
		return "", err
	}
	return Sum(data), nil
}

// specSum is the sum of a spec: of the file for a work file, else at the final commit.
func specSum(in RecordInput, spec string) (string, error) {
	if !ignored(in.Repo, spec) {
		return blobSum(in.Repo, in.FinalSHA, spec)
	}
	data, err := os.ReadFile(filepath.Join(in.Repo, spec))
	if err != nil {
		return "", err
	}
	return Sum(data), nil
}

// roundArtefacts is, per round of order, the artefact hash of round-<n>.snapshot.md, the version
// that round read; nil for a round without a snapshot.
func roundArtefacts(attemptDir string, order []int) ([]any, error) {
	out := make([]any, len(order))
	for i, n := range order {
		data, err := os.ReadFile(filepath.Join(attemptDir, fmt.Sprintf("round-%d.snapshot.md", n)))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out[i] = protocol.ArtefactHash(data)
	}
	return out, nil
}

// issueSpecValue is the issue_spec of the record: nil without an issue.
func issueSpecValue(issue *Issue) any {
	if issue == nil {
		return nil
	}
	o := orderedjson.NewObject()
	o.Set("issue", json.Number(strconv.Itoa(issue.Number)))
	o.Set("fetched_at", issue.FetchedAt)
	o.Set("sha256", issue.Sum)
	o.Set("file", fmt.Sprintf("issue-%d.md", issue.Number))
	return o
}

// trajectoryValue is the trajectory of the record: nil when unknown.
func trajectoryValue(trajectory *Trajectory) any {
	if trajectory == nil {
		return nil
	}
	o := orderedjson.NewObject()
	o.Set("repo", trajectory.Repo)
	o.Set("issue", json.Number(strconv.Itoa(trajectory.Issue)))
	return o
}

// setSkillSums sets the sums of the prompt and schema files in the skill directory (relative to
// repo unless absolute); an optional file that is missing is nil.
func setSkillSums(rec *orderedjson.Object, repo, skillDir string) error {
	skill := skillDir
	if !filepath.IsAbs(skill) {
		skill = filepath.Join(repo, skill)
	}
	for _, f := range []struct {
		key, file string
		required  bool
	}{
		{"prompt_sha256", "reviewer-prompt.md", true},
		{"verifier_prompt_sha256", "verifier-prompt.md", false},
		{"schema_sha256", "findings.schema.json", true},
		{"verification_schema_sha256", "verification.schema.json", false},
	} {
		path := filepath.Join(skill, f.file)
		if !f.required && !isFile(path) {
			rec.Set(f.key, nil)
			continue
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rec.Set(f.key, Sum(data))
	}
	return nil
}

// recordLevel is the level of the record: the given one, nil at fallback, else the reasoning
// effort of the Codex config (nil when it has none).
func recordLevel(in RecordInput, cfg map[string]string) any {
	switch {
	case in.Level != "":
		return in.Level
	case in.ReviewMode == "fallback":
		return nil
	default:
		if effort, ok := cfg["model_reasoning_effort"]; ok {
			return effort
		}
		return nil
	}
}

// setAssignment checks the assignment and sets it with whether it was applied.
func setAssignment(rec *orderedjson.Object, in RecordInput, kind string) error {
	if err := CheckAssignment(in.Assignment, in.AssignmentApplied); err != nil {
		return err
	}
	if err := checkAssignmentKind(in.Assignment, kind); err != nil {
		return err
	}
	if in.Assignment == "" || in.Assignment == "standard" {
		rec.Set("assignment", "standard")
		rec.Set("assignment_applied", nil)
	} else {
		rec.Set("assignment", in.Assignment)
		rec.Set("assignment_applied", *in.AssignmentApplied)
	}
	return nil
}

// shadowValue is the shadow reviewer of a paired round 1: nil when not paired.
func shadowValue(paired bool, shadowModel string) any {
	if !paired {
		return nil
	}
	shadow := orderedjson.NewObject()
	shadow.Set("model", shadowModel)
	shadow.Set("same_family", true)
	return shadow
}

// rename is os.Rename; a test replaces it to make the last step of Write fail.
var rename = os.Rename

func recordString(record *orderedjson.Object, key string) (string, error) {
	v, _ := record.Get(key)
	s, ok := v.(string)
	if !ok {
		return "", fmt.Errorf("record: missing key '%s'", key)
	}
	return s, nil
}

// Write fills the staging directory of Reserve with the attempt files, record.json last, and
// renames it to the final directory in one step. The final directory is never overwritten.
func Write(attemptDir string, record *orderedjson.Object, dataRoot, issueBody string) (string, error) {
	kind, err := recordString(record, "kind")
	if err != nil {
		return "", err
	}
	chain, err := recordString(record, "chain_key")
	if err != nil {
		return "", err
	}
	attempt, err := recordString(record, "attempt")
	if err != nil {
		return "", err
	}
	final := filepath.Join(dataRoot, kind+"-review", chain, attempt)
	staging := stagingDir(dataRoot, kind, chain, attempt)
	if _, err := os.Lstat(final); err == nil {
		return "", fmt.Errorf("attempt already exists in the data directory: %s", final)
	}
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	entries, err := os.ReadDir(attemptDir)
	if err != nil {
		return "", err
	}
	for _, e := range entries { // ReadDir sorts by name
		name := e.Name()
		if roundFile.MatchString(name) || budgetFile.MatchString(name) ||
			strings.HasSuffix(name, ".decisions.json") || name == "attempt.json" || name == kind+".md" || slices.Contains(pairFiles, name) {
			if err := copyFile(filepath.Join(attemptDir, name), filepath.Join(staging, name)); err != nil {
				return "", err
			}
		}
	}
	if issueBody != "" {
		spec, _ := record.Get("issue_spec")
		obj, ok := spec.(*orderedjson.Object)
		if !ok {
			return "", errors.New("record: issue body given, but no issue_spec")
		}
		file, _ := obj.Get("file")
		name, _ := file.(string)
		if err := copyFile(issueBody, filepath.Join(staging, name)); err != nil {
			return "", err
		}
	}
	data, err := orderedjson.Marshal(record)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(staging, "record.json"), data, 0o644); err != nil {
		return "", err
	}
	return final, rename(staging, final)
}
