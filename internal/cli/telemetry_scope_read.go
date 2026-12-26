package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/dirglob"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/postartefact"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scopedrift"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry/collect"
	"github.com/CorneeldH/lighthouse/internal/telemetry/reading"
	"github.com/CorneeldH/lighthouse/internal/telemetry/transcript"
)

const (
	scopeNumericScore = "scope.files_outside_plan"
	generatedHeadLen  = 5
	kindPlan          = "plan"
	kindSpec          = "spec"
)

// scopeSession is one session row of a trajectory.
type scopeSession struct{ Key, Path, Branch string }

// scopeTrajectory is a trajectory with its sessions, the newest first.
type scopeTrajectory struct {
	scopedrift.Trajectory
	Sessions []scopeSession
}

// loadScopeTrajectories reads the trajectories of repo with their sessions, and the ids of those
// that already have the numeric scope scores.
func loadScopeTrajectories(ctx context.Context, st *store.Store, repo string) ([]scopeTrajectory, map[int64]bool, error) {
	rows, err := st.DB.QueryContext(ctx, `SELECT id, repo, issue, COALESCE(plan_path, '') FROM trajectories
		WHERE repo = ? COLLATE NOCASE ORDER BY id`, repo)
	if err != nil {
		return nil, nil, err
	}
	var trajs []scopeTrajectory
	byID := map[int64]int{}
	for rows.Next() {
		var t scopeTrajectory
		if err := rows.Scan(&t.ID, &t.Repo, &t.Issue, &t.PlanPath); err != nil {
			_ = rows.Close()
			return nil, nil, err
		}
		byID[t.ID] = len(trajs)
		trajs = append(trajs, t)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}
	_ = rows.Close()
	if err := attachScopeSessions(ctx, st.DB, trajs, byID); err != nil {
		return nil, nil, err
	}
	done, err := scopeMeasuredIDs(ctx, st.DB)
	return trajs, done, err
}

func attachScopeSessions(ctx context.Context, db *sql.DB, trajs []scopeTrajectory, byID map[int64]int) error {
	rows, err := db.QueryContext(ctx, `SELECT trajectory_id, session_key, transcript_path, branch FROM sessions
		WHERE trajectory_id IS NOT NULL ORDER BY started_at DESC, id DESC`)
	if err != nil {
		return err
	}
	defer func() { _ = rows.Close() }()
	for rows.Next() {
		var id int64
		var s scopeSession
		if err := rows.Scan(&id, &s.Key, &s.Path, &s.Branch); err != nil {
			return err
		}
		if i, ok := byID[id]; ok {
			trajs[i].Sessions = append(trajs[i].Sessions, s)
			trajs[i].SessionKeys = append(trajs[i].SessionKeys, s.Key)
		}
	}
	return rows.Err()
}

// scopeMeasuredIDs is the set of trajectory ids that have a numeric scope record.
func scopeMeasuredIDs(ctx context.Context, db *sql.DB) (map[int64]bool, error) {
	rows, err := db.QueryContext(ctx, `SELECT DISTINCT subject_id FROM scores
		WHERE subject_kind = 'trajectory' AND name = ? AND value IS NOT NULL`, scopeNumericScore)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	done := map[int64]bool{}
	for rows.Next() {
		var raw string
		if err := rows.Scan(&raw); err != nil {
			return nil, err
		}
		if id, err := strconv.ParseInt(raw, 10, 64); err == nil {
			done[id] = true
		}
	}
	return done, rows.Err()
}

// scopeReader holds the readers of scopedrift.Deps for one run.
type scopeReader struct {
	ctx     context.Context
	env     scopeEnv
	f       forge.Forge
	trust   func(login string) (bool, error)
	repo    repoconfig.Repo
	dir     string
	merged  map[string]forge.Change
	reviews []collect.Review
	sess    map[int64][]scopeSession
	notes   map[int64]string
}

func newScopeReader(ctx context.Context, env scopeEnv, f forge.Forge, repo repoconfig.Repo, dir string, merged map[string]forge.Change) *scopeReader {
	reviews, _ := collectDeployment(env.Getenv, env.HostToml, repo)
	return &scopeReader{ctx: ctx, env: env, f: f, trust: env.Trust(f), repo: repo, dir: dir, merged: merged, reviews: reviews,
		sess: map[int64][]scopeSession{}, notes: map[int64]string{}}
}

// branchOf is the newest session branch that has a merged pull request in the window; "" is none.
// It also keeps the sessions of the trajectory for Signals.
func (r *scopeReader) branchOf(tr scopeTrajectory) string {
	r.sess[tr.ID] = tr.Sessions
	for _, s := range tr.Sessions {
		if _, ok := r.merged[s.Branch]; ok && s.Branch != "" {
			return s.Branch
		}
	}
	return ""
}

func (r *scopeReader) note(id int64) string { return r.notes[id] }

func (r *scopeReader) deps() scopedrift.Deps {
	return scopedrift.Deps{
		PlanTexts:   r.planTexts,
		PRFiles:     r.prFiles,
		Signals:     r.signals,
		IsGenerated: r.isGenerated,
		Now:         r.env.Now,
	}
}

// planTexts is the plan, tried from the review record, the plan path and the plan chain of the
// issue, and the spec chain when there is one.
func (r *scopeReader) planTexts(ctx context.Context, t scopedrift.Trajectory) ([]string, bool, error) {
	plan, ok, err := r.plan(ctx, t)
	if err != nil || !ok {
		return nil, false, err
	}
	texts := []string{plan}
	spec, found, err := r.chainText(ctx, t.Issue, kindSpec)
	if err != nil {
		return nil, false, err
	}
	if found {
		texts = append(texts, spec)
	}
	return texts, true, nil
}

func (r *scopeReader) plan(ctx context.Context, t scopedrift.Trajectory) (string, bool, error) {
	if text, ok := collect.PlanRecordCopy(r.reviews, t.Repo, t.Issue); ok {
		return text, true, nil
	}
	if t.PlanPath != "" {
		text, ok, err := collect.ReadPlanFile(ctx, r.dir, r.repo.DefaultBranch, t.PlanPath)
		if err != nil || ok {
			return text, ok, err
		}
	}
	return r.chainText(ctx, t.Issue, kindPlan)
}

// chainText is the newest complete chain of kind in the comments of the issue, read only through
// the trust function and never written to a work file. No chain is not found; a chain that cannot
// be read is an error, never a silent gap.
func (r *scopeReader) chainText(ctx context.Context, issue int, kind string) (string, bool, error) {
	chains, _, err := postartefact.Chains(ctx, r.f, issue, kind, r.trust)
	if err != nil {
		return "", false, err
	}
	if len(chains) == 0 {
		return "", false, nil
	}
	newest := chains[0]
	for _, c := range chains[1:] {
		if c.Version >= newest.Version {
			newest = c
		}
	}
	return string(newest.Content), true, nil
}

func (r *scopeReader) prFiles(ctx context.Context, branch string) ([]string, int, bool, error) {
	pr, ok := r.merged[branch]
	if !ok {
		return nil, 0, false, nil
	}
	files, err := r.f.ChangedPaths(ctx, pr.Number)
	if err != nil {
		return nil, 0, false, err
	}
	return files, pr.Number, true, nil
}

// signals reads the transcript of every session that is a file; the others count as not readable
// and their reasons go in the note of the trajectory.
func (r *scopeReader) signals(_ context.Context, t scopedrift.Trajectory) ([]reading.ScopeSignals, int, int, error) {
	sessions := r.sess[t.ID]
	var out []reading.ScopeSignals
	var reasons []string
	for _, s := range sessions {
		sig, reason, err := readScopeSession(s.Path)
		if err != nil {
			return nil, 0, 0, err
		}
		if reason != "" {
			reasons = appendUnique(reasons, reason)
			continue
		}
		out = append(out, sig)
	}
	if len(out) < len(sessions) {
		r.notes[t.ID] = fmt.Sprintf("%d van %d sessies leesbaar: %s", len(out), len(sessions), strings.Join(reasons, ", "))
	}
	return out, len(out), len(sessions), nil
}

func appendUnique(list []string, s string) []string {
	for _, e := range list {
		if e == s {
			return list
		}
	}
	return append(list, s)
}

// readScopeSession parses a transcript file with its subagent files. A path that is no file, or a
// file that is gone, gives a reason and no error.
func readScopeSession(path string) (reading.ScopeSignals, string, error) {
	if !filepath.IsAbs(path) {
		scheme, _, _ := strings.Cut(path, ":")
		return reading.ScopeSignals{}, "geen bestand (" + scheme + ")", nil
	}
	files, closeAll, err := openTranscriptFiles(path)
	defer closeAll()
	if errors.Is(err, fs.ErrNotExist) {
		return reading.ScopeSignals{}, "bestand ontbreekt", nil
	}
	if err != nil {
		return reading.ScopeSignals{}, "", err
	}
	rd, err := transcript.Parse(files)
	if err != nil {
		return reading.ScopeSignals{}, "", fmt.Errorf("transcript %s: %w", path, err)
	}
	return rd.ScopeSignals(), "", nil
}

// openTranscriptFiles opens the main file and the subagent files of a session; closeAll closes
// what was opened, also after an error.
func openTranscriptFiles(path string) ([]transcript.File, func(), error) {
	var opened []*os.File
	closeAll := func() {
		for _, fh := range opened {
			_ = fh.Close()
		}
	}
	dir := filepath.Dir(path)
	id := strings.TrimSuffix(filepath.Base(path), ".jsonl")
	subs, _ := dirglob.Glob(dir, dirglob.QuoteMeta(id)+"/subagents/*.jsonl")
	sort.Strings(subs)
	var files []transcript.File
	for _, p := range append([]string{path}, subs...) {
		fh, err := os.Open(p)
		if err != nil {
			return nil, closeAll, err
		}
		opened = append(opened, fh)
		files = append(files, transcript.File{Name: filepath.Base(p), R: fh})
	}
	return files, closeAll, nil
}

// isGenerated reads the first lines of the file on origin/<default> for a generated-code marker.
func (r *scopeReader) isGenerated(path string) bool {
	out, err := exec.CommandContext(r.ctx, "git", "-C", r.dir, "show", "origin/"+r.repo.DefaultBranch+":"+path).Output()
	if err != nil {
		return false
	}
	lines := strings.SplitN(string(out), "\n", generatedHeadLen+1)
	head := strings.Join(lines[:min(len(lines), generatedHeadLen)], "\n")
	return strings.Contains(head, "Code generated") || strings.Contains(head, "DO NOT EDIT")
}
