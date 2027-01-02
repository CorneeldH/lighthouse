package forge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"testing"
)

type fakeResponse struct {
	status int
	body   string
	link   string
	err    error
}

// fakeTransport answers from a URL map and counts requests. With getOnly it fails the test on any non-GET.
type fakeTransport struct {
	t         *testing.T
	getOnly   bool
	mu        sync.Mutex
	responses map[string]fakeResponse
	requests  []*http.Request
}

func (f *fakeTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.requests = append(f.requests, r)
	if f.getOnly && r.Method != http.MethodGet {
		f.t.Errorf("method %s: forge client must only GET", r.Method)
		return nil, fmt.Errorf("method %s not allowed", r.Method)
	}
	resp, ok := f.responses[r.URL.String()]
	if !ok {
		return nil, fmt.Errorf("unexpected URL %s", r.URL)
	}
	if resp.err != nil {
		return nil, resp.err
	}
	h := http.Header{}
	if resp.link != "" {
		h.Set("Link", resp.link)
	}
	return &http.Response{
		StatusCode: resp.status,
		Header:     h,
		Body:       io.NopCloser(strings.NewReader(resp.body)),
		Request:    r,
	}, nil
}

func newTestClient(t *testing.T, responses map[string]fakeResponse) (*GitHub, *fakeTransport) {
	t.Helper()
	ft := &fakeTransport{t: t, getOnly: true, responses: responses}
	c := New("o/r", "secret-token")
	c.HTTP = &http.Client{Transport: ft}
	return c, ft
}

const (
	issuesURL1   = "https://api.github.com/repos/o/r/issues?state=open&per_page=100"
	issuesURL2   = "https://api.github.com/repos/o/r/issues?state=open&per_page=100&page=2"
	commentsURL1 = "https://api.github.com/repos/o/r/issues/7/comments?per_page=100"
	commentsURL2 = "https://api.github.com/repos/o/r/issues/7/comments?per_page=100&page=2"
)

func nextLink(url string) string { return fmt.Sprintf(`<%s>; rel="next", <%s>; rel="last"`, url, url) }

func issuesJSON(from, count int) string {
	items := make([]string, 0, count)
	for i := from; i < from+count; i++ {
		items = append(items, fmt.Sprintf(`{"number":%d,"title":"t%d","html_url":"https://github.com/o/r/issues/%d","comments":%d}`, i, i, i, i%3))
	}
	return strings.Join(items, ",")
}

func TestOpenIssuesFollowsPages(t *testing.T) {
	page2 := `[` + issuesJSON(101, 1) + `,{"number":999,"title":"pr","html_url":"u","comments":0,"pull_request":{}}]`
	c, ft := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 200, body: `[` + issuesJSON(1, 100) + `]`, link: nextLink(issuesURL2)},
		issuesURL2: {status: 200, body: page2},
	})
	issues, err := c.OpenIssues(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(issues) != 101 {
		t.Fatalf("got %d issues, want 101 (PR excluded)", len(issues))
	}
	for _, i := range issues {
		if i.Number == 999 {
			t.Errorf("pull request %d must not be listed", i.Number)
		}
	}
	last := issues[100]
	if last.Number != 101 || last.Title != "t101" || last.URL != "https://github.com/o/r/issues/101" || last.Comments != 101%3 {
		t.Errorf("last issue mapped wrong: %+v", last)
	}
	if len(ft.requests) != 2 {
		t.Errorf("got %d requests, want 2", len(ft.requests))
	}
}

func commentsJSON(from, count int, lastRockets int) string {
	items := make([]string, 0, count)
	for i := from; i < from+count; i++ {
		rockets := 0
		if i == from+count-1 {
			rockets = lastRockets
		}
		items = append(items, fmt.Sprintf(`{"id":%d,"user":{"login":"u%d"},"body":"b%d","created_at":"2026-01-01T00:00:%02dZ","html_url":"https://github.com/o/r/issues/7#issuecomment-%d","reactions":{"rocket":%d,"+1":5}}`, 1000+i, i, i, i%60, i, rockets))
	}
	return strings.Join(items, ",")
}

func TestCommentsFollowsPages(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		commentsURL1: {status: 200, body: `[` + commentsJSON(0, 100, 0) + `]`, link: nextLink(commentsURL2)},
		commentsURL2: {status: 200, body: `[` + commentsJSON(100, 1, 2) + `]`},
	})
	comments, err := c.Comments(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if len(comments) != 101 {
		t.Fatalf("got %d comments, want 101", len(comments))
	}
	last := comments[100]
	if last.Rockets != 2 {
		t.Errorf("Rockets = %d, want 2", last.Rockets)
	}
	if last.Body != "b100" || last.CreatedAt != "2026-01-01T00:00:40Z" || last.URL != "https://github.com/o/r/issues/7#issuecomment-100" {
		t.Errorf("last comment mapped wrong: %+v", last)
	}
	if comments[0].Rockets != 0 {
		t.Errorf("first Rockets = %d, want 0", comments[0].Rockets)
	}
}

func TestCommentsCarryIDAndAuthor(t *testing.T) {
	body := `[` + commentsJSON(3, 1, 0) + `,{"id":9,"user":null,"body":"gone","created_at":"x","html_url":"y","reactions":{"rocket":0}}]`
	c, _ := newTestClient(t, map[string]fakeResponse{commentsURL1: {status: 200, body: body}})
	comments, err := c.Comments(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	if comments[0].ID != 1003 || comments[0].Author != "u3" {
		t.Errorf("first = id %d author %q, want 1003 and u3", comments[0].ID, comments[0].Author)
	}
	if comments[1].ID != 9 || comments[1].Author != "" {
		t.Errorf("user null = id %d author %q, want 9 and empty", comments[1].ID, comments[1].Author)
	}
}

func TestRequestHeaders(t *testing.T) {
	c, ft := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 200, body: `[]`},
	})
	if _, err := c.OpenIssues(context.Background()); err != nil {
		t.Fatal(err)
	}
	h := ft.requests[0].Header
	want := map[string]string{
		"Authorization":        "Bearer secret-token",
		"Accept":               "application/vnd.github+json",
		"X-GitHub-Api-Version": "2022-11-28",
	}
	for k, v := range want {
		if got := h.Get(k); got != v {
			t.Errorf("header %s = %q, want %q", k, got, v)
		}
	}
}

func TestNewDefaults(t *testing.T) {
	c := New("o/r", "t")
	if c.BaseURL != "https://api.github.com" {
		t.Errorf("BaseURL = %q", c.BaseURL)
	}
	if c.HTTP == nil || c.HTTP.Timeout.Seconds() != 30 {
		t.Errorf("HTTP client = %+v, want timeout 30s", c.HTTP)
	}
}

func TestNotConfigured(t *testing.T) {
	for name, c := range map[string]*GitHub{"no token": New("o/r", ""), "no repo": New("", "t")} {
		t.Run(name, func(t *testing.T) {
			ft := &fakeTransport{t: t}
			c.HTTP = &http.Client{Transport: ft}
			issues, err := c.OpenIssues(context.Background())
			if !errors.Is(err, ErrNotConfigured) || issues != nil {
				t.Errorf("OpenIssues = %v, %v", issues, err)
			}
			comments, err := c.Comments(context.Background(), 1)
			if !errors.Is(err, ErrNotConfigured) || comments != nil {
				t.Errorf("Comments = %v, %v", comments, err)
			}
			if len(ft.requests) != 0 {
				t.Errorf("got %d requests, want 0", len(ft.requests))
			}
		})
	}
}

func TestForgeErrors(t *testing.T) {
	cases := map[string]fakeResponse{
		"500":          {status: 500, body: `{"message":"boom"}`},
		"401":          {status: 401, body: `{"message":"Bad credentials"}`},
		"invalid json": {status: 200, body: `not json`},
		"transport":    {err: errors.New("connection refused")},
	}
	for name, resp := range cases {
		t.Run(name, func(t *testing.T) {
			c, _ := newTestClient(t, map[string]fakeResponse{issuesURL1: resp, commentsURL1: resp})
			issues, err := c.OpenIssues(context.Background())
			if err == nil || issues != nil {
				t.Errorf("OpenIssues = %v, %v; want nil slice and error", issues, err)
			}
			comments, err := c.Comments(context.Background(), 7)
			if err == nil || comments != nil {
				t.Errorf("Comments = %v, %v; want nil slice and error", comments, err)
			}
			if err != nil && strings.Contains(err.Error(), "secret-token") {
				t.Errorf("error leaks the token: %v", err)
			}
		})
	}
}

func TestErrorOnLaterPageDropsPartialList(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 200, body: `[` + issuesJSON(1, 100) + `]`, link: nextLink(issuesURL2)},
		issuesURL2: {status: 502, body: `bad gateway`},
	})
	issues, err := c.OpenIssues(context.Background())
	if err == nil || issues != nil {
		t.Errorf("OpenIssues = %d issues, %v; want nil and error", len(issues), err)
	}
}

func TestReadsOnlyGET(t *testing.T) {
	c, ft := newTestClient(t, map[string]fakeResponse{
		issuesURL1:   {status: 200, body: `[]`},
		commentsURL1: {status: 200, body: `[]`},
	})
	if _, err := c.OpenIssues(context.Background()); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Comments(context.Background(), 7); err != nil {
		t.Fatal(err)
	}
	if len(ft.requests) != 2 {
		t.Fatalf("got %d requests, want 2", len(ft.requests))
	}
	// The fake transport fails the test on any method other than GET.
}

func TestNextPageOnOtherHostIsRefused(t *testing.T) {
	evil := "https://evil.example/repositories/1/issues?page=2"
	methods := map[string]func(c *GitHub) (any, error){
		"OpenIssues": func(c *GitHub) (any, error) { return c.OpenIssues(context.Background()) },
		"Comments":   func(c *GitHub) (any, error) { return c.Comments(context.Background(), 7) },
	}
	for name, call := range methods {
		t.Run(name, func(t *testing.T) {
			c, ft := newTestClient(t, map[string]fakeResponse{
				issuesURL1:   {status: 200, body: `[` + issuesJSON(1, 1) + `]`, link: nextLink(evil)},
				commentsURL1: {status: 200, body: `[]`, link: nextLink(evil)},
			})
			got, err := call(c)
			if err == nil {
				t.Fatal("err = nil, want an error for a next page on another host")
			}
			if s, ok := got.([]Issue); ok && s != nil {
				t.Fatalf("issues = %v, want nil", s)
			}
			for _, r := range ft.requests {
				if r.URL.Host == "evil.example" {
					t.Fatalf("request sent to %s", r.URL)
				}
			}
		})
	}
}

func TestNextPageOnSameHostWithOtherPathIsFollowed(t *testing.T) {
	next := "https://api.github.com/repositories/42/issues?state=open&per_page=100&page=2"
	c, _ := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 200, body: `[` + issuesJSON(1, 1) + `]`, link: nextLink(next)},
		next:       {status: 200, body: `[` + issuesJSON(2, 1) + `]`},
	})
	got, err := c.OpenIssues(context.Background())
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v, %v; want 2 issues", got, err)
	}
}

func TestErrorIncludesGitHubMessage(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 401, body: `{"message":"Bad credentials"}`},
	})
	_, err := c.OpenIssues(context.Background())
	if err == nil || !strings.Contains(err.Error(), "Bad credentials") {
		t.Fatalf("err = %v, want it to contain Bad credentials", err)
	}
	if strings.Contains(err.Error(), "secret-token") {
		t.Fatalf("err leaks the token: %v", err)
	}
}

func TestStatusErrorKeepsMessage(t *testing.T) {
	c, _ := newTestClient(t, map[string]fakeResponse{
		issuesURL1: {status: 404, body: `{"message":"Not Found"}`},
	})
	_, err := c.OpenIssues(context.Background())
	var se *httpStatusError
	if !errors.As(err, &se) {
		t.Fatalf("err = %v, want *httpStatusError", err)
	}
	if se.Code != 404 || se.Message != "Not Found" || se.RateLimited {
		t.Fatalf("got %+v, want 404, Not Found, not rate limited", se)
	}
}

func TestIssueReadsTitleAndURL(t *testing.T) {
	srv, c := boardClient(t)
	srv.Issues = map[int]map[string]any{
		7: {"number": 7, "title": "Een issue", "html_url": "https://github.com/o/r/issues/7", "comments": 3},
	}
	got, err := c.Issue(context.Background(), 7)
	if err != nil {
		t.Fatal(err)
	}
	want := Issue{Number: 7, Title: "Een issue", URL: "https://github.com/o/r/issues/7", Comments: 3}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Issue(7) = %+v, want %+v", got, want)
	}
	if _, err := c.Issue(context.Background(), 8); err == nil {
		t.Error("Issue(8) of a missing issue: err = nil, want the 404")
	}
	if _, err := New("", "t").Issue(context.Background(), 7); !errors.Is(err, ErrNotConfigured) {
		t.Errorf("unconfigured Issue: err = %v, want ErrNotConfigured", err)
	}
}

// seqTransport answers each request with the next response of its list and counts requests.
type seqTransport struct {
	mu       sync.Mutex
	statuses []int
	requests int
}

func (s *seqTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := s.statuses[min(s.requests, len(s.statuses)-1)]
	s.requests++
	body := `[]`
	if status >= 400 {
		body = `{"message":"Server Error"}`
	}
	return &http.Response{StatusCode: status, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
}

func seqClient(statuses ...int) (*GitHub, *seqTransport) {
	st := &seqTransport{statuses: statuses}
	c := New("o/r", "secret-token")
	c.HTTP = &http.Client{Transport: st}
	c.retryWait = func(context.Context) error { return nil }
	return c, st
}

func TestReadRetriesTransient5xxOnce(t *testing.T) {
	for _, code := range []int{502, 503, 504} {
		t.Run(fmt.Sprint(code), func(t *testing.T) {
			c, st := seqClient(code, 200)
			if _, err := c.Comments(context.Background(), 7); err != nil {
				t.Fatalf("Comments after one %d: %v", code, err)
			}
			if st.requests != 2 {
				t.Errorf("requests = %d, want 2", st.requests)
			}
		})
	}
}

func TestReadGivesUpAfterOneRetry(t *testing.T) {
	c, st := seqClient(502, 502, 200)
	_, err := c.Comments(context.Background(), 7)
	if err == nil || !IsTransient(err) {
		t.Fatalf("err = %v, want a transient error", err)
	}
	if st.requests != 2 {
		t.Errorf("requests = %d, want 2 (one retry only)", st.requests)
	}
}

func TestReadDoesNotRetryOtherErrors(t *testing.T) {
	for _, code := range []int{500, 401, 404} {
		c, st := seqClient(code, 200)
		_, err := c.Comments(context.Background(), 7)
		if err == nil || IsTransient(err) {
			t.Errorf("%d: err = %v, want a non-transient error", code, err)
		}
		if st.requests != 1 {
			t.Errorf("%d: requests = %d, want 1", code, st.requests)
		}
	}
}

func TestWriteIsNotRetried(t *testing.T) {
	c, st := seqClient(502, 200)
	if _, err := c.do(context.Background(), http.MethodPost, c.BaseURL+"/x", map[string]any{"a": 1}, nil); err == nil {
		t.Fatal("POST after 502: want the error")
	}
	if st.requests != 1 {
		t.Errorf("requests = %d, want 1: a write is never retried", st.requests)
	}
}

// Classification: behaviour. Fails if IsGone misses a wrapped 404 or 410, or calls another status,
// a plain error or nil gone: a caller would then drop an issue it could not read.
func TestIsGone(t *testing.T) {
	for _, code := range []int{404, 410} {
		if !IsGone(fmt.Errorf("wrap: %w", &httpStatusError{Code: code})) {
			t.Errorf("a wrapped %d is gone", code)
		}
	}
	for _, err := range []error{nil, errors.New("boom"), &httpStatusError{Code: 500}, &httpStatusError{Code: 403}} {
		if IsGone(err) {
			t.Errorf("%v is not gone", err)
		}
	}
}

func TestIsTransient(t *testing.T) {
	if IsTransient(errors.New("boom")) || IsTransient(nil) {
		t.Error("a plain error or nil is not transient")
	}
	if !IsTransient(fmt.Errorf("wrap: %w", &httpStatusError{Code: 504})) {
		t.Error("a wrapped 504 is transient")
	}
	if IsTransient(&httpStatusError{Code: 500}) {
		t.Error("500 is not transient")
	}
}
