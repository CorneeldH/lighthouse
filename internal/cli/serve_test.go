package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/forge/gitlabtest"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/nodeapi"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/priorities"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/server"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/web"
)

// syncBuf is a buffer the serve goroutine writes while the test reads (-race).
type syncBuf struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuf) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuf) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

// noHostToml points LIGHTHOUSE_HOST_TOML at a missing file, so a command test never reads
// the real host.toml.
func noHostToml(t *testing.T) {
	t.Helper()
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "host.toml"))
}

func TestServeDefaults(t *testing.T) {
	noHostToml(t)
	var out bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &out)
	root.SetArgs([]string{"serve", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"127.0.0.1:8127", "--db", "--repo", "owner/name", "--forge-url", "https://api.github.com"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("serve --help lacks %q:\n%s", want, out.String())
		}
	}
}

// waitListening waits for the serve start line and returns the address it names.
func waitListening(t *testing.T, errOut *syncBuf, done <-chan error) string {
	t.Helper()
	const marker = "lighthouse: listening on "
	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, rest, ok := strings.Cut(errOut.String(), marker); ok && strings.Contains(rest, "\n") {
			return strings.TrimSpace(rest)
		}
		if time.Now().After(deadline) {
			t.Fatalf("no start line within 5s; stderr: %q", errOut.String())
		}
		select {
		case err := <-done:
			t.Fatalf("serve returned early: %v", err)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// startServe runs serve on a free port and returns its address and a stop func that
// cancels and waits for the result.
func startServe(t *testing.T) (addr string, stop func() error) {
	t.Helper()
	return startServeRepos(t, nil)
}

// startServeRepos is startServe with repos feeding the forge endpoints.
func startServeRepos(t *testing.T, repos []overview.RepoSource) (addr string, stop func() error) {
	t.Helper()
	return startServeInterval(t, repos, server.RefreshInterval)
}

// startServeInterval is startServeRepos with interval between two overview builds.
func startServeInterval(t *testing.T, repos []overview.RepoSource, interval time.Duration) (addr string, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	errOut := &syncBuf{}
	done := make(chan error, 1)
	go func() {
		done <- serve(ctx, "127.0.0.1:0", filepath.Join(t.TempDir(), "l.db"), serveForge{sources: repos}, server.RunsMeta{}, brakeSettings{}, nil, nil, hostconfig.Hub{}, nil, nil, interval, server.PrioritiesInterval, errOut)
	}()

	addr = waitListening(t, errOut, done)
	return addr, func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(11 * time.Second):
			return errors.New("serve did not stop within 11s")
		}
	}
}

func TestServeStopsOnCancel(t *testing.T) {
	addr, stop := startServe(t)
	resp, err := http.Get("http://" + addr + "/api/health")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("health = %d, want 200", resp.StatusCode)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

func TestServeForgeNotConfigured(t *testing.T) {
	addr, stop := startServe(t)
	resp, err := http.Get("http://" + addr + "/api/questions")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("questions = %d, want 503", resp.StatusCode)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

func TestServeForgeURL(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/issues":
			_, _ = io.WriteString(w, `[{"number":7,"title":"T","html_url":"https://h/7","comments":1}]`)
		case "/repos/o/r/issues/7/comments":
			_, _ = io.WriteString(w, `[{"body":"🤖 Vraag\n\nA of B?","created_at":"2026-10-27T10:00:00Z","html_url":"https://h/7#c1","reactions":{"rocket":0}}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer fake.Close()

	noHostToml(t)
	t.Setenv("GH_TOKEN", "t")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"),
		"--repo", "o/r", "--forge-url", fake.URL + "/"})
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()

	addr := waitListening(t, errOut, done)

	resp, err := http.Get("http://" + addr + "/api/questions")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("questions = %d, want 200: %s", resp.StatusCode, body)
	}
	for _, want := range []string{`"number":7`, "A of B?"} {
		if !strings.Contains(string(body), want) {
			t.Errorf("body lacks %q: %s", want, body)
		}
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
	case <-time.After(11 * time.Second):
		t.Fatal("serve did not stop within 11s")
	}
}

// hostToml writes a host.toml whose [dispatch] serves repos and returns its path.
func hostToml(t *testing.T, repos ...string) string {
	t.Helper()
	quoted := make([]string, len(repos))
	for i, r := range repos {
		quoted[i] = fmt.Sprintf("%q", r)
	}
	path := filepath.Join(t.TempDir(), "host.toml")
	body := "[dispatch]\nrepos = [" + strings.Join(quoted, ", ") + "]\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeCommandFiltersController(t *testing.T) {
	question := func(n int) []map[string]any {
		return []map[string]any{{"body": fmt.Sprintf("🤖 Vraag\n\nVraag op %d?", n), "created_at": "2026-10-27T10:00:00Z",
			"html_url": fmt.Sprintf("https://h/%d#c1", n), "reactions": map[string]any{"rocket": 0}}}
	}
	fake := forgetest.New(t)
	fake.ProjectID = "PVT_x"
	fake.BoardNodes = []map[string]any{
		boardNode("I7", "c1", issueContent(7, "zeven", nil)),
		boardNode("I8", "h1", issueContent(8, "acht", nil)),
	}
	fake.Issues = map[int]map[string]any{
		7: {"number": 7, "title": "zeven", "html_url": "https://h/7", "comments": 1},
		8: {"number": 8, "title": "acht", "html_url": "https://h/8", "comments": 1},
	}
	fake.Comments = map[int][]map[string]any{7: question(7), 8: question(8)}

	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	t.Setenv("GH_TOKEN", "t")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"),
		"--repo", "o/r", "--forge-url", fake.URL()})
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()

	addr := waitListening(t, errOut, done)

	resp, err := http.Get("http://" + addr + "/api/questions")
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("questions = %d, want 200: %s", resp.StatusCode, body)
	}
	if !strings.Contains(string(body), `"number":7`) {
		t.Errorf("body lacks #7, which is in Controller: %s", body)
	}
	if strings.Contains(string(body), `"number":8`) {
		t.Errorf("body has #8, which is not in Controller: %s", body)
	}
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("serve = %v, want nil", err)
		}
	case <-time.After(11 * time.Second):
		t.Fatal("serve did not stop within 11s")
	}
}

// noController is a repo whose board has no Controller option.
const noController = `[forge]
repo = "o/r"

[forge.board]
project_id = "PVT_x"
status_field_id = "SF"

[forge.board.status_options]
"On hold" = "h1"
`

func TestForgeReposFromHostToml(t *testing.T) {
	served := repoDir(t, completeRepo)
	tests := []struct {
		name       string
		hostToml   string
		repo       string
		wantSlugs  string
		wantFilter bool
		wantErrOut string
	}{
		{"served repo", hostToml(t, served), "o/r", "o/r", true, ""},
		{"served without --repo", hostToml(t, served), "", "o/r", true, ""},
		{"no Controller option", hostToml(t, repoDir(t, noController)), "o/r", "o/r", false,
			"lighthouse: " + "%s" + ": missing forge.board.status_options.Controller: overview shows every open issue\n"},
		{"label mode", hostToml(t, repoDir(t, "[forge]\nrepo = \"o/r\"\nstatus = \"labels\"\n")), "o/r", "o/r", true, ""},
		{"no board", hostToml(t, repoDir(t, "[forge]\nrepo = \"o/r\"\n")), "o/r", "o/r", false, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var errOut bytes.Buffer
			got, _, err := forgeRepos(tt.hostToml, tt.repo, "http://forge", func(string) string { return "t" }, &errOut)
			if err != nil {
				t.Fatalf("forgeRepos: %v", err)
			}
			if s := slugs(got); s != tt.wantSlugs {
				t.Fatalf("slugs = %q, want %q", s, tt.wantSlugs)
			}
			if got[0].Controller != tt.wantFilter {
				t.Errorf("filter != nil is %v, want %v", got[0].Controller, tt.wantFilter)
			}
			want := tt.wantErrOut
			if strings.Contains(want, "%s") {
				want = fmt.Sprintf(want, firstRepo(t, tt.hostToml))
			}
			if errOut.String() != want {
				t.Errorf("errOut = %q, want %q", errOut.String(), want)
			}
		})
	}
}

// slugs joins the slugs of repos with commas.
func slugs(repos []overview.RepoSource) string {
	s := make([]string, len(repos))
	for i, r := range repos {
		s[i] = r.Slug
	}
	return strings.Join(s, ",")
}

// firstRepo returns the first path in [dispatch] repos of the host.toml at path.
func firstRepo(t *testing.T, path string) string {
	t.Helper()
	cfg, err := hostconfig.LoadDispatch(path)
	if err != nil || len(cfg.Repos) == 0 {
		t.Fatalf("host.toml %s: %v, repos %v", path, err, cfg.Repos)
	}
	return cfg.Repos[0]
}

func TestForgeReposDispatchClientPerRepo(t *testing.T) {
	withBoard := repoDir(t, completeRepo)
	noBoard := repoDir(t, "[forge]\nrepo = \"o/s\"\n")
	var errOut bytes.Buffer
	got, _, err := forgeRepos(hostToml(t, withBoard, noBoard), "", "http://forge", func(string) string { return "t" }, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if s := slugs(got); s != "o/r,o/s" {
		t.Fatalf("slugs = %q, want o/r,o/s", s)
	}
	wantFilter := []bool{true, false}
	for i, g := range got {
		c, ok := g.Src.(*forge.GitHub)
		if !ok || c.Repo != g.Slug {
			t.Errorf("source %s: Src = %+v, want the forge client of %s", g.Slug, g.Src, g.Slug)
		}
		if g.Controller != wantFilter[i] {
			t.Errorf("source %s: filter != nil is %v, want %v", g.Slug, g.Controller, wantFilter[i])
		}
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want empty", errOut.String())
	}
}

func TestForgeReposSkipsBrokenRepo(t *testing.T) {
	broken := repoDir(t, "[forge")
	other := repoDir(t, strings.Replace(completeRepo, `repo = "o/r"`, `repo = "o/s"`, 1))
	var errOut bytes.Buffer
	got, _, err := forgeRepos(hostToml(t, broken, other), "", "http://forge", func(string) string { return "t" }, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if s := slugs(got); s != "o/s" {
		t.Errorf("slugs = %q, want o/s", s)
	}
	lines := strings.Split(strings.TrimSuffix(errOut.String(), "\n"), "\n")
	if len(lines) != 1 || !strings.HasPrefix(lines[0], "lighthouse: skip "+broken+": ") {
		t.Errorf("errOut = %q, want one line starting %q", errOut.String(), "lighthouse: skip "+broken+": ")
	}
}

func TestForgeReposWithoutDispatch(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "host.toml")
	getenv := func(k string) string {
		if k == "GH_TOKEN" {
			return "tok"
		}
		return ""
	}
	var errOut bytes.Buffer
	got, _, err := forgeRepos(missing, "o/r", "http://forge/", getenv, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if len(got) != 1 || got[0].Slug != "o/r" || got[0].Controller || got[0].Board {
		t.Fatalf("forgeRepos = %+v, want one source o/r without filter", got)
	}
	c, ok := got[0].Src.(*forge.GitHub)
	if !ok || c.Repo != "o/r" || c.Token != "tok" || c.BaseURL != "http://forge" {
		t.Errorf("Src = %+v, want the forge client of o/r at http://forge with token tok", got[0].Src)
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want empty", errOut.String())
	}

	// Without --repo there is nothing to serve.
	got, _, err = forgeRepos(missing, "", "http://forge", getenv, &errOut)
	if err != nil || len(got) != 0 {
		t.Errorf("forgeRepos without repo = (%+v, %v), want (none, nil)", got, err)
	}
}

func TestForgeReposIgnoresRepoFlag(t *testing.T) {
	var errOut bytes.Buffer
	got, _, err := forgeRepos(hostToml(t, repoDir(t, completeRepo)), "x/y", "http://forge", func(string) string { return "t" }, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if s := slugs(got); s != "o/r" {
		t.Errorf("slugs = %q, want o/r", s)
	}
	if want := "lighthouse: --repo x/y ignored: serving the repos of [dispatch]\n"; errOut.String() != want {
		t.Errorf("errOut = %q, want %q", errOut.String(), want)
	}
}

func TestForgeReposUnreadableHostToml(t *testing.T) {
	for _, repo := range []string{"o/r", ""} {
		if _, _, err := forgeRepos(unreadableHostToml(t), repo, "http://forge", func(string) string { return "t" }, io.Discard); err == nil {
			t.Errorf("forgeRepos(repo %q) on an unreadable host.toml = nil error, want one", repo)
		}
	}
}

// unreadableHostToml writes a host.toml that does not parse and returns its path.
func unreadableHostToml(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(path, []byte("[dispatch\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestServeCommandStopsOnUnreadableHostToml(t *testing.T) {
	t.Setenv("LIGHTHOUSE_HOST_TOML", unreadableHostToml(t))
	t.Setenv("GH_TOKEN", "t")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"),
		"--repo", "o/r"})
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()

	select {
	case err := <-done:
		if err == nil {
			t.Error("serve = nil, want the host.toml error")
		}
	case <-time.After(5 * time.Second):
		cancel()
		err := <-done
		t.Fatalf("serve still running after 5s, want it to stop on the host.toml error; after cancel: %v", err)
	}
	if strings.Contains(errOut.String(), "listening") {
		t.Errorf("serve started listening: %q", errOut.String())
	}
}

// startServeCommand runs `lighthouse serve` on a free port with args added and returns its
// address and a stop func that cancels and waits for the result.
func startServeCommand(t *testing.T, args ...string) (addr string, stop func() error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs(append([]string{"serve", "--addr", "127.0.0.1:0"}, args...))
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()

	addr = waitListening(t, errOut, done)
	return addr, func() error {
		cancel()
		select {
		case err := <-done:
			return err
		case <-time.After(11 * time.Second):
			return errors.New("serve did not stop within 11s")
		}
	}
}

// getBody returns the status and body of GET path on addr.
func getBody(t *testing.T, addr, path string) (int, string) {
	t.Helper()
	resp, err := http.Get("http://" + addr + path)
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, string(body)
}

func TestServeRunsWithoutDispatch(t *testing.T) {
	noHostToml(t)
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "")
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	// A missing host.toml gives the defaults of hostconfig.LoadDispatch.
	const want = `{"runs":[],"deferred":[],"waiting":[],"workspace_url":"http://127.0.0.1:8091","night":"21:00-08:00"}`
	if code, body := getBody(t, addr, "/api/runs"); code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("runs = %d %s, want 200 %s", code, body, want)
	}
	if code, body := getBody(t, addr, "/api/questions"); code != http.StatusServiceUnavailable {
		t.Errorf("questions = %d %s, want 503", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

func TestServeRunsFromTickState(t *testing.T) {
	db := filepath.Join(t.TempDir(), "l.db")
	ctx := context.Background()
	st, err := store.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	for _, repo := range []string{"o/r", "x/y"} {
		views := []dispatch.RunView{{Issue: 7, Title: "zeven in " + repo, State: "open", Stand: "working"}}
		if err := dispatch.SaveRunView(ctx, st.DB, repo, views, at); err != nil {
			t.Fatal(err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	addr, stop := startServeCommand(t, "--db", db)
	code, body := getBody(t, addr, "/api/runs")
	if code != http.StatusOK {
		t.Fatalf("runs = %d %s, want 200", code, body)
	}
	var got struct {
		Runs []dispatch.RunView `json:"runs"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Runs) != 1 || got.Runs[0].Repo != "o/r" || got.Runs[0].Title != "zeven in o/r" || !got.Runs[0].At.Equal(at) {
		t.Errorf("runs = %+v, want only #7 of o/r, the served repo, at %s", got.Runs, at)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

// countingSource is a forge.Forge without issues that counts its OpenIssues calls.
type countingSource struct {
	forge.Forge
	calls atomic.Int32
}

func (c *countingSource) OpenIssues(context.Context) ([]forge.Issue, error) {
	c.calls.Add(1)
	return nil, nil
}

func (c *countingSource) Comments(context.Context, int) ([]protocol.Comment, error) {
	return nil, nil
}

// Production change that turns it red: serve leaving --overview-interval out of the cache, so
// an awake repo rebuilds only every server.RefreshInterval.
func TestServeRebuildsOnTheOverviewInterval(t *testing.T) {
	src := &countingSource{}
	addr, stop := startServeInterval(t, []overview.RepoSource{{Slug: "o/r", Src: src}}, 20*time.Millisecond)
	if code, body := getBody(t, addr, "/api/questions"); code != http.StatusOK {
		t.Fatalf("questions = %d %s, want 200", code, body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for src.calls.Load() < 3 {
		if time.Now().After(deadline) {
			t.Fatalf("OpenIssues calls = %d after 5s at a 20ms interval, want at least 3", src.calls.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v", err)
	}
}

func TestServeRefusesANonPositiveOverviewInterval(t *testing.T) {
	for _, v := range []string{"0s", "-1s"} {
		errOut := &syncBuf{}
		root := NewRoot(strings.NewReader(""), io.Discard, errOut)
		root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"),
			"--overview-interval", v})
		if err := root.ExecuteContext(context.Background()); err == nil || !strings.Contains(err.Error(), "--overview-interval must be positive") {
			t.Errorf("%s: err = %v, want the positive-interval refusal", v, err)
		}
	}
}

// A served repo without its token is skipped for the forge, with one line, but its slug stays
// among those /api/runs shows.
func TestServeSkipsRepoWithoutToken(t *testing.T) {
	withToken := repoDir(t, completeRepo)
	without := repoDir(t, "[forge]\nrepo = \"o/s\"\ntoken_env = \"MISSING\"\n")
	getenv := func(k string) string { return map[string]string{"GH_TOKEN": "t"}[k] }
	var errOut bytes.Buffer
	got, served, err := forgeRepos(hostToml(t, withToken, without), "", "http://forge", getenv, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if s := slugs(got); s != "o/r" {
		t.Errorf("sources = %q, want o/r", s)
	}
	if want := "lighthouse: skip " + without + ": no GitHub token: set MISSING\n"; errOut.String() != want {
		t.Errorf("errOut = %q, want %q", errOut.String(), want)
	}
	if !slices.Equal(served, []string{"o/r", "o/s"}) {
		t.Errorf("slugs = %q, want [o/r o/s]", served)
	}
}

// Without any token serve still starts: /api/runs shows the runs of the served repo from the
// database, and the forge endpoints answer 503.
func TestServeRunsOfTokenlessRepo(t *testing.T) {
	db := filepath.Join(t.TempDir(), "l.db")
	ctx := context.Background()
	st, err := store.Open(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	at := time.Date(2026, 11, 1, 9, 0, 0, 0, time.UTC)
	views := []dispatch.RunView{{Issue: 7, Title: "zeven", State: "open", Stand: "working"}}
	if err := dispatch.SaveRunView(ctx, st.DB, "o/r", views, at); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	addr, stop := startServeCommand(t, "--db", db)
	code, body := getBody(t, addr, "/api/runs")
	if code != http.StatusOK {
		t.Fatalf("runs = %d %s, want 200", code, body)
	}
	var got struct {
		Runs []dispatch.RunView `json:"runs"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Runs) != 1 || got.Runs[0].Repo != "o/r" || got.Runs[0].Issue != 7 {
		t.Errorf("runs = %+v, want #7 of o/r", got.Runs)
	}
	if code, body := getBody(t, addr, "/api/questions"); code != http.StatusServiceUnavailable {
		t.Errorf("questions = %d %s, want 503", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

// --forge-url defaults to "": the opener then sends a GitHub repo to https://api.github.com and
// a GitLab repo to its own host, never one URL for both.
func TestServeForgeURLDefaultEmpty(t *testing.T) {
	noHostToml(t)
	t.Setenv("LIGHTHOUSE_FORGE_URL", "")
	var out bytes.Buffer
	root := NewRoot(strings.NewReader(""), &out, &out)
	cmd, _, err := root.Find([]string{"serve"})
	if err != nil {
		t.Fatal(err)
	}
	if f := cmd.Flags().Lookup("forge-url"); f == nil || f.DefValue != "" {
		t.Fatalf("--forge-url = %+v, want a flag with default \"\"", f)
	}
	root.SetArgs([]string{"serve", "--help"})
	if err := root.Execute(); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "https://api.github.com") {
		t.Errorf("serve --help lacks https://api.github.com:\n%s", out.String())
	}
}

// nodeServeHost writes a host.toml with [node] and [dispatch.forge] (and extra [dispatch] text)
// and returns the paths of the host.toml, the node token and the forge token. forgeToken ""
// means no forge token file at all.
func nodeServeHost(t *testing.T, forgeURL, forgeToken, extra string) (nodeToken string) {
	t.Helper()
	dir := t.TempDir()
	nodeToken = filepath.Join(dir, "node-token")
	if err := os.WriteFile(nodeToken, []byte("node-secret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	forgeTokenFile := filepath.Join(dir, "forge-token")
	if forgeToken != "" {
		if err := os.WriteFile(forgeTokenFile, []byte(forgeToken), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	body := fmt.Sprintf("[node]\ntoken_file = %q\n\n[dispatch.forge]\nurl = %q\ntoken_file = %q\n\n%s",
		nodeToken, forgeURL, forgeTokenFile, extra)
	path := filepath.Join(dir, "host.toml")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", path)
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "")
	t.Setenv("XDG_STATE_HOME", filepath.Join(dir, "state"))
	return nodeToken
}

func nodeGet(t *testing.T, addr, path, token string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, "http://"+addr+path, nil)
	if err != nil {
		t.Fatal(err)
	}
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	return resp.StatusCode, string(b)
}

func TestServeWithoutNodeSectionHasNoNodeRoutes(t *testing.T) {
	noHostToml(t)
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "")
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	if code, body := getBody(t, addr, "/api/node/v1/info"); code != http.StatusNotFound {
		t.Errorf("node info = %d %s, want 404", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

func TestServeWithNodeSectionAndNoForgeTokenFails(t *testing.T) {
	nodeServeHost(t, "http://forge.invalid", "", "")
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db")})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "dispatch.forge.token_file") {
		t.Fatalf("serve = %v, want an error naming dispatch.forge.token_file", err)
	}
}

func TestServeWithNodeSectionMountsRoutes(t *testing.T) {
	tok := nodeServeHost(t, "http://forge.invalid", "forge-secret\n", "")
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	if code, body := nodeGet(t, addr, "/api/node/v1/info", ""); code != http.StatusUnauthorized {
		t.Errorf("info without token = %d %s, want 401", code, body)
	}
	if code, body := nodeGet(t, addr, "/api/node/v1/info", "wrong"); code != http.StatusForbidden {
		t.Errorf("info with wrong token = %d %s, want 403", code, body)
	}
	secret, err := os.ReadFile(tok)
	if err != nil {
		t.Fatal(err)
	}
	if code, body := nodeGet(t, addr, "/api/node/v1/info", strings.TrimSpace(string(secret))); code != http.StatusOK {
		t.Errorf("info with token = %d %s, want 200", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

func TestServeFailsOnNodeWithoutServeKeys(t *testing.T) {
	noHostToml(t)
	path := filepath.Join(t.TempDir(), "host.toml")
	body := "[dispatch.nodes.a]\nnode_id = \"node-a\"\nslots = 1\n"
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", path)
	root := NewRoot(strings.NewReader(""), io.Discard, io.Discard)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db")})
	err := root.ExecuteContext(context.Background())
	if err == nil || !strings.Contains(err.Error(), "dispatch.nodes.a.serve_url") || !strings.Contains(err.Error(), "add serve_url") {
		t.Fatalf("serve = %v, want an error naming dispatch.nodes.a.serve_url and the step", err)
	}
}

func TestServeUnknownProfileIs400(t *testing.T) {
	tok := nodeServeHost(t, "http://forge.invalid", "forge-secret", "[dispatch.profiles.software]\ntarget_key = \"t-software\"\n")
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	secret, _ := os.ReadFile(tok)
	path := "/api/node/v1/workspaces/ws1/transcript/" + "11111111-1111-4111-8111-111111111111" + "?profile=elders"
	if code, body := nodeGet(t, addr, path, strings.TrimSpace(string(secret))); code != http.StatusBadRequest {
		t.Errorf("transcript with unknown profile = %d %s, want 400", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

// TestServeProfileFromNodeHostToml: a profile of [dispatch.profiles] on the node passes the
// profile check; the request then fails on the forge (workspace gone), not with 400.
func TestServeProfileFromNodeHostToml(t *testing.T) {
	forgeSrv := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(forgeSrv.Close)
	tok := nodeServeHost(t, forgeSrv.URL, "forge-secret", "[dispatch.profiles.software]\ntarget_key = \"t-software\"\n")
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	secret, _ := os.ReadFile(tok)
	path := "/api/node/v1/workspaces/ws1/transcript/" + "11111111-1111-4111-8111-111111111111" + "?profile=software"
	code, body := nodeGet(t, addr, path, strings.TrimSpace(string(secret)))
	if code != http.StatusNotFound || !strings.Contains(body, "workspace_gone") {
		t.Errorf("transcript with known profile = %d %s, want 404 workspace_gone", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

// A GitLab repo of [dispatch] repos is served from its own forge: its open issues and their
// comments reach the overview, and the GitHub URL and token are never part of it.
func TestServeShowsGitLabRepo(t *testing.T) {
	srv := gitlabtest.New(t)
	srv.Login = "lh-bot"
	srv.Project = "g/sub/p"
	srv.SetStatuses("To do")
	srv.AddIssue(map[string]any{"iid": 7, "id": 9007, "title": "zeven", "state": "opened", "labels": []string{},
		"web_url": "https://gl/g/sub/p/-/issues/7", "user_notes_count": 1, "updated_at": time.Now().UTC().Format(time.RFC3339)})
	srv.AddNote(7, "lh-bot", "🤖 Vraag\n\nWelke kleur?", false)
	dir := repoDir(t, `[forge]
kind = "gitlab"
repo = "g/sub/p"

[forge.board]

[forge.board.status_options]
"Controller" = "To do"
`)
	vars := map[string]string{"GITLAB_TOKEN": "gl-secret", "GH_TOKEN": "gh-secret"}
	github := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		t.Errorf("GitHub got %s %s, want no request for a GitLab repo", r.Method, r.URL)
	}))
	defer github.Close()
	o := newForgeOpener(func(k string) string { return vars[k] }, github.URL)
	o.gitlabURL = srv.URL()
	var errOut bytes.Buffer
	repos, _, slugs, err := forgeReposWith(hostToml(t, dir), "", o, &errOut)
	if err != nil || len(repos) != 1 || len(slugs) != 1 || slugs[0] != "g/sub/p" {
		t.Fatalf("forgeReposWith = %v, %v, %v; want the one GitLab repo", repos, slugs, err)
	}
	if errOut.Len() != 0 {
		t.Errorf("errOut = %q, want nothing", errOut.String())
	}
	srv.SetWorkItemStatus(7, "To do")
	ov, err := overview.BuildAll(t.Context(), repos)
	if err != nil {
		t.Fatalf("BuildAll: %v", err)
	}
	if len(ov.Questions) != 1 || ov.Questions[0].Number != 7 || ov.Questions[0].Repo != "g/sub/p" ||
		!strings.Contains(ov.Questions[0].Question, "Welke kleur?") {
		t.Errorf("Questions = %+v, want the question on g/sub/p#7", ov.Questions)
	}
}

// Every production source gets a NewTrusted with the answer_permissions of [dispatch]: an
// answer of a login without such a role leaves the question open, one of an admin closes it.
func TestForgeReposSourcesCarryNewTrusted(t *testing.T) {
	srv := gitlabtest.New(t)
	srv.Login = "lh-bot"
	srv.Project = "g/sub/p"
	srv.SetStatuses("To do")
	srv.AddIssue(map[string]any{"iid": 7, "id": 9007, "title": "zeven", "state": "opened", "labels": []string{},
		"web_url": "https://gl/g/sub/p/-/issues/7", "user_notes_count": 2, "updated_at": time.Now().UTC().Format(time.RFC3339)})
	srv.AddNote(7, "lh-bot", "🤖 Vraag\n\nWelke kleur?", false)
	srv.AddNote(7, "guest", "blauw", false)
	srv.SetMember("guest", 10)
	srv.SetMember("owner", 50)
	dir := repoDir(t, `[forge]
kind = "gitlab"
repo = "g/sub/p"

[forge.board]

[forge.board.status_options]
"Controller" = "To do"
`)
	vars := map[string]string{"GITLAB_TOKEN": "gl-secret"}
	o := newForgeOpener(func(k string) string { return vars[k] }, "http://127.0.0.1:1")
	o.gitlabURL = srv.URL()
	repos, _, _, err := forgeReposWith(hostToml(t, dir), "", o, io.Discard)
	if err != nil || len(repos) != 1 {
		t.Fatalf("forgeReposWith = %v, %v; want the one repo", repos, err)
	}
	if repos[0].NewTrusted == nil {
		t.Fatal("NewTrusted is nil: an answer of anyone would count")
	}
	srv.SetWorkItemStatus(7, "To do")
	ov, err := overview.BuildAll(t.Context(), repos)
	if err != nil || len(ov.Questions) != 1 {
		t.Fatalf("BuildAll = %+v, %v; want the question open after an answer of a read member", ov, err)
	}
	srv.AddNote(7, "owner", "blauw dus", false)
	ov, err = overview.BuildAll(t.Context(), repos)
	if err != nil || len(ov.Questions) != 0 {
		t.Errorf("BuildAll = %+v, %v; want no question after an answer of an admin", ov, err)
	}
}

// planningSource is a forge.Forge with one milestone whose description it keeps. The embedded
// forge.Forge is nil: a method not defined here would panic, so a test reaches only these.
type planningSource struct {
	forge.Forge
	mu          sync.Mutex
	description string
}

func (p *planningSource) Kind() string { return "github" }

func (p *planningSource) Planning(context.Context) (forge.Planning, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return forge.Planning{Milestones: []forge.MilestoneCount{{Milestone: forge.Milestone{Number: 3, Title: "M", Description: p.description}}}}, nil
}

func (p *planningSource) OpenIssues(context.Context) ([]forge.Issue, error) { return nil, nil }

func (p *planningSource) Comments(context.Context, int) ([]protocol.Comment, error) { return nil, nil }

func (p *planningSource) MilestoneByNumber(context.Context, int) (forge.Milestone, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return forge.Milestone{Number: 3, Title: "M", State: "open", Description: p.description}, nil
}

func (p *planningSource) EditMilestone(_ context.Context, number int, _, description, _ *string) (forge.Milestone, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.description = *description
	return forge.Milestone{Number: number, Title: "M", State: "open", Description: p.description}, nil
}

// The rank endpoint writes to the forge and the cache shows the new description at once, with
// no build in between (the refresh interval is far longer than the test).
func TestServeMilestoneRankEndToEnd(t *testing.T) {
	src := &planningSource{description: "Priority: 1"}
	addr, stop := startServeRepos(t, []overview.RepoSource{{Slug: "o/r", Src: src}})
	get := func() string {
		resp, err := http.Get("http://" + addr + "/api/priorities")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = resp.Body.Close() }()
		b, _ := io.ReadAll(resp.Body)
		return string(b)
	}
	for deadline := time.Now().Add(5 * time.Second); !strings.Contains(get(), "Priority: 1"); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("before = %s, want Priority: 1", get())
		}
	}
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/priorities/milestone-ranks",
		strings.NewReader(`{"repo":"o/r","changes":[{"number":3,"from":1,"to":2}]}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("POST = %d %s, want 200", resp.StatusCode, b)
	}
	if body := get(); !strings.Contains(body, "Priority: 2") || strings.Contains(body, "Priority: 1") {
		t.Errorf("after = %s, want Priority: 2 only", body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v", err)
	}
}

// servePriorities serves the fake with host.toml hostPath and the --repo o/r, and returns the
// issue label keys of /api/priorities by issue number.
func servePriorities(t *testing.T, hostPath string, fake *forgetest.Server) map[int][]string {
	t.Helper()
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostPath)
	t.Setenv("GH_TOKEN", "t")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errOut := &syncBuf{}
	root := NewRoot(strings.NewReader(""), io.Discard, errOut)
	root.SetArgs([]string{"serve", "--addr", "127.0.0.1:0", "--db", filepath.Join(t.TempDir(), "l.db"),
		"--repo", "o/r", "--forge-url", fake.URL()})
	done := make(chan error, 1)
	go func() { done <- root.ExecuteContext(ctx) }()
	addr := waitListening(t, errOut, done)

	var got struct {
		Repos []struct {
			Issues []struct {
				Number int      `json:"number"`
				Labels []string `json:"labels"`
			} `json:"issues"`
		} `json:"repos"`
	}
	// The first request wakes the repo; its planning shows once both builds are done.
	for deadline := time.Now().Add(5 * time.Second); len(got.Repos) != 1; time.Sleep(20 * time.Millisecond) {
		code, body := getBody(t, addr, "/api/priorities")
		if err := json.Unmarshal([]byte(body), &got); err != nil || time.Now().After(deadline) {
			t.Fatalf("priorities = %d %s, err %v; want one repo within 5s", code, body, err)
		}
	}
	keys := map[int][]string{}
	for _, i := range got.Repos[0].Issues {
		keys[i.Number] = i.Labels
	}
	return keys
}

func TestServePrioritiesLabelKeyFromRepoConfig(t *testing.T) {
	fake := forgetest.New(t)
	fake.Issues = map[int]map[string]any{
		1: {"number": 1, "title": "one", "html_url": "https://h/1", "state": "open", "labels": []any{map[string]any{"name": "shape-me"}}},
		2: {"number": 2, "title": "two", "html_url": "https://h/2", "state": "open", "labels": []any{map[string]any{"name": "needs-session"}}},
	}
	repo := repoDir(t, "[forge]\nrepo = \"o/r\"\n\n[labels]\nneeds_session = \"shape-me\"\n")
	got := servePriorities(t, hostToml(t, repo), fake)
	if !reflect.DeepEqual(got[1], []string{"needs_session"}) || len(got[2]) != 0 {
		t.Errorf("label keys = %v, want #1 needs_session through the configured name and #2 none", got)
	}
}

func TestServePrioritiesLabelKeyFromRepoFlagUsesDefaults(t *testing.T) {
	fake := forgetest.New(t)
	fake.Issues = map[int]map[string]any{
		1: {"number": 1, "title": "one", "html_url": "https://h/1", "state": "open", "labels": []any{map[string]any{"name": "needs-session"}}},
	}
	got := servePriorities(t, filepath.Join(t.TempDir(), "host.toml"), fake)
	if !reflect.DeepEqual(got[1], []string{"needs_session"}) {
		t.Errorf("label keys = %v, want #1 needs_session through the default name", got)
	}
}

// TestServeTelemetryOnAFreshDatabase: without a database file, store.Open creates it, so the
// read-only open beside it succeeds and the telemetry endpoints serve.
func TestServeTelemetryOnAFreshDatabase(t *testing.T) {
	addr, stop := startServe(t)
	code, body := getBody(t, addr, "/api/telemetry/coverage")
	if code != http.StatusOK || !strings.Contains(body, `"not_migrated":false`) {
		t.Errorf("coverage = %d %s, want 200 on a migrated database", code, body)
	}
	if code, body := getBody(t, addr, "/api/telemetry/trajectories"); code != http.StatusOK || strings.TrimSpace(body) != `{"trajectories":[],"machines":[]}` {
		t.Errorf("trajectories = %d %s, want 200 with none", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
}

// postSeen posts body to /api/scheduled/seen on addr as the page would, same origin and JSON.
func postSeen(t *testing.T, addr, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodPost, "http://"+addr+"/api/scheduled/seen", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Origin", "http://"+addr)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	return resp.StatusCode, strings.TrimSpace(string(b))
}

// Classification: io (SQLite) and cli-output. Serve without served repos lists nothing although
// the database holds failures, and refuses to mark a repo it does not serve without writing.
func TestServeScheduledNilSlugs(t *testing.T) {
	noHostToml(t)
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "")
	db := scheduledFixture(t)
	addr, stop := startServeCommand(t, "--db", db)
	if code, body := getBody(t, addr, "/api/scheduled/failures"); code != http.StatusOK || strings.TrimSpace(body) != `{"failures":[]}` {
		t.Errorf("failures = %d %s, want 200 {\"failures\":[]}", code, body)
	}
	code, body := postSeen(t, addr, `{"repo":"o/a","schedule":"reflect","through":"2026-11-16T03:10:00Z"}`)
	if code != http.StatusUnprocessableEntity {
		t.Errorf("seen = %d %s, want 422", code, body)
	}
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
	if got := seenRows(t, db); len(got) != 0 {
		t.Errorf("scheduled_seen = %v, want none", got)
	}
}

// failedReflectRun puts one failed reflect run of o/r in the database db.
func failedReflectRun(t *testing.T, db string) runs.Run {
	t.Helper()
	ctx := context.Background()
	st, err := store.OpenShared(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	day := time.Date(2026, 11, 16, 3, 0, 0, 0, time.UTC)
	r, err := runs.Take(ctx, st.DB, runs.Claim{
		Repo: "o/r", Schedule: "reflect", SessionID: runs.NewSessionID(), Mode: "start",
		Trigger: "scheduled", TriggerKey: "scheduled:reflect:20261116T0300", Now: day,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := runs.Release(ctx, st.DB, r.ID, runs.Failed, "exit 1", day.Add(10*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	return r
}

// postSeenWant posts a seen mark for repo through through and checks the status and, when
// wantBody is not empty, the body.
func postSeenWant(t *testing.T, addr, repo, through string, wantCode int, wantBody string) {
	t.Helper()
	code, body := postSeen(t, addr, fmt.Sprintf(`{"repo":%q,"schedule":"reflect","through":%q}`, repo, through))
	if code != wantCode || (wantBody != "" && body != wantBody) {
		t.Errorf("seen %s through %s = %d %s, want %d %s", repo, through, code, body, wantCode, wantBody)
	}
}

// Classification: io (SQLite) and cli-output. Serve lists the failures of its served repo o/r
// only, marks them through the POST, answers with the list left, and refuses o/a, not served.
func TestServeScheduledServedRepo(t *testing.T) {
	db := scheduledFixture(t)
	r := failedReflectRun(t, db)

	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	addr, stop := startServeCommand(t, "--db", db)
	code, body := getBody(t, addr, "/api/scheduled/failures")
	want := fmt.Sprintf(`{"failures":[{"repo":"o/r","schedule":"reflect","slot":"20261116T0300","reason":"exit 1","ended_at":"2026-11-16T03:10:00Z","run_id":%d,"count":1,"seen_at":""}]}`, r.ID)
	if code != http.StatusOK || strings.TrimSpace(body) != want {
		t.Errorf("failures = %d %s, want 200 %s", code, body, want)
	}
	postSeenWant(t, addr, "o/a", "2026-11-16T03:10:00Z", http.StatusUnprocessableEntity, "")
	postSeenWant(t, addr, "o/r", "2026-11-16T03:11:00Z", http.StatusUnprocessableEntity, "")
	postSeenWant(t, addr, "o/r", "2026-11-16T03:10:00Z", http.StatusOK, `{"failures":[]}`)
	if err := stop(); err != nil {
		t.Fatalf("serve = %v, want nil", err)
	}
	got := seenRows(t, db)
	if len(got) != 1 || !strings.HasPrefix(got[0], "o/r reflect 2026-11-16T03:10:00Z ") {
		t.Errorf("scheduled_seen = %v, want one row o/r reflect through 2026-11-16T03:10:00Z", got)
	}
}

// Classification: pure-logic on the guard of serve. markScheduledSeen refuses a malformed through
// as runs.ErrNotAFailure (422, never 500), and a repo outside slugs as server.ErrUnknownRepo,
// before any write.
func TestMarkScheduledSeenRefuses(t *testing.T) {
	db := scheduledFixture(t)
	st, err := store.OpenShared(context.Background(), db)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name, repo, through string
		want                error
	}{
		{"malformed through", "o/a", "yesterday", runs.ErrNotAFailure},
		{"empty through", "o/a", "", runs.ErrNotAFailure},
		{"unknown repo", "o/b", "2026-11-14T03:10:00Z", server.ErrUnknownRepo},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := markScheduledSeen(context.Background(), st.DB, []string{"o/a"}, tt.repo, "reflect", tt.through)
			if !errors.Is(err, tt.want) {
				t.Errorf("err = %v, want %v", err, tt.want)
			}
		})
	}
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}
	if got := seenRows(t, db); len(got) != 0 {
		t.Errorf("scheduled_seen = %v, want none", got)
	}
}

// A served repo with an old [labels] key is skipped with one line naming its path and labels
// migrate, and gets no forge source; its slug is unknown, so it is not among the served slugs.
func TestServeStartSkipsRepoWithOldLabelKeyLoudly(t *testing.T) {
	old := repoDir(t, oldKeyRepo)
	var errOut bytes.Buffer
	got, served, err := forgeRepos(hostToml(t, old), "", "", nil, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if len(got) != 0 || len(served) != 0 {
		t.Errorf("sources = %q, slugs = %q, want none", slugs(got), served)
	}
	oldKeySkipLine(t, errOut.String(), old)
}

func TestUILogLine(t *testing.T) {
	got := uiLogLine(web.Info{Commit: "0123456789abcdef", Status: web.StatusStale})
	want := "lighthouse: waarschuwing: de ingebouwde UI hoort niet bij web/ van deze build (UI-commit 0123456); bouw opnieuw, zie docs/install.md"
	if got != want {
		t.Errorf("stale = %q, want %q", got, want)
	}
	for _, s := range []web.Status{web.StatusOK, web.StatusUnknown, web.StatusRelease} {
		if got := uiLogLine(web.Info{Commit: "0123456789abcdef", Status: s}); got != "" {
			t.Errorf("%s = %q, want empty", s, got)
		}
	}
}

// nodeRoutes fills the permission modes of the node from its own profiles: a bypass launch for a
// profile that has bypass is accepted, one for a profile without it is refused.
func TestNodeRoutesPermissionModes(t *testing.T) {
	dir := t.TempDir()
	forgeToken := filepath.Join(dir, "forge.token")
	nodeToken := filepath.Join(dir, "node.token")
	for p, c := range map[string]string{forgeToken: "forge\n", nodeToken: "secret\n"} {
		if err := os.WriteFile(p, []byte(c), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	hostToml := filepath.Join(dir, "host.toml")
	if err := os.WriteFile(hostToml, []byte(fmt.Sprintf("[node]\ntoken_file = %q\n", nodeToken)), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := hostconfig.Dispatch{
		Forge: hostconfig.DispatchForge{URL: "http://127.0.0.1:1", TokenFile: forgeToken},
		Profiles: map[string]hostconfig.Profile{
			"free":   {PermissionMode: hostconfig.PermissionBypass},
			"strict": {},
		},
	}
	getenv := func(k string) string {
		if k == "XDG_STATE_HOME" {
			return filepath.Join(dir, "state")
		}
		return ""
	}
	h, err := nodeRoutes(hostToml, cfg, getenv)
	if err != nil || h == nil {
		t.Fatalf("nodeRoutes = %v, %v", h, err)
	}
	for profile, want := range map[string]int{"free": http.StatusOK, "strict": http.StatusBadRequest} {
		body, _ := json.Marshal(map[string]any{
			"repo": "owner/repo", "issue": 1, "session_id": "3c9e1f4a-7b2d-4e8f-a1c6-5d0b9e2f7a14",
			"mode": "start", "profile": profile, "instructions": "x\n", "permission_mode": "bypassPermissions",
		})
		req := httptest.NewRequest(http.MethodPut, nodeapi.Prefix+"/workspaces/ws-1/launch", bytes.NewReader(body))
		req.Header.Set("Authorization", "Bearer secret")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("%s: status = %d, want %d: %s", profile, rec.Code, want, rec.Body.String())
		}
	}
}

// forgeRepos has no token fallback: a repo without a token is skipped with the plain message,
// which does not point at gh auth login.
func TestForgeReposWithoutFallbackSkipsRepo(t *testing.T) {
	without := repoDir(t, completeRepo)
	var errOut bytes.Buffer
	got, _, err := forgeRepos(hostToml(t, without), "", "http://forge", func(string) string { return "" }, &errOut)
	if err != nil {
		t.Fatalf("forgeRepos: %v", err)
	}
	if len(got) != 0 {
		t.Errorf("sources = %q, want none", slugs(got))
	}
	if want := "lighthouse: skip " + without + ": no GitHub token: set GH_TOKEN or GITHUB_TOKEN\n"; errOut.String() != want {
		t.Errorf("errOut = %q, want %q", errOut.String(), want)
	}
}

// sourcesOf is the sources of GET path on addr by slug, in order.
func sourcesOf(t *testing.T, addr, path string) ([]priorities.SourceStatus, string) {
	t.Helper()
	code, body := getBody(t, addr, path)
	var got struct {
		Sources []priorities.SourceStatus `json:"sources"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil || code != http.StatusOK {
		t.Fatalf("%s = %d %s, err %v; want 200", path, code, body, err)
	}
	return got.Sources, body
}

// Production change that turns it red: a repo without a token left out of the RepoCache, so the
// page shows nothing of it; or the reason dropped.
func TestServeRepoWithoutTokenIsFailedSource(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, repoDir(t, completeRepo)))
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	defer func() { _ = stop() }()
	for _, path := range []string{"/api/priorities", "/api/inbox"} {
		got, body := sourcesOf(t, addr, path)
		if len(got) != 1 || got[0].Slug != prioSlug || got[0].State != priorities.StateFailed ||
			got[0].Error != "no GitHub token: set GH_TOKEN or GITHUB_TOKEN" {
			t.Errorf("%s: sources = %s, want o/r failed with the token reason", path, body)
		}
	}
}

// Production change that turns it red: a duplicate slug shown under that slug (the two repos
// then collide), or an unopenable repo put after the repos that open instead of at its place.
func TestServeDuplicateSlugShowsConfigPath(t *testing.T) {
	first, other, second := repoDir(t, "[forge]\nrepo = \"o/r\"\n"), repoDir(t, "[forge]\nrepo = \"o/s\"\n"), repoDir(t, "[forge]\nrepo = \"o/r\"\n")
	t.Setenv("GH_TOKEN", "t")
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml(t, first, other, second))
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"), "--forge-url", "http://127.0.0.1:1")
	defer func() { _ = stop() }()
	got, body := sourcesOf(t, addr, "/api/priorities")
	slugs := []string{}
	for _, s := range got {
		slugs = append(slugs, s.Slug)
	}
	if !slices.Equal(slugs, []string{first, "o/s", second}) {
		t.Fatalf("source slugs = %q, want the two paths around o/s", slugs)
	}
	for _, s := range []priorities.SourceStatus{got[0], got[2]} {
		if s.State != priorities.StateFailed || !strings.Contains(s.Error, "is also the repo of") {
			t.Errorf("source %s = %+v in %s, want failed as a duplicate", s.Slug, s, body)
		}
	}
}

// hangTransport answers no request: each waits until its context ends.
type hangTransport struct{}

func (hangTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	<-r.Context().Done()
	return nil, r.Context().Err()
}

// Production change that turns it red: serve opening its forges without the gate or with
// another call timeout, so a hanging call lasts the 30 s of the plain client.
func TestServeUsesTenSecondCallTimeout(t *testing.T) {
	dir := repoDir(t, "[forge]\nkind = \"gitlab\"\nrepo = \"g/p\"\n")
	host := hostToml(t, dir)
	synctest.Test(t, func(t *testing.T) {
		o := serveOpener(func(string) string { return "gl" }, "")
		o.gitlabURL = "http://gitlab.invalid"
		o.http.Transport = hangTransport{}
		served, err := servedReposWith(host, "", o, io.Discard)
		if err != nil || len(served.sources) != 1 {
			t.Fatalf("servedReposWith = %+v, %v; want the one repo", served, err)
		}
		start := time.Now()
		if _, err := served.sources[0].Src.OpenIssues(context.Background()); err == nil {
			t.Fatal("OpenIssues = nil error, want the call timeout")
		}
		if took := time.Since(start); took != 10*time.Second {
			t.Errorf("hanging call took %s, want 10s", took)
		}
		if n := served.calls("g/p"); n < 1 {
			t.Errorf("gate calls of g/p = %d, want the call counted", n)
		}
	})
}

// Production change that turns it red: the build line of the cache not reaching errOut, the
// calls of the gate left out, or a retry longer than a short (test) interval.
func TestCacheOptionsOfServe(t *testing.T) {
	var errOut bytes.Buffer
	calls := func(string) int64 { return 7 }
	o := cacheOptions(time.Second, 2*time.Second, calls, &errOut)
	o.Log("lighthouse: o/r overview build")
	if errOut.String() != "lighthouse: o/r overview build\n" {
		t.Errorf("errOut = %q, want the build line", errOut.String())
	}
	if o.Calls == nil || o.Calls("o/r") != 7 {
		t.Error("Calls is not the calls given")
	}
	if o.RefreshInterval != time.Second || o.RefreshRetry != time.Second || o.PrioritiesInterval != 2*time.Second || o.PrioritiesRetry != 2*time.Second {
		t.Errorf("options = %+v, want the intervals given and each retry no longer than its interval", o)
	}
}
