package forge

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"
)

const (
	gateURL      = "http://forge.test/x"
	gateRepoA    = "o/a"
	gateRepoB    = "o/b"
	gateRepoC    = "o/c"
	gateCallTime = 10 * time.Second
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func gateResp(body io.ReadCloser) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: body}
}

// ctxBody is a body whose Read blocks until the request context is done.
type ctxBody struct{ ctx context.Context }

func (b ctxBody) Read([]byte) (int, error) { <-b.ctx.Done(); return 0, b.ctx.Err() }
func (b ctxBody) Close() error             { return nil }

// gateGet does one GET through rt and returns the response and the error of the call itself.
func gateGet(ctx context.Context, rt http.RoundTripper) (*http.Response, error) {
	req, _ := http.NewRequestWithContext(ctx, http.MethodGet, gateURL, nil)
	return rt.RoundTrip(req)
}

func closeBody(resp *http.Response) {
	if resp != nil {
		_ = resp.Body.Close()
	}
}

// peak tracks how many calls are in flight now, per key and in total, and the highest of both.
type peak struct {
	mu       sync.Mutex
	cur      map[string]int
	max      map[string]int
	total    int
	maxTotal int
}

func newPeak() *peak { return &peak{cur: map[string]int{}, max: map[string]int{}} }

func (p *peak) enter(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cur[key]++
	p.total++
	p.max[key] = max(p.max[key], p.cur[key])
	p.maxTotal = max(p.maxTotal, p.total)
}

func (p *peak) leave(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.cur[key]--
	p.total--
}

// Classification: logic. Fails when the gate lets more than the per-repo cap, or more than the
// shared cap, through at once.
func TestGateCapsPerRepoAndShared(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGate(16)
		p := newPeak()
		var wg sync.WaitGroup
		for _, repo := range []string{gateRepoA, gateRepoB, gateRepoC} {
			next := rtFunc(func(r *http.Request) (*http.Response, error) {
				p.enter(repo)
				time.Sleep(time.Second)
				p.leave(repo)
				return gateResp(io.NopCloser(strings.NewReader("ok"))), nil
			})
			rt := g.Transport(next, repo, 8, gateCallTime)
			for range 10 {
				wg.Go(func() {
					resp, err := gateGet(t.Context(), rt)
					if err != nil {
						t.Error(err)
						return
					}
					_, _ = io.ReadAll(resp.Body)
					_ = resp.Body.Close()
				})
			}
		}
		wg.Wait()
		for repo, m := range p.max {
			if m > 8 {
				t.Errorf("repo %s ran %d calls at once, want at most 8", repo, m)
			}
		}
		if p.maxTotal != 16 {
			t.Errorf("peak of all repos = %d, want 16 (the shared cap, reached and never passed)", p.maxTotal)
		}
	})
}

// Classification: logic. Fails when one repo can take the plekken of the others, that is when
// the per-repo cap is not checked before the shared one.
func TestGateHangingRepoDoesNotBlockOther(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGate(16)
		hang := make(chan struct{})
		a := g.Transport(rtFunc(func(r *http.Request) (*http.Response, error) {
			<-hang
			return gateResp(io.NopCloser(strings.NewReader(""))), nil
		}), gateRepoA, 8, gateCallTime*100)
		var started atomic.Int32
		b := g.Transport(rtFunc(func(r *http.Request) (*http.Response, error) {
			started.Add(1)
			<-hang
			return gateResp(io.NopCloser(strings.NewReader(""))), nil
		}), gateRepoB, 8, gateCallTime*100)
		for range 20 { // repo A queues far more than it may run
			go func() { _, _ = gateGet(t.Context(), a) }()
		}
		for range 20 {
			go func() { _, _ = gateGet(t.Context(), b) }()
		}
		synctest.Wait()
		if got := started.Load(); got != 8 {
			t.Errorf("repo B started %d calls beside a hanging repo A, want 8", got)
		}
		close(hang)
		synctest.Wait()
	})
}

// Classification: logic. Fails when the call timeout starts before the call has its plek.
func TestGateWaitDoesNotCountForCallTimeout(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGate(16)
		var work atomic.Int64 // how long the next call takes inside next
		next := rtFunc(func(r *http.Request) (*http.Response, error) {
			select {
			case <-time.After(time.Duration(work.Load())):
				return gateResp(io.NopCloser(strings.NewReader(""))), nil
			case <-r.Context().Done():
				return nil, r.Context().Err()
			}
		})
		rt := g.Transport(next, gateRepoA, 1, gateCallTime)
		held, err := gateGet(t.Context(), rt) // takes the only plek of the repo
		if err != nil {
			t.Fatal(err)
		}
		work.Store(int64(9 * time.Second))
		errs := make(chan error, 1)
		go func() { resp, err := gateGet(t.Context(), rt); closeBody(resp); errs <- err }()
		time.Sleep(25 * time.Second) // the call waits 25 s for the plek
		_ = held.Body.Close()
		synctest.Wait()
		if err := <-errs; err != nil {
			t.Errorf("call that waited 25 s and then took 9 s: %v, want success", err)
		}
		work.Store(int64(11 * time.Second))
		go func() { resp, err := gateGet(t.Context(), rt); closeBody(resp); errs <- err }()
		synctest.Wait()
		if err := <-errs; !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("call that took 11 s: %v, want context.DeadlineExceeded", err)
		}
	})
}

// Classification: logic. Fails when the timeout stops at the headers, or the plek stays taken
// after a failed body read.
func TestGateBodyReadIsCovered(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGate(16)
		next := rtFunc(func(r *http.Request) (*http.Response, error) {
			return gateResp(ctxBody{r.Context()}), nil
		})
		rt := g.Transport(next, gateRepoA, 1, gateCallTime)
		start := time.Now()
		resp, err := gateGet(t.Context(), rt)
		if err != nil {
			t.Fatal(err)
		}
		_, err = io.ReadAll(resp.Body)
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != gateCallTime {
			t.Fatalf("read = %v after %v, want DeadlineExceeded after 10 s", err, time.Since(start))
		}
		second, err := gateGet(t.Context(), rt) // the only plek of the repo is free again
		if err != nil {
			t.Fatalf("second call: %v, want the plek released after the read error", err)
		}
		_ = second.Body.Close()
	})
}

// Classification: logic. Fails when waiting for a plek ignores the context of the request.
func TestGateWaitingCallFollowsRequestContext(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		g := NewGate(16)
		next := rtFunc(func(r *http.Request) (*http.Response, error) {
			return gateResp(io.NopCloser(strings.NewReader(""))), nil
		})
		rt := g.Transport(next, gateRepoA, 1, gateCallTime)
		held, err := gateGet(t.Context(), rt) // body not closed: the plek stays taken
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = held.Body.Close() }()
		ctx, cancel := context.WithTimeout(t.Context(), 3*time.Second)
		defer cancel()
		_, err = gateGet(ctx, rt)
		if !errors.Is(err, context.DeadlineExceeded) {
			t.Errorf("waiting call = %v, want the DeadlineExceeded of its own context", err)
		}
	})
}

// Classification: logic. Fails when Calls counts the wrong repo or leaves a started call out.
func TestGateCallsCountsPerRepo(t *testing.T) {
	g := NewGate(16)
	next := rtFunc(func(r *http.Request) (*http.Response, error) {
		return gateResp(io.NopCloser(strings.NewReader(""))), nil
	})
	for repo, n := range map[string]int{gateRepoA: 3, gateRepoB: 5} {
		rt := g.Transport(next, repo, 8, gateCallTime)
		for range n {
			resp, err := gateGet(t.Context(), rt)
			if err != nil {
				t.Fatal(err)
			}
			_ = resp.Body.Close()
		}
	}
	if a, b := g.Calls(gateRepoA), g.Calls(gateRepoB); a != 3 || b != 5 {
		t.Errorf("Calls = %d and %d, want 3 and 5", a, b)
	}
	if c := g.Calls(gateRepoC); c != 0 {
		t.Errorf("Calls of an unknown repo = %d, want 0", c)
	}
}
