package realized

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	scoreName   = "adopted_realized"
	scoreSource = "lighthouse"
)

// findingKey is the key of a review finding: round and index in that round.
var findingKey = regexp.MustCompile(`^r([1-9][0-9]*)-f([1-9][0-9]*)$`)

type adopted struct {
	id                      int64
	key, component, recPath string
}

// Measure judges every adopted finding of the plan and spec reviews of the trajectory (repo,
// issue) that has no verdict yet, writes one adopted_realized score each and one output line
// "realized #<issue> <key>: <label> — <reason>". comments are the comments of the issue, which
// hold the version chains of spec and plan. A score that cannot be written is an output line,
// never an error; an error is only a failed read of the database.
func Measure(ctx context.Context, db *sql.DB, comments []protocol.Comment, repo string, issue int, now time.Time, out io.Writer) error {
	findings, err := adoptedFindings(ctx, db, repo, issue)
	if err != nil {
		return err
	}
	records := map[string]*recordDoc{}
	for _, f := range findings {
		sourceID := repo + ":" + strconv.FormatInt(f.id, 10) + ":" + scoreName
		done, err := scored(ctx, db, sourceID)
		if err != nil {
			return err
		}
		if done {
			continue
		}
		rec, ok := records[f.recPath]
		if !ok {
			rec = readRecord(f.recPath)
			records[f.recPath] = rec
		}
		if _, err := fmt.Fprintln(out, judgeAndRecord(ctx, db, rec, f, comments, repo, issue, now)); err != nil {
			return err
		}
	}
	return nil
}

// judgeAndRecord judges one finding, writes its score and returns the output line. A record that
// cannot be read now may be readable later: no verdict, so a later run tries again.
func judgeAndRecord(ctx context.Context, db *sql.DB, rec *recordDoc, f adopted, comments []protocol.Comment, repo string, issue int, now time.Time) string {
	if rec.retry != "" {
		return fmt.Sprintf("realized #%d %s: not judged, tries again later — %s", issue, f.key, rec.retry)
	}
	v := rec.judge(f, comments, issue)
	line := fmt.Sprintf("realized #%d %s: %s — %s", issue, f.key, v.Label, v.Reason)
	id := strconv.FormatInt(f.id, 10)
	err := telemetry.RecordScore(ctx, db, telemetry.ScoreRecord{
		Origin: telemetry.Origin{Source: scoreSource, SourceID: repo + ":" + id + ":" + scoreName, RecordedAt: now},
		Repo:   repo, Name: scoreName, Label: v.Label,
		SubjectKind: telemetry.SubjectFinding, SubjectID: id, Annotator: telemetry.AnnotatorCode,
	})
	if err != nil {
		line += fmt.Sprintf(" (not recorded: %s)", oneLine(err.Error()))
	}
	return line
}

// adoptedWhere selects the adopted findings of the plan and spec reviews of one trajectory
// (repo, issue); the arguments are repo and issue.
const adoptedWhere = `t.repo = ? COLLATE NOCASE AND t.issue = ? AND f.decision = 'adopted'
	  AND f.component IN ('plan_review', 'spec_review')`

// HasUnscored reports that the trajectory has an adopted finding of a plan or spec review without
// an adopted_realized score, so that Measure has something to judge. The source id is the one
// Measure looks up.
func HasUnscored(ctx context.Context, db *sql.DB, repo string, issue int) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE `+adoptedWhere+` AND NOT EXISTS (SELECT 1 FROM scores s
			WHERE s.source = ? AND s.source_id = ? || ':' || f.id || ':' || ?)`,
		repo, issue, scoreSource, repo, scoreName).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("realized: read findings: %w", err)
	}
	return n > 0, nil
}

func adoptedFindings(ctx context.Context, db *sql.DB, repo string, issue int) ([]adopted, error) {
	rows, err := db.QueryContext(ctx, `SELECT f.id, f.finding_key, f.component, f.record_path
		FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE `+adoptedWhere+` ORDER BY f.id`, repo, issue)
	if err != nil {
		return nil, fmt.Errorf("realized: read findings: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []adopted
	for rows.Next() {
		var f adopted
		if err := rows.Scan(&f.id, &f.key, &f.component, &f.recPath); err != nil {
			return nil, fmt.Errorf("realized: read findings: %w", err)
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// scored reports that the score with this source id exists: its verdict stands.
func scored(ctx context.Context, db *sql.DB, sourceID string) (bool, error) {
	var n int
	err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM scores WHERE source = ? AND source_id = ?`,
		scoreSource, sourceID).Scan(&n)
	if err != nil {
		return false, fmt.Errorf("realized: read scores: %w", err)
	}
	return n > 0, nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// recordDoc is what one record.json says about the reviewed file, and the files next to it.
type recordDoc struct {
	dir       string
	kind      string // spec or plan
	file      string // the reviewed file, the file of its chain
	artefacts []any  // hash per round, null for a round without a snapshot
	hasArte   bool
	err       string // the record is no usable JSON: a permanent not_measurable
	retry     string // record.json or <kind>.md cannot be read: no verdict, a later run retries
	final     string // content of <kind>.md next to the record
}

func readRecord(path string) *recordDoc {
	d := &recordDoc{dir: filepath.Dir(path)}
	data, err := os.ReadFile(path)
	if err != nil {
		d.retry = "record unreadable: " + oneLine(err.Error())
		return d
	}
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		d.err = "record is no JSON object: " + oneLine(err.Error())
		return d
	}
	d.kind, _ = raw["kind"].(string)
	if d.kind != "spec" && d.kind != "plan" {
		d.err = "record has no kind spec or plan"
		return d
	}
	d.file, _ = raw[d.kind].(string)
	d.artefacts, d.hasArte = raw["round_artefacts"].([]any)
	if body, err := os.ReadFile(filepath.Join(d.dir, d.kind+".md")); err == nil {
		d.final = string(body)
	} else {
		d.retry = d.kind + ".md next to the record is unreadable: " + oneLine(err.Error())
	}
	return d
}

// judge is the verdict of one adopted finding of the record.
func (d *recordDoc) judge(f adopted, cs []protocol.Comment, issue int) Verdict {
	if d.err != "" {
		return Verdict{LabelNotMeasurable, d.err}
	}
	m := findingKey.FindStringSubmatch(f.key)
	if m == nil {
		return Verdict{LabelUnknown, "finding_key " + strconv.Quote(f.key) + " is not r<n>-f<m>"}
	}
	round, _ := strconv.Atoi(m[1])
	index, _ := strconv.Atoi(m[2])
	reviewed, nm := d.reviewed(cs, round)
	if nm != "" {
		return Verdict{LabelNotMeasurable, nm}
	}
	if d.file == "" {
		return Verdict{LabelNotMeasurable, "record names no " + d.kind + " file"}
	}
	last, ok := versionContent(cs, d.kind, d.file, protocol.ArtefactHash([]byte(d.final)))
	if !ok {
		return Verdict{LabelNotMeasurable, "the last version of " + d.file + " is not a complete version in the chain"}
	}
	section, why := d.section(round, index)
	if why != "" {
		return Verdict{LabelUnknown, why}
	}
	return Judge(section, d.reason(round, f.key), reviewed, last, issue)
}

// reviewed is the content of the version that the round read; a non-empty reason says why not.
func (d *recordDoc) reviewed(cs []protocol.Comment, round int) (string, string) {
	if !d.hasArte {
		return "", "record has no round_artefacts"
	}
	if round > len(d.artefacts) {
		return "", fmt.Sprintf("round_artefacts has no entry for round %d", round)
	}
	hash, _ := d.artefacts[round-1].(string)
	if hash == "" {
		return "", fmt.Sprintf("round_artefacts has no hash for round %d", round)
	}
	if d.file == "" {
		return "", "record names no " + d.kind + " file"
	}
	content, ok := versionContent(cs, d.kind, d.file, hash)
	if !ok {
		return "", fmt.Sprintf("the version of round %d (%s) is not a complete version in the chain of %s", round, hash, d.file)
	}
	return content, ""
}

// section is the section name the finding names, in round-<round>.json.
func (d *recordDoc) section(round, index int) (string, string) {
	name := fmt.Sprintf("round-%d.json", round)
	data, err := os.ReadFile(filepath.Join(d.dir, name))
	if err != nil {
		return "", name + " is unreadable"
	}
	var doc struct {
		Findings []map[string]any `json:"findings"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return "", name + " is no review round"
	}
	if index > len(doc.Findings) {
		return "", fmt.Sprintf("%s has no finding %d", name, index)
	}
	for _, key := range []string{"plan_section", "spec_section"} {
		if s, ok := doc.Findings[index-1][key].(string); ok && strings.TrimSpace(s) != "" {
			return s, ""
		}
	}
	return "", fmt.Sprintf("finding %d of %s names no section", index, name)
}

// reason is the reason of the decision on the finding; "" when there is none to read.
func (d *recordDoc) reason(round int, key string) string {
	data, err := os.ReadFile(filepath.Join(d.dir, fmt.Sprintf("round-%d.decisions.json", round)))
	if err != nil {
		return ""
	}
	var rows []struct {
		ID     string `json:"finding_id"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(data, &rows) != nil {
		return ""
	}
	for _, r := range rows {
		if r.ID == key {
			return r.Reason
		}
	}
	return ""
}

// versionContent is the content of the complete version of the chain whose hash is hash.
func versionContent(cs []protocol.Comment, kind, file, hash string) (string, bool) {
	parts := protocol.ArtefactVersionByHash(cs, kind, file, hash)
	if len(parts) == 0 {
		return "", false
	}
	bodies := make([]string, len(parts))
	for i, p := range parts {
		bodies[i] = p.Body
	}
	return protocol.ArtefactContent(bodies)
}
