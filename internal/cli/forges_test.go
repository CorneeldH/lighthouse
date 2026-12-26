package cli

import (
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/overview"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// spyOpener is an opener whose open records each Config and returns an inert GitHub client.
func spyOpener(vars map[string]string, githubURL string) (*forgeOpener, *[]forge.Config) {
	o := newForgeOpener(func(k string) string { return vars[k] }, githubURL)
	var got []forge.Config
	o.open = func(cfg forge.Config) (forge.Forge, error) {
		got = append(got, cfg)
		return forge.New(cfg.Repo, cfg.Token), nil
	}
	return o, &got
}

// Classification: logic. Fails when forRepo leaves out the labels of a label mode repo, or sets
// them on a board repo.
func TestOpenerPassesLabelStatusInLabelMode(t *testing.T) {
	const tokenVar = "GH_TOKEN"
	o, got := spyOpener(map[string]string{tokenVar: "gh-secret"}, "http://override")
	labels := repoconfig.Labels{StatusToDo: "to-do"}
	ctx := context.Background()
	if _, err := o.forRepo(ctx, repoconfig.Repo{Slug: "o/r", Kind: "github", StatusMode: "labels", Labels: labels}); err != nil {
		t.Fatal(err)
	}
	if _, err := o.forRepo(ctx, repoconfig.Repo{Slug: "o/r", Kind: "github", Labels: labels}); err != nil {
		t.Fatal(err)
	}
	if (*got)[0].LabelStatus == nil || (*got)[0].LabelStatus.StatusToDo != labels.StatusToDo || (*got)[1].LabelStatus != nil {
		t.Errorf("LabelStatus = %v, %v; want the labels in label mode and nil in board mode", (*got)[0].LabelStatus, (*got)[1].LabelStatus)
	}
}

func TestOpenerOverrideOnlyForGitHub(t *testing.T) {
	o, got := spyOpener(map[string]string{"GH_TOKEN": "gh-secret", "GITLAB_TOKEN": "gl-secret"}, "http://override")
	board := &repoconfig.Board{ProjectID: "PVT_x"}
	ctx := context.Background()
	if _, err := o.forRepo(ctx, repoconfig.Repo{Slug: "g/l", Kind: "gitlab", Host: "gitlab.example", Board: board}); err != nil {
		t.Fatalf("gitlab forRepo = %v", err)
	}
	if _, err := o.forRepo(ctx, repoconfig.Repo{Slug: "o/r", Kind: "github", Board: board}); err != nil {
		t.Fatalf("github forRepo = %v", err)
	}
	if len(*got) != 2 {
		t.Fatalf("open calls = %d, want 2", len(*got))
	}
	gl, gh := (*got)[0], (*got)[1]
	if gl.Kind != "gitlab" || gl.BaseURL != "" || gl.Repo != "g/l" || gl.Host != "gitlab.example" || gl.Token != "gl-secret" || gl.Board != board {
		t.Errorf("gitlab Config = %+v, want kind gitlab, no BaseURL, repo g/l, host gitlab.example, the GitLab token and its board", gl)
	}
	if gh.Kind != "github" || gh.BaseURL != "http://override" || gh.Repo != "o/r" || gh.Token != "gh-secret" || gh.Board != board {
		t.Errorf("github Config = %+v, want kind github, BaseURL http://override, repo o/r, the GitHub token and its board", gh)
	}
	if gl.HTTP == nil || gl.HTTP != gh.HTTP {
		t.Errorf("HTTP clients %p and %p, want one shared client", gl.HTTP, gh.HTTP)
	}
}

func TestOpenerTokenPerKind(t *testing.T) {
	for name, tc := range map[string]struct {
		repo     repoconfig.Repo
		fallback func(ctx context.Context, kind, host string) string
		env      map[string]string // replaces the default environment when set
		want     string            // the token open gets; "" is a *forge.TokenError
		wantErr  string
		// wantFallback is the Fallback flag the *forge.TokenError must carry.
		wantFallback bool
	}{
		"github":                      {repo: repoconfig.Repo{Slug: "o/r", Kind: "github"}, want: "gh-secret"},
		"gitlab":                      {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab"}, want: "gl-secret"},
		"gitlab token_env unset":      {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK"}, wantErr: "no GitLab token: set WORK"},
		"github token_env unset, ask": {repo: repoconfig.Repo{Slug: "o/r", Kind: "github", TokenEnv: "WORK"}, fallback: func(context.Context, string, string) string { return "asked" }, want: "asked"},
		"gitlab token_env unset, ask": {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK"}, fallback: func(context.Context, string, string) string { return "asked" }, want: "asked"},
		"github none, ask empty": {repo: repoconfig.Repo{Slug: "o/r", Kind: "github", TokenEnv: "WORK"}, fallback: func(context.Context, string, string) string { return "" },
			wantErr: "no GitHub token: set WORK, or log in with gh auth login", wantFallback: true},
		"github no fallback (nil)": {repo: repoconfig.Repo{Slug: "o/r", Kind: "github", TokenEnv: "WORK"}, wantErr: "no GitHub token: set WORK"},
		"github token_env set": {repo: repoconfig.Repo{Slug: "o/r", Kind: "github", TokenEnv: "WORK"}, env: map[string]string{"WORK": "from-work"},
			fallback: func(context.Context, string, string) string {
				t.Error("fallback asked while the environment holds a token")
				return "x"
			}, want: "from-work"},
		"gitlab none, ask empty": {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK", Host: "git.example.org"}, fallback: func(context.Context, string, string) string { return "" },
			wantErr: "no GitLab token: set WORK, or log in with glab auth login or a git credential helper for git.example.org", wantFallback: true},
		"gitlab no fallback": {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK"}, wantErr: "no GitLab token: set WORK"},
		"gitlab env wins": {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK"}, env: map[string]string{"WORK": "from-work"},
			fallback: func(context.Context, string, string) string {
				t.Error("fallback asked while the environment holds a token")
				return "x"
			}, want: "from-work"},
		"gitlab fallback gets kind and host": {repo: repoconfig.Repo{Slug: "g/l", Kind: "gitlab", TokenEnv: "WORK", Host: "git.example.org"},
			fallback: func(_ context.Context, kind, host string) string {
				if kind != "gitlab" || host != "git.example.org" {
					t.Errorf("fallback got kind %q host %q, want gitlab git.example.org", kind, host)
				}
				return "asked"
			}, want: "asked"},
	} {
		t.Run(name, func(t *testing.T) {
			vars := map[string]string{"GH_TOKEN": "gh-secret", "GITLAB_TOKEN": "gl-secret"}
			if tc.env != nil {
				vars = tc.env
			}
			o, got := spyOpener(vars, "")
			o.tokenFallback = tc.fallback
			_, err := o.forRepo(context.Background(), tc.repo)
			if tc.wantErr != "" {
				requireTokenError(t, err, tc.wantErr, got)
				var te *forge.TokenError
				if errors.As(err, &te) && te.Fallback != tc.wantFallback {
					t.Errorf("TokenError.Fallback = %v, want %v", te.Fallback, tc.wantFallback)
				}
				return
			}
			if err != nil {
				t.Fatalf("forRepo = %v", err)
			}
			if len(*got) != 1 || (*got)[0].Token != tc.want {
				t.Errorf("open got %+v, want one Config with token %q", *got, tc.want)
			}
		})
	}
}

// requireTokenError checks that err is a *forge.TokenError with message want, that no token leaks
// into it and that open was never called.
func requireTokenError(t *testing.T, err error, want string, got *[]forge.Config) {
	t.Helper()
	var te *forge.TokenError
	if !errors.As(err, &te) || err.Error() != want {
		t.Fatalf("err = %v, want *forge.TokenError %q", err, want)
	}
	for _, secret := range []string{"gh-secret", "gl-secret", "asked"} {
		if strings.Contains(err.Error(), secret) {
			t.Errorf("err %q contains a token", err)
		}
	}
	if len(*got) != 0 {
		t.Errorf("open called %d times after a token error", len(*got))
	}
}

func TestOpenerSharesLogin(t *testing.T) {
	srv := forgetest.New(t)
	srv.Login = "lh-bot"
	o := newForgeOpener(func(k string) string {
		return map[string]string{"GH_TOKEN": "tok", "OTHER": "tok2"}[k]
	}, srv.URL())
	ctx := context.Background()
	for i, repo := range []repoconfig.Repo{
		{Slug: "o/r", Kind: "github"},
		{Slug: "o/s", Kind: "github"},
		{Slug: "o/t", Kind: "github", TokenEnv: "OTHER"},
	} {
		rf, err := o.forRepo(ctx, repo)
		if err != nil {
			t.Fatalf("forRepo(%s) = %v", repo.Slug, err)
		}
		if who, err := rf.who(); err != nil || who != "lh-bot" {
			t.Fatalf("who(%s) = %q, %v", repo.Slug, who, err)
		}
		if want := []int{1, 1, 2}[i]; srv.Count("/user") != want {
			t.Errorf("after %s: /user requests = %d, want %d (one per token)", repo.Slug, srv.Count("/user"), want)
		}
	}
}

// A login that failed because the ctx of its forRepo call was cancelled is not kept: a later
// forRepo with the same token, on a live ctx, asks GET /user again. The opener is shared across
// the tick and triage calls, so one cancelled call must not fail every later login.
func TestOpenerLoginForgetsCancelledCtx(t *testing.T) {
	srv := forgetest.New(t)
	srv.Login = "lh-bot"
	o := newForgeOpener(func(k string) string { return map[string]string{"GH_TOKEN": "tok"}[k] }, srv.URL())
	repo := repoconfig.Repo{Slug: "o/r", Kind: "github"}

	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	rf, err := o.forRepo(cancelled, repo)
	if err != nil {
		t.Fatalf("forRepo = %v", err)
	}
	if _, err := rf.who(); !errors.Is(err, context.Canceled) {
		t.Fatalf("who on a cancelled ctx = %v, want context.Canceled", err)
	}

	rf, err = o.forRepo(context.Background(), repo)
	if err != nil {
		t.Fatalf("forRepo = %v", err)
	}
	if who, err := rf.who(); err != nil || who != "lh-bot" {
		t.Fatalf("who on a live ctx = %q, %v; want lh-bot", who, err)
	}
	if n := srv.Count("/user"); n != 1 {
		t.Errorf("/user requests = %d, want 1: the cancelled one never reached the server", n)
	}
}

// A login that failed on a live ctx is kept: the tick asks GET /user once per token, also when
// it fails.
func TestOpenerLoginKeepsFailure(t *testing.T) {
	srv := forgetest.New(t)
	srv.Login = ""
	o := newForgeOpener(func(k string) string { return map[string]string{"GH_TOKEN": "tok"}[k] }, srv.URL())
	for _, slug := range []string{"o/r", "o/s"} {
		rf, err := o.forRepo(context.Background(), repoconfig.Repo{Slug: slug, Kind: "github"})
		if err != nil {
			t.Fatalf("forRepo(%s) = %v", slug, err)
		}
		if _, err := rf.who(); err == nil {
			t.Fatalf("who(%s) = nil error, want the empty-login error", slug)
		}
	}
	if n := srv.Count("/user"); n != 1 {
		t.Errorf("/user requests = %d, want 1", n)
	}
}

func TestForgeOpenerPassesCache(t *testing.T) {
	ctx := context.Background()
	gh := repoconfig.Repo{Slug: "o/r"}
	t.Run("with a state dir", func(t *testing.T) {
		o, got := spyOpener(map[string]string{"GH_TOKEN": "t", "XDG_STATE_HOME": t.TempDir()}, "")
		if _, err := o.forRepo(ctx, gh); err != nil {
			t.Fatal(err)
		}
		if (*got)[0].Cache == nil || (*got)[0].CacheLog == nil {
			t.Errorf("github Config Cache/CacheLog = %v/%v, want both set", (*got)[0].Cache, (*got)[0].CacheLog)
		}
	})
	t.Run("without a state dir", func(t *testing.T) {
		o, got := spyOpener(map[string]string{"GH_TOKEN": "t"}, "")
		if _, err := o.forRepo(ctx, gh); err != nil {
			t.Fatal(err)
		}
		if (*got)[0].Cache != nil {
			t.Errorf("Cache = %v, want nil", (*got)[0].Cache)
		}
	})
	t.Run("gitlab gets none", func(t *testing.T) {
		o, got := spyOpener(map[string]string{"GITLAB_TOKEN": "t", "XDG_STATE_HOME": t.TempDir()}, "")
		if _, err := o.forRepo(ctx, repoconfig.Repo{Slug: "g/l", Kind: "gitlab", Host: "gitlab.example"}); err != nil {
			t.Fatal(err)
		}
		if (*got)[0].Cache != nil {
			t.Errorf("gitlab Cache = %v, want nil", (*got)[0].Cache)
		}
	})
}

func TestForgeOpenerOpensCacheLazily(t *testing.T) {
	state := t.TempDir()
	o, _ := spyOpener(map[string]string{"GH_TOKEN": "t", "XDG_STATE_HOME": state}, "")
	list := func() int {
		es, err := os.ReadDir(state)
		if err != nil {
			t.Fatal(err)
		}
		return len(es)
	}
	if n := list(); n != 0 {
		t.Fatalf("newForgeOpener created %d entries under the state dir", n)
	}
	if _, err := o.forRepo(context.Background(), repoconfig.Repo{Slug: "o/r"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(state, "lighthouse", "forge-cache.db")); err != nil {
		t.Errorf("first github forRepo left no cache file: %v", err)
	}
}

// Classification: logic. Fails when forRepo gives the repos one client or one gate, leaves the
// client Timeout on next to the call timeout, or does not cap a repo at 8 calls.
func TestForRepoUsesOwnGatePerRepo(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		o, got := spyOpener(map[string]string{ghTokenVar: "t"}, "")
		var started atomic.Int32
		hang := make(chan struct{})
		o.http = &http.Client{Timeout: time.Hour, Transport: roundTripFunc(func(*http.Request) (*http.Response, error) {
			started.Add(1)
			<-hang
			return &http.Response{StatusCode: 200, Body: http.NoBody}, nil
		})}
		o.gate, o.callTimeout = forge.NewGate(16), time.Minute
		for _, slug := range []string{"o/a", "o/b"} {
			if _, err := o.forRepo(t.Context(), repoconfig.Repo{Slug: slug}); err != nil {
				t.Fatal(err)
			}
		}
		a, b := (*got)[0].HTTP, (*got)[1].HTTP
		if a == b || a.Timeout != 0 {
			t.Fatalf("clients %p and %p, Timeout %v; want two clients without a Timeout", a, b, a.Timeout)
		}
		for range 12 {
			go getAndClose(a)
		}
		synctest.Wait()
		if n := started.Load(); n != 8 {
			t.Errorf("repo a started %d calls, want the cap of 8", n)
		}
		go getAndClose(b)
		synctest.Wait()
		if n := started.Load(); n != 9 {
			t.Errorf("started = %d, want repo b to run beside the capped repo a (9)", n)
		}
		close(hang)
		synctest.Wait()
	})
}

func getAndClose(c *http.Client) {
	if resp, err := c.Get("http://forge.test/x"); err == nil {
		_ = resp.Body.Close()
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const ghTokenVar = "GH_TOKEN"

// Classification: io (forge over HTTP). Fails when the read commands open their forges without
// the gate, so their calls are neither capped nor given readCallTimeout.
func TestReadCommandsCallThroughGate(t *testing.T) {
	fake := overviewFake(t, questionBody)
	env := overviewTestEnv(t, "t")
	served, err := forgeReposFallback(env.HostToml, "o/r", fake.URL, env.Getenv, nil, io.Discard)
	if err != nil || len(served.sources) != 1 {
		t.Fatalf("forgeReposFallback = %+v, %v; want the one repo", served, err)
	}
	if _, err := overview.BuildAll(t.Context(), served.sources); err != nil {
		t.Fatalf("BuildAll: %v", err)
	}
	if n := served.calls("o/r"); n == 0 {
		t.Errorf("gate counted %d calls of o/r, want every call of the read through it", n)
	}
}
