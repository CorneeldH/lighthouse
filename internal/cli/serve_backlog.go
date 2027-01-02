package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"
	"time"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// serveBacklogExec is the judge of the backlog judgments serve starts; a test replaces it.
var serveBacklogExec = NewBacklogExec

// errServeStopping refuses a judgment that would start while serve shuts down.
var errServeStopping = errors.New("serve is stopping: no new judgment")

// backlogServe is the backlog judgment of serve: the suggestions read the database and the
// cached planning, never the forge; a judgment runs in a goroutine on the refresh context of serve,
// which serve cancels and waits for before it closes the store.
type backlogServe struct {
	ctx    context.Context
	db     *sql.DB
	cache  *server.RepoCache
	forges map[string]forge.Forge
	roots  map[string]string // lowercased slug to checkout, as repoRoots
	exec   backlogjudge.Exec
	origin func(dir string) string
	now    func() time.Time
	log    io.Writer

	mu      sync.Mutex
	stopped bool
	active  int // judgments started and not yet released
	running sync.WaitGroup
}

// newBacklogServe is the backlog judgment over the repos of sources, whose checkouts are roots;
// the judgments run on ctx and their lines go to log.
func newBacklogServe(ctx context.Context, db *sql.DB, cache *server.RepoCache, sources []overview.RepoSource,
	roots map[string]string, log io.Writer) *backlogServe {
	forges := make(map[string]forge.Forge, len(sources))
	for _, s := range sources {
		forges[s.Slug] = s.Src
	}
	return &backlogServe{ctx: ctx, db: db, cache: cache, forges: forges, roots: roots, exec: serveBacklogExec(),
		origin: repoSlugFromRemote, now: time.Now, log: log}
}

// suggestions is the last judgment of repo, filtered against the planning the cache holds of it.
func (b *backlogServe) suggestions(ctx context.Context, repo string) (backlogjudge.Report, error) {
	in := b.cache.Inputs([]string{repo}, nil)
	if len(in) == 0 {
		return backlogjudge.Report{}, fmt.Errorf("%w: %s", server.ErrUnknownRepo, repo)
	}
	b.cache.Want([]string{repo})
	if !in[0].Planning.Has {
		return backlogjudge.Report{}, fmt.Errorf("%w: %s", server.ErrNoPlanning, repo)
	}
	return backlogjudge.View(ctx, b.db, repo, planningOf(in[0].Planning.Val), b.now())
}

// planningOf is the part of a cached planning that decides the backlog: the milestone of every
// issue and the open milestones.
func planningOf(r priorities.Repo) forge.Planning {
	p := forge.Planning{Issues: make([]forge.PlanIssue, 0, len(r.Issues)), Milestones: make([]forge.MilestoneCount, 0, len(r.Milestones))}
	for _, is := range r.Issues {
		pi := forge.PlanIssue{Number: is.Number, Title: is.Title}
		if m := is.Milestone; m != nil {
			pi.Milestone = &forge.Milestone{Number: m.Number, Title: m.Title, State: m.State}
		}
		p.Issues = append(p.Issues, pi)
	}
	for _, m := range r.Milestones {
		p.Milestones = append(p.Milestones, forge.MilestoneCount{Milestone: forge.Milestone{Number: m.Number, Title: m.Title, State: "open"}})
	}
	return p
}

// judge claims the slot of repo and starts its judgment in the background; ErrUnknownRepo,
// backlogjudge.ErrBusy or the database error of the claim refuses it.
func (b *backlogServe) judge(ctx context.Context, repo string) error {
	f, ok := b.forges[repo]
	if !ok {
		return fmt.Errorf("%w: %s", server.ErrUnknownRepo, repo)
	}
	src := b.source(repo, f) // before the lock: it runs git
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.stopped {
		return errServeStopping
	}
	c, ok, err := backlogjudge.TakeSlot(ctx, b.db, repo, b.now())
	if err != nil {
		return err
	}
	if !ok {
		return backlogjudge.ErrBusy
	}
	b.active++
	b.running.Go(func() {
		defer b.done()
		if err := backlogjudge.RunClaimed(b.ctx, b.db, c, src, b.now); err != nil {
			_, _ = fmt.Fprintf(b.log, "lighthouse: backlog judgment of %s: %s\n", repo, oneLine(err))
		}
	})
	return nil
}

func (b *backlogServe) done() {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.active--
}

// wait refuses every new judgment and returns when the running ones have released their slot,
// with one line on the log when it has to wait.
func (b *backlogServe) wait() {
	b.mu.Lock()
	b.stopped = true
	if b.active > 0 {
		_, _ = fmt.Fprintf(b.log, "lighthouse: waiting for %d backlog judgment(s) to end\n", b.active)
	}
	b.mu.Unlock()
	b.running.Wait()
}

// source is what the judgment of slug reads: the project language of its checkout, and its
// direction documents only when the checkout's origin is slug.
func (b *backlogServe) source(slug string, f forge.Forge) backlogjudge.Source {
	src := backlogjudge.Source{Repo: slug, Forge: f, Model: tri.Model, Exec: b.exec, Log: b.log}
	root, ok := b.roots[strings.ToLower(slug)]
	if !ok {
		return src
	}
	src.Root = root
	repo, err := repoconfig.Load(root)
	if err != nil {
		b.noDirection(slug, root, oneLine(err))
		return src
	}
	if !strings.EqualFold(repo.Slug, slug) {
		b.noDirection(slug, root, fmt.Sprintf("its lighthouse.toml names %q", repo.Slug))
		return src
	}
	src.Language = repo.Language
	if origin := b.origin(root); !strings.EqualFold(origin, slug) {
		b.noDirection(slug, root, fmt.Sprintf("its origin is %q", origin))
		return src
	}
	src.Paths = repo.Paths
	return src
}

// noDirection is the log line of a judgment of slug that reads no direction documents from its
// checkout root, for why.
func (b *backlogServe) noDirection(slug, root, why string) {
	_, _ = fmt.Fprintf(b.log, "lighthouse: backlog judgment of %s: checkout %s: %s: no direction documents\n", slug, root, why)
}
