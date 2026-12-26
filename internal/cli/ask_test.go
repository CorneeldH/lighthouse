package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/forge/gitlabtest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const askSession = "3f2b8c1e-5d4a-4e7b-9c10-0a1b2c3d4e5f"

// askFixture is a forgetest server with issue 42, a repo dir with lighthouse.toml (language nl)
// and an env that has a token and the session. XDG_STATE_HOME points at an empty temp dir.
func askFixture(t *testing.T) (*forgetest.Server, askEnv, string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	srv := forgetest.New(t)
	srv.Login = "bot"
	srv.Issues = map[int]map[string]any{
		42: {"number": 42, "title": "De titel", "html_url": "https://github.com/o/r/issues/42"},
	}
	dir := repoDir(t, "[forge]\nrepo = \"o/r\"\n\n[project]\nlanguage = \"nl\"\n")
	env := askEnv{
		Getenv: func(k string) string {
			return map[string]string{"GH_TOKEN": "tok", "LIGHTHOUSE_CONTROLLER_RUN": askSession}[k]
		},
		Cwd:           dir,
		ForgeURL:      srv.URL(),
		TokenFallback: func(context.Context, string, string) string { return "" },
	}
	return srv, env, dir
}

// runAsk runs `lighthouse ask args` and returns the exit code, stdout and stderr.
func runAsk(env askEnv, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newAskCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"ask"}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

var askBase = []string{"--issue", "42", "--phase", "execution", "--where", "Task 2 klaar", "--what", "Twee keuzes"}

func askArgs(extra ...string) []string { return append(append([]string{}, askBase...), extra...) }

var oneQuestion = []string{"--question", "Welke aanpak?", "--option", "A", "--option", "B", "--recommended", "b"}

func TestAskPostsBundle(t *testing.T) {
	srv, env, dir := askFixture(t)
	code, out, errOut := runAsk(env, askArgs(
		"--task", "Task 2",
		"--question", "Welke aanpak?", "--option", "aanpak A", "--option", "aanpak B", "--recommended", "b",
		"--question", "Wanneer weg?", "--option", "nu", "--option", "later", "--option", "nooit", "--recommended", "a",
		"--command", "sudo dnf install ripgrep")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	posted := bodies(srv, 42)
	if len(posted) != 1 {
		t.Fatalf("comments on #42 = %d, want 1", len(posted))
	}
	if want := srv.IssueComments(42)[0]["html_url"].(string) + "\n"; out != want {
		t.Errorf("stdout = %q, want the comment URL %q", out, want)
	}
	got, ok := protocol.ParseQuestion(posted[0])
	if !ok {
		t.Fatalf("not a question:\n%s", posted[0])
	}
	want := protocol.CleanFields(protocol.QuestionFields{
		Phase: "execution", Task: "Task 2", Where: "Task 2 klaar", What: "Twee keuzes",
		Commands: []string{"sudo dnf install ripgrep"},
		Questions: []protocol.Question{
			{Question: "Welke aanpak?", Options: []protocol.Option{{Text: "aanpak A"}, {Text: "aanpak B", Recommended: true}}},
			{Question: "Wanneer weg?", Options: []protocol.Option{{Text: "nu", Recommended: true}, {Text: "later"}, {Text: "nooit"}}},
		},
	})
	if !reflect.DeepEqual(got, want) {
		t.Errorf("parsed = %+v\nwant   = %+v", got, want)
	}
	h, _ := protocol.ParseHeader(posted[0])
	if h.Session != askSession {
		t.Errorf("footer session = %q, want %q", h.Session, askSession)
	}
	if !strings.Contains(posted[0], "De titel") || !strings.Contains(posted[0], dir) {
		t.Errorf("body lacks the title or the worktree %s:\n%s", dir, posted[0])
	}
	if !strings.Contains(posted[0], protocol.Heading("question_where", "nl")) {
		t.Errorf("body is not in the project language nl:\n%s", posted[0])
	}
}

func TestAskCleansOption(t *testing.T) {
	srv, env, _ := askFixture(t)
	code, _, errOut := runAsk(env, askArgs("--question", "Q?", "--option", "kies <sub>dit</sub>", "--option", "B", "--recommended", "a")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	posted := bodies(srv, 42)
	if len(posted) != 1 {
		t.Fatalf("comments = %d, want 1", len(posted))
	}
	got, _ := protocol.ParseQuestion(posted[0])
	// An open <sub> would read as the start of the footer; only the opening tag is escaped.
	const want = "kies &lt;sub&gt;dit</sub>"
	if text := got.Questions[0].Options[0].Text; text != want {
		t.Errorf("posted option = %q, want the cleaned %q", text, want)
	}
}

func TestAskRejectsShape(t *testing.T) {
	q := func(text string, n int, rec ...string) []string {
		out := []string{"--question", text}
		for i := range n {
			out = append(out, "--option", string(rune('A'+i)))
		}
		for _, r := range rec {
			out = append(out, "--recommended", r)
		}
		return out
	}
	join := func(parts ...[]string) []string {
		var out []string
		for _, p := range parts {
			out = append(out, p...)
		}
		return out
	}
	noIssue := []string{"--phase", "p", "--where", "w", "--what", "x"}
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"five questions", askArgs(join(q("1", 2, "a"), q("2", 2, "a"), q("3", 2, "a"), q("4", 2, "a"), q("5", 2, "a"))...), "5 questions, want 1 to 4"},
		{"no question", askArgs(), "0 questions, want 1 to 4"},
		{"one option", askArgs(q("1", 1, "a")...), "question 1: 1 options, want 2 to 6"},
		{"seven options", askArgs(q("1", 7, "a")...), "question 1: 7 options, want 2 to 6"},
		{"option before question", askArgs("--option", "A", "--question", "1", "--option", "B", "--option", "C", "--recommended", "a"), "--option before the first --question"},
		{"recommended before question", askArgs("--recommended", "a", "--question", "1", "--option", "B", "--option", "C", "--recommended", "a"), "--recommended before the first --question"},
		{"two recommended", askArgs(q("1", 3, "a", "b")...), "question 1: 2 times --recommended, want exactly one"},
		{"no recommended", askArgs(q("1", 3)...), "question 1: 0 times --recommended, want exactly one"},
		{"recommended f at three options", askArgs(q("1", 3, "f")...), "question 1: --recommended f points to no option"},
		{"recommended not a letter", askArgs(q("1", 3, "z")...), "question 1: --recommended z points to no option"},
		{"empty option", askArgs("--question", "1", "--option", " ", "--option", "B", "--recommended", "a"), "question 1: an option is empty"},
		{"empty where", join([]string{"--issue", "42", "--phase", "p", "--where", " ", "--what", "x"}, q("1", 2, "a")), "where is empty"},
		{"no issue", join(noIssue, q("1", 2, "a")), "--issue"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, env, _ := askFixture(t)
			code, out, errOut := runAsk(env, tc.args...)
			if code != 1 {
				t.Errorf("exit %d, want 1", code)
			}
			if !strings.Contains(errOut, tc.want) || !strings.HasSuffix(strings.TrimSpace(errOut), "; nothing posted") {
				t.Errorf("stderr = %q, want %q and a '; nothing posted' ending", errOut, tc.want)
			}
			if out != "" || len(srv.Posts) != 0 {
				t.Errorf("stdout %q, %d POSTs; want nothing", out, len(srv.Posts))
			}
		})
	}
	t.Run("no session", func(t *testing.T) {
		for _, session := range []string{"", "not-a-uuid"} {
			srv, env, _ := askFixture(t)
			env.Getenv = func(k string) string {
				return map[string]string{"GH_TOKEN": "tok", "LIGHTHOUSE_CONTROLLER_RUN": session}[k]
			}
			code, _, errOut := runAsk(env, askArgs(oneQuestion...)...)
			if code != 1 || !strings.Contains(errOut, "LIGHTHOUSE_CONTROLLER_RUN") || !strings.Contains(errOut, "nothing posted") || len(srv.Posts) != 0 {
				t.Errorf("session %q: exit %d, stderr %q, %d POSTs", session, code, errOut, len(srv.Posts))
			}
		}
	})
}

func TestAskPostFailsExit1(t *testing.T) {
	srv, env, _ := askFixture(t)
	srv.Fail = map[string]int{"POST /repos/o/r/issues/42/comments": 500}
	code, out, errOut := runAsk(env, askArgs(oneQuestion...)...)
	if code != 1 || out != "" {
		t.Errorf("exit %d, stdout %q; want 1 and nothing", code, out)
	}
	if !strings.HasPrefix(errOut, "lighthouse ask: post failed: ") {
		t.Errorf("stderr = %q, want the 'lighthouse ask: post failed: ' prefix", errOut)
	}
	if n := len(bodies(srv, 42)); n != 0 {
		t.Errorf("%d comments stored, want none", n)
	}
}

func TestAskUnknownIssueExit1(t *testing.T) {
	srv, env, _ := askFixture(t)
	args := append([]string{"--issue", "43"}, askBase[2:]...)
	code, _, errOut := runAsk(env, append(args, oneQuestion...)...)
	if code != 1 || !strings.HasPrefix(errOut, "lighthouse ask: post failed: ") || len(srv.Posts) != 0 {
		t.Errorf("exit %d, stderr %q, %d POSTs", code, errOut, len(srv.Posts))
	}
}

func TestAskNoLighthouseToml(t *testing.T) {
	srv, env, _ := askFixture(t)
	env.Cwd = t.TempDir()
	code, _, errOut := runAsk(env, askArgs(oneQuestion...)...)
	if code != 1 || !strings.Contains(errOut, "lighthouse.toml") || !strings.HasSuffix(strings.TrimSpace(errOut), "; nothing posted") {
		t.Errorf("exit %d, stderr %q; want 1, lighthouse.toml and '; nothing posted'", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}

func TestAskNoToken(t *testing.T) {
	srv, env, _ := askFixture(t)
	env.Getenv = func(k string) string { return map[string]string{"LIGHTHOUSE_CONTROLLER_RUN": askSession}[k] }
	code, _, errOut := runAsk(env, askArgs(oneQuestion...)...)
	if code != 1 || !strings.Contains(errOut, "GH_TOKEN") || len(srv.Posts) != 0 {
		t.Errorf("exit %d, stderr %q, %d POSTs", code, errOut, len(srv.Posts))
	}
}

func TestAskTokenOrder(t *testing.T) {
	for _, tc := range []struct{ gh, github, ghCLI, want string }{
		{"a", "b", "c", "a"}, {"", "b", "c", "b"}, {"", "", "c", "c"},
	} {
		env := askEnv{
			Getenv:        func(k string) string { return map[string]string{"GH_TOKEN": tc.gh, "GITHUB_TOKEN": tc.github}[k] },
			TokenFallback: func(context.Context, string, string) string { return tc.ghCLI },
		}
		o := askOpener(env)
		var got string
		o.open = func(cfg forge.Config) (forge.Forge, error) {
			got = cfg.Token
			return forge.New(cfg.Repo, cfg.Token), nil
		}
		if _, err := o.forRepo(context.Background(), repoconfig.Repo{Slug: "o/r", Kind: "github"}); err != nil || got != tc.want {
			t.Errorf("token(%+v) = %q, %v; want %q", tc, got, err, tc.want)
		}
	}
}

func TestAskDryRunPostsNothing(t *testing.T) {
	srv, env, _ := askFixture(t)
	code, out, errOut := runAsk(env, askArgs(append([]string{"--dry-run"}, oneQuestion...)...)...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
	if _, ok := protocol.ParseQuestion(out); !ok {
		t.Errorf("stdout is not the rendered question:\n%s", out)
	}
}

func TestAskOpensNoDatabase(t *testing.T) {
	_, env, _ := askFixture(t)
	state := os.Getenv("XDG_STATE_HOME")
	if code, _, errOut := runAsk(env, askArgs(oneQuestion...)...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(state, "lighthouse", "lighthouse.db")); !os.IsNotExist(err) {
		t.Errorf("lighthouse.db: stat err = %v, want not exist", err)
	}
}

// A text the controller would not read back as it went in is refused before the post.
func TestAskRefusesUnreadableRoundTrip(t *testing.T) {
	srv, env, _ := askFixture(t)
	what := "eerste regel\n\n**" + protocol.Heading("question_where", "nl") + ":** nog een veld"
	code, _, errOut := runAsk(env, "--issue", "42", "--phase", "p", "--where", "w", "--what", what,
		"--question", "Q", "--option", "A", "--option", "B", "--recommended", "a")
	if code != 1 || !strings.Contains(errOut, "reads back differently") || !strings.HasSuffix(strings.TrimSpace(errOut), "; nothing posted") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}

// run.md points the run at `lighthouse ask --help`: every flag must say there what it takes.
func TestAskHelpDescribesEveryFlag(t *testing.T) {
	srv, env, _ := askFixture(t)
	code, out, errOut := runAsk(env, "--help")
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// Column width and the `[=true|false]` pflag v1.1 prints after a bool flag are pflag's
	// layout, not ask's: compare with the whitespace collapsed and that marker dropped.
	flat := strings.ReplaceAll(strings.Join(strings.Fields(out), " "), "[=true|false]", "")
	for _, want := range []string{
		"--issue int the issue number <N> from the prompt (issue #<N>, controller-run); required",
		"--phase string the phase of the run; required",
		"--task string the task of the run; optional",
		"--where string where the run stands; required",
		"--what string what is going on; required",
		"--question string opens a question; 1 to 4 per call",
		"--option string an option of the last --question; 2 to 6 per question",
		"--recommended string the letter (a-f) of the recommended option of the last --question; exactly once per question",
		"--command stringArray a command the user has to run, put unchanged in the question; optional, repeatable",
		"--dry-run print the question instead of posting it",
	} {
		if !strings.Contains(flat, want) {
			t.Errorf("help lacks %q:\n%s", want, out)
		}
	}
	// #204: ask renders only its fixed parts in the project language; the run writes the rest.
	language := "Write the text of --task, --where, --what, --question and --option in that language; --command stays literal."
	if !strings.Contains(strings.Join(strings.Fields(out), " "), language) {
		t.Errorf("help lacks %q:\n%s", language, out)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}

// A run may call ask from a subdirectory of its worktree: lighthouse.toml is read from the
// top of the git repository, and that top is the worktree in the question.
func TestAskFromSubdirectoryReadsRepoRoot(t *testing.T) {
	srv, env, root := askFixture(t)
	// The body names the root as git reports it, resolved: on macOS t.TempDir() lies under
	// /var, a symlink to /private/var.
	root, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	git := exec.Command("git", "-C", root, "init", "-q")
	if out, err := git.CombinedOutput(); err != nil {
		t.Fatalf("git init: %v\n%s", err, out)
	}
	sub := filepath.Join(root, "internal", "pkg")
	if err := os.MkdirAll(sub, 0o755); err != nil {
		t.Fatal(err)
	}
	env.Cwd = sub
	code, _, errOut := runAsk(env, askArgs(oneQuestion...)...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	posted := bodies(srv, 42)
	if len(posted) != 1 {
		t.Fatalf("comments on #42 = %d, want 1", len(posted))
	}
	if !strings.Contains(posted[0], root) || strings.Contains(posted[0], sub) {
		t.Errorf("body names the worktree %s, want the root %s:\n%s", sub, root, posted[0])
	}
}

// A flag cobra cannot parse ends like every other refusal before the post, with exit 2
// (wrong usage). The reason in the middle is pflag's own wording (v1.1 says "must be an
// integer"), so only ask's frame is pinned.
func TestAskFlagErrorNothingPosted(t *testing.T) {
	const suffix = "; nothing posted\n"
	cases := []struct {
		name   string
		args   []string
		prefix string
	}{
		{"issue not a number", append([]string{"--issue", "abc"}, askBase[2:]...),
			`lighthouse ask: invalid argument "abc" for "--issue" flag: `},
		{"unknown flag", askArgs("--bogus"), "lighthouse ask: unknown flag: --bogus" + suffix},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			srv, env, _ := askFixture(t)
			code, out, errOut := runAsk(env, append(tc.args, oneQuestion...)...)
			if code != 2 || out != "" || !strings.HasPrefix(errOut, tc.prefix) ||
				!strings.HasSuffix(errOut, suffix) || strings.Count(errOut, "\n") != 1 {
				t.Errorf("exit %d, stdout %q, stderr %q; want 2, nothing and one line %q…%q", code, out, errOut, tc.prefix, suffix)
			}
			if len(srv.Posts) != 0 {
				t.Errorf("%d POSTs, want none", len(srv.Posts))
			}
		})
	}
}

// The fallback also serves a GitLab repo without GITLAB_TOKEN, with the kind and host of the
// repo. The ask fixture has no GitLab seam, so the opener is tested directly against the fake
// GitLab; nothing goes to gitlab.com.
func TestAskTokenFallbackForGitLab(t *testing.T) {
	srv := gitlabtest.New(t)
	srv.Login = "lh-bot"
	srv.Project = "g/p"
	var kind, host string
	env := askEnv{
		Getenv: func(string) string { return "" },
		TokenFallback: func(_ context.Context, k, h string) string {
			kind, host = k, h
			if k == "gitlab" {
				return "x"
			}
			return ""
		},
	}
	o := askOpener(env)
	o.gitlabURL = srv.URL()
	var got forge.Config
	realOpen := o.open
	o.open = func(cfg forge.Config) (forge.Forge, error) { got = cfg; return realOpen(cfg) }
	rf, err := o.forRepo(context.Background(), repoconfig.Repo{Slug: "g/p", Kind: "gitlab", Host: "git.example.org"})
	if err != nil {
		t.Fatalf("forRepo = %v", err)
	}
	if got.Token != "x" || got.BaseURL != srv.URL() {
		t.Errorf("Config token %q base %q, want the fallback token and the fake", got.Token, got.BaseURL)
	}
	if kind != "gitlab" || host != "git.example.org" {
		t.Errorf("fallback got kind %q host %q, want gitlab git.example.org", kind, host)
	}
	if who, err := rf.who(); err != nil || who != "lh-bot" {
		t.Errorf("who = %q, %v; the fake refuses a request without a token", who, err)
	}
}

func TestGhAuthTokenWithinGivesUpOnAHangingGh(t *testing.T) {
	stubbin.RequirePOSIX(t, "exec of a long sleep")
	dir := t.TempDir()
	stubbin.MakeScript(t, dir, "gh", "exec sleep 10\n")
	stubbin.Prepend(t, dir)
	start := time.Now()
	got := ghAuthTokenWithin(200 * time.Millisecond)
	if got != "" {
		t.Errorf("token = %q, want none from a hanging gh", got)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %v, want it to give up after the timeout", d)
	}
}

func TestGhAuthTokenWithinReadsTheToken(t *testing.T) {
	dir := t.TempDir()
	stubbin.Make(t, dir, "gh", stubbin.Spec{Stdout: "tok123\n"})
	stubbin.Prepend(t, dir)
	if got := ghAuthTokenWithin(5 * time.Second); got != "tok123" {
		t.Errorf("token = %q, want tok123", got)
	}
}

func TestAskNeedFlag(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{{[]string{"--need", "do"}, "do"}, {[]string{"--need", "decide"}, "decide"}, {nil, "decide"}} {
		srv, env, _ := askFixture(t)
		code, _, errOut := runAsk(env, askArgs(append(tc.args, oneQuestion...)...)...)
		if code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", tc.args, code, errOut)
		}
		got, _ := protocol.ParseQuestion(bodies(srv, 42)[0])
		if protocol.NeedOf(got) != tc.want {
			t.Errorf("%v: need %q, want %q", tc.args, protocol.NeedOf(got), tc.want)
		}
		if has := strings.Contains(bodies(srv, 42)[0], "need: do"); has != (tc.want == "do") {
			t.Errorf("%v: need: do line present = %v", tc.args, has)
		}
	}
	srv, env, _ := askFixture(t)
	code, _, errOut := runAsk(env, askArgs(append([]string{"--need", "foo"}, oneQuestion...)...)...)
	if code != 1 || !strings.Contains(errOut, "--need") || !strings.HasSuffix(strings.TrimSpace(errOut), "nothing posted") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}

// The old values of --need are no alias: each fails with the new value in the error, before any
// call on the forge, so nothing is posted.
func TestAskNeedRejectsOld(t *testing.T) {
	for _, c := range []struct{ old, want string }{{"mind", "decide"}, {"hands", "do"}} {
		srv, env, _ := askFixture(t)
		code, _, errOut := runAsk(env, askArgs(append([]string{"--need", c.old}, oneQuestion...)...)...)
		if code != 1 || !strings.Contains(errOut, "--need "+c.want) || !strings.HasSuffix(strings.TrimSpace(errOut), "nothing posted") {
			t.Errorf("--need %s: exit %d, stderr %q; want 1, --need %s and nothing posted", c.old, code, errOut, c.want)
		}
		if len(srv.Posts) != 0 || srv.Count("/repos/o/r/issues/42") != 0 {
			t.Errorf("--need %s: %d POSTs, %d issue reads; want none", c.old, len(srv.Posts), srv.Count("/repos/o/r/issues/42"))
		}
	}
}

// kindedQuestion is oneQuestion with --kind after it.
func kindedQuestion(kind string) []string {
	return append(append([]string{}, oneQuestion...), "--kind", kind)
}

func TestAskKindSelfPostsNothing(t *testing.T) {
	srv, env, dir := askFixture(t)
	toml := "[forge]\nrepo = \"o/r\"\n\n[project]\nlanguage = \"nl\"\n\n[question_rights]\ntechnical = \"self\"\n"
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	code, _, errOut := runAsk(env, askArgs(kindedQuestion("technical")...)...)
	want := `nothing posted: kind technical is decided by the agent; record it under "Zelf beslist" in the spec`
	if code != 1 || !strings.Contains(errOut, want) {
		t.Errorf("exit %d, stderr %q, want it to contain %q", code, errOut, want)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
	// One self sub-question among others also refuses the whole call.
	args := askArgs(append(kindedQuestion("model"), kindedQuestion("technical")...)...)
	if code, _, errOut := runAsk(env, args...); code != 1 || !strings.Contains(errOut, "kind technical is decided by the agent") {
		t.Errorf("bundle: exit %d, stderr %q", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}

func TestAskKindAskPostsAsBefore(t *testing.T) {
	srv, env, dir := askFixture(t)
	toml := "[forge]\nrepo = \"o/r\"\n\n[project]\nlanguage = \"nl\"\n\n[question_rights]\ntechnical = \"self\"\n"
	if err := os.WriteFile(filepath.Join(dir, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	if code, _, errOut := runAsk(env, askArgs(kindedQuestion("interaction")...)...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	got, ok := protocol.ParseQuestion(bodies(srv, 42)[0])
	if !ok || got.Kind != "interaction" || len(got.Questions) != 1 || len(got.Questions[0].Options) != 2 {
		t.Errorf("parsed %+v (ok %v)", got, ok)
	}
}

// Several kinds in one bundle give mixed; the same kind twice gives that kind.
func TestAskKindBundleHeader(t *testing.T) {
	for _, tc := range []struct{ a, b, want string }{{"model", "interaction", "mixed"}, {"model", "model", "model"}} {
		srv, env, _ := askFixture(t)
		args := askArgs(append(kindedQuestion(tc.a), kindedQuestion(tc.b)...)...)
		if code, _, errOut := runAsk(env, args...); code != 0 {
			t.Fatalf("%v: exit %d, stderr %q", tc, code, errOut)
		}
		if got, _ := protocol.ParseQuestion(bodies(srv, 42)[0]); got.Kind != tc.want || len(got.Questions) != 2 {
			t.Errorf("%v: Kind %q with %d questions, want %q and 2", tc, got.Kind, len(got.Questions), tc.want)
		}
	}
}

func TestAskWithoutKindUnchanged(t *testing.T) {
	srv, env, _ := askFixture(t)
	if code, _, errOut := runAsk(env, askArgs(oneQuestion...)...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	body := bodies(srv, 42)[0]
	if strings.Contains(body, "kind:") {
		t.Errorf("header has a kind line:\n%s", body)
	}
	if got, _ := protocol.ParseQuestion(body); got.Kind != "" {
		t.Errorf("Kind = %q, want empty", got.Kind)
	}
}

func TestAskBadKindUsageError(t *testing.T) {
	srv, env, _ := askFixture(t)
	for _, args := range [][]string{
		kindedQuestion("foo"),
		kindedQuestion("self"),
		append(kindedQuestion("model"), "--kind", "technical"),
		{"--kind", "model"},
	} {
		code, _, errOut := runAsk(env, askArgs(args...)...)
		if code != 1 || !strings.Contains(errOut, "--kind") || !strings.HasSuffix(strings.TrimSpace(errOut), "nothing posted") {
			t.Errorf("%v: exit %d, stderr %q", args, code, errOut)
		}
	}
	if len(srv.Posts) != 0 {
		t.Errorf("%d POSTs, want none", len(srv.Posts))
	}
}
