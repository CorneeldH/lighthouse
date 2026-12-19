package roborev

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// reviewRecordSchema is the schema_version of record.json.
const reviewRecordSchema = 1

// reviewedSHARe is a commit sha as git prints it, abbreviated or full (SHA-1 or SHA-256): it is
// one path segment of the chain, so nothing else may pass.
var reviewedSHARe = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// issueBranchRe is the branch name of an issue: issue-<nr> or issue-<nr>-<slug>. It mirrors
// telemetry.IssueFromBranch, which this package cannot import (telemetry imports roborev).
var issueBranchRe = regexp.MustCompile(`^issue-(\d+)(-|$)`)

// decisionNames maps the uitkomst of a roborev decision to the decision of a review record.
var decisionNames = map[string]string{"fixed": "adopted", "refuted": "rejected", "left": "left_open"}

// Decision is one validated decision of `record --done`: the finding it answers (path, line,
// severity) and its uitkomst (fixed, refuted or left).
type Decision struct {
	Path     *string
	Line     *int
	Severity string
	Decision string
}

// ReviewRecordInput is what WriteReviewRecord needs: Repo is the forge slug (`owner/name`),
// Findings the raw review in its own order, Decisions the validated decisions in the order given.
type ReviewRecordInput struct {
	Repo, Branch, ReviewedSHA string
	Findings                  []Finding
	Decisions                 []Decision
	Now                       time.Time
}

// ReviewChain is the chain of a roborev review record, one path segment:
// `<owner>-<name>--<BranchStem>--<sha>`.
func ReviewChain(repo, branch, sha string) string {
	return strings.ReplaceAll(repo, "/", "-") + "--" + BranchStem(branch) + "--" + sha
}

type reviewFindingJSON struct {
	FindingID string  `json:"finding_id"`
	Path      *string `json:"path"`
	Line      *int    `json:"line"`
	Severity  string  `json:"severity"`
	Decision  string  `json:"decision"`
	Problem   string  `json:"problem"`
}

type reviewRecordJSON struct {
	SchemaVersion int `json:"schema_version"`
	ChainKey      struct {
		Repo   string `json:"repo"`
		Branch string `json:"branch"`
		SHA    string `json:"sha"`
	} `json:"chain_key"`
	ReviewedSHA string `json:"reviewed_sha"`
	Trajectory  struct {
		Repo  string `json:"repo"`
		Issue int    `json:"issue"`
	} `json:"trajectory"`
	WrittenAt string              `json:"written_at"`
	Findings  []reviewFindingJSON `json:"findings"`
}

// WriteReviewRecord writes the review record of a done roborev review to
// `<dataRoot>/roborev-review/<chain>/<attempt>/record.json` and returns that path. A branch
// without an issue number or an empty Repo has no trajectory: then it writes nothing and returns
// an empty path and no error. A ReviewedSHA that is not 7 to 64 lowercase hex digits is an error,
// and nothing is written. The attempt starts with a UTC timestamp, so the newest sorts last;
// the file is staged in `.<attempt>.tmp` and renamed, as plan and spec records are.
//
// Route in a controller run (task 4 of #723): plan-review-record and spec-review-record write to
// datadir.Dir(os.Getenv) in a controller run too; no separate route exists for review records,
// and nothing mounts the data directory differently from the state directory. So this record goes
// to the same data directory and `review-index` picks it up there; no `<state>/runs/` route.
func WriteReviewRecord(dataRoot string, in ReviewRecordInput) (string, error) {
	issue, ok := reviewIssue(in)
	if !ok {
		return "", nil
	}
	if !reviewedSHARe.MatchString(in.ReviewedSHA) {
		return "", fmt.Errorf("reviewed sha %q is not a lowercase hex commit sha", in.ReviewedSHA)
	}
	rec := buildReviewRecord(in, issue)
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return "", err
	}
	suffix := make([]byte, 3)
	if _, err := rand.Read(suffix); err != nil {
		return "", err
	}
	attempt := in.Now.UTC().Format("20060102T150405Z") + "-" + hex.EncodeToString(suffix)
	chainDir := filepath.Join(dataRoot, "roborev-review", ReviewChain(in.Repo, in.Branch, in.ReviewedSHA))
	return commitReviewRecord(chainDir, attempt, append(data, '\n'))
}

// reviewIssue is the issue of the branch, when the record has a trajectory at all.
func reviewIssue(in ReviewRecordInput) (int, bool) {
	m := issueBranchRe.FindStringSubmatch(in.Branch)
	if m == nil || in.Repo == "" {
		return 0, false
	}
	n, err := strconv.Atoi(m[1])
	return n, err == nil && n >= 1
}

func buildReviewRecord(in ReviewRecordInput, issue int) reviewRecordJSON {
	var rec reviewRecordJSON
	rec.SchemaVersion = reviewRecordSchema
	rec.ChainKey.Repo, rec.ChainKey.Branch, rec.ChainKey.SHA = in.Repo, in.Branch, in.ReviewedSHA
	rec.ReviewedSHA = in.ReviewedSHA
	rec.Trajectory.Repo, rec.Trajectory.Issue = in.Repo, issue
	rec.WrittenAt = in.Now.UTC().Format(time.RFC3339)
	rec.Findings = pairFindings(in.Findings, in.Decisions)
	return rec
}

// pairFindings gives every finding the first unused decision with its (path, line, severity), in
// the raw order of the findings: so two findings with an equal triple get f1 and f2 in order.
func pairFindings(findings []Finding, decisions []Decision) []reviewFindingJSON {
	used := make([]bool, len(decisions))
	out := make([]reviewFindingJSON, 0, len(findings))
	for i, f := range findings {
		row := reviewFindingJSON{
			FindingID: "f" + strconv.Itoa(i+1), Path: f.Path, Line: f.Line,
			Severity: f.Severity, Problem: f.Text,
		}
		for j, d := range decisions {
			if used[j] || !sameTriple(f, d) {
				continue
			}
			used[j] = true
			row.Decision = decisionNames[d.Decision]
			break
		}
		out = append(out, row)
	}
	return out
}

// sameTriple compares the triple as matchFindings does: a nil path is "" and a nil line 0, so a
// decision that validation paired with a finding without a location is paired here too.
func sameTriple(f Finding, d Decision) bool {
	return f.Severity == d.Severity && valueOf(f.Path) == valueOf(d.Path) && valueOf(f.Line) == valueOf(d.Line)
}

// valueOf is *p, or the zero value for nil.
func valueOf[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// commitReviewRecord writes data to `<chainDir>/.<attempt>.tmp/record.json` and renames the
// staging directory to `<chainDir>/<attempt>`; the final directory is never overwritten.
func commitReviewRecord(chainDir, attempt string, data []byte) (string, error) {
	staging := filepath.Join(chainDir, "."+attempt+".tmp")
	final := filepath.Join(chainDir, attempt)
	if err := os.MkdirAll(staging, 0o755); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(staging, "record.json"), data, 0o644); err != nil {
		return "", err
	}
	if _, err := os.Lstat(final); err == nil {
		return "", fmt.Errorf("attempt already exists: %s", final)
	}
	if err := os.Rename(staging, final); err != nil {
		return "", err
	}
	return filepath.Join(final, "record.json"), nil
}

// ReviewRecordTarget asks Record for a review record next to the state file. DataRoot is called
// only when a record is due, so a skip never creates the data directory. Repo is the forge slug.
// Written gets the path of a written record; Stderr (os.Stderr when nil) the warning of a failure.
type ReviewRecordTarget struct {
	DataRoot func() (string, error)
	Repo     string
	Written  func(path string)
	Stderr   io.Writer
}

// writeReviewRecordFor writes the review record of a done review checked against its raw review.
// Every failure is one warning line: the state file is the product, never an error of Record.
func writeReviewRecordFor(root string, t *ReviewRecordTarget, sha string, found []Finding, clean []any) {
	stderr := t.Stderr
	if stderr == nil {
		stderr = os.Stderr
	}
	path, err := func() (string, error) {
		branch, err := git(root, true, "rev-parse", "--abbrev-ref", "HEAD")
		if err != nil {
			return "", err
		}
		dataRoot, err := t.DataRoot()
		if err != nil {
			return "", err
		}
		return WriteReviewRecord(dataRoot, ReviewRecordInput{
			Repo: t.Repo, Branch: branch, ReviewedSHA: sha,
			Findings: found, Decisions: decisionsOf(clean), Now: time.Now(),
		})
	}()
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "warning: roborev review record not written: %v\n", err)
		return
	}
	if path != "" && t.Written != nil {
		t.Written(path)
	}
}
