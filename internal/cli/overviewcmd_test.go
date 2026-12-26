package cli

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// overviewFake is a GitHub with one issue (7) whose only comment is body; "" means no issues.
func overviewFake(t *testing.T, body string) *httptest.Server {
	t.Helper()
	return overviewFakeTitled(t, body, "T")
}

// overviewFakeTitled is overviewFake with the title of issue 7 set.
func overviewFakeTitled(t *testing.T, body, title string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/issues":
			if body == "" {
				_, _ = io.WriteString(w, `[]`)
				return
			}
			_, _ = io.WriteString(w, `[{"number":7,"title":`+jsonString(title)+`,"html_url":"https://h/7","comments":1}]`)
		case "/repos/o/r/issues/7/comments":
			_, _ = io.WriteString(w, `[{"body":`+jsonString(body)+`,"created_at":"2026-10-27T10:00:00Z","html_url":"https://h/7#c1","reactions":{"rocket":0}}]`)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}

func jsonString(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`, "\n", `\n`).Replace(s) + `"`
}

func overviewTestEnv(t *testing.T, token string) overviewEnv {
	t.Helper()
	return overviewEnv{
		HostToml: filepath.Join(t.TempDir(), "host.toml"),
		Getenv: func(k string) string {
			if k == "GH_TOKEN" {
				return token
			}
			return ""
		},
	}
}

// runOverview runs `lighthouse <args>` with only the three overview commands.
func runOverview(t *testing.T, env overviewEnv, args ...string) (string, string, int) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newQuestionsCommand(env), newReturnedCommand(env), newInboxCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(args)
	code := execute(root, &errOut)
	return out.String(), errOut.String(), code
}

const (
	questionBody = "🤖 Vraag\n\nA of B?"
	returnedBody = "🤖 Returned\nreason: too big"
)

func TestQuestionsJSON(t *testing.T) {
	fake := overviewFake(t, questionBody)
	out, errOut, code := runOverview(t, overviewTestEnv(t, "t"), "questions", "--repo", "o/r", "--forge-url", fake.URL, "--json")
	want := `{"questions":[{"repo":"o/r","number":7,"title":"T","url":"https://h/7","question":"A of B?","answer_url":"https://h/7#c1","need":"decide","id":0,"options":[]}]}` + "\n"
	if code != 0 || out != want {
		t.Fatalf("questions --json = %d, %q (stderr %q); want 0, %q", code, out, errOut, want)
	}
}

func TestQuestionsText(t *testing.T) {
	fake := overviewFake(t, questionBody)
	out, _, code := runOverview(t, overviewTestEnv(t, "t"), "questions", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "o/r#7 T\n" {
		t.Errorf("questions = %d, %q; want 0, one line", code, out)
	}
	fake = overviewFake(t, "")
	out, _, code = runOverview(t, overviewTestEnv(t, "t"), "questions", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "no questions\n" {
		t.Errorf("empty questions = %d, %q", code, out)
	}
}

func TestQuestionsEmptyJSONIsEmptyArray(t *testing.T) {
	fake := overviewFake(t, "")
	out, errOut, code := runOverview(t, overviewTestEnv(t, "t"), "questions", "--repo", "o/r", "--forge-url", fake.URL, "--json")
	if code != 0 || out != `{"questions":[]}`+"\n" {
		t.Fatalf("questions --json = %d, %q (stderr %q); want an empty array", code, out, errOut)
	}
}

func TestReturnedJSON(t *testing.T) {
	fake := overviewFake(t, returnedBody)
	out, errOut, code := runOverview(t, overviewTestEnv(t, "t"), "returned", "--repo", "o/r", "--forge-url", fake.URL, "--json")
	want := `{"returned":[{"repo":"o/r","number":7,"title":"T","url":"https://h/7","reason":"too big","needs":""}]}` + "\n"
	if code != 0 || out != want {
		t.Fatalf("returned --json = %d, %q (stderr %q); want 0, %q", code, out, errOut, want)
	}
}

func TestReturnedText(t *testing.T) {
	fake := overviewFake(t, returnedBody)
	out, _, code := runOverview(t, overviewTestEnv(t, "t"), "returned", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "o/r#7 T\n" {
		t.Errorf("returned = %d, %q; want 0, one line", code, out)
	}
	fake = overviewFake(t, "")
	out, _, code = runOverview(t, overviewTestEnv(t, "t"), "returned", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 0 || out != "no returned issues\n" {
		t.Errorf("empty returned = %d, %q", code, out)
	}
}

func TestReturnedEmptyJSONIsEmptyArray(t *testing.T) {
	fake := overviewFake(t, "")
	out, errOut, code := runOverview(t, overviewTestEnv(t, "t"), "returned", "--repo", "o/r", "--forge-url", fake.URL, "--json")
	if code != 0 || out != `{"returned":[]}`+"\n" {
		t.Fatalf("returned --json = %d, %q (stderr %q); want an empty array", code, out, errOut)
	}
}

func TestQuestionsNoRepoExit1(t *testing.T) {
	for _, name := range []string{"questions", "returned"} {
		_, errOut, code := runOverview(t, overviewTestEnv(t, "t"), name)
		if code != 1 || !strings.Contains(errOut, "--repo") || !strings.Contains(errOut, "forge not configured") {
			t.Errorf("%s without a repo = %d, %q; want 1 naming --repo", name, code, errOut)
		}
	}
}

func TestQuestionsForgeErrorExit1(t *testing.T) {
	fake := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "boom", http.StatusInternalServerError)
	}))
	defer fake.Close()
	out, errOut, code := runOverview(t, overviewTestEnv(t, "t"), "questions", "--repo", "o/r", "--forge-url", fake.URL)
	if code != 1 || errOut == "" {
		t.Errorf("questions on a failing forge = %d, %q; want 1 with a message", code, errOut)
	}
	if out != "" {
		t.Errorf("questions on a failing forge wrote stdout %q; want none", out)
	}
}

func TestQuestionsUnknownArgExit2(t *testing.T) {
	for _, name := range []string{"questions", "returned"} {
		_, _, code := runOverview(t, overviewTestEnv(t, "t"), name, "extra")
		if code != 2 {
			t.Errorf("%s extra = %d, want 2", name, code)
		}
	}
}

func TestQuestionsUnknownFlagExit2(t *testing.T) {
	for _, name := range []string{"questions", "returned"} {
		_, _, code := runOverview(t, overviewTestEnv(t, "t"), name, "--nope")
		if code != 2 {
			t.Errorf("%s --nope = %d, want 2", name, code)
		}
	}
}

func TestQuestionsRepoWithoutTokenExit1(t *testing.T) {
	_, errOut, code := runOverview(t, overviewTestEnv(t, ""), "questions", "--repo", "o/r")
	if code != 1 || !strings.Contains(errOut, "GH_TOKEN") {
		t.Errorf("questions without a token = %d, %q; want 1 naming the token", code, errOut)
	}
}
