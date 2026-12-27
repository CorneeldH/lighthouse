package cli

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"os"
	"sync"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forgecache"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// perRepoCalls is how many calls of one repo may be in flight at once through the gate.
const perRepoCalls = 8

// forgeOpener opens the forge of each repo with that repo's token, and shares the http client
// and the token login of forges with the same kind, host, base URL and token.
type forgeOpener struct {
	getenv    func(string) string
	githubURL string // override for GitHub repos only; "" is the default
	gitlabURL string // API base URL for GitLab repos; only tests set it, "" is host or gitlab.com
	// tokenFallback is the last resort for a token the environment does not hold: for GitHub
	// `gh auth token`, for GitLab glab or a git credential helper. Only interactive commands set
	// it; nil is none, so a tick, serve or the pusher never run a helper.
	tokenFallback func(ctx context.Context, kind, host string) string
	open          func(forge.Config) (forge.Forge, error) // forge.Open; tests replace it
	http          *http.Client
	cache         *forgecache.Lazy // the GitHub ETag cache, opened on the first GitHub forRepo
	// gate caps the calls in flight per repo and over all repos, and gives each call callTimeout
	// (waiting for a slot does not count). nil leaves o.http as the client: a tick and
	// `lighthouse forge` keep their 30 s.
	gate        *forge.Gate
	callTimeout time.Duration
	// enrichMemo sets forge.GitHub.EnrichMemo on each GitHub client it opens. Only openForges
	// sets it: its clients live one tick; serve, the pusher and postartefact read fresh.
	enrichMemo bool
	// retryLogin keeps only a token login that succeeded, so a failed GET /user is asked again on
	// the next who. Only serve sets it: it lives for days and checks the role at every write; a
	// tick asks GET /user once per token, also when it fails.
	retryLogin bool
	mu         sync.Mutex // guards logins
	logins     map[loginKey]*tokenLoginOnce
}

// loginKey is what the token login of a forge depends on.
type loginKey struct{ kind, host, baseURL, token string }

// repoForge is the forge of one repo with the login of its token.
type repoForge struct {
	forge.Forge
	who func() (string, error) // tokenLogin, once per loginKey
}

// newForgeOpener returns an opener that reads tokens through getenv and sends GitHub requests
// to githubURL ("" is the default API root).
func newForgeOpener(getenv func(string) string, githubURL string) *forgeOpener {
	return &forgeOpener{
		getenv:    getenv,
		githubURL: githubURL,
		open:      forge.Open,
		http:      &http.Client{Timeout: 30 * time.Second},
		cache:     forgecache.NewLazy(getenv, os.Stderr),
		logins:    map[loginKey]*tokenLoginOnce{},
	}
}

// forRepo opens the forge of repo. A token that is not set is a *forge.TokenError, also after
// tokenFallback gave nothing. The login of the forge is asked once per loginKey,
// on the first call of who, with ctx; see tokenLoginOnce for a cancelled ctx.
func (o *forgeOpener) forRepo(ctx context.Context, repo repoconfig.Repo) (repoForge, error) {
	token, err := o.resolveToken(ctx, repo)
	if err != nil {
		return repoForge{}, err
	}
	cfg := forgeConfig(repo, token, o.clientFor(repo.Slug), o.getenv)
	switch cfg.Kind {
	case "", "github":
		cfg.BaseURL = o.githubURL
		cfg.Cache, cfg.CacheLog = o.cache.Store(), os.Stderr
	case "gitlab":
		cfg.BaseURL = o.gitlabURL
	}
	// The guard goes on after the EnrichMemo assert, which needs the bare client.
	guard := cfg.Guard
	cfg.Guard = nil
	f, err := o.open(cfg)
	if err != nil {
		return repoForge{}, err
	}
	if gh, ok := f.(*forge.GitHub); ok && o.enrichMemo {
		gh.EnrichMemo = true
	}
	f = forge.Guarded(f, guard)
	key := loginKey{kind: f.Kind(), host: cfg.Host, baseURL: cfg.BaseURL, token: token}
	o.mu.Lock()
	l, ok := o.logins[key]
	if !ok {
		l = &tokenLoginOnce{retry: o.retryLogin}
		o.logins[key] = l
	}
	o.mu.Unlock()
	return repoForge{Forge: f, who: func() (string, error) { return l.get(ctx, f) }}, nil
}

// clientFor is the http client of the repo with slug: o.http, or with a gate its own client whose
// transport takes per-repo and shared slots and carries the call timeout instead of a client Timeout.
func (o *forgeOpener) clientFor(slug string) *http.Client {
	if o.gate == nil {
		return o.http
	}
	return &http.Client{Transport: o.gate.Transport(o.http.Transport, slug, perRepoCalls, o.callTimeout)}
}

// resolveToken is the token of repo from the environment, else from tokenFallback. A token that
// is not set is a *forge.TokenError that records the fallback that was tried.
func (o *forgeOpener) resolveToken(ctx context.Context, repo repoconfig.Repo) (string, error) {
	token, err := forge.Token(repo.Kind, repo.TokenEnv, o.getenv)
	var te *forge.TokenError
	if !errors.As(err, &te) {
		return token, err
	}
	if o.tokenFallback != nil {
		if t := o.tokenFallback(ctx, te.Kind, repo.Host); t != "" {
			return t, nil
		}
	}
	o.markFallbackTried(te, repo.Host)
	return "", err
}

// markFallbackTried records on te that tokenFallback was tried and gave nothing, and for GitLab
// the host whose logins would have worked. Without tokenFallback it changes nothing.
func (o *forgeOpener) markFallbackTried(te *forge.TokenError, host string) {
	if o.tokenFallback == nil {
		return
	}
	te.Fallback = true
	if te.Kind == "gitlab" {
		te.Host = cmp.Or(host, forge.DefaultGitLabHost)
	}
}

// tokenLoginOnce is the token login of one loginKey, asked once and then kept, a failure too.
// Only a failure while the ctx of the asker is done is not kept: it says nothing of the token,
// and an opener that outlives one request (serve) must not keep it for the next. With retry no
// failure is kept (forgeOpener.retryLogin).
type tokenLoginOnce struct {
	mu    sync.Mutex
	retry bool
	done  bool
	login string
	err   error
}

func (l *tokenLoginOnce) get(ctx context.Context, f forge.Forge) (string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.done {
		return l.login, l.err
	}
	login, err := tokenLogin(ctx, f)
	if err != nil && (l.retry || ctx.Err() != nil) {
		return "", err
	}
	l.done, l.login, l.err = true, login, err
	return login, err
}

// tokenLogin returns the login of the token. A 🚀 counts only from this login, so an empty
// login is an error rather than a gather in which no 🚀 counts.
func tokenLogin(ctx context.Context, f forge.Forge) (string, error) {
	login, err := f.Login(ctx)
	if err != nil {
		return "", err
	}
	if login == "" {
		return "", errors.New("GET /user: token has no login")
	}
	return login, nil
}

// openTally counts what a command opened, to decide whether it can go on: when no repo got a
// forge it fails on the first token error, and when no repo needed a forge, a GitHub token
// must still be set, as before forges were per repo.
type openTally struct {
	tried, opened bool
	tokenErr      *forge.TokenError
}

// add counts one forRepo outcome.
func (t *openTally) add(err error) {
	t.tried = true
	var te *forge.TokenError
	switch {
	case err == nil:
		t.opened = true
	case t.tokenErr == nil && errors.As(err, &te):
		t.tokenErr = te
	}
}

// err is why the command cannot go on, or nil.
func (t openTally) err(getenv func(string) string) error {
	switch {
	case t.opened:
	case t.tokenErr != nil:
		return t.tokenErr
	case !t.tried:
		if _, err := forge.Token("github", "", getenv); err != nil {
			return err
		}
	}
	return nil
}

// forgeConfig is the forge.Config of repo: the board, or in label mode (forge.status = "labels")
// the labels of its status, and the sensitive-refs guard when that component is on, which reads its
// environment through getenv (the opener's).
func forgeConfig(repo repoconfig.Repo, token string, client *http.Client, getenv func(string) string) forge.Config {
	cfg := forge.Config{Kind: repo.Kind, Repo: repo.Slug, Host: repo.Host, Token: token, Board: repo.Board, HTTP: client,
		Guard: sensitiveRefsGuard(repo.Dir, repo.Slug, getenv)}
	if repo.LabelStatus() {
		cfg.LabelStatus = &repo.Labels
	}
	return cfg
}
