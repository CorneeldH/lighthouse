// Package forgetest is a fake GitHub for tests of forge and its callers. It answers the REST
// routes and GraphQL operations the forge client uses, from plain fields, and counts requests.
// It does not import forge: the shapes it serves are GitHub's, not the client's.
package forgetest

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// Server is a fake GitHub API. Set its fields before the first request; read Posts and Count
// after the requests returned. A POSTed comment or 🚀 lands in Comments or Rockets, so the
// next GET returns it; read those through IssueComments while requests may still run.
type Server struct {
	// Login is the login GET /user answers for the token, and the author of what is POSTed.
	Login string
	// Now stamps the created_at of a POSTed comment; nil is time.Now.
	Now func() time.Time
	// Comments are the comments per issue number, in GitHub's REST shape (id, body, created_at,
	// html_url, user, reactions). A comment without a reactions key gets reactions.rocket from
	// the length of Rockets[id].
	Comments map[int][]map[string]any
	// BeforeComments, when set, runs before a GET of the comments of an issue is served, with
	// its number: a test can change the forge or the database between two requests.
	BeforeComments func(number int)
	// Issues are the issues per number in GitHub's REST shape, served by GET
	// /repos/{owner}/{name}/issues/{number}; a missing number answers 404. A POSTed issue or
	// pull request lands here with the next free number, shared with Pulls.
	Issues map[int]map[string]any
	// Pulls are the pull requests in REST shape (number, title, body, head.ref, optional state,
	// draft), served by GET /repos/{owner}/{name}/pulls in the order given, filtered on state
	// (default open; an item without state is open), and one by GET .../pulls/{number}. A
	// POSTed pull request lands here and, with a "pull_request" key, in Issues.
	Pulls []map[string]any
	// MergedPRs are the merged pull requests per number in search-result shape (number, title,
	// html_url, draft, state, closed_at, pull_request.merged_at), served only by GET /search/issues.
	MergedPRs map[int]map[string]any
	// Events are the issue events per issue number in REST shape (event, created_at, milestone
	// with its title), served by GET .../issues/{number}/events in the order given.
	Events map[int][]map[string]any
	// BlockedBy are the blockers per issue number in REST issue shape (number, state,
	// repository_url), served by GET .../issues/{number}/dependencies/blocked_by. A number
	// without an entry is served the blockedBy nodes of its BoardNodes item in that repo.
	BlockedBy map[int][]map[string]any
	// Releases are the releases per repo ("owner/name") in REST shape (tag_name, name, body,
	// html_url, draft, prerelease), served by GET /repos/{owner}/{name}/releases in the order
	// given, in pages.
	Releases map[string][]map[string]any
	// FailFirst maps "METHOD path" to the status only the first such request answers; the next
	// ones are served as usual. Fail wins over FailFirst.
	FailFirst map[string]int
	// Fail maps "METHOD path", such as "POST /repos/o/r/issues/7/comments", to the status that
	// request answers instead. A failed write is still in Posts, but changes nothing.
	Fail map[string]int
	// FailMessage maps the same key to the "message" of that failure; the default is the
	// status text.
	FailMessage map[string]string
	// OnWrite, when set, runs with "METHOD path" before every write is served, under the lock:
	// a test changes the stored state there, as someone else would between two requests.
	OnWrite func(key string)
	// FailPage maps "METHOD path?page=<p>", such as "GET /users/o/projectsV2/1/items?page=2",
	// to the status that page answers instead; a request without page is page 1. Fail and
	// FailFirst key on the path alone, so they cannot fail one later page.
	FailPage map[string]int
	// Milestones are the milestones in REST shape (number, title, state, description), served by
	// GET .../milestones and changed by POST and PATCH; an issue's milestone is looked up here.
	Milestones []map[string]any
	// Labels are the label names of the repo, served by GET .../labels.
	Labels []string
	// Visibility is the "visibility" GET /repos/{owner}/{name} answers; "" leaves the key out.
	Visibility string
	// ClosingPRs and RefPRs are the PR nodes (number, headRefName, merged, isCrossRepository, body,
	// repository.nameWithOwner) per issue number that the IssueClosingHeads query serves as
	// closedByPullRequestsReferences and as the sources of the cross-referenced events.
	ClosingPRs, RefPRs map[int][]map[string]any
	// LabelColors are the colours the server stored per label name, as POSTed (six hex digits).
	LabelColors map[string]string
	// Commits are the shas GET /repos/{owner}/{name}/commits/{sha} knows; any other answers 404.
	Commits []string
	// PullFiles are the file paths of the diff per pull request number, served by
	// GET .../pulls/{number}/files in pages, as {"filename": path}.
	PullFiles map[int][]string
	// RefCommits are the shas per ref, newest first, served by GET .../commits?sha=<ref> in
	// pages; a ref that is missing answers 404.
	RefCommits map[string][]string
	// Compares maps "<sha>...<branch>" to the status GET .../compare/{sha}...{branch} answers
	// ("identical", "ahead", "behind", "diverged"); a pair that is missing answers 404.
	Compares map[string]string
	// Roles maps a login to its role_name on the repo; a login that is missing answers 404.
	Roles map[string]string
	// RoleStatus, when not 0, is the status every permission request answers.
	RoleStatus int
	// Rockets are the logins with a 🚀 per comment ID.
	Rockets map[int64][]string
	// Branches are the pull request nodes per head branch, in GraphQL shape (number, state,
	// isDraft, mergeable, headRefOid, headRefName, baseRefName, isCrossRepository, url,
	// mergedAt, closedAt, statusCheckRollup). GET .../pulls?head=<owner>:<branch> serves them
	// translated to REST, in pages; GET .../pulls/{number} serves one with mergeable, when Pulls
	// has no such number. The statusCheckRollup.state of a node (and of a closing PR in
	// BoardNodes) becomes the check runs, statuses and suites of its headRefOid.
	Branches map[string][]map[string]any
	// OpenPullNodes are more pull request nodes in the shape of Branches, with "author" as the
	// login that opened them: GET .../pulls without head serves them translated to REST after
	// Pulls, filtered on state, and they count as PR nodes for GET .../pulls/{number} and the
	// checks of their headRefOid.
	OpenPullNodes []map[string]any
	// OpenPRNodes are the open pull requests in GraphQL shape (number, title, url, isDraft,
	// mergeable, statusCheckRollup), served by OpenPRsWithStatus in pages of 100 in the order
	// given, after the cursor "cursor-<offset>".
	OpenPRNodes []map[string]any
	// BoardNodes are the project items in GraphQL shape, as input only: the fake serves them as
	// REST by GET .../projectsV2/{number}/items and .../items/{id} (the id of node i is
	// 5000+i). A nested connection carries its own pageInfo when a test sets one. A node with
	// "isArchived": true is left out of the items list and served by .../items/{id} with
	// archived_at set, as GitHub does.
	BoardNodes []map[string]any
	// ProjectID is the node ID of the project of BoardNodes.
	ProjectID string
	// NoDependencySummary leaves issue_dependencies_summary out of the issue list; by default
	// every listed issue carries it, with total_blocked_by from BlockedBy.
	NoDependencySummary bool
	// ListArchived makes the items list serve archived BoardNodes too, with archived_at set,
	// which GitHub never does: a test that the client still skips them sets it.
	ListArchived bool
	// BlockingPage2Fails, per issue number, makes the second page of the blocking list of that
	// issue answer a 500.
	BlockingPage2Fails map[int]bool
	// PullsPage2Fails makes the second page of the pull request list answer a 500.
	PullsPage2Fails bool
	// BlockingExtra are blocked issues per issue number in REST shape (number, state,
	// repository_url), served by the blocking list after the ones derived from BlockedBy: an
	// issue in another repository, or this one under another spelling.
	BlockingExtra map[int][]map[string]any
	// ChangeClosingPRs are the pull requests that close an issue, per issue number, in GraphQL shape
	// (number, state, headRefName, isCrossRepository, body, repository.nameWithOwner), served
	// by IssueChanges as closedByPullRequestsReferences in pages of 100.
	ChangeClosingPRs map[int][]map[string]any
	// ChangeRefPRs are the pull requests whose cross-reference events an issue's timeline shows,
	// per issue number, in the same shape, served by IssueChanges as the source of each
	// CROSS_REFERENCED_EVENT in pages of 100.
	ChangeRefPRs map[int][]map[string]any
	// IssueChangesPage2Fails, per issue number, makes every IssueChanges page after a cursor
	// answer a GraphQL error.
	IssueChangesPage2Fails map[int]bool
	// Closers are the closes of an issue in order, per issue number: the pull request that
	// closed it, Number 0 by hand. IssueCloser serves the last as the closer of the last
	// ClosedEvent.
	Closers map[int][]Closer
	// StateEvents are the closes and reopenings of an issue in order, per issue number;
	// IssueReopens serves them as CLOSED_EVENT and REOPENED_EVENT timeline items in pages of 100.
	StateEvents map[int][]StateEvent
	// IssueReopensPage2Fails, per issue number, makes every IssueReopens page after a cursor
	// answer a GraphQL error.
	IssueReopensPage2Fails map[int]bool
	// LabelEvents are the labelings and unlabelings of an issue, per issue number; IssueLabelEvents
	// serves them as LABELED_EVENT and UNLABELED_EVENT timeline items in pages of 100.
	LabelEvents map[int][]LabelEvent
	// LabelEventsPage2Fails, per issue number, makes every IssueLabelEvents page after a cursor
	// answer a GraphQL error.
	LabelEventsPage2Fails map[int]bool
	// GraphQLErrors, when set, makes every GraphQL operation answer 200 with these errors and
	// null data.
	GraphQLErrors []string
	// FailOps maps a GraphQL operation name, such as "IssueCloser", to an error message: only
	// that operation answers 200 with that error and null data; the others work as usual.
	FailOps map[string]string

	// ProjectAtOrg puts the project under /orgs/{owner}/projectsV2/{number}; /users/{owner}/…
	// then answers 404. By default it is under /users/.
	ProjectAtOrg bool
	// FieldIDs are the node IDs of the single-select fields of the project; nil is every
	// field.id in BoardNodes plus DefaultFieldIDs. Their REST IDs are 100 plus the index in the
	// sorted list; the field "Linked pull requests" is always 99.
	FieldIDs []string

	// StatusSets are the item PATCHes of the project, in order, as {"project": ProjectID, "item":
	// node ID, "field": field node ID, "option": option ID}; a failed one (Fail) is in it too, but
	// changes nothing. Read it after the requests returned.
	StatusSets []map[string]any

	// Posts are the JSON bodies of all POST requests, in order.
	Posts []Post

	t      *testing.T
	srv    *httptest.Server
	mu     sync.Mutex
	counts map[string]int
	total  int
	notMod map[string]int
	gql    int
}

// Post is one write request (POST, PATCH, PUT or DELETE) as the server received it. Body is nil
// for a DELETE.
type Post struct {
	Method string
	Path   string
	Body   map[string]any
}

// New starts a server that closes when the test ends.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{t: t, counts: map[string]int{}, notMod: map[string]int{}}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /user", s.user)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues", s.listIssues)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/{number}", s.issue)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/{number}/dependencies/blocked_by", s.blockedBy)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/{number}/dependencies/blocking", s.blocking)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/{number}/events", s.events)
	mux.HandleFunc("GET /repos/{owner}/{name}", s.repo)
	mux.HandleFunc("GET /repos/{owner}/{name}/pulls", s.pulls)
	mux.HandleFunc("GET /repos/{owner}/{name}/pulls/{number}", s.pull)
	mux.HandleFunc("POST /repos/{owner}/{name}/pulls", s.createPull)
	mux.HandleFunc("POST /repos/{owner}/{name}/issues", s.createIssue)
	mux.HandleFunc("POST /repos/{owner}/{name}/security-advisories", s.createAdvisory)
	mux.HandleFunc("PATCH /repos/{owner}/{name}/issues/{number}", s.patchIssue)
	mux.HandleFunc("POST /repos/{owner}/{name}/issues/{number}/labels", s.addLabels)
	mux.HandleFunc("PUT /repos/{owner}/{name}/issues/{number}/labels", s.setLabels)
	mux.HandleFunc("DELETE /repos/{owner}/{name}/issues/{number}/labels/{label}", s.removeLabel)
	mux.HandleFunc("POST /repos/{owner}/{name}/issues/{number}/dependencies/blocked_by", s.addBlockedBy)
	mux.HandleFunc("GET /search/issues", s.searchRoute)
	mux.HandleFunc("GET /repos/{owner}/{name}/milestones", s.listMilestones)
	mux.HandleFunc("GET /repos/{owner}/{name}/milestones/{number}", s.milestone)
	mux.HandleFunc("POST /repos/{owner}/{name}/milestones", s.createMilestone)
	mux.HandleFunc("PATCH /repos/{owner}/{name}/milestones/{number}", s.patchMilestone)
	mux.HandleFunc("GET /repos/{owner}/{name}/labels", s.labels)
	mux.HandleFunc("POST /repos/{owner}/{name}/labels", s.createLabel)
	mux.HandleFunc("DELETE /repos/{owner}/{name}/labels/{label}", s.deleteLabel)
	mux.HandleFunc("PATCH /repos/{owner}/{name}/labels/{label}", s.renameLabel)
	mux.HandleFunc("GET /repos/{owner}/{name}/commits/{sha}", s.commit)
	mux.HandleFunc("GET /repos/{owner}/{name}/compare/{spec...}", s.compare)
	mux.HandleFunc("PATCH /repos/{owner}/{name}/pulls/{number}", s.patchPull)
	mux.HandleFunc("GET /repos/{owner}/{name}/releases", s.releases)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/{number}/comments", s.comments)
	mux.HandleFunc("POST /repos/{owner}/{name}/issues/{number}/comments", s.createComment)
	mux.HandleFunc("GET /repos/{owner}/{name}/issues/comments/{id}/reactions", s.reactions)
	mux.HandleFunc("POST /repos/{owner}/{name}/issues/comments/{id}/reactions", s.addReaction)
	mux.HandleFunc("GET /repos/{owner}/{name}/collaborators/{user}/permission", s.permission)
	s.projectRoutes(mux)
	s.pullRoutes(mux)
	mux.HandleFunc("POST /graphql", s.graphql)
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		t.Errorf("forgetest: unexpected request %s %s", r.Method, r.URL)
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
	})
	s.srv = httptest.NewServer(s.etag(s.record(mux)))
	t.Cleanup(s.srv.Close)
	return s
}

// URL is the base URL to give the client.
func (s *Server) URL() string { return s.srv.URL }

// Count returns how many requests hit key: a REST path such as "/user" or
// "/repos/o/r/issues/7/comments", or a GraphQL operation name such as "Planning".
func (s *Server) Count(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.counts[key]
}

// Total returns how many requests of any route the server received.
func (s *Server) Total() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.total
}

// NotModified returns how many GET requests to key (a path, as Count takes it) were answered
// 304 because their If-None-Match matched the ETag of the body.
func (s *Server) NotModified(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.notMod[key]
}

// etag gives every 200 answer to a GET an ETag (sha256 of the body) and answers a request with
// that ETag in If-None-Match 304, without a body and without Link, as GitHub does.
func (s *Server) etag(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			next.ServeHTTP(w, r)
			return
		}
		rec := httptest.NewRecorder()
		next.ServeHTTP(rec, r)
		for k, v := range rec.Header() {
			w.Header()[k] = v
		}
		if rec.Code != http.StatusOK {
			w.WriteHeader(rec.Code)
			_, _ = w.Write(rec.Body.Bytes())
			return
		}
		sum := sha256.Sum256(rec.Body.Bytes())
		tag := `"` + hex.EncodeToString(sum[:]) + `"`
		w.Header().Set("ETag", tag)
		if r.Header.Get("If-None-Match") == tag {
			w.Header().Del("Link")
			w.Header().Del("Content-Type")
			s.mu.Lock()
			s.notMod[r.URL.Path]++
			s.mu.Unlock()
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.WriteHeader(rec.Code)
		_, _ = w.Write(rec.Body.Bytes())
	})
}

// GraphQLCount returns how many GraphQL requests of any operation the server received.
func (s *Server) GraphQLCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.gql
}

func (s *Server) inc(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.counts[key]++
}

// record counts the path, refuses a request without a token, keeps every POST body, and
// answers the status of Fail for the request when it names one.
func (s *Server) record(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.inc(r.URL.Path)
		s.mu.Lock()
		s.total++
		s.mu.Unlock()
		if !strings.HasPrefix(r.Header.Get("Authorization"), "Bearer ") {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"message": "Requires authentication"})
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			raw, _ := io.ReadAll(r.Body)
			var body map[string]any
			if r.Method != http.MethodDelete {
				if err := json.Unmarshal(raw, &body); err != nil {
					s.t.Errorf("forgetest: %s %s: body is no JSON object: %v", r.Method, r.URL.Path, err)
				}
			}
			s.mu.Lock()
			s.Posts = append(s.Posts, Post{Method: r.Method, Path: r.URL.Path, Body: body})
			if s.OnWrite != nil {
				s.OnWrite(r.Method + " " + r.URL.Path)
			}
			s.mu.Unlock()
			if m := itemPath.FindStringSubmatch(r.URL.Path); m != nil && r.Method == http.MethodPatch {
				s.recordStatusSet(r.URL.Path, m[1], body)
			}
			r.Body = io.NopCloser(bytes.NewReader(raw))
		}
		key := r.Method + " " + r.URL.Path
		if status := s.Fail[key]; status != 0 {
			writeJSON(w, status, map[string]any{"message": cmp.Or(s.FailMessage[key], http.StatusText(status))})
			return
		}
		if status := s.FailPage[key+"?page="+cmp.Or(r.URL.Query().Get("page"), "1")]; status != 0 {
			writeJSON(w, status, map[string]any{"message": http.StatusText(status)})
			return
		}
		if status := s.failFirst(r.Method + " " + r.URL.Path); status != 0 {
			writeJSON(w, status, map[string]any{"message": http.StatusText(status)})
			return
		}
		next.ServeHTTP(w, r)
	})
}

// repo answers the repository with default branch main.
func (s *Server) repo(w http.ResponseWriter, _ *http.Request) {
	out := map[string]any{"default_branch": "main"}
	if s.Visibility != "" {
		out["visibility"] = s.Visibility
	}
	writeJSON(w, http.StatusOK, out)
}

// failFirst returns the FailFirst status for key once and then forgets it.
func (s *Server) failFirst(key string) int {
	s.mu.Lock()
	defer s.mu.Unlock()
	status := s.FailFirst[key]
	delete(s.FailFirst, key)
	return status
}

func (s *Server) releases(w http.ResponseWriter, r *http.Request) {
	var out []any
	for _, rel := range s.Releases[r.PathValue("owner")+"/"+r.PathValue("name")] {
		out = append(out, rel)
	}
	s.page(w, r, out)
}

func (s *Server) user(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"login": s.Login})
}

func (s *Server) issue(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, err := strconv.Atoi(r.PathValue("number"))
	issue, ok := s.Issues[n]
	if err != nil || !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	writeJSON(w, http.StatusOK, issue)
}

// listIssues serves Issues by number, filtered on state (default open; an item without state
// is open), milestone (the milestone.number, or "*" for any milestone) and since (an item with
// an updated_at before it is left out; one without updated_at stays), in pages.
func (s *Server) listIssues(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state := r.URL.Query().Get("state")
	if state == "" {
		state = "open"
	}
	milestone := r.URL.Query().Get("milestone")
	var since time.Time
	if raw := r.URL.Query().Get("since"); raw != "" {
		var err error
		if since, err = time.Parse(time.RFC3339, raw); err != nil {
			s.t.Errorf("forgetest: issues since %q is no RFC 3339 time", raw)
		}
	}
	label := r.URL.Query().Get("labels")
	var nums []int
	for n := range s.Issues {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	var out []any
	for _, n := range nums {
		it := s.Issues[n]
		if st, _ := it["state"].(string); state != "all" && state != cmp.Or(st, "open") {
			continue
		}
		if label != "" && !slices.Contains(labelNames(it["labels"]), label) {
			continue
		}
		if milestone != "" {
			m, _ := it["milestone"].(map[string]any)
			if m == nil || (milestone != "*" && fmt.Sprint(m["number"]) != milestone) {
				continue
			}
		}
		if upd, err := time.Parse(time.RFC3339, fmt.Sprint(it["updated_at"])); err == nil && upd.Before(since) {
			continue
		}
		if _, has := it["issue_dependencies_summary"]; !has && !s.NoDependencySummary {
			it = maps.Clone(it)
			it["issue_dependencies_summary"] = map[string]any{"total_blocked_by": s.blockedByCount(r.PathValue("owner")+"/"+r.PathValue("name"), n)}
		}
		out = append(out, it)
	}
	s.page(w, r, out)
}

// blockedByCount is the number of blockers the blocked_by list of issue n serves.
func (s *Server) blockedByCount(repo string, n int) int {
	if bs, ok := s.BlockedBy[n]; ok {
		return len(bs)
	}
	return len(s.nodeBlockers(repo, int64(n)))
}

// searchRoute serves GET /search/issues: a query with a merged: or closed: range (the period
// lists of lighthouse report) goes to search, any other to searchIssues.
func (s *Server) searchRoute(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query().Get("q")
	if strings.Contains(q, "merged:") || strings.Contains(q, "closed:") {
		s.search(w, r)
		return
	}
	s.searchIssues(w, r)
}

// search serves GET /search/issues for the qualifiers "is:pr is:merged merged:A..B" (MergedPRs)
// and "is:issue is:closed closed:A..B" (closed Issues), the range inclusive as GitHub's is, in
// pages with total_count. Any other query is a test error.
func (s *Server) search(w http.ResponseWriter, r *http.Request) {
	var kind, field string
	var rng [2]time.Time
	for _, f := range strings.Fields(r.URL.Query().Get("q")) {
		switch {
		case f == "is:pr" || f == "is:issue":
			kind = strings.TrimPrefix(f, "is:")
		case strings.HasPrefix(f, "merged:") || strings.HasPrefix(f, "closed:"):
			field = f[:6]
			lo, hi, ok := strings.Cut(f[7:], "..")
			var err1, err2 error
			rng[0], err1 = time.Parse(time.RFC3339, lo)
			rng[1], err2 = time.Parse(time.RFC3339, hi)
			if !ok || err1 != nil || err2 != nil {
				s.t.Errorf("forgetest: search range %q is no RFC 3339 pair", f)
			}
		}
	}
	if kind == "" || field == "" {
		s.t.Errorf("forgetest: search q = %q; only is:pr/is:issue with merged:/closed: is served", r.URL.Query().Get("q"))
	}
	source := s.Issues
	if kind == "pr" {
		source = s.MergedPRs
	}
	var nums []int
	for n := range source {
		nums = append(nums, n)
	}
	slices.Sort(nums)
	var out []any
	for _, n := range nums {
		it := source[n]
		at, _ := it["closed_at"].(string)
		if pr, ok := it["pull_request"].(map[string]any); ok && field == "merged" {
			at, _ = pr["merged_at"].(string)
		}
		when, err := time.Parse(time.RFC3339, at)
		if err != nil || when.Before(rng[0]) || when.After(rng[1]) {
			continue
		}
		out = append(out, it)
	}
	s.pageAs(w, r, out, func(p []any) any {
		return map[string]any{"total_count": len(out), "incomplete_results": false, "items": p}
	})
}

// events serves the Events of one issue.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	var out []any
	for _, e := range s.Events[n] {
		out = append(out, e)
	}
	s.page(w, r, out)
}

// blockedBy serves BlockedBy[n], else the blockedBy nodes of the BoardNodes item of issue n in
// the repo of the path, translated to REST.
func (s *Server) blockedBy(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []any
	if bs, ok := s.BlockedBy[n]; ok {
		for _, b := range bs {
			out = append(out, b)
		}
	} else {
		out = s.nodeBlockers(r.PathValue("owner")+"/"+r.PathValue("name"), int64(n))
	}
	s.page(w, r, out)
}

// blocking serves the issues that issue {number} blocks, the reverse of BlockedBy: every issue n
// whose BlockedBy lists {number} in this repo, in number order, in the shape of Issues[n] with
// its repository_url. BlockingPage2Fails makes page two a 500.
func (s *Server) blocking(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.BlockingPage2Fails[n] && r.URL.Query().Get("page") == "2" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "Server Error"})
		return
	}
	repoURL := s.URL() + "/repos/" + r.PathValue("owner") + "/" + r.PathValue("name")
	var blocked []int
	for m, bs := range s.BlockedBy {
		for _, b := range bs {
			if commentID(b["number"]) == int64(n) && b["repository_url"] == repoURL {
				blocked = append(blocked, m)
				break
			}
		}
	}
	slices.Sort(blocked)
	var out []any
	for _, m := range blocked {
		state, _ := s.Issues[m]["state"].(string)
		out = append(out, map[string]any{"number": m, "state": cmp.Or(state, "open"), "repository_url": repoURL})
	}
	for _, b := range s.BlockingExtra[n] {
		out = append(out, b)
	}
	s.page(w, r, out)
}

func (s *Server) pulls(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.PullsPage2Fails && r.URL.Query().Get("page") == "2" {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"message": "Server Error"})
		return
	}
	if head := r.URL.Query().Get("head"); head != "" {
		s.branchPulls(w, r, head)
		return
	}
	state := cmp.Or(r.URL.Query().Get("state"), "open")
	var out []any
	repo := r.PathValue("owner") + "/" + r.PathValue("name")
	pulls := slices.Clone(s.Pulls)
	for _, n := range s.OpenPullNodes {
		pulls = append(pulls, restPull(n, repo))
	}
	for _, p := range pulls {
		if st, _ := p["state"].(string); state != "all" && state != cmp.Or(st, "open") {
			continue
		}
		out = append(out, p)
	}
	s.page(w, r, out)
}

func (s *Server) pull(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	n, _ := strconv.Atoi(r.PathValue("number"))
	if i := s.pullIndex(n); i >= 0 {
		writeJSON(w, http.StatusOK, s.Pulls[i])
		return
	}
	if p := s.nodePull(int64(n), r.PathValue("owner")+"/"+r.PathValue("name")); p != nil {
		writeJSON(w, http.StatusOK, p)
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
}

// pullIndex is the index of pull request n in Pulls, or -1. Call it with s.mu held.
func (s *Server) pullIndex(n int) int {
	return slices.IndexFunc(s.Pulls, func(p map[string]any) bool { return commentID(p["number"]) == int64(n) })
}

func (s *Server) comments(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	if s.BeforeComments != nil {
		s.BeforeComments(n)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []any
	for _, c := range s.Comments[n] {
		if _, ok := c["reactions"]; !ok {
			cp := make(map[string]any, len(c)+1)
			for k, v := range c {
				cp[k] = v
			}
			cp["reactions"] = map[string]any{"rocket": len(s.Rockets[commentID(c["id"])])}
			c = cp
		}
		out = append(out, c)
	}
	s.page(w, r, out)
}

func (s *Server) reactions(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("content") != "rocket" {
		s.t.Errorf("forgetest: reactions request %s without content=rocket", r.URL)
	}
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []any
	for _, login := range s.Rockets[id] {
		out = append(out, map[string]any{"content": "rocket", "user": map[string]any{"login": login}})
	}
	s.page(w, r, out)
}

// createComment stores the comment as Login's and answers 201 with it, as GitHub does.
func (s *Server) createComment(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.PathValue("number"))
	var req struct {
		Body string `json:"body"`
	}
	if err == nil {
		err = json.NewDecoder(r.Body).Decode(&req)
	}
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed"})
		return
	}
	repo := r.PathValue("owner") + "/" + r.PathValue("name")
	writeJSON(w, http.StatusCreated, s.addComment(repo, n, s.Login, req.Body))
}

// AddComment appends a comment by login to issue n, with the next free id, and returns it in
// GitHub's REST shape; its html_url names repo o/r. Safe to call while requests run, also
// from BeforeComments.
func (s *Server) AddComment(n int, login, body string) map[string]any {
	return s.addComment("o/r", n, login, body)
}

// addComment keeps comments per issue number, whatever repo; repo only shapes html_url.
func (s *Server) addComment(repo string, n int, login, body string) map[string]any {
	now := time.Now
	if s.Now != nil {
		now = s.Now
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var id int64
	for _, cs := range s.Comments {
		for _, c := range cs {
			id = max(id, commentID(c["id"]))
		}
	}
	id++
	if s.Comments == nil {
		s.Comments = map[int][]map[string]any{}
	}
	c := map[string]any{"id": id, "body": body, "created_at": now().UTC().Format(time.RFC3339),
		"html_url": fmt.Sprintf("https://github.com/%s/issues/%d#issuecomment-%d", repo, n, id),
		"user":     map[string]any{"login": login}}
	s.Comments[n] = append(s.Comments[n], c)
	return c
}

// IssueComments returns the comments the server holds on issue n, posted ones included.
func (s *Server) IssueComments(n int) []map[string]any {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]map[string]any{}, s.Comments[n]...)
}

// addReaction adds Login's 🚀 to the comment once, as GitHub keeps one reaction per user.
func (s *Server) addReaction(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	var req struct {
		Content string `json:"content"`
	}
	if err == nil {
		err = json.NewDecoder(r.Body).Decode(&req)
	}
	if err != nil || req.Content != "rocket" {
		s.t.Errorf("forgetest: reaction %s: %v, content %q; only rocket is served", r.URL, err, req.Content)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"message": "Validation Failed"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Rockets == nil {
		s.Rockets = map[int64][]string{}
	}
	status := http.StatusOK
	if !slices.Contains(s.Rockets[id], s.Login) {
		s.Rockets[id] = append(s.Rockets[id], s.Login)
		status = http.StatusCreated
	}
	writeJSON(w, status, map[string]any{"content": "rocket", "user": map[string]any{"login": s.Login}})
}

// legacyPermission is GitHub's permission field per role: it knows no maintain or triage,
// which is why the client reads role_name.
var legacyPermission = map[string]string{"admin": "admin", "maintain": "write", "write": "write", "triage": "read", "read": "read"}

func (s *Server) permission(w http.ResponseWriter, r *http.Request) {
	if s.RoleStatus != 0 {
		writeJSON(w, s.RoleStatus, map[string]any{"message": http.StatusText(s.RoleStatus)})
		return
	}
	role, ok := s.Roles[r.PathValue("user")]
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]any{"message": "Not Found"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"permission": legacyPermission[role], "role_name": role})
}

// page serves one page of items as GitHub does: per_page (default 30, at most 100) and page
// from the query, and a Link rel="next" while more items follow.
func (s *Server) page(w http.ResponseWriter, r *http.Request, items []any) {
	s.pageAs(w, r, items, func(items []any) any { return items })
}

// pageAs is page with the items of the page wrapped by wrap, as search results are.
func (s *Server) pageAs(w http.ResponseWriter, r *http.Request, items []any, wrap func([]any) any) {
	q := r.URL.Query()
	per, err := strconv.Atoi(q.Get("per_page"))
	if err != nil || per <= 0 {
		per = 30
	}
	per = min(per, 100)
	page, err := strconv.Atoi(q.Get("page"))
	if err != nil || page < 1 {
		page = 1
	}
	start := min((page-1)*per, len(items))
	end := min(start+per, len(items))
	if end < len(items) {
		q.Set("page", strconv.Itoa(page+1))
		next := url.URL{Path: r.URL.Path, RawQuery: q.Encode()}
		w.Header().Set("Link", fmt.Sprintf(`<%s%s>; rel="next"`, s.srv.URL, next.String()))
	}
	writeJSON(w, http.StatusOK, wrap(append([]any{}, items[start:end]...)))
}

func (s *Server) graphql(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Query     string         `json:"query"`
		Variables map[string]any `json:"variables"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"message": "Problems parsing JSON"})
		return
	}
	op := operationName(req.Query)
	s.inc(op)
	s.mu.Lock()
	s.gql++
	s.mu.Unlock()
	msgs := s.GraphQLErrors
	if m, ok := s.FailOps[op]; ok {
		msgs = []string{m}
	}
	if len(msgs) > 0 {
		writeGraphQLErrors(w, msgs...)
		return
	}
	data, ok := s.graphqlData(w, op, req.Variables)
	if !ok {
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": data})
}

// connection cuts items by the cursor "cursor-<offset>" in after (nil or "" for the first page)
// into a page of 100 and the connection around it. A stuck cursor, when not nil, makes the page
// claim a next page with that endCursor, whatever the cursor asked. op names the operation in a
// test error.
func (s *Server) connection(op string, after any, items []map[string]any, stuck *string) map[string]any {
	start := 0
	if a, _ := after.(string); a != "" {
		n, err := strconv.Atoi(strings.TrimPrefix(a, "cursor-"))
		if err != nil {
			s.t.Errorf("forgetest: %s after = %q, not a cursor this server gave", op, a)
		}
		start = min(n, len(items))
	}
	end := min(start+100, len(items))
	more, cursor := end < len(items), fmt.Sprintf("cursor-%d", end)
	if stuck != nil {
		more, cursor = true, *stuck
	}
	return map[string]any{
		"pageInfo": map[string]any{"hasNextPage": more, "endCursor": cursor},
		"nodes":    append([]map[string]any{}, items[start:end]...),
	}
}

// issueChanges serves ChangeClosingPRs and ChangeRefPRs of issue nr, each connection only when its
// @include variable (closing, refs) is true, after its own cursor (closingAfter, refsAfter).
func (s *Server) issueChanges(vars map[string]any) (any, error) {
	nr := issueNr(vars)
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.IssueChangesPage2Fails[nr] && (vars["closingAfter"] != nil || vars["refsAfter"] != nil) {
		return nil, fmt.Errorf("something went wrong on page two")
	}
	issue := map[string]any{}
	if on, _ := vars["closing"].(bool); on {
		issue["closedByPullRequestsReferences"] = s.connection("IssueChanges", vars["closingAfter"], s.ChangeClosingPRs[nr], nil)
	}
	if on, _ := vars["refs"].(bool); on {
		var events []map[string]any
		for _, pr := range s.ChangeRefPRs[nr] {
			events = append(events, map[string]any{"source": pr})
		}
		issue["timelineItems"] = s.connection("IssueChanges", vars["refsAfter"], events, nil)
	}
	return repoIssue(issue), nil
}

// Closer is the pull request of one close: Number 0 is a close by hand; Repo is its
// repository as nameWithOwner, "" the repository asked for.
type Closer struct {
	Number int
	Repo   string
}

// StateEvent is one close or reopening of an issue: State "closed" or "reopened"; for a close,
// Closer is its pull request as for Closers; At is createdAt.
type StateEvent struct {
	State  string
	Closer Closer
	At     time.Time
}

// LabelEvent is one labeling (Added) or unlabeling of an issue.
type LabelEvent struct {
	Label string
	Added bool
	At    time.Time
}

// opLabelEvents is the GraphQL operation that lists the label events of an issue.
const opLabelEvents = "IssueLabelEvents"

// timelineNode is a timeline item of the given type and time.
func timelineNode(typename string, at time.Time) map[string]any {
	return map[string]any{"__typename": typename, "createdAt": at.UTC().Format(time.RFC3339)}
}

// pageTwoCursor is the cursor in $after, and the error every page after a cursor answers when
// fails is set.
func pageTwoCursor(fails bool, vars map[string]any) (any, error) {
	after := vars["after"]
	if fails && after != nil {
		return nil, fmt.Errorf("something went wrong on page two")
	}
	return after, nil
}

// errIssueNotFound is what issueReopens answers for an issue not in Issues; the handler turns it
// into GitHub's NOT_FOUND error on repository.issue.
var errIssueNotFound = errors.New("issue not found")

// graphqlData answers operation op: its data, or ok false when it already wrote an error to w.
func (s *Server) graphqlData(w http.ResponseWriter, op string, vars map[string]any) (data any, ok bool) {
	switch op {
	case "OpenPRsWithStatus":
		data = s.openPRsWithStatus(vars)
	case "LabelIssues":
		data = s.labelIssues(vars)
	case "IssueChanges":
		var err error
		if data, err = s.issueChanges(vars); err != nil {
			writeGraphQLErrors(w, err.Error())
			return nil, false
		}
	case "IssueCloser":
		data = s.issueCloser(vars)
	case "IssueReopens":
		return issueReply(w)(s.issueReopens(vars))
	case opLabelEvents:
		return issueReply(w)(s.issueLabelEvents(vars))
	case "IssueClosingHeads":
		data = s.issueClosingHeads(vars)
	default:
		s.t.Errorf("forgetest: unknown GraphQL operation %q", op)
		writeGraphQLErrors(w, "unknown operation "+op)
		return nil, false
	}
	return data, true
}

// issueNotFoundBody is GitHub's answer for an issue that does not exist: a null issue and a
// NOT_FOUND error on repository.issue.
const issueNotFoundBody = `{"data":{"repository":{"issue":null}},"errors":[{"type":"NOT_FOUND","path":["repository","issue"],"message":"Could not resolve to an Issue"}]}`

// writeGraphQLErrors answers 200 with null data and one error per message.
func writeGraphQLErrors(w http.ResponseWriter, msgs ...string) {
	var errs []any
	for _, m := range msgs {
		errs = append(errs, map[string]any{"message": m})
	}
	writeJSON(w, http.StatusOK, map[string]any{"data": nil, "errors": errs})
}

// repoIssue wraps issue as the data of a query on repository.issue.
func repoIssue(issue any) map[string]any {
	return map[string]any{"repository": map[string]any{"issue": issue}}
}

// repoIssueTimeline is repoIssue of an issue that holds only timelineItems.
func repoIssueTimeline(items any) map[string]any {
	return repoIssue(map[string]any{"timelineItems": items})
}

// closerNode is the closer of a ClosedEvent: a pull request number in repository repo.
func closerNode(number int, repo string) map[string]any {
	return map[string]any{"number": number, "repository": map[string]any{"nameWithOwner": repo}}
}

// issueNr is the issue number in the variables of a query.
func issueNr(vars map[string]any) int { return int(commentID(vars["nr"])) }

// issueReply turns the result of an issue timeline query into the answer of graphqlData: GitHub's
// NOT_FOUND on repository.issue for an unknown issue, a plain GraphQL error otherwise, written to
// w with ok false.
func issueReply(w http.ResponseWriter) func(data any, err error) (any, bool) {
	return func(data any, err error) (any, bool) {
		switch {
		case errors.Is(err, errIssueNotFound):
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, issueNotFoundBody)
		case err != nil:
			writeGraphQLErrors(w, err.Error())
		default:
			return data, true
		}
		return nil, false
	}
}

// issueReopens serves the StateEvents of issue nr as the timelineItems of CLOSED_EVENT and
// REOPENED_EVENT: __typename and createdAt on each, a closer (null for a close by hand) on a
// ClosedEvent only, after the cursor in $after.
func (s *Server) issueReopens(vars map[string]any) (any, error) {
	nr := issueNr(vars)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.Issues[nr]; !ok {
		return nil, errIssueNotFound
	}
	after, err := pageTwoCursor(s.IssueReopensPage2Fails[nr], vars)
	if err != nil {
		return nil, err
	}
	var items []map[string]any
	for _, e := range s.StateEvents[nr] {
		closed := e.State == "closed"
		typename := "ReopenedEvent"
		if closed {
			typename = "ClosedEvent"
		}
		node := timelineNode(typename, e.At)
		if closed {
			var closer any
			if e.Closer.Number != 0 {
				repo := cmp.Or(e.Closer.Repo, fmt.Sprint(vars["owner"], "/", vars["name"]))
				closer = closerNode(e.Closer.Number, repo)
			}
			node["closer"] = closer
		}
		items = append(items, node)
	}
	return repoIssueTimeline(s.connection("IssueReopens", after, items, nil)), nil
}

// issueLabelEvents serves the LabelEvents of issue nr as the timelineItems of LABELED_EVENT and
// UNLABELED_EVENT: __typename, createdAt and label.name on each, after the cursor in $after.
func (s *Server) issueLabelEvents(vars map[string]any) (any, error) {
	nr := issueNr(vars)
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.Issues[nr]; !ok {
		return nil, errIssueNotFound
	}
	after, err := pageTwoCursor(s.LabelEventsPage2Fails[nr], vars)
	if err != nil {
		return nil, err
	}
	var items []map[string]any
	for _, e := range s.LabelEvents[nr] {
		typename := "UnlabeledEvent"
		if e.Added {
			typename = "LabeledEvent"
		}
		node := timelineNode(typename, e.At)
		node["label"] = labelNode{Name: e.Label}
		items = append(items, node)
	}
	return repoIssueTimeline(s.connection(opLabelEvents, after, items, nil)), nil
}

// issueCloser serves the last ClosedEvent of issue nr, as timelineItems(last: 1) does: its
// closer a pull request, or null for a close by hand; no node for an issue never closed.
func (s *Server) issueCloser(vars map[string]any) any {
	nr := issueNr(vars)
	s.mu.Lock()
	defer s.mu.Unlock()
	nodes := []any{}
	if cs := s.Closers[nr]; len(cs) > 0 {
		var closer any
		if last := cs[len(cs)-1]; last.Number != 0 {
			repo := cmp.Or(last.Repo, fmt.Sprint(vars["owner"], "/", vars["name"]))
			closer = closerNode(last.Number, repo)
		}
		nodes = append(nodes, map[string]any{"closer": closer})
	}
	return repoIssueTimeline(map[string]any{"nodes": nodes})
}

// operationName is the name after "query " or "mutation " at the start of a query.
func operationName(query string) string {
	q := strings.TrimSpace(query)
	for _, kw := range []string{"query ", "mutation "} {
		if rest, ok := strings.CutPrefix(q, kw); ok {
			end := strings.IndexFunc(rest, func(r rune) bool {
				return r != '_' && (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9')
			})
			if end < 0 {
				return rest
			}
			return rest[:end]
		}
	}
	return ""
}

// commentID reads a comment's id as a test may have written it.
func commentID(v any) int64 {
	switch id := v.(type) {
	case int:
		return int64(id)
	case int64:
		return id
	case float64:
		return int64(id)
	}
	return 0
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// openPRsWithStatus serves one page of 100 OpenPRNodes after the cursor "cursor-<offset>".
func (s *Server) openPRsWithStatus(vars map[string]any) any {
	return map[string]any{"repository": map[string]any{"pullRequests": s.connection("OpenPRsWithStatus", vars["after"], s.OpenPRNodes, nil)}}
}

// issueClosingHeads serves ClosingPRs and RefPRs of the issue in vars as the connections of the
// IssueClosingHeads query, in one page.
func (s *Server) issueClosingHeads(vars map[string]any) any {
	nr, _ := vars["nr"].(float64)
	s.mu.Lock()
	defer s.mu.Unlock()
	closing := append([]map[string]any{}, s.ClosingPRs[int(nr)]...)
	timeline := []map[string]any{}
	for _, n := range s.RefPRs[int(nr)] {
		timeline = append(timeline, map[string]any{"source": n})
	}
	page := map[string]any{"hasNextPage": false}
	return map[string]any{"repository": map[string]any{"issue": map[string]any{
		"closedByPullRequestsReferences": map[string]any{"pageInfo": page, "nodes": closing},
		"timelineItems":                  map[string]any{"pageInfo": page, "nodes": timeline},
	}}}
}

// restIssue is the shape of a REST issue as Server.Issues holds it.
type restIssue struct {
	Number    int         `json:"number"`
	Title     string      `json:"title"`
	State     string      `json:"state"`
	UpdatedAt string      `json:"updated_at"`
	Labels    []restLabel `json:"labels"`
}

type restLabel struct {
	Name string `json:"name"`
}

// RESTIssue is the REST issue n in state ("open" or "closed"), updated at updated (RFC 3339),
// with the labels names: a value for Server.Issues.
func RESTIssue(n int, state, updated string, names ...string) map[string]any {
	is := restIssue{Number: n, Title: "issue", State: state, UpdatedAt: updated, Labels: []restLabel{}}
	for _, name := range names {
		is.Labels = append(is.Labels, restLabel{name})
	}
	raw, err := json.Marshal(is)
	if err != nil {
		panic(err)
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		panic(err)
	}
	return out
}

// labelNode is the label of a labeling event.
type labelNode struct {
	Name string `json:"name"`
}
