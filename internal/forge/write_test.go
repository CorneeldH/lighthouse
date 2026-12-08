package forge

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

// writeServer answers every request with status and body after checking the wire contract:
// POST, path, JSON body and the fixed headers.
func writeServer(t *testing.T, wantPath, wantBody string, status int, resp string) *GitHub {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost {
			t.Errorf("method = %s, want POST", r.Method)
		}
		if r.URL.Path != wantPath {
			t.Errorf("path = %s, want %s", r.URL.Path, wantPath)
		}
		raw, _ := io.ReadAll(r.Body)
		if strings.TrimSpace(string(raw)) != wantBody {
			t.Errorf("body = %s, want %s", raw, wantBody)
		}
		for k, v := range map[string]string{
			"Content-Type":         "application/json",
			"Authorization":        "Bearer secret-token",
			"Accept":               "application/vnd.github+json",
			"X-GitHub-Api-Version": "2022-11-28",
		} {
			if got := r.Header.Get(k); got != v {
				t.Errorf("header %s = %q, want %q", k, got, v)
			}
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestCreateCommentPosts(t *testing.T) {
	c := writeServer(t, "/repos/o/r/issues/7/comments", `{"body":"🤖 Vraag"}`, 201,
		`{"id":42,"html_url":"u","created_at":"2026-10-31T10:00:00Z","body":"🤖 Vraag","user":{"login":"lh-bot"}}`)
	got, err := c.CreateComment(context.Background(), 7, "🤖 Vraag")
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != 42 || got.Author != "lh-bot" || got.URL != "u" ||
		got.CreatedAt != "2026-10-31T10:00:00Z" || got.Body != "🤖 Vraag" {
		t.Fatalf("got %+v", got)
	}
}

func TestAcknowledge(t *testing.T) {
	const path = "/repos/o/r/issues/comments/42/reactions"
	for _, status := range []int{200, 201} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			c := writeServer(t, path, `{"content":"rocket"}`, status, `{"id":1,"content":"rocket"}`)
			if err := c.Acknowledge(context.Background(), 0, 42); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("forbidden", func(t *testing.T) {
		c := writeServer(t, path, `{"content":"rocket"}`, 403, `{"message":"Resource not accessible"}`)
		err := c.Acknowledge(context.Background(), 0, 42)
		if err == nil {
			t.Fatal("want error")
		}
		for _, want := range []string{"POST", "403", "Resource not accessible"} {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("error %q lacks %q", err, want)
			}
		}
		if strings.Contains(err.Error(), "secret-token") {
			t.Errorf("error leaks token: %q", err)
		}
	})
}

// mergeServer answers a PUT merge request with status, header and resp after checking the wire
// contract: method, path, the squash body and the fixed headers.
func mergeServer(t *testing.T, status int, header map[string]string, resp string) *GitHub {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPut {
			t.Errorf("method = %s, want PUT", r.Method)
		}
		if r.URL.Path != "/repos/o/r/pulls/12/merge" {
			t.Errorf("path = %s, want /repos/o/r/pulls/12/merge", r.URL.Path)
		}
		var got map[string]string
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("body: %v", err)
		}
		if len(got) != 2 || got["sha"] != "abc1234" || got["merge_method"] != "squash" {
			t.Errorf("body = %v, want sha abc1234 and merge_method squash", got)
		}
		for k, v := range map[string]string{
			"Content-Type":         "application/json",
			"Authorization":        "Bearer secret-token",
			"Accept":               "application/vnd.github+json",
			"X-GitHub-Api-Version": "2022-11-28",
		} {
			if got := r.Header.Get(k); got != v {
				t.Errorf("header %s = %q, want %q", k, got, v)
			}
		}
		for k, v := range header {
			w.Header().Set(k, v)
		}
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c
}

func TestMergePR(t *testing.T) {
	const (
		kindNil = iota
		kindRefused
		kindHeadMoved
		kindOther
	)
	tests := []struct {
		name    string
		status  int
		header  map[string]string
		resp    string
		kind    int
		message string
	}{
		{"merged", 200, nil, `{"merged":true,"message":"Pull Request successfully merged"}`, kindNil, ""},
		{"200 not merged", 200, nil, `{"merged":false,"message":"x"}`, kindRefused, "x"},
		{"head changed", 409, nil, `{"message":"Head branch was modified. Review and try the merge again."}`, kindHeadMoved, ""},
		{"base changed", 405, nil, `{"message":"Base branch was modified. Review and try the merge again."}`, kindHeadMoved, ""},
		{"not mergeable", 405, nil, `{"message":"Pull Request is not mergeable"}`, kindRefused, "Pull Request is not mergeable"},
		{"403 no limit", 403, nil, `{"message":"Resource not accessible by personal access token"}`, kindRefused, "Resource not accessible by personal access token"},
		{"403 rate limit header", 403, map[string]string{"x-ratelimit-remaining": "0"}, `{"message":"Forbidden"}`, kindOther, ""},
		{"403 retry-after", 403, map[string]string{"retry-after": "60"}, `{"message":"Forbidden"}`, kindOther, ""},
		{"403 rate limit message", 403, nil, `{"message":"API rate limit exceeded for user"}`, kindOther, ""},
		{"422", 422, nil, `{"message":"Validation failed"}`, kindOther, ""},
		{"500", 500, nil, `{"message":"boom"}`, kindOther, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			c := mergeServer(t, tt.status, tt.header, tt.resp)
			err := c.MergePR(context.Background(), 12, "abc1234")
			var mr *MergeRefused
			switch tt.kind {
			case kindNil:
				if err != nil {
					t.Fatalf("err = %v, want nil", err)
				}
			case kindRefused:
				if !errors.As(err, &mr) || mr.Message != tt.message {
					t.Fatalf("err = %v, want MergeRefused %q", err, tt.message)
				}
			case kindHeadMoved:
				if !errors.Is(err, ErrHeadMoved) {
					t.Fatalf("err = %v, want ErrHeadMoved", err)
				}
			case kindOther:
				if err == nil || errors.As(err, &mr) || errors.Is(err, ErrHeadMoved) {
					t.Fatalf("err = %v, want a plain error", err)
				}
			}
		})
	}
}

// recorder answers by "METHOD path" and logs every request as "METHOD path body".
func recorder(t *testing.T, answers map[string]string) (*GitHub, *[]string) {
	t.Helper()
	var log []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		log = append(log, strings.TrimSpace(r.Method+" "+r.URL.RequestURI()+" "+string(raw)))
		resp, ok := answers[r.Method+" "+r.URL.Path]
		if !ok {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
			w.WriteHeader(404)
			return
		}
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	c := New("o/r", "secret-token")
	c.BaseURL = srv.URL
	return c, &log
}

func TestCreatePRSendsDraftAndReadsResult(t *testing.T) {
	c, log := recorder(t, map[string]string{"POST /repos/o/r/pulls": `{"number":9,"state":"open","draft":true,
		"html_url":"u","head":{"ref":"pins/x","sha":"abc"}}`})
	got, err := c.CreatePR(context.Background(), NewPR{Title: "T", Body: "B", Head: "pins/x", Base: "main", Draft: true})
	if err != nil {
		t.Fatal(err)
	}
	want := `POST /repos/o/r/pulls {"base":"main","body":"B","draft":true,"head":"pins/x","title":"T"}`
	if len(*log) != 1 || (*log)[0] != want {
		t.Errorf("requests = %q, want %q", *log, want)
	}
	if got.Number != 9 || got.State != "OPEN" || !got.Draft || got.HeadRef != "pins/x" || got.HeadSHA != "abc" || got.URL != "u" {
		t.Errorf("got %+v", got)
	}
}

func TestCloseCommentsBeforeClosing(t *testing.T) {
	for _, tt := range []struct {
		name, kind string
		close      func(*GitHub) error
	}{
		{"issue", "issues", func(c *GitHub) error { return c.CloseIssue(context.Background(), 4, "reden") }},
		{"pr", "pulls", func(c *GitHub) error { return c.ClosePR(context.Background(), 4, "reden") }},
	} {
		t.Run(tt.name, func(t *testing.T) {
			c, log := recorder(t, map[string]string{
				"POST /repos/o/r/issues/4/comments":  `{"id":1,"user":{"login":"b"}}`,
				"PATCH /repos/o/r/" + tt.kind + "/4": `{}`,
			})
			if err := tt.close(c); err != nil {
				t.Fatal(err)
			}
			want := []string{`POST /repos/o/r/issues/4/comments {"body":"reden"}`, `PATCH /repos/o/r/` + tt.kind + `/4 {"state":"closed"}`}
			if !slices.Equal(*log, want) {
				t.Errorf("requests = %q, want %q", *log, want)
			}
		})
	}
	t.Run("no comment", func(t *testing.T) {
		c, log := recorder(t, map[string]string{"PATCH /repos/o/r/issues/4": `{}`})
		if err := c.CloseIssue(context.Background(), 4, ""); err != nil {
			t.Fatal(err)
		}
		if len(*log) != 1 {
			t.Errorf("requests = %q, want only the PATCH", *log)
		}
	})
}

func TestUpdateBodyPatches(t *testing.T) {
	c, log := recorder(t, map[string]string{"PATCH /repos/o/r/issues/4": `{}`, "PATCH /repos/o/r/pulls/5": `{}`})
	if err := c.UpdateIssueBody(context.Background(), 4, "i"); err != nil {
		t.Fatal(err)
	}
	if err := c.UpdatePRBody(context.Background(), 5, "p"); err != nil {
		t.Fatal(err)
	}
	want := []string{`PATCH /repos/o/r/issues/4 {"body":"i"}`, `PATCH /repos/o/r/pulls/5 {"body":"p"}`}
	if !slices.Equal(*log, want) {
		t.Errorf("requests = %q, want %q", *log, want)
	}
}

func TestGitHubUpdatePRTitle(t *testing.T) {
	c, log := recorder(t, map[string]string{"PATCH /repos/o/r/pulls/5": `{}`})
	if err := c.UpdatePRTitle(context.Background(), 5, "Nieuwe titel"); err != nil {
		t.Fatal(err)
	}
	want := []string{`PATCH /repos/o/r/pulls/5 {"title":"Nieuwe titel"}`}
	if !slices.Equal(*log, want) {
		t.Errorf("requests = %q, want %q", *log, want)
	}
}

func TestFindByMarkerFiltersAndReadsHead(t *testing.T) {
	c, log := recorder(t, map[string]string{
		"GET /repos/o/r/issues": `[{"number":1,"title":"Issue one","state":"open","body":"x <!-- m -->"},
			{"number":2,"state":"closed","body":"other"},
			{"number":3,"state":"closed","body":null},
			{"number":4,"title":"Pin PR","state":"closed","body":"<!-- m -->","pull_request":{}}]`,
		"GET /repos/o/r/pulls/4": `{"head":{"ref":"pins/y"}}`,
	})
	got, err := c.FindByMarker(context.Background(), "<!-- m -->")
	if err != nil {
		t.Fatal(err)
	}
	want := []Item{{Number: 1, Title: "Issue one", State: "open", Body: "x <!-- m -->"}, {Number: 4, Title: "Pin PR", IsPR: true, State: "closed", Body: "<!-- m -->", HeadRef: "pins/y"}}
	if !slices.Equal(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if (*log)[0] != "GET /repos/o/r/issues?state=all&per_page=100" || len(*log) != 2 {
		t.Errorf("requests = %q; want the state=all list and one pulls read", *log)
	}
	if _, err := c.FindByMarker(context.Background(), ""); err == nil {
		t.Error("an empty marker would match everything; want an error")
	}
}
