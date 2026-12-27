package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

// srTestName is the one name on the list of the guard fixture; srTestHome a home path the seed
// rule home-path hits.
const (
	srTestName = "Globex"
	srTestHome = "/home/annsmith"
)

// srGuardProject is a git repo for Acme/widgets with the sensitive-refs component written as
// components (nil: no components.toml), the seed pattern config, and a name list holding
// srTestName when list is true. The host directory is a temp dir; no CI secret is set.
func srGuardProject(t *testing.T, components *string, list bool) string {
	t.Helper()
	dir := gateProject(t)
	toml := "[project]\nlanguage = \"en\"\n\n[forge]\nkind = \"github\"\nrepo = \"Acme/widgets\"\n\n" +
		"[paths]\nspecs = \".lighthouse/work/specs\"\n"
	srWrite(t, filepath.Join(dir, "lighthouse.toml"), toml)
	srWrite(t, filepath.Join(dir, ".gitignore"), ".lighthouse/work/\n")
	if components != nil {
		srWrite(t, filepath.Join(dir, ".lighthouse", "components.toml"), *components)
	}
	srWrite(t, filepath.Join(dir, srConfigFile), sensitiverefs.SeedConfig)
	host := t.TempDir()
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(host, "host.toml"))
	t.Setenv(srSecretEnv, "")
	// Not a controller run, whatever runs the tests: the guard reads the host list.
	t.Setenv("LIGHTHOUSE_STATE_DIR", "")
	t.Setenv("LIGHTHOUSE_CONTROLLER_RUN", "")
	if list {
		srWrite(t, sensitiverefs.ListPath(host, "Acme/widgets"), "client: "+srTestName+"\n")
	}
	return dir
}

// srTestEnv is the environment of a forge opener in these tests: the process environment for the
// LIGHTHOUSE_ variables and HOME (the guard reads those through it), "tok" for every token.
func srTestEnv(k string) string {
	if strings.HasPrefix(k, "LIGHTHOUSE_") || k == "HOME" {
		return os.Getenv(k)
	}
	return "tok"
}

func srStand(s string) *string {
	v := "[components]\n\"sensitive-refs\" = \"" + s + "\"\n"
	return &v
}

// srServer is a fake GitHub with issue 7 and its (empty) comments.
func srServer(t *testing.T) *forgetest.Server {
	t.Helper()
	srv := forgetest.New(t)
	srv.Issues = map[int]map[string]any{7: {"number": 7, "title": "T", "state": "open"}}
	srv.Comments = map[int][]map[string]any{7: {}}
	return srv
}

// srForgeRun runs `lighthouse forge args...` in project against srv through the real opener, so
// forgeConfig picks the guard.
func srForgeRun(srv *forgetest.Server, project string, args ...string) (code int, stdout, stderr string) {
	return srForgeRunEnv(srv, project, srTestEnv, args...)
}

// srForgeRunEnv is srForgeRun with the opener's environment getenv.
func srForgeRunEnv(srv *forgetest.Server, project string, getenv func(string) string, args ...string) (code int, stdout, stderr string) {
	o := newForgeOpener(getenv, srv.URL())
	env := &forgeEnv{
		open:   forgeOpenFrom(o, project),
		branch: func() (string, error) { return "issue-7-x", nil },
		repo:   func() (repoconfig.Repo, error) { return repoconfig.Load(project) },
		getenv: getenv,
	}
	return runForgeEnv(env, args...)
}

// srPostArtefactRun runs `lighthouse post-artefact 7 <spec>` in project against srv, with a
// work file spec holding text.
func srPostArtefactRun(t *testing.T, srv *forgetest.Server, project, text string) (code int, stdout, stderr string) {
	t.Helper()
	spec := filepath.Join(project, ".lighthouse", "work", "specs", "s.md")
	srWrite(t, spec, text)
	t.Setenv("LIGHTHOUSE_TOML", filepath.Join(project, "lighthouse.toml"))
	env := postArtefactEnvWith(newForgeOpener(srTestEnv, srv.URL()))
	var out, errOut bytes.Buffer
	top := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	top.AddCommand(newPostArtefactCommand(env))
	top.SetOut(&out)
	top.SetErr(&errOut)
	top.SetArgs([]string{"post-artefact", "7", spec})
	code = execute(top, &errOut)
	return code, out.String(), errOut.String()
}

// srRefused fails unless a command exited non-zero after the check refused it, srv got no write
// (with total: no request at all), and stdout and stderr hold none of leaks.
func srRefused(t *testing.T, srv *forgetest.Server, total bool, code int, out, errOut string, leaks ...string) {
	t.Helper()
	if code == 0 || !strings.Contains(errOut, "sensitive-reference check") {
		t.Errorf("code %d stderr %q, want a refusal by the check", code, errOut)
	}
	if len(srv.Posts) != 0 {
		t.Errorf("writes = %v, want none", srv.Posts)
	}
	if total && srv.Total() != 0 {
		t.Errorf("requests = %d, want 0", srv.Total())
	}
	for _, leak := range leaks {
		if strings.Contains(out+errOut, leak) {
			t.Errorf("output shows %q: stdout %q stderr %q", leak, out, errOut)
		}
	}
}

// Classification: io. Fails when a forge write or post-artefact with a listed name in its text
// reaches the forge, exits 0, or shows the name on stdout or stderr.
func TestGuard_IssueCommentPRPostArtefactRefuseHit(t *testing.T) {
	cases := []struct {
		name string
		run  func(t *testing.T, srv *forgetest.Server, project string) (int, string, string)
		// total: the command sends no request at all; else only no write.
		total bool
	}{
		{"issue create", func(t *testing.T, srv *forgetest.Server, p string) (int, string, string) {
			return srForgeRun(srv, p, "issue", "create", "--title", "For "+srTestName, "--body-file", bodyFile(t, "plain\n"))
		}, true},
		{"issue comment", func(t *testing.T, srv *forgetest.Server, p string) (int, string, string) {
			return srForgeRun(srv, p, "issue", "comment", "7", "--body-file", bodyFile(t, "line one\nask "+srTestName+"\n"))
		}, true},
		{"pr create", func(t *testing.T, srv *forgetest.Server, p string) (int, string, string) {
			return srForgeRun(srv, p, "pr", "create", "--title", srTestName+" fix", "--body-file", bodyFile(t, "pb\n"))
		}, true},
		{"post-artefact", func(t *testing.T, srv *forgetest.Server, p string) (int, string, string) {
			return srPostArtefactRun(t, srv, p, "# Spec\n\nFor "+srTestName+".\n")
		}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := srGuardProject(t, srStand("on"), true)
			srv := srServer(t)
			code, out, errOut := tc.run(t, srv, project)
			srRefused(t, srv, tc.total, code, out, errOut, srTestName)
		})
	}
}

// Classification: io. Fails when a write goes out while the name list is missing.
func TestGuard_CouldNotCheckRefusesWrite(t *testing.T) {
	project := srGuardProject(t, srStand("on"), false)
	srv := srServer(t)
	code, out, errOut := srForgeRun(srv, project, "issue", "comment", "7", "--body-file", bodyFile(t, "harmless\n"))
	if code == 0 || srv.Total() != 0 {
		t.Errorf("code %d, requests %d; want a refusal and 0 requests", code, srv.Total())
	}
	if !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "name list missing") {
		t.Errorf("stderr %q, want COULD NOT CHECK naming the missing list", errOut)
	}
	if out != "" {
		t.Errorf("stdout %q, want empty", out)
	}
}

// Classification: io. Fails when a repo without the component explicitly on gets any change:
// the same write must reach the forge byte for byte as in a repo without components.toml.
func TestGuard_ComponentOffChangesNothing(t *testing.T) {
	bad := "[components\n"
	cases := map[string]*string{
		"no file":       nil,
		"off":           srStand("off"),
		"log":           srStand("log"),
		"not named":     func() *string { v := "level = \"strict\"\n[components]\n\"other\" = \"on\"\n"; return &v }(),
		"unreadable":    &bad,
		"level only on": func() *string { v := "level = \"on\"\n"; return &v }(),
	}
	body := "for " + srTestName + " at " + srTestHome + "/x\n"
	var want []forgetest.Post
	for _, name := range []string{"no file", "off", "log", "not named", "unreadable", "level only on"} {
		t.Run(name, func(t *testing.T) {
			project := srGuardProject(t, cases[name], false)
			srv := srServer(t)
			code, _, errOut := srForgeRun(srv, project, "issue", "comment", "7", "--body-file", bodyFile(t, body))
			if code != 0 {
				t.Fatalf("code %d stderr %q, want the write to go out", code, errOut)
			}
			if want == nil {
				want = srv.Posts
				if len(want) != 1 || want[0].Body["body"] != body {
					t.Fatalf("posts = %v, want one comment with the body", want)
				}
				return
			}
			if !reflect.DeepEqual(srv.Posts, want) {
				t.Errorf("posts = %v, want %v", srv.Posts, want)
			}
		})
	}
}

// srGuardOn is the guard of a fixture project with the component on and the list present.
func srGuardOn(t *testing.T) forge.Guard {
	t.Helper()
	project := srGuardProject(t, srStand("on"), true)
	g := sensitiveRefsGuard(project, "Acme/widgets", os.Getenv)
	if g == nil {
		t.Fatal("no guard with the component on")
	}
	return g
}

func srCheck(g forge.Guard, ctx context.Context, protocol bool, body string) error {
	return g.Check(ctx, forge.GuardCtx{Method: "CreateComment", Protocol: protocol, ExemptValues: exemptOf(ctx)},
		[]forge.GuardField{{Name: "comment", Text: body}})
}

// exemptOf reads the exempt values the way the decorator does, by a guarded write.
func exemptOf(ctx context.Context) []string {
	var got []string
	f := forge.Guarded(nopForge{}, guardFunc(func(_ context.Context, c forge.GuardCtx, _ []forge.GuardField) error {
		got = c.ExemptValues
		return nil
	}))
	_, _ = f.CreateComment(ctx, 1, "x")
	return got
}

type guardFunc func(context.Context, forge.GuardCtx, []forge.GuardField) error

func (g guardFunc) Check(ctx context.Context, c forge.GuardCtx, fs []forge.GuardField) error {
	return g(ctx, c, fs)
}

type nopForge struct{ forge.Forge }

func (nopForge) CreateComment(context.Context, int, string) (protocol.Comment, error) {
	return protocol.Comment{}, nil
}

// Classification: logic. Fails when the exemptions of a protocol comment are missing (worktree
// and transcript values the caller marks exempt hit the home-path rule), when they reach beyond
// those values or lines (another line, or the name check), or when a plain comment gets them.
func TestGuard_ProtocolCommentExemptions(t *testing.T) {
	g := srGuardOn(t)
	ws := srTestHome + "/.kenn/forge/worktrees/acme/issue-7-x"
	transcript := "http://av.test/s?dir=" + srTestHome + "/abc"
	started := protocol.RenderStarted(protocol.Started{Session: "abc", Worktree: ws, Command: "/lighthouse-start-issue 7",
		Start: "2026-12-27T10:00:00Z", Branch: "issue-7-x"}, "en")
	returned := protocol.RenderReturned("silent", "abc", transcript, "", "en", false)
	command := "/lighthouse-review-spec " + ws + "/spec.md"
	handoff := func(command string) string {
		return protocol.RenderStarted(protocol.Started{Session: "abc", Worktree: ws, Command: command,
			Start: "2026-12-27T10:00:00Z", Branch: "issue-7-x"}, "en")
	}
	nameCommand := "/lighthouse-review-spec " + ws + "/" + srTestName + ".md"
	exempt := forge.WithGuardExempt(context.Background(), ws, transcript)
	cases := []struct {
		name     string
		ctx      context.Context
		protocol bool
		body     string
		want     string // "" is allowed
	}{
		{"started, worktree exempt", exempt, true, started, ""},
		{"started, worktree not exempt", context.Background(), true, started, "comment:3: home-path"},
		{"started as plain comment", exempt, false, started, "comment:3: home-path"},
		{"returned, transcript exempt", exempt, true, returned, ""},
		{"returned, transcript not exempt", context.Background(), true, returned, "comment:4: home-path"},
		{"returned, name in reason", exempt, true,
			protocol.RenderReturned("ask "+srTestName, "abc", transcript, "", "en", false), "comment:2: client"},
		{"returned, home path in reason", exempt, true,
			protocol.RenderReturned("see "+ws, "abc", transcript, "", "en", false), "comment:2: home-path"},
		{"handoff, command exempt", forge.WithGuardExempt(context.Background(), ws, command), true, handoff(command), ""},
		{"handoff, command not exempt", exempt, true, handoff(command), "comment:4: home-path"},
		{"handoff, name in the relocated tail", forge.WithGuardExempt(context.Background(), ws, nameCommand), true,
			handoff(nameCommand), "comment:4: client"},
		{"started, name in worktree", forge.WithGuardExempt(context.Background(), "/w/"+srTestName), true,
			protocol.RenderStarted(protocol.Started{Session: "abc", Worktree: "/w/" + srTestName, Command: "c", Start: "s"}, "en"),
			"comment:3: client"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := srCheck(g, tc.ctx, tc.protocol, tc.body)
			if tc.want == "" {
				if err != nil {
					t.Fatalf("refused: %v", err)
				}
				return
			}
			var re *forge.RefusedError
			if !errors.As(err, &re) || re.Detail != tc.want {
				t.Fatalf("err = %v, want a refusal with detail %q", err, tc.want)
			}
		})
	}
}

// Classification: logic. Fails when a worktree line under the [worktree] root of the repo is
// not exempt without a caller value, or when a path that only starts like the root is.
func TestGuard_ProtocolWorktreeUnderRoot(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	srWrite(t, filepath.Join(project, "lighthouse.toml"),
		"[project]\nlanguage = \"en\"\n[forge]\nrepo = \"Acme/widgets\"\n[worktree]\nroot = \""+srTestHome+"/wt\"\n")
	g := sensitiveRefsGuard(project, "Acme/widgets", os.Getenv)
	body := func(wt string) string {
		return protocol.RenderStarted(protocol.Started{Session: "abc", Worktree: wt, Command: "c", Start: "s"}, "en")
	}
	if err := srCheck(g, context.Background(), true, body(srTestHome+"/wt/issue-7-x")); err != nil {
		t.Errorf("worktree under the root refused: %v", err)
	}
	// A value with whitespace is no single path: an agent could hang a pattern hit behind the root.
	for _, wt := range []string{srTestHome + "/wt-old/issue-7-x", srTestHome + "/wt/../x", srTestHome + "/wt/x 10.1.2.3"} {
		if err := srCheck(g, context.Background(), true, body(wt)); err == nil {
			t.Errorf("worktree %q outside the root, or not one path, allowed", wt)
		}
	}
}

// Classification: io. Fails when a refusal shows the value, the line or a path with a name on
// stdout or stderr, for a hit in a label, a title and a body, and for COULD NOT CHECK with an
// unreadable list.
func TestGuard_RefusalLeaksNoValue(t *testing.T) {
	secretLine := "token at " + srTestHome + "/" + srTestName
	cases := []struct {
		name string
		args func(t *testing.T) []string
	}{
		{"label", func(t *testing.T) []string {
			return []string{"issue", "create", "--title", "T", "--body-file", bodyFile(t, "b\n"), "--label", srTestName}
		}},
		{"title", func(t *testing.T) []string {
			return []string{"issue", "create", "--title", secretLine, "--body-file", bodyFile(t, "b\n")}
		}},
		{"body", func(t *testing.T) []string {
			return []string{"issue", "comment", "7", "--body-file", bodyFile(t, "ok\n"+secretLine+"\n")}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			project := srGuardProject(t, srStand("on"), true)
			srv := srServer(t)
			code, out, errOut := srForgeRun(srv, project, tc.args(t)...)
			srRefused(t, srv, true, code, out, errOut, srTestName, srTestHome, secretLine)
		})
	}
	t.Run("unreadable list", func(t *testing.T) {
		project := srGuardProject(t, srStand("on"), false)
		host := filepath.Dir(os.Getenv("LIGHTHOUSE_HOST_TOML"))
		listDir := filepath.Join(host, "sensitive-refs")
		// A directory where the list file belongs: it exists but cannot be read as a file.
		if err := os.MkdirAll(sensitiverefs.ListPath(host, "Acme/widgets"), 0o755); err != nil {
			t.Fatal(err)
		}
		srv := srServer(t)
		code, _, errOut := srForgeRun(srv, project, "issue", "comment", "7", "--body-file", bodyFile(t, "x\n"))
		if code == 0 || srv.Total() != 0 || !strings.Contains(errOut, "COULD NOT CHECK — name list unreadable") {
			t.Fatalf("code %d, requests %d, stderr %q; want COULD NOT CHECK for an unreadable list", code, srv.Total(), errOut)
		}
		if strings.Contains(errOut, listDir) || strings.Contains(errOut, "Acme__widgets") {
			t.Errorf("stderr %q shows the path of the list", errOut)
		}
	})
}

// Classification: logic. Fails when a list that appears after a COULD NOT CHECK is not used by
// the same guard: a failed load must not be remembered.
func TestGuard_FailedLoadIsNotRemembered(t *testing.T) {
	project := srGuardProject(t, srStand("on"), false)
	g := sensitiveRefsGuard(project, "Acme/widgets", os.Getenv)
	if err := srCheck(g, context.Background(), false, "x"); err == nil || !strings.Contains(err.Error(), "COULD NOT CHECK") {
		t.Fatalf("err = %v, want COULD NOT CHECK", err)
	}
	host := filepath.Dir(os.Getenv("LIGHTHOUSE_HOST_TOML"))
	srWrite(t, sensitiverefs.ListPath(host, "Acme/widgets"), "client: "+srTestName+"\n")
	if err := srCheck(g, context.Background(), false, "plain"); err != nil {
		t.Errorf("after the list appeared: %v, want allowed", err)
	}
	if err := srCheck(g, context.Background(), false, srTestName); err == nil {
		t.Error("after the list appeared: the name is allowed")
	}
}

// Classification: logic. Fails when sensitiveRefsGuard builds a guard for an empty root.
func TestGuard_EmptyRootNoGuard(t *testing.T) {
	if g := sensitiveRefsGuard("", "Acme/widgets", os.Getenv); g != nil {
		t.Errorf("guard = %v, want nil", g)
	}
}

// Classification: logic. Fails when the guard hides the GitHub client from the EnrichMemo
// assert of forRepo, so a tick with the guard set loses its enrichment memo.
func TestGuard_EnrichMemoSurvivesGuard(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	repo, err := repoconfig.Load(project)
	if err != nil {
		t.Fatal(err)
	}
	o := newForgeOpener(srTestEnv, "http://127.0.0.1:9")
	o.enrichMemo = true
	var raw forge.Forge
	o.open = func(cfg forge.Config) (forge.Forge, error) {
		f, err := forge.Open(cfg)
		raw = f
		return f, err
	}
	rf, err := o.forRepo(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	gh, ok := raw.(*forge.GitHub)
	if !ok || !gh.EnrichMemo {
		t.Errorf("opened forge = %T, EnrichMemo set: %v; want a GitHub with EnrichMemo", raw, ok && gh.EnrichMemo)
	}
	if _, bare := rf.Forge.(*forge.GitHub); bare {
		t.Error("forRepo returned the bare GitHub: the guard is not applied")
	}
	if _, err := rf.CreateComment(context.Background(), 7, srTestName); err == nil {
		t.Error("the guarded forge let the name through")
	}
}
