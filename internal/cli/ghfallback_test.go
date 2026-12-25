package cli

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const fakeGhToken = "fake-gh-token"

// authFake is a GitHub with one open issue (7) whose only comment is comment, an empty planning and a
// log of the Authorization headers it saw.
type authFake struct {
	*httptest.Server
	mu   sync.Mutex
	seen []string
}

func newAuthFake(t *testing.T, comment string) *authFake {
	t.Helper()
	f := &authFake{}
	f.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		f.seen = append(f.seen, r.Header.Get("Authorization"))
		f.mu.Unlock()
		switch {
		case r.URL.Path == "/repos/o/r/issues":
			_, _ = io.WriteString(w, `[{"number":7,"title":"T","html_url":"https://h/7","comments":1}]`)
		case r.URL.Path == "/repos/o/r/issues/7/comments":
			_, _ = io.WriteString(w, `[{"body":`+jsonString(comment)+`,"created_at":"2026-10-27T10:00:00Z","html_url":"https://h/7#c1","reactions":{"rocket":0}}]`)
		case r.URL.Path == "/repos/o/r/milestones", strings.HasSuffix(r.URL.Path, "/blocked_by"):
			_, _ = io.WriteString(w, `[]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.Close)
	return f
}

// sawBearer reports whether every request carried Authorization: Bearer token, and at least one came.
func (f *authFake) sawBearer(token string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, a := range f.seen {
		if a != "Bearer "+token {
			return false
		}
	}
	return len(f.seen) > 0
}

// stubGh puts a gh on PATH that prints token for `auth token` and writes marker when it runs.
func stubGh(t *testing.T, token, marker string) {
	t.Helper()
	dir := t.TempDir()
	stubbin.MakeScript(t, dir, "gh", "echo ran > "+stubbin.Quote(marker)+"\necho "+token+"\n")
	stubbin.Prepend(t, dir)
}

func fallbackEnv(t *testing.T) overviewEnv {
	t.Helper()
	env := overviewTestEnv(t, "")
	env.TokenFallback = forgeTokenFallback
	return env
}

func TestInboxFallsBackToGhAuthToken(t *testing.T) {
	fake := newAuthFake(t, questionBody)
	stubGh(t, fakeGhToken, filepath.Join(t.TempDir(), "ran"))
	out, errOut, code := runOverview(t, fallbackEnv(t), "inbox", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || !strings.Contains(out, "o/r#7") || strings.Contains(errOut, "no GitHub token") {
		t.Fatalf("inbox = %d, %q (stderr %q); want the issue and no token message", code, out, errOut)
	}
	if !fake.sawBearer(fakeGhToken) {
		t.Errorf("forge saw %q, want only Bearer %s", fake.seen, fakeGhToken)
	}
}

func TestQuestionsFallsBackToGhAuthToken(t *testing.T) {
	fake := newAuthFake(t, questionBody)
	stubGh(t, fakeGhToken, filepath.Join(t.TempDir(), "ran"))
	out, errOut, code := runOverview(t, fallbackEnv(t), "questions", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "o/r#7 T\n" || strings.Contains(errOut, "no GitHub token") {
		t.Fatalf("questions = %d, %q (stderr %q); want the issue and no token message", code, out, errOut)
	}
	if !fake.sawBearer(fakeGhToken) {
		t.Errorf("forge saw %q, want only Bearer %s", fake.seen, fakeGhToken)
	}
}

func TestReturnedFallsBackToGhAuthToken(t *testing.T) {
	fake := newAuthFake(t, returnedBody)
	stubGh(t, fakeGhToken, filepath.Join(t.TempDir(), "ran"))
	out, errOut, code := runOverview(t, fallbackEnv(t), "returned", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "o/r#7 T\n" || strings.Contains(errOut, "no GitHub token") {
		t.Fatalf("returned = %d, %q (stderr %q); want the issue and no token message", code, out, errOut)
	}
	if !fake.sawBearer(fakeGhToken) {
		t.Errorf("forge saw %q, want only Bearer %s", fake.seen, fakeGhToken)
	}
}

func TestPrioritiesFallsBackToGhAuthToken(t *testing.T) {
	fake := newAuthFake(t, questionBody)
	stubGh(t, fakeGhToken, filepath.Join(t.TempDir(), "ran"))
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "host.toml"))
	t.Setenv("LIGHTHOUSE_FORGE_REPO", "o/r")
	t.Setenv("LIGHTHOUSE_FORGE_URL", fake.URL)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	env := defaultPrioritiesEnv()
	dbPath := filepath.Join(t.TempDir(), "lighthouse.db")
	env.DBPath = func() (string, error) { return dbPath, nil }
	out, errOut, code := runPriorities(env, prioJSONFlag)
	if code != 0 || !strings.Contains(out, `"number":7`) || strings.Contains(errOut, "no GitHub token") {
		t.Fatalf("priorities = %d, %q (stderr %q); want the issue and no token message", code, out, errOut)
	}
	if !fake.sawBearer(fakeGhToken) {
		t.Errorf("forge saw %q, want only Bearer %s", fake.seen, fakeGhToken)
	}
}

func TestOverviewTokenEnvWinsOverGh(t *testing.T) {
	fake := newAuthFake(t, questionBody)
	marker := filepath.Join(t.TempDir(), "ran")
	stubGh(t, "other-token", marker)
	repo := repoDir(t, "[forge]\nrepo = \"o/r\"\ntoken_env = \"WORK\"\n")
	env := fallbackEnv(t)
	env.HostToml = hostToml(t, repo)
	env.Getenv = func(k string) string {
		if k == "WORK" {
			return "from-env"
		}
		return ""
	}
	_, errOut, code := runOverview(t, env, "questions", "--forge-url", fake.URL)
	if code != 0 {
		t.Fatalf("questions = %d (stderr %q); want 0", code, errOut)
	}
	if !fake.sawBearer("from-env") {
		t.Errorf("forge saw %q, want only Bearer from-env", fake.seen)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Error("gh ran although token_env held a token")
	}
}

func TestOverviewNoTokenNoGhKeepsMessage(t *testing.T) {
	stubbin.Alone(t, t.TempDir()) // a PATH without gh
	_, errOut, code := runOverview(t, fallbackEnv(t), "questions", "--repo", "o/r", "--forge-url", "http://127.0.0.1:1")
	want := "no GitHub token: set GH_TOKEN or GITHUB_TOKEN, or log in with gh auth login"
	if code != 1 || !strings.Contains(errOut, want) {
		t.Errorf("questions = %d, %q; want 1 with %q", code, errOut, want)
	}
}
