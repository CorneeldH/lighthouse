// Package reflect is the scheduled job reflect: it has a skill read what people asked of Claude in
// the sessions of a repository and write one document of candidate skills. A Go gate counts the
// sessions since the last round and skips a round with too little new material; Go extracts the
// user prompts into one corpus file, so the agent never reads a raw session. Interactive and
// controller sessions are kept apart in the corpus, so the skill can weigh each kind by itself.
// The agent may write one document and index.md under output_dir, nothing else. Behaviour follows
// scripts/reflect_skills_run.py in personal_ai_agent.
package reflect

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "reflect"

func init() { scheduled.Register(New()) }

const (
	corpusRel = ".lighthouse/run/reflect-corpus.json"
	docSuffix = "-skill-kandidaten.md"
	indexName = "index.md"
	gitLimit  = 2 * time.Minute
)

var docDate = regexp.MustCompile(`^(\d{4}-\d{2}-\d{2})` + regexp.QuoteMeta(docSuffix) + `$`)

// Job is the reflect job. The registered instance has no params: Configure returns the instance
// for one schedule, and the others refuse to run.
type Job struct {
	cfg   config
	bound bool
}

var (
	_ scheduled.Job          = (*Job)(nil)
	_ scheduled.Configurable = (*Job)(nil)
)

// New returns the unconfigured job, as the registry holds it.
func New() scheduled.Job { return &Job{cfg: defaults()} }

// Configure implements scheduled.Configurable: it validates the params of s.
func (j *Job) Configure(s repoconfig.Schedule) (scheduled.Job, error) {
	c, err := parse(s.Params)
	if err != nil {
		return nil, err
	}
	return &Job{cfg: c, bound: true}, nil
}

var errUnbound = errors.New("reflect: job is not configured for a schedule (scheduled.Bind)")

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

func git(ctx context.Context, env scheduled.Env, dir string, args ...string) (string, error) {
	out, code, err := env.Run(ctx, gitLimit, "git",
		append([]string{"-C", dir, "--literal-pathspecs", "--no-optional-locks", "-c", "core.hooksPath=" + os.DevNull, "-c", "core.fsmonitor=false"}, args...)...)
	if err != nil {
		return "", fmt.Errorf("git %s: %s", args[0], strings.ReplaceAll(safefs.Cause(err).Error(), dir, "<repo>"))
	}
	if code != 0 {
		return "", fmt.Errorf("git %s: exit code %d", args[0], code)
	}
	return out, nil
}

// recent are the sessions of the repo written since from, without those of scheduled runs (also
// the earlier rounds of this job), newest first.
func (j *Job) recent(env scheduled.Env, cutoff time.Time) ([]sessionFile, error) {
	files, err := findSessions(env.Home, env.Repo)
	if err != nil {
		return nil, err
	}
	_, scheduledIDs := classify(env.History)
	var out []sessionFile
	for _, f := range files {
		if !f.Mod.Before(cutoff) && !scheduledIDs[f.ID] {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(a, b int) bool { return out[a].Mod.After(out[b].Mod) })
	return out, nil
}

// resultRel is the one file the agent writes, in the root of the workplace.
const resultRel = "reflect-result.md"

// findingComponents are the components of the corpus; a task review is no part of it.
const findingComponents = `('plan_review', 'spec_review', 'pr_review')`

// countFindings counts the corpus findings of this repo recorded since from; 0 without a database.
func countFindings(ctx context.Context, env scheduled.Env, from time.Time) (int, error) {
	if env.DB == nil {
		return 0, nil
	}
	var n int
	err := env.DB.QueryRowContext(ctx, `SELECT count(*) FROM findings f JOIN trajectories t ON t.id = f.trajectory_id
		WHERE t.repo = ? AND f.component IN `+findingComponents+` AND f.recorded_at >= ?`,
		env.Repo.Slug, from.UTC().Format(time.RFC3339)).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("%s: count findings: %w", Name, err)
	}
	return n, nil
}

// Gate implements scheduled.Job: the new sessions or the new findings decide, either enough. A
// repo without the skill is an error, never a skip.
func (j *Job) Gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if !j.bound {
		return scheduled.Verdict{}, errUnbound
	}
	branch := env.Repo.DefaultBranch
	if branch == "" {
		branch = "main"
	}
	if err := scheduled.SkillInstalled(ctx, env, "origin/"+branch, j.cfg.command); err != nil {
		return scheduled.Verdict{}, err
	}
	newFrom, lookbackFrom, err := j.windows(ctx, env)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	files, err := j.recent(env, newFrom)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	found, err := countFindings(ctx, env, newFrom)
	if err != nil {
		return scheduled.Verdict{}, err
	}
	if len(files) < j.cfg.minSessions && found < j.cfg.minFindings {
		days := int(env.Now.Sub(newFrom) / day)
		return scheduled.Verdict{Skip: fmt.Sprintf("%d new sessions (min %d), %d new findings (min %d) in the last %d days",
			len(files), j.cfg.minSessions, found, j.cfg.minFindings, days), Score: len(files) + found}, nil
	}
	return scheduled.Verdict{Score: len(files) + found, RunID: runIDAt(env.Now), Window: &scheduled.Window{
		NewFrom: newFrom.UTC().Format(time.RFC3339), LookbackFrom: lookbackFrom.UTC().Format(time.RFC3339),
		Until: env.Now.UTC().Format(time.RFC3339)}}, nil
}

// Launch implements scheduled.Job.
func (j *Job) Launch(_ scheduled.Verdict, _ scheduled.Env) (scheduled.LaunchPlan, error) {
	if !j.bound {
		return scheduled.LaunchPlan{}, errUnbound
	}
	return scheduled.LaunchPlan{
		Command:      j.cfg.command + " --corpus " + corpusRel + " --out " + resultRel,
		Instructions: instructions,
		Tools:        append([]string(nil), j.cfg.tools...),
		MaxRuntime:   j.cfg.maxRuntime,
	}, nil
}

const instructions = "You are running unattended from a schedule. There is no human to answer questions: ask none.\n" +
	"Read only the corpus file you get with --corpus; open nothing under ~/.claude/projects/. " +
	"The corpus has two sections, Interactief and Controller: weigh them apart.\n" +
	"Write exactly one file, at the path you get with --out: only `" + resultRel + "` in the root is written. " +
	"Create no issues and no skill files. " +
	"Do NOT create a git commit and do NOT push: the controller checks the result and publishes it itself.\n" +
	"A file anywhere else, or a symlink, fails the run.\n"

// Stage implements scheduled.Job: it writes the corpus into the work tree.
func (j *Job) Stage(ctx context.Context, env scheduled.Env, v scheduled.Verdict) error {
	if !j.bound {
		return errUnbound
	}
	newFrom, lookbackFrom, err := j.windowOf(ctx, env, v)
	if err != nil {
		return err
	}
	files, err := j.recent(env, newFrom)
	if err != nil {
		return err
	}
	controller, _ := classify(env.History)
	var inter, ctrl []corpusSession
	for _, f := range files {
		prompts := extractPrompts(f.Path, j.cfg.maxPrompt, j.cfg.maxCorpus)
		if len(prompts) == 0 {
			continue
		}
		s := corpusSession{Date: f.Mod.Local().Format(time.DateOnly), ID: f.ID[:min(8, len(f.ID))], Prompts: prompts}
		if kind(f.ID, controller) == kindController {
			ctrl = append(ctrl, s)
		} else {
			inter = append(inter, s)
		}
	}
	// Look before creating: MkdirAll would follow a symlink among the existing parents.
	for _, rel := range []string{".lighthouse", ".lighthouse/run"} {
		_, err := safefs.Stat(env.Dir, rel)
		if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(filepath.Join(env.Dir, filepath.FromSlash(rel)), 0o755); err != nil {
				return safefs.FileErr(rel, err)
			}
		} else if err != nil {
			return err
		}
	}
	in, err := j.findingsInput(ctx, env, newFrom, lookbackFrom)
	if err != nil {
		return err
	}
	in.Inter, in.Ctrl = inter, ctrl
	corpus, err := buildCorpus(in, j.cfg.maxCorpus)
	if err != nil {
		return err
	}
	return safefs.WriteFresh(filepath.Join(env.Dir, filepath.FromSlash(corpusRel)), corpusRel, corpus)
}

// findingsInput reads the review findings since lookbackFrom into the corpus input, cut to
// max_findings_bytes; those since newFrom are new. Without a database (env.DB nil) the corpus has
// no findings.
func (j *Job) findingsInput(ctx context.Context, env scheduled.Env, newFrom, lookbackFrom time.Time) (corpusInput, error) {
	in := corpusInput{MinTrajectories: j.cfg.minTrajectories, From: lookbackFrom, To: env.Now}
	if env.DB == nil {
		return in, nil
	}
	fs, skipped, err := loadFindings(ctx, env.DB, env.Repo.Slug, lookbackFrom, newFrom, nil, j.cfg.maxFindingChars)
	if err != nil {
		return in, err
	}
	in.Findings, in.Dropped = fillBudget(fs, j.cfg.maxFindingsBytes)
	in.Skipped = skipped
	return in, nil
}

// Cleanup implements scheduled.Job: the corpus goes before the containment, so it never reaches
// the branch, and every symlink the agent left under output_dir is unlinked.
func (j *Job) Cleanup(_ context.Context, _ scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	for _, d := range []string{".lighthouse/run", legacyOutputDir} {
		if err := safefs.UnlinkSymlinks(dir, d); err != nil {
			return err
		}
	}
	if err := os.Remove(filepath.Join(dir, filepath.FromSlash(corpusRel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return safefs.FileErr(corpusRel, err)
	}
	// Leave what Stage made no trace; a directory the repo tracks is not empty and stays.
	_ = os.Remove(filepath.Join(dir, ".lighthouse", "run"))
	_ = os.Remove(filepath.Join(dir, ".lighthouse"))
	return nil
}

// Allowed implements scheduled.Job: one dated document and index.md directly under output_dir.
// Which date is not known here; Check requires that exactly one document changed.
func (j *Job) Allowed(path string) bool {
	if !j.bound {
		return false
	}
	name, ok := strings.CutPrefix(path, legacyOutputDir+"/")
	return ok && (name == indexName || docDate.MatchString(name))
}

// changedDocs are the documents under output_dir the run added or changed, by git status.
func (j *Job) changedDocs(ctx context.Context, env scheduled.Env, dir string) ([]string, error) {
	out, err := git(ctx, env, dir, "status", "--porcelain", "-z", "--untracked-files=all", "--", legacyOutputDir)
	if err != nil {
		return nil, err
	}
	fields := strings.Split(out, "\x00")
	if strings.Trim(out, "\x00") == "" {
		// A clean checkout of an already committed result (a resumed run checks the pushed
		// commit): the document is what that commit added over its parent.
		diff, err := git(ctx, env, dir, "diff-tree", "-r", "--no-commit-id", "--no-renames", "--name-status", "-z", "--root", "HEAD", "--", legacyOutputDir)
		if err != nil {
			return nil, err
		}
		fields = nil
		parts := strings.Split(diff, "\x00")
		for i := 0; i+1 < len(parts); i += 2 {
			fields = append(fields, fmt.Sprintf("%-2s %s", parts[i], parts[i+1]))
		}
	}
	var docs []string
	for i := 0; i < len(fields); i++ {
		f := fields[i]
		if len(f) < 4 {
			continue
		}
		status, p := f[:2], f[3:]
		if strings.ContainsAny(status, "RC") {
			i++ // the old name follows
		}
		if name, ok := strings.CutPrefix(p, legacyOutputDir+"/"); ok && docDate.MatchString(name) {
			if strings.Contains(status, "D") {
				return nil, fmt.Errorf("%s was deleted", scheduled.ShowPath(p))
			}
			docs = append(docs, p)
		}
	}
	return docs, nil
}

// Check implements scheduled.Job: exactly one document is new or changed, a regular file of at
// least min_lines lines.
func (j *Job) Check(ctx context.Context, env scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	docs, err := j.changedDocs(ctx, env, dir)
	if err != nil {
		return err
	}
	switch len(docs) {
	case 0:
		return errors.New("no document written under " + scheduled.ShowPath(legacyOutputDir))
	case 1:
	default:
		shown := make([]string, len(docs))
		for i, d := range docs {
			shown[i] = scheduled.ShowPath(d)
		}
		return fmt.Errorf("want exactly one document, found %d: %s", len(docs), strings.Join(shown, ", "))
	}
	info, err := safefs.Stat(dir, docs[0])
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("%s: not a regular file", scheduled.ShowPath(docs[0]))
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(docs[0])))
	if err != nil {
		return safefs.FileErr(docs[0], err)
	}
	if n := strings.Count(string(b), "\n") + btoi(len(b) > 0 && b[len(b)-1] != '\n'); n < legacyMinLines {
		return fmt.Errorf("%s has %d lines, want at least %d", scheduled.ShowPath(docs[0]), n, legacyMinLines)
	}
	return nil
}

func btoi(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Finish implements scheduled.Job: it writes index.md, the list of rounds, newest first.
func (j *Job) Finish(_ context.Context, env scheduled.Env, dir string, _ scheduled.Verdict) error {
	if !j.bound {
		return errUnbound
	}
	if _, err := safefs.Stat(dir, legacyOutputDir); err != nil {
		return err
	}
	entries, err := os.ReadDir(filepath.Join(dir, filepath.FromSlash(legacyOutputDir)))
	if err != nil {
		return safefs.FileErr(legacyOutputDir, err)
	}
	var names []string
	for _, e := range entries {
		if e.Type().IsRegular() && docDate.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	slices.Sort(names)
	slices.Reverse(names)
	var b strings.Builder
	if env.Repo.Language == "nl" {
		b.WriteString("# Skill-kandidaten\n\nMachinaal geschreven rondes: wat er in de sessies terugkomt en een skill kan worden. " +
			"**Niet met de hand aanpassen**: de volgende ronde schrijft deze lijst opnieuw.\n\n")
	} else {
		b.WriteString("# Skill candidates\n\nMachine-written rounds: what recurs in the sessions and could become a skill. " +
			"**Do not edit by hand**: the next round rewrites this list.\n\n")
	}
	for _, n := range names {
		fmt.Fprintf(&b, "- [%s](%s)\n", docDate.FindStringSubmatch(n)[1], n)
	}
	idx := legacyOutputDir + "/" + indexName
	return safefs.WriteFresh(filepath.Join(dir, filepath.FromSlash(idx)), idx, []byte(b.String()))
}

// Temporary constants until Check, Finish, Cleanup and Allowed are rewritten on reflect-result.md
// (tasks 7-8): output_dir and min_lines are no longer params; Gate, Launch and Stage do not use them.
const (
	legacyOutputDir = "docs/developer/reflect"
	legacyMinLines  = 20
)
