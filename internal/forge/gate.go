package forge

import (
	"context"
	"io"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// Gate caps the calls in flight: per repo and, over all repos, a shared number. A call takes a
// plek of its repo first and then a shared one, so a repo that hangs holds at most its own cap
// and leaves the shared plekken to the others.
type Gate struct {
	shared chan struct{}
	mu     sync.Mutex // guards repos
	repos  map[string]*repoGate
}

type repoGate struct {
	slots chan struct{}
	calls atomic.Int64
}

// NewGate is a Gate that lets shared calls through at once, over all repos.
func NewGate(shared int) *Gate {
	return &Gate{shared: make(chan struct{}, shared), repos: map[string]*repoGate{}}
}

// repo is the gate of repo, made with perRepo plekken on the first use.
func (g *Gate) repo(repo string, perRepo int) *repoGate {
	g.mu.Lock()
	defer g.mu.Unlock()
	r, ok := g.repos[repo]
	if !ok {
		r = &repoGate{slots: make(chan struct{}, perRepo)}
		g.repos[repo] = r
	}
	return r
}

// Calls is the number of calls of repo that got their plekken since the gate was made.
func (g *Gate) Calls(repo string) int64 {
	g.mu.Lock()
	r := g.repos[repo]
	g.mu.Unlock()
	if r == nil {
		return 0
	}
	return r.calls.Load()
}

// Transport wraps next: every call of repo waits for a plek of the repo (perRepo of them) and a
// shared one. Only then callTimeout starts, over the call and the read of its body; waiting does
// not count. The plekken come free when the body is closed or a read fails. A callTimeout of 0
// is no timeout. Waiting follows the context of the request.
func (g *Gate) Transport(next http.RoundTripper, repo string, perRepo int, callTimeout time.Duration) http.RoundTripper {
	if next == nil {
		next = http.DefaultTransport
	}
	return &gateTransport{next: next, gate: g, repo: g.repo(repo, perRepo), timeout: callTimeout}
}

type gateTransport struct {
	next    http.RoundTripper
	gate    *Gate
	repo    *repoGate
	timeout time.Duration
}

func (t *gateTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if err := t.acquire(req.Context()); err != nil {
		return nil, err
	}
	t.repo.calls.Add(1)
	ctx, cancel := req.Context(), context.CancelFunc(func() {})
	if t.timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, t.timeout)
	}
	done := func() { cancel(); t.release() }
	resp, err := t.next.RoundTrip(req.WithContext(ctx))
	if err != nil {
		done()
		return nil, err
	}
	resp.Body = &gateBody{ReadCloser: resp.Body, done: sync.OnceFunc(done)}
	return resp, nil
}

// acquire takes a plek of the repo and then a shared one, or gives up when ctx is done.
func (t *gateTransport) acquire(ctx context.Context) error {
	select {
	case t.repo.slots <- struct{}{}:
	case <-ctx.Done():
		return context.Cause(ctx)
	}
	select {
	case t.gate.shared <- struct{}{}:
		return nil
	case <-ctx.Done():
		<-t.repo.slots
		return context.Cause(ctx)
	}
}

func (t *gateTransport) release() {
	<-t.gate.shared
	<-t.repo.slots
}

// gateBody gives the plekken and the timeout back at Close or at the first failed read.
type gateBody struct {
	io.ReadCloser
	done func()
}

func (b *gateBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if err != nil {
		b.done()
	}
	return n, err
}

func (b *gateBody) Close() error {
	err := b.ReadCloser.Close()
	b.done()
	return err
}
