package cli

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/forge/gitlabtest"
	"github.com/CorneeldH/lighthouse/internal/inboxact"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/server"
)

// Classification: cli-output (the answer role and the inbox actions serve hands the server).
// These tests fail when serve does not check the role at its start, keeps a role of a repo
// whose login is missing or unreadable, or acts on a repo it does not serve.

// fakeRole is the env of one repo whose token is login: an error from Login when err is set,
// trusted when trusted is true. logins counts the Login calls.
type fakeRole struct {
	login   string
	trusted bool
	err     error
	logins  atomic.Int32
}

func (f *fakeRole) env() inboxact.Env {
	return inboxact.Env{
		Login: func(context.Context) (string, error) {
			f.logins.Add(1)
			return f.login, f.err
		},
		Trusted: func(_ context.Context, login string) (bool, error) { return f.trusted && login == f.login, nil },
	}
}

// actsOf is inboxActs over the fakes, in the order of slugs.
func actsOf(slugs []string, fakes ...*fakeRole) inboxActs {
	a := inboxActs{order: slugs, envs: map[string]func() inboxact.Env{}}
	for k, s := range slugs {
		a.envs[s] = fakes[k].env
	}
	return a
}

func TestServeCheckRoles(t *testing.T) {
	tests := []struct {
		name  string
		slugs []string
		fakes []*fakeRole
		want  server.InboxRole
	}{
		{"every repo may answer", []string{"o/a", "o/b"}, []*fakeRole{{login: "bot", trusted: true}, {login: "bot2", trusted: true}},
			server.InboxRole{OK: true, Login: "bot"}},
		{"role missing", []string{"o/a", "o/b"}, []*fakeRole{{login: "bot", trusted: true}, {login: "bot", trusted: false}},
			server.InboxRole{Login: "bot", Reason: "bot mag in o/b geen Vragen beantwoorden: die rol staat niet in [dispatch] answer_permissions"}},
		{"login unreadable", []string{"o/a"}, []*fakeRole{{err: errors.New("401 Unauthorized")}},
			server.InboxRole{Reason: "de rol in o/a is niet te lezen: 401 Unauthorized"}},
		{"no repos", nil, nil, server.InboxRole{Reason: "geen repo uit [dispatch] repos om Vragen in te beantwoorden"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := actsOf(tt.slugs, tt.fakes...).checkRoles(t.Context()); got != tt.want {
				t.Errorf("role = %+v, want %+v", got, tt.want)
			}
		})
	}
}

// Production change that turns it red: the role checked on every read of /api/inbox instead of
// once, or the outcome of the check not kept.
func TestServeRoleCheckOnceAtStart(t *testing.T) {
	f := &fakeRole{login: "bot", trusted: true}
	r := newRoleCheck()
	if got := r.get(t.Context()); got != (server.InboxRole{Reason: "de rol van de token wordt nog gecontroleerd"}) {
		t.Errorf("before the check = %+v, want pending", got)
	}
	r.run(t.Context(), actsOf([]string{"o/a"}, f))
	for range 3 {
		if got := r.get(t.Context()); got != (server.InboxRole{OK: true, Login: "bot"}) {
			t.Errorf("after the check = %+v, want ok for bot", got)
		}
	}
	if n := f.logins.Load(); n != 1 {
		t.Errorf("Login calls = %d, want 1", n)
	}
}

func TestServeInboxActsRefuseUnservedRepo(t *testing.T) {
	a := actsOf([]string{"o/a"}, &fakeRole{login: "bot", trusted: true})
	const want = "x/y is geen repo van deze server"
	res, err := a.answer(t.Context(), "x/y", inboxact.AnswerRequest{Issue: 1, QuestionID: 2})
	var r *inboxact.Refusal
	if !errors.As(err, &r) || r.Reason != want || res.Posted {
		t.Errorf("answer = %+v, %v; want refusal %q", res, err, want)
	}
	if _, err := a.done(t.Context(), "x/y", 1, 0); !errors.As(err, &r) || r.Reason != want {
		t.Errorf("done = %v, want refusal %q", err, want)
	}
}

// The actors of serve act on the real forge of a [dispatch] repo: the role of the token login is
// read from the forge at the start, and an answer posts a note on the issue once it may.
func TestServeActorsAnswerOnTheForge(t *testing.T) {
	srv := gitlabtest.New(t)
	srv.Login = "lh-bot"
	srv.Project = "g/sub/p"
	srv.SetStatuses("To do")
	srv.AddIssue(map[string]any{"iid": 7, "id": 9007, "title": "zeven", "state": "opened", "labels": []string{},
		"web_url": "https://gl/g/sub/p/-/issues/7", "user_notes_count": 1, "updated_at": time.Now().UTC().Format(time.RFC3339)})
	qid := srv.AddNote(7, "lh-bot", "🤖 Vraag\n\nWelke kleur?", false)
	dir := repoDir(t, "[forge]\nkind = \"gitlab\"\nrepo = \"g/sub/p\"\n")
	vars := map[string]string{"GITLAB_TOKEN": "gl-secret"}
	o := newForgeOpener(func(k string) string { return vars[k] }, "http://127.0.0.1:1")
	o.gitlabURL = srv.URL()
	served, err := openServed(hostToml(t, dir), "", o, io.Discard)
	if err != nil || len(served.actors) != 1 {
		t.Fatalf("openServed = %+v, %v; want one actor", served.actors, err)
	}
	noRun := func(context.Context, string, int) (string, error) { return "", nil }
	acts := newInboxActs(served.actors, noRun)
	want := server.InboxRole{Login: "lh-bot", Reason: "lh-bot mag in g/sub/p geen Vragen beantwoorden: die rol staat niet in [dispatch] answer_permissions"}
	if got := acts.checkRoles(t.Context()); got != want {
		t.Errorf("role without membership = %+v, want %+v", got, want)
	}
	srv.SetMember("lh-bot", 50)
	if got := acts.checkRoles(t.Context()); got != (server.InboxRole{OK: true, Login: "lh-bot"}) {
		t.Errorf("role as owner = %+v, want ok", got)
	}
	res, err := acts.answer(t.Context(), "g/sub/p", inboxact.AnswerRequest{Issue: 7, QuestionID: qid, Free: "blauw"})
	if err != nil || !res.Posted {
		t.Fatalf("answer = %+v, %v; want posted", res, err)
	}
	if posts := postedNotes(srv.Requests()); posts != 1 {
		t.Errorf("note posts = %d, want 1 in %v", posts, srv.Requests())
	}
}

// postedNotes counts the POSTs of a note in reqs.
func postedNotes(reqs []string) int {
	n := 0
	for _, r := range reqs {
		if strings.HasPrefix(r, "POST ") && strings.Contains(r, "/notes") {
			n++
		}
	}
	return n
}

// Production change that turns it red: serve leaving AnswerRole unset or never running the check
// at its start, so /api/inbox reports answering off or pending for good.
func TestServeReportsTheRoleOfItsStart(t *testing.T) {
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv("LIGHTHOUSE_HOST_TOML", brakeHostToml(t, ""))
	addr, stop := startServeCommand(t, "--db", filepath.Join(t.TempDir(), "l.db"))
	defer func() { _ = stop() }()
	// The only repo has no token, so serve acts on no repo: the check says so.
	const want = `{"ok":false,"login":"","reason":"geen repo uit [dispatch] repos om Vragen in te beantwoorden"}`
	var got string
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		code, body := getBody(t, addr, "/api/inbox")
		var b struct {
			Role json.RawMessage `json:"answer_role"`
		}
		if code != http.StatusOK || json.Unmarshal([]byte(body), &b) != nil {
			t.Fatalf("inbox = %d %s", code, body)
		}
		if got = string(b.Role); got == want {
			return
		}
	}
	t.Errorf("answer_role = %s, want %s", got, want)
}

// Production change that turns it red: the serve opener keeping a failed token login, so one
// failing GET /user at the role check of the start fails every later write for good.
func TestServeLoginRetriesAfterFailure(t *testing.T) {
	var up atomic.Bool
	var asked atomic.Int32
	gh := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/user" {
			t.Errorf("unexpected %s %s", r.Method, r.URL)
			http.NotFound(w, r)
			return
		}
		asked.Add(1)
		if !up.Load() {
			http.Error(w, `{"message":"bad gateway"}`, http.StatusBadGateway)
			return
		}
		_, _ = w.Write([]byte(`{"login":"lh-bot"}`))
	}))
	defer gh.Close()
	o := serveOpener(func(k string) string { return map[string]string{"GH_TOKEN": "tok"}[k] }, gh.URL)
	rf, err := o.forRepo(context.Background(), repoconfig.Repo{Slug: "o/r", Kind: "github"})
	if err != nil {
		t.Fatal(err)
	}
	login := newInboxActor(repoconfig.Repo{Slug: "o/r", Dir: t.TempDir()}, rf, nil).env(nil).Login
	if _, err := login(t.Context()); err == nil {
		t.Fatal("login while GET /user fails = nil error, want the failure")
	}
	up.Store(true)
	before := asked.Load()
	if got, err := login(t.Context()); err != nil || got != "lh-bot" {
		t.Errorf("login after the failure = %q, %v; want lh-bot", got, err)
	}
	if asked.Load() == before {
		t.Error("GET /user not asked again after the failure")
	}
	// A login that succeeded is kept: no more GET /user.
	n := asked.Load()
	if got, _ := login(t.Context()); got != "lh-bot" || asked.Load() != n {
		t.Errorf("second login = %q with %d new requests, want lh-bot from the kept login", got, asked.Load()-n)
	}
}
