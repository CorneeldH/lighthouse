package designmetrics

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/designmetrics"
	"github.com/CorneeldH/lighthouse/internal/designmetrics/designmetricstest"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

const (
	botLogin = "lh-bot"
	slug     = "o/r"

	month09 = "2026-09"
	month10 = "2026-10"
	month11 = "2026-11"
)

var t0 = time.Date(2026, 12, 7, 5, 0, 0, 0, time.UTC)

// fakeAxis is an Axis whose result a test sets between rounds.
type fakeAxis struct {
	name   string
	head   float64
	months map[string]float64 // change_amp: p90 per month, every month has 5 PRs
	err    error
	detail []string
}

func (a *fakeAxis) Name() string { return a.name }

func (a *fakeAxis) Measure(context.Context, designmetrics.Options) (designmetrics.Result, error) {
	if a.err != nil {
		return designmetrics.Result{}, a.err
	}
	res := designmetrics.Result{Axis: a.name, Status: designmetrics.StatusMeasured, Detail: a.detail}
	if a.name == "hotspots" {
		h := a.head
		res.Head = &h
		res.Scores = []designmetrics.Score{{Name: "design.hotspots.top10", Value: &h}}
	}
	if a.name == "duplication" {
		h := a.head
		res.Head = &h
		res.Scores = []designmetrics.Score{{Name: "design.duplication.ratio", Value: &h}}
	}
	for month, p90 := range a.months {
		n, p := 5.0, p90
		res.Scores = append(res.Scores,
			designmetrics.Score{Name: "design.change_amp.n", Period: month, Value: &n},
			designmetrics.Score{Name: "design.change_amp.p90", Period: month, Value: &p})
	}
	return res, nil
}

// harness is one repo clone with a db, a fake forge and two fake axes.
type harness struct {
	t    *testing.T
	rig  *designmetricstest.Rig
	db   *sql.DB
	srv  *forgetest.Server
	fg   forge.Forge // nil: a repo without forge
	repo repoconfig.Repo
	hot  *fakeAxis
	dup  *fakeAxis // not in axes until withDuplication
	amp  *fakeAxis
	n    int
}

func newHarness(t *testing.T, extraToml string) *harness {
	t.Helper()
	rig := designmetricstest.NewRig(t)
	rig.Commit(t0.AddDate(0, -1, 0), "config", map[string]string{"lighthouse.toml": "[forge]\nrepo = \"" + slug + "\"\n" + extraToml})
	repo, err := repoconfig.Load(rig.Dir)
	if err != nil {
		t.Fatalf("repoconfig.Load: %v", err)
	}
	st, err := store.OpenShared(context.Background(), filepath.Join(t.TempDir(), "l.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	srv := forgetest.New(t)
	srv.Login = botLogin
	srv.Issues = map[int]map[string]any{}
	c := forge.New(slug, "secret-token")
	c.BaseURL = srv.URL()
	h := &harness{t: t, rig: rig, db: st.DB, srv: srv, fg: c, repo: repo,
		hot: &fakeAxis{name: "hotspots", head: 1000}, dup: &fakeAxis{name: "duplication", head: 0.05}, amp: &fakeAxis{name: "change_amp"}}
	old := axes
	axes = func() []designmetrics.Axis { return []designmetrics.Axis{h.amp, h.hot} }
	t.Cleanup(func() { axes = old })
	return h
}

// withDuplication adds the duplication axis to the axes the job measures.
func (h *harness) withDuplication() {
	axes = func() []designmetrics.Axis { return []designmetrics.Axis{h.amp, h.hot, h.dup} }
}

// withImports adds the real imports axis to the axes the job measures.
func (h *harness) withImports() {
	axes = func() []designmetrics.Axis { return []designmetrics.Axis{designmetrics.Imports{}, h.amp, h.hot} }
}

// withAllAxes measures fake duplication, change amplification and hotspots and the real imports axis.
func (h *harness) withAllAxes() {
	axes = func() []designmetrics.Axis { return []designmetrics.Axis{h.dup, designmetrics.Imports{}, h.amp, h.hot} }
}

// violations pushes a tree with n violations of designmetricstest.ContractToml among of store files.
func (h *harness) violations(n, of int) {
	h.t.Helper()
	h.rig.Commit(t0.AddDate(0, -1, 0), "imports "+strconv.Itoa(n), designmetricstest.StoreImports(n, of))
}

// round runs the job once, as the next scheduled run of a week later.
func (h *harness) round() error {
	h.t.Helper()
	h.n++
	now := t0.AddDate(0, 0, 7*h.n)
	env := scheduled.Env{Repo: h.repo, Now: now, Run: workplace.ExecRunner(), Forge: h.fg, RunID: h.addRun(now)}
	return New().(scheduled.Direct).Run(context.Background(), h.db, env)
}

func (h *harness) mustRound() {
	h.t.Helper()
	if err := h.round(); err != nil {
		h.t.Fatalf("round %d: %v", h.n, err)
	}
}

// creates counts the issues the job created.
func (h *harness) creates() int { return h.posts("POST", "/repos/"+slug+"/issues") }

func (h *harness) posts(method, path string) int {
	n := 0
	for _, p := range h.srv.Posts {
		if p.Method == method && p.Path == path {
			n++
		}
	}
	return n
}

// decision is the decision record of scheduled round n.
func (h *harness) decision(n int) string {
	h.t.Helper()
	hist, err := designmetrics.ReadHistory(context.Background(), h.db, slug, 20)
	if err != nil {
		h.t.Fatal(err)
	}
	for _, r := range hist.Rounds {
		if r.Subject == strconv.Itoa(n) {
			return r.Decision
		}
	}
	h.t.Fatalf("no stored round %d", n)
	return ""
}

func (h *harness) count(name string) int {
	h.t.Helper()
	var n int
	if err := h.db.QueryRow(`SELECT count(*) FROM scores WHERE name = ?`, name).Scan(&n); err != nil {
		h.t.Fatal(err)
	}
	return n
}

// issueBody is the body of the only issue on the fake forge.
func (h *harness) issueBody() string {
	h.t.Helper()
	for _, it := range h.srv.Issues {
		return it["body"].(string)
	}
	h.t.Fatal("no issue on the forge")
	return ""
}

func mustContain(t *testing.T, got string, wants ...string) {
	t.Helper()
	for _, w := range wants {
		if !strings.Contains(got, w) {
			t.Errorf("%q does not contain %q", got, w)
		}
	}
}

var errBoom = errors.New("boom")

func itoa(n int) string { return strconv.Itoa(n) }

// forgeOf is the fake forge client of h again, after a test set h.fg to nil.
func forgeOf(h *harness) forge.Forge {
	c := forge.New(slug, "secret-token")
	c.BaseURL = h.srv.URL()
	return c
}

// addRun inserts the ended runs row of round h.n, which the scores of the round refer to, and
// returns its id.
func (h *harness) addRun(at time.Time) string {
	h.t.Helper()
	key := "dm-" + strconv.Itoa(h.n)
	res, err := h.db.Exec(`INSERT INTO runs (repo, schedule, session_id, mode, trigger, trigger_key, attempt,
		started_at, ended_at, outcome) VALUES (?, 'design-metrics', ?, 'start', 'scheduled', ?, 1, ?, ?, 'done')`,
		slug, key, key, at.Format(time.RFC3339), at.Format(time.RFC3339))
	if err != nil {
		h.t.Fatalf("insert run: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		h.t.Fatal(err)
	}
	return strconv.FormatInt(id, 10)
}
