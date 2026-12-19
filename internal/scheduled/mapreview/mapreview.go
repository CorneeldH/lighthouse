// Package mapreview is the scheduled job map-review: it has a model hold the what and why of the
// catalog (docs/site/data/catalog.json) against the code each item's ref points at. A Go gate
// picks the items whose ref changed since the last review, capped per run with the remainder
// carried to the next; the run may change only what and why, and an item whose text cannot be
// repaired becomes a line in a decision issue.
package mapreview

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/CorneeldH/lighthouse/internal/maps"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/scheduled/safefs"
)

// Name is the job name a [[schedule]] block names in `job`.
const Name = "map-review"

const (
	// catalogPath is the catalog the job reviews, relative to the work tree.
	catalogPath = "docs/site/data/catalog.json"
	// itemsPath selects the items of the catalog (maps.Select).
	itemsPath = "items[]"
	// notesPath is the file the run writes a line to per item whose text cannot be repaired;
	// Finish publishes it and removes it, it is never committed.
	notesPath = "map-review-notes.md"
	// maxNotes is the limit, in characters, of the notes: the decision issue holds them with
	// its marker under the 65536 of GitHub.
	maxNotes = 50000
	maxBody  = 60000
)

// textFields are the only fields of an item the run may change.
var textFields = []string{"what", "why"}

func init() { scheduled.Register(New()) }

// Job is the map-review job. The registered instance has no params: Configure returns the
// instance for one schedule, and the others refuse to run.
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

var errUnbound = errors.New("mapreview: job is not configured for a schedule (scheduled.Bind)")

// Name implements scheduled.Job.
func (*Job) Name() string { return Name }

// Gate implements scheduled.Job: after a fetch, the catalog items on origin/<default> whose ref
// changed since the last review, plus the remainder of the last done run, capped at max_items.
func (j *Job) Gate(ctx context.Context, env scheduled.Env) (scheduled.Verdict, error) {
	if !j.bound {
		return scheduled.Verdict{}, errUnbound
	}
	return j.gate(ctx, env)
}

// Launch implements scheduled.Job.
func (j *Job) Launch(v scheduled.Verdict, _ scheduled.Env) (scheduled.LaunchPlan, error) {
	if !j.bound {
		return scheduled.LaunchPlan{}, errUnbound
	}
	return scheduled.LaunchPlan{
		Command:      "Review the catalog entries listed in your instructions.",
		Instructions: instructions(strings.Split(v.Args, idSeparator)),
		Tools:        slices.Clone(j.cfg.tools),
		MaxRuntime:   j.cfg.maxRuntime,
	}, nil
}

func instructions(ids []string) string {
	var b strings.Builder
	b.WriteString("You are running unattended from a schedule. There is no human to answer questions: ask none.\n" +
		"Review these entries of the catalog `" + catalogPath + "`, by their `id`:\n\n")
	for _, id := range ids {
		b.WriteString("- " + id + "\n")
	}
	b.WriteString("\nFor each entry, read its `what` and `why` and the code its `ref` points at. When `what` or `why` " +
		"no longer describes what that code does, rewrite it in the style of the other entries.\n" +
		"Change only `what` and `why` in `" + catalogPath + "`: no other field, no other entry's order, no other file.\n" +
		"Leave a field that is derived from elsewhere alone, even when it is wrong (a skill's `what` comes from the " +
		"`description` in its SKILL.md frontmatter, see `[[map.derive]]` in lighthouse.toml): it is not yours to edit.\n" +
		"Run `lighthouse map check` afterwards; it must report nothing.\n" +
		"When the code of an entry changed so much that its text cannot be repaired, keep its text and write one line " +
		"for it in `" + notesPath + "` at the root of the work tree: `- <id>: <what changed>`.\n" +
		"Do NOT create a git commit and do NOT push: the controller checks and commits the result itself.\n" +
		"A file anywhere else, or a symlink, fails the run.\n")
	return b.String()
}

// Stage implements scheduled.Job: the run needs nothing staged.
func (*Job) Stage(context.Context, scheduled.Env, scheduled.Verdict) error { return nil }

// Cleanup implements scheduled.Job: it unlinks a symlink the agent left on the way to the
// catalog or at the notes file, so Check and Finish never read through one.
func (j *Job) Cleanup(_ context.Context, _ scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	for _, rel := range []string{catalogPath, notesPath} {
		if err := safefs.UnlinkSymlinks(dir, rel); err != nil {
			return err
		}
	}
	return nil
}

// Allowed implements scheduled.Job: the catalog and the notes file, nothing else.
func (j *Job) Allowed(path string) bool {
	return j.bound && (path == catalogPath || path == notesPath)
}

// readRegular reads rel under dir; a symlink on the way or anything but a regular file is an error.
func readRegular(dir, rel string) ([]byte, error) {
	info, err := safefs.Stat(dir, rel)
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s: is not a regular file", rel)
	}
	b, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
	if err != nil {
		return nil, safefs.FileErr(rel, err)
	}
	return b, nil
}

// structure is the canonical JSON of a catalog without the text fields of its items.
func structure(b []byte) ([]byte, error) {
	root, err := orderedjson.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", catalogPath, err)
	}
	items, err := maps.Select(maps.Doc{Path: catalogPath, Root: root}, itemsPath)
	if err != nil {
		return nil, err
	}
	for _, it := range items {
		if o, ok := it.Value.(*orderedjson.Object); ok {
			for _, f := range textFields {
				o.Delete(f)
			}
		}
	}
	return orderedjson.Canonical(root)
}

// Check implements scheduled.Job: the catalog differs from env.Base at most in what and why, map
// check is clean, and a notes file fits the decision issue and holds no secret.
func (j *Job) Check(ctx context.Context, env scheduled.Env, dir string) error {
	if !j.bound {
		return errUnbound
	}
	if err := sameStructure(ctx, env, dir); err != nil {
		return err
	}
	res, err := maps.Check(dir, env.Repo)
	if err != nil {
		return fmt.Errorf("map check: %w", err)
	}
	if len(res.Problems) > 0 {
		return fmt.Errorf("map check: %s", strings.Join(res.Problems, "; "))
	}
	return checkNotes(dir)
}

// sameStructure compares the catalog in dir with the one env.Base holds, what and why left out.
// Not HEAD: on the resume path of Postcheck dir is a checkout of the pushed commit itself.
func sameStructure(ctx context.Context, env scheduled.Env, dir string) error {
	if env.Base == "" {
		return fmt.Errorf("%s: the run has no base commit to compare with", catalogPath)
	}
	before, err := git(ctx, env, dir, gitLimit, "show", env.Base+":"+catalogPath)
	if err != nil {
		return err
	}
	after, err := readRegular(dir, catalogPath)
	if err != nil {
		return err
	}
	want, err := structure([]byte(before))
	if err != nil {
		return fmt.Errorf("base: %w", err)
	}
	got, err := structure(after)
	if err != nil {
		return err
	}
	if !bytes.Equal(want, got) {
		return fmt.Errorf("%s: the run changed more than what and why: another field, an item or their order", catalogPath)
	}
	return nil
}

// checkNotes accepts a missing notes file, or a regular one that fits and holds no secret.
func checkNotes(dir string) error {
	b, err := readNotes(dir)
	if err != nil || b == nil {
		return err
	}
	if n := utf8.RuneCount(b); n > maxNotes {
		return fmt.Errorf("%s: %d characters, the limit is %d", notesPath, n, maxNotes)
	}
	// The secret scan after Finish never sees this file: it is not committed.
	if findings := scheduled.ScanSecrets(dir, []string{notesPath}); len(findings) > 0 {
		return fmt.Errorf("secret scan: %s", strings.Join(findings, "; "))
	}
	return nil
}

// readNotes is the notes file of dir; nil when there is none.
func readNotes(dir string) ([]byte, error) {
	b, err := readRegular(dir, notesPath)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// removeNotes removes the notes file of dir; a missing file is fine.
func removeNotes(dir string) error {
	if err := os.Remove(filepath.Join(dir, notesPath)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return safefs.FileErr(notesPath, err)
	}
	return nil
}

// Finish implements scheduled.Job: it reads the notes, removes the file on every route (it is
// never committed), and opens or updates the decision issue when the notes hold text. The job
// cannot write the PR body (the dispatcher makes the PR after Finish, with a fixed body), so a
// decision issue carries what the run could not repair.
func (j *Job) Finish(ctx context.Context, env scheduled.Env, dir string, v scheduled.Verdict) (err error) {
	defer func() {
		if rmErr := removeNotes(dir); rmErr != nil && err == nil {
			err = rmErr
		}
	}()
	if !j.bound {
		return errUnbound
	}
	b, err := readNotes(dir)
	if err != nil {
		return err
	}
	notes := strings.TrimSpace(string(b))
	if notes == "" {
		return nil
	}
	return publish(ctx, env, dir, v, notes)
}

// publish opens or updates the decision issue of the job with notes.
func publish(ctx context.Context, env scheduled.Env, dir string, v scheduled.Verdict, notes string) error {
	if env.Forge == nil {
		return fmt.Errorf("%s: the repo has no forge", Name)
	}
	label := env.Repo.Labels.NeedsSession
	if label == "" {
		return fmt.Errorf("%s: labels.needs_session is not set", Name)
	}
	if v.RunID == "" {
		return fmt.Errorf("%s: the verdict has no run id", Name)
	}
	base, err := git(ctx, env, dir, gitLimit, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		return err
	}
	t := textsFor(env.Repo.Language)
	_, err = scheduled.PublishDecisionIssue(ctx, env.Forge, scheduled.Publish{
		Kind:         Name,
		Title:        Name + ": " + t.title,
		Label:        label,
		Run:          v.RunID,
		Base:         strings.TrimSpace(base),
		Now:          env.Now,
		Body:         t.intro + "\n\n" + notes + "\n",
		MaxBody:      maxBody,
		CommentTitle: t.previous,
	})
	return err
}

// texts are the words of the decision issue in one language.
type texts struct{ title, intro, previous string }

func textsFor(language string) texts {
	if language == "nl" {
		return texts{
			title:    "catalogus-items om te herschrijven",                                                                     // lighthouse: allow-language
			intro:    "De review van de catalogus kon de tekst van deze items niet herstellen; het gedrag veranderde te veel:", // lighthouse: allow-language
			previous: "Vorige review",                                                                                          // lighthouse: allow-language
		}
	}
	return texts{
		title:    "catalog entries to rewrite",
		intro:    "The review of the catalog could not repair the text of these entries; their behaviour changed too much:",
		previous: "Previous review",
	}
}
