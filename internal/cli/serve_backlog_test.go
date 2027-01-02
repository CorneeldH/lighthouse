package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/backlogjudge"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
	tri "github.com/CorneeldH/lighthouse/internal/triage"
)

// Classification: wiring and io (SQLite, a git checkout, forge and judge doubles). These tests
// fail when serve's backlog suggestions read the forge instead of the cached planning or skip the
// filter, when a POST does not end in a stored judgment with the model and the project language,
// when serve closes the store before a running judgment released its slot, when a checkout of
// another repo feeds the direction documents, or when a judgment writes to the forge.

// backlogPlanning is the backlog of the serve tests: issues 1 and 3 in the backlog, issue 2 in
// open milestone 7.
func backlogPlanning() forge.Planning {
	return forge.Planning{
		Issues: []forge.PlanIssue{{Number: 1, Title: "a"}, {Number: 2, Title: "b",
			Milestone: &forge.Milestone{Number: 7, Title: "m", State: "open"}}, {Number: 3, Title: "c"}},
		Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 7, Title: "m", State: "open"}}},
	}
}

// readOnlyForge serves backlogPlanning until fail is set, then fails Planning. It counts the
// Planning calls. Every other method, every forge write included, panics on the nil embedded
// Forge, so a judgment or a read that writes fails the test.
type readOnlyForge struct {
	forge.Forge
	fail     atomic.Bool
	planning atomic.Int64
}

func (f *readOnlyForge) Kind() string { return "github" }

func (f *readOnlyForge) OpenIssues(context.Context) ([]forge.Issue, error) {
	return []forge.Issue{}, nil
}

func (f *readOnlyForge) Planning(context.Context) (forge.Planning, error) {
	f.planning.Add(1)
	if f.fail.Load() {
		return forge.Planning{}, errors.New("forge down")
	}
	return backlogPlanning(), nil
}

func backlogSources(f forge.Forge) []overview.RepoSource {
	return []overview.RepoSource{{Slug: backlogSlug, Src: f, Labels: repoconfig.DefaultLabels()}}
}

// storeJudgment saves res as the judgment of backlogSlug in db.
func storeJudgment(t *testing.T, db *store.Store, res backlogjudge.Result) {
	t.Helper()
	payload, err := json.Marshal(res)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	c, ok, err := backlogjudge.TakeSlot(ctx, db.DB, backlogSlug, backlogNow)
	if err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v", ok, err)
	}
	save := &backlogjudge.Stored{Repo: backlogSlug, GeneratedAt: "2027-01-02T09:00:00.000000000Z", Model: "m", Payload: payload}
	if err := backlogjudge.Release(ctx, db.DB, c, backlogNow, "", save); err != nil {
		t.Fatal(err)
	}
}

func openBacklogStore(t *testing.T) *store.Store {
	t.Helper()
	st, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

// Red when the suggestions call the forge (Planning fails after the cache filled) or are not
// filtered against the cached planning.
func TestServeBacklogSuggestionsFromCache(t *testing.T) {
	st := openBacklogStore(t)
	storeJudgment(t, st, backlogjudge.Result{
		Groups: []backlogjudge.Group{{Title: "G", Issues: []int{1, 2}, Reason: "r"}},
		Fits:   []backlogjudge.Fit{{Issue: 1, Milestone: 7, Reason: "fits"}, {Issue: 3, Milestone: 9, Reason: "closed"}},
	})
	synctest.Test(t, func(t *testing.T) {
		f := &readOnlyForge{}
		cache := server.NewRepoCache(backlogSources(f), nil, server.RepoCacheOptions{})
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() { defer close(done); cache.Run(ctx) }()
		defer func() { cancel(); <-done }()
		cache.Want([]string{backlogSlug})
		synctest.Wait()
		f.fail.Store(true)
		before := f.planning.Load()
		b := newBacklogServe(ctx, st.DB, cache, backlogSources(f), nil, &syncBuf{})
		b.now = func() time.Time { return backlogNow }
		rep, err := b.suggestions(ctx, backlogSlug)
		synctest.Wait()
		if err != nil {
			t.Fatalf("suggestions: %v", err)
		}
		if got := f.planning.Load(); got != before {
			t.Errorf("Planning calls %d -> %d: the suggestions read the forge", before, got)
		}
		// Issue 2 is in milestone 7 now, so the group falls; milestone 9 is not open.
		if len(rep.Suggestions.Groups) != 0 || len(rep.Suggestions.Fits) != 1 || rep.Suggestions.Fits[0].Issue != 1 {
			t.Errorf("suggestions = %+v, want only the fit of #1", rep.Suggestions)
		}
	})
}

// Red when an unknown repo is not ErrUnknownRepo, or a repo without a cached planning is not
// ErrNoPlanning.
func TestServeBacklogSuggestionsRefused(t *testing.T) {
	st := openBacklogStore(t)
	cache := server.NewRepoCache(backlogSources(&readOnlyForge{}), nil, server.RepoCacheOptions{})
	b := newBacklogServe(context.Background(), st.DB, cache, backlogSources(&readOnlyForge{}), nil, &syncBuf{})
	if _, err := b.suggestions(context.Background(), "o/x"); !errors.Is(err, server.ErrUnknownRepo) {
		t.Errorf("unknown repo: err = %v, want ErrUnknownRepo", err)
	}
	if _, err := b.suggestions(context.Background(), backlogSlug); !errors.Is(err, server.ErrNoPlanning) {
		t.Errorf("no planning: err = %v, want ErrNoPlanning", err)
	}
}

// backlogCheckout is a checkout of o/r with language nl and one strategy document; with origin
// it has a git origin remote of that URL.
func backlogCheckout(t *testing.T, origin string) string {
	t.Helper()
	root := t.TempDir()
	headings, err := os.ReadFile("../../pack/core/headings.toml")
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"lighthouse.toml":           "[forge]\nrepo = \"o/r\"\n\n[project]\nlanguage = \"nl\"\n\n[paths]\nstrategy = \"docs/strategie.md\"\n",
		".lighthouse/headings.toml": string(headings),
		"docs/strategie.md":         "# S\n\n## Bewust niet\n\n- **S1** iets\n",
	}
	for rel, text := range files {
		p := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if origin != "" {
		for _, args := range [][]string{{"init", "-q"}, {"remote", "add", "origin", origin}} {
			if out, err := exec.Command("git", append([]string{"-C", root}, args...)...).CombinedOutput(); err != nil {
				t.Fatalf("git %v: %v\n%s", args, err, out)
			}
		}
	}
	return root
}

// judgeDouble answers every prompt with one valid fit and records the prompts. With gate set, a
// call first reports on started and then waits for gate.
type judgeDouble struct {
	mu      sync.Mutex
	prompts []string
	started chan struct{}
	gate    chan struct{}
}

func (j *judgeDouble) exec(_ context.Context, prompt string) ([]byte, error) {
	j.mu.Lock()
	j.prompts = append(j.prompts, prompt)
	j.mu.Unlock()
	if j.gate != nil {
		j.started <- struct{}{}
		<-j.gate
	}
	r := backlogjudge.Result{Fits: []backlogjudge.Fit{{Issue: 1, Milestone: 7, Reason: "past", Basis: "strategie/S1"}}}
	return json.Marshal(map[string]any{"is_error": false, "structured_output": r})
}

func (j *judgeDouble) calls() []string {
	j.mu.Lock()
	defer j.mu.Unlock()
	return append([]string(nil), j.prompts...)
}

// useJudge makes j the judge of the judgments serve starts, for this test.
func useJudge(t *testing.T, j *judgeDouble) {
	t.Helper()
	old := serveBacklogExec
	serveBacklogExec = func() backlogjudge.Exec { return j.exec }
	t.Cleanup(func() { serveBacklogExec = old })
}

func postJudge(t *testing.T, addr string) int {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/backlog/judge", strings.NewReader(`{"repo":"o/r"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	return resp.StatusCode
}

// markWriter writes to buf and closes seen at the first write that holds marker.
type markWriter struct {
	buf    *syncBuf
	marker string
	seen   chan struct{}
	once   sync.Once
}

func (w *markWriter) Write(p []byte) (int, error) {
	if strings.Contains(string(p), w.marker) {
		w.once.Do(func() { close(w.seen) })
	}
	return w.buf.Write(p)
}

// startBacklogServe runs serve over one readOnlyForge repo whose checkout is root, with the
// database at dbPath, and returns its address and its result.
func startBacklogServe(t *testing.T, ctx context.Context, dbPath, root string, errOut *markWriter) (string, <-chan error) {
	t.Helper()
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, "127.0.0.1:0", dbPath, serveForge{sources: backlogSources(&readOnlyForge{})}, server.RunsMeta{},
			brakeSettings{}, nil, nil, hostconfig.Hub{}, map[string]string{backlogSlug: root}, nil, time.Hour, server.PrioritiesInterval, errOut)
	}()
	return waitListening(t, errOut.buf, done), done
}

// storedJudgment is the judgment of backlogSlug in the database at dbPath.
func storedJudgment(t *testing.T, dbPath string) (backlogjudge.Stored, bool) {
	t.Helper()
	st, err := store.OpenShared(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	saved, ok, err := backlogjudge.Load(context.Background(), st.DB, backlogSlug)
	if err != nil {
		t.Fatal(err)
	}
	return saved, ok
}

// Red when a POST does not lead to a stored judgment with tri.Model and the project language in
// the prompt, when a second POST during the run is not 409, or when serve closes the store
// before the judgment released its slot: the judge only returns once serve says it waits for
// it, so a serve that does not wait stores nothing.
func TestServeBacklogJudgeSavesJudgment(t *testing.T) {
	errOut := &markWriter{buf: &syncBuf{}, marker: "waiting for 1 backlog judgment", seen: make(chan struct{})}
	j := &judgeDouble{started: make(chan struct{}), gate: errOut.seen}
	useJudge(t, j)
	dbPath := filepath.Join(t.TempDir(), "l.db")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	addr, done := startBacklogServe(t, ctx, dbPath, backlogCheckout(t, "https://github.com/o/r.git"), errOut)
	if code := postJudge(t, addr); code != http.StatusAccepted {
		t.Fatalf("POST = %d, want 202", code)
	}
	<-j.started
	if code := postJudge(t, addr); code != http.StatusConflict {
		t.Errorf("second POST = %d, want 409", code)
	}
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("serve = %v; stderr %s", err, errOut.buf.String())
	}
	saved, ok := storedJudgment(t, dbPath)
	if !ok || saved.Model != tri.Model || !strings.Contains(string(saved.Payload), `"issue":1`) {
		t.Fatalf("stored = %+v, %v; want the fit under model %s", saved, ok, tri.Model)
	}
	if p := j.calls(); len(p) != 1 || !strings.Contains(p[0], "(nl)") {
		t.Errorf("prompts = %d, want one naming the language nl", len(p))
	}
}

// Red when a checkout whose origin is another repo feeds its direction documents to the judgment.
func TestServeBacklogWrongRootSkipsDirection(t *testing.T) {
	j := &judgeDouble{}
	useJudge(t, j)
	st := openBacklogStore(t)
	root := backlogCheckout(t, "https://github.com/o/other.git")
	log := &syncBuf{}
	b := newBacklogServe(context.Background(), st.DB, nil, backlogSources(&readOnlyForge{}), map[string]string{backlogSlug: root}, log)
	if err := b.judge(context.Background(), backlogSlug); err != nil {
		t.Fatal(err)
	}
	b.wait()
	if len(j.calls()) != 0 {
		t.Errorf("judge called %d times, want none without direction", len(j.calls()))
	}
	state, err := backlogjudge.ReadState(context.Background(), st.DB, backlogSlug, time.Now())
	if err != nil || state.Running || !strings.Contains(state.LastError, "no direction documents") {
		t.Errorf("state = %+v, %v; want a free slot with the no-direction note", state, err)
	}
	if !strings.Contains(log.String(), "o/other") {
		t.Errorf("log = %q, want a line naming the origin o/other", log.String())
	}
}

// Red when an unknown repo, a held slot or a database error is not refused as such.
func TestServeBacklogJudgeRefused(t *testing.T) {
	useJudge(t, &judgeDouble{})
	st := openBacklogStore(t)
	b := newBacklogServe(context.Background(), st.DB, nil, backlogSources(&readOnlyForge{}), nil, &syncBuf{})
	if err := b.judge(context.Background(), "o/x"); !errors.Is(err, server.ErrUnknownRepo) {
		t.Errorf("unknown repo: err = %v, want ErrUnknownRepo", err)
	}
	if _, ok, err := backlogjudge.TakeSlot(context.Background(), st.DB, backlogSlug, time.Now()); err != nil || !ok {
		t.Fatalf("TakeSlot = %v, %v", ok, err)
	}
	if err := b.judge(context.Background(), backlogSlug); !errors.Is(err, backlogjudge.ErrBusy) {
		t.Errorf("held slot: err = %v, want ErrBusy", err)
	}
	_ = st.Close()
	err := b.judge(context.Background(), backlogSlug)
	if err == nil || errors.Is(err, backlogjudge.ErrBusy) {
		t.Errorf("closed database: err = %v, want the database error", err)
	}
	b.wait()
	if err := b.judge(context.Background(), backlogSlug); err == nil || !strings.Contains(fmt.Sprint(err), "stopping") {
		t.Errorf("after wait: err = %v, want serve is stopping", err)
	}
}

// Red when a checkout without a loadable lighthouse.toml, or one of another repo, drops the
// direction documents without a line on the log.
func TestServeBacklogSourceNotesSkippedDirection(t *testing.T) {
	other := backlogCheckout(t, "https://github.com/o/r.git")
	if err := os.WriteFile(filepath.Join(other, "lighthouse.toml"), []byte("[forge]\nrepo = \"o/other\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for name, root := range map[string]string{"no config": t.TempDir(), "other repo": other} {
		log := &syncBuf{}
		b := newBacklogServe(context.Background(), nil, nil, nil, map[string]string{backlogSlug: root}, log)
		src := b.source(backlogSlug, &readOnlyForge{})
		if src.Paths != (repoconfig.Paths{}) || !strings.Contains(log.String(), "no direction documents") {
			t.Errorf("%s: paths %+v, log %q; want no paths and a line", name, src.Paths, log.String())
		}
	}
}
