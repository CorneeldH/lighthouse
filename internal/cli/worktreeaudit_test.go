package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/fixturesetup"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/prbody"
	"github.com/CorneeldH/lighthouse/internal/scriptcase"
	"github.com/CorneeldH/lighthouse/internal/testpath"
)

const worktreeAuditFixtures = "../../tests/pack/fixtures/scripts/worktree-audit/cases.json"

// TestWorktreeAuditCases replays every case of cases.json, the fixture that worktree_audit.py ran
// against first, through the real command: real git against the setup repo, the forge on a replay
// server (reached as in tests/pack, by the loopback override and a dummy token).
func TestWorktreeAuditCases(t *testing.T) {
	for _, c := range scriptcase.Load(t, worktreeAuditFixtures) {
		t.Run(c.Name, func(t *testing.T) {
			if c.Only != "" && c.Only != "go" {
				t.Skip("not a Go case")
			}
			root := prepareWorktreeAuditCase(t, c)
			// gh is never scripted any more: a call of it fails the case.
			if len(c.Calls) != 0 {
				t.Fatal("a worktree-audit case scripts gh calls")
			}
			code, out, errOut := runWorktreeAuditCase(t, c, root)
			if code != c.Expect.Code {
				t.Errorf("exit code = %d, want %d; stdout %q stderr %q", code, c.Expect.Code, out, errOut)
			}
			checkWorktreeAuditOutput(t, c.Expect, root, out, errOut)
		})
	}
}

// prepareWorktreeAuditCase builds the repository of the case under <tmp>/root, points the config,
// the environment and the forge at it, enters the root and returns it.
func prepareWorktreeAuditCase(t *testing.T, c scriptcase.Case) string {
	t.Helper()
	// The Python runner's root is <tmp>/root: the main checkout's row shows that name.
	// git reports the resolved path, so resolve the temp dir too: on macOS t.TempDir()
	// lies under /var, a symlink to /private/var.
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(tmp, "root")
	if err := os.Mkdir(root, 0o755); err != nil {
		t.Fatal(err)
	}
	fixturesetup.Build(t, root, c.Setup)
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(toml, []byte(fixturesetup.Fill(t, c.Config, root)), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_TOML", toml)
	testpath.SetHome(t, t.TempDir())
	for k, v := range c.Env {
		t.Setenv(k, fixturesetup.Fill(t, v, root))
	}
	t.Chdir(root)
	t.Setenv("GH_TOKEN", "dummy")
	t.Setenv("GITHUB_TOKEN", "")
	t.Setenv(prbody.GitHubAPIURLEnv, scriptcase.ReplayForge(t, fillForgeCalls(t, c.ForgeCalls, root)))
	return root
}

// runWorktreeAuditCase runs worktree-audit with the arguments of the case and returns the exit
// code, stdout and stderr.
func runWorktreeAuditCase(t *testing.T, c scriptcase.Case, root string) (code int, stdout, stderr string) {
	t.Helper()
	env := defaultWorktreeAuditEnv()
	var out, errOut bytes.Buffer
	top := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	top.AddCommand(newWorktreeAuditCommand(env))
	top.SetOut(&out)
	top.SetErr(&errOut)
	args := []string{"worktree-audit"}
	for _, a := range c.Argv {
		args = append(args, fixturesetup.Fill(t, a, root))
	}
	top.SetArgs(args)
	code = execute(top, &errOut)
	return code, out.String(), errOut.String()
}

// checkWorktreeAuditOutput compares stdout and stderr with the expectation of the case.
func checkWorktreeAuditOutput(t *testing.T, exp scriptcase.Expect, root, stdout, stderr string) {
	t.Helper()
	contains := len(exp.StdoutContains)+len(exp.StderrContains) > 0
	if want := nativeRootPaths(fixturesetup.Fill(t, exp.Stdout, root), root); !contains && stdout != want {
		t.Errorf("stdout\n got %q\nwant %q", stdout, want)
	}
	if want := fixturesetup.Fill(t, exp.Stderr, root); !contains && stderr != want {
		t.Errorf("stderr\n got %q\nwant %q", stderr, want)
	}
	for _, want := range exp.StdoutContains {
		if !strings.Contains(stdout, want) {
			t.Errorf("stdout %q lacks %q", stdout, want)
		}
	}
	for _, want := range exp.StderrContains {
		if !strings.Contains(stderr, want) {
			t.Errorf("stderr %q lacks %q", stderr, want)
		}
	}
}

func worktreeAuditToml(t *testing.T, text string) {
	t.Helper()
	postArtefactToml(t, text)
}

// The token goes with every request, so only a loopback API URL is followed: any other value is
// ignored and the real GitHub API is used.
func TestWorktreeAuditForgeFollowsOnlyALoopbackAPIURL(t *testing.T) {
	worktreeAuditToml(t, "[forge]\nrepo = \"o/r\"\n")
	t.Setenv("GH_TOKEN", "dummy")
	for _, tc := range []struct{ name, url, want string }{
		{"loopback", "http://127.0.0.1:9", "http://127.0.0.1:9"},
		{"elsewhere", "https://evil.example.com/api", "https://api.github.com"},
		{"unset", "", "https://api.github.com"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(prbody.GitHubAPIURLEnv, tc.url)

			f, err := defaultWorktreeAuditEnv().Forge()

			if err != nil {
				t.Fatal(err)
			}
			if gh, ok := f.(*forge.GitHub); !ok || gh.BaseURL != tc.want {
				t.Errorf("forge = %#v, want a GitHub with BaseURL %q", f, tc.want)
			}
		})
	}
}

// Someone who is only logged in through `gh auth login` keeps working; without that token too
// the error is a *forge.TokenError.
func TestWorktreeAuditForgeFallsBackToGhAuthToken(t *testing.T) {
	worktreeAuditToml(t, "[forge]\nrepo = \"o/r\"\n")
	none := func(string) string { return "" }

	o := newForgeOpener(none, "")
	o.tokenFallback = func(context.Context, string, string) string { return "from-gh" }
	f, err := worktreeAuditEnvWith(o).Forge()
	if err != nil {
		t.Fatal(err)
	}
	if gh, ok := f.(*forge.GitHub); !ok || gh.Token != "from-gh" {
		t.Errorf("forge = %#v, want a GitHub with the token of gh auth token", f)
	}

	_, err = worktreeAuditEnvWith(newForgeOpener(none, "")).Forge()
	var te *forge.TokenError
	if !errors.As(err, &te) {
		t.Errorf("err = %v, want a *forge.TokenError", err)
	}
}

// A GitLab repo opens a GitLab forge, with the token of GITLAB_TOKEN and never gh's.
func TestWorktreeAuditForgeOpensGitLab(t *testing.T) {
	worktreeAuditToml(t, "[forge]\nkind = \"gitlab\"\nhost = \"git.example.org\"\nrepo = \"g/p\"\n")
	getenv := func(k string) string {
		if k == "GITLAB_TOKEN" {
			return "glpat"
		}
		return ""
	}
	o := newForgeOpener(getenv, "")
	o.tokenFallback = func(context.Context, string, string) string {
		t.Error("gh auth token asked for a GitLab repo")
		return "x"
	}

	f, err := worktreeAuditEnvWith(o).Forge()

	if err != nil {
		t.Fatal(err)
	}
	if f.Kind() != "gitlab" {
		t.Errorf("kind = %q, want gitlab", f.Kind())
	}
}

// nativeRootPaths turns the part after root of every path under root into the native form: the
// fixture writes `{root}/.claude/worktrees/x`, the command prints what git reports, with
// backslashes on Windows. On other systems this changes nothing.
func nativeRootPaths(text, root string) string {
	slash := filepath.ToSlash(root)
	re := regexp.MustCompile(regexp.QuoteMeta(slash) + `(/[^\s"]*)`)
	return re.ReplaceAllStringFunc(text, func(m string) string {
		return root + filepath.FromSlash(strings.TrimPrefix(m, slash))
	})
}

// runAuditJSON replays the case of cases.json with the given name, with --json added to its argv,
// and returns the exit code, stdout with the root replaced by {root}, and stderr.
func runAuditJSON(t *testing.T, name string) (code int, stdout, stderr string) {
	t.Helper()
	return runAuditJSONWith(t, name, func(*scriptcase.Case) {})
}

// runAuditJSONWith is runAuditJSON with tweak applied to the case first.
func runAuditJSONWith(t *testing.T, name string, tweak func(*scriptcase.Case)) (code int, stdout, stderr string) {
	t.Helper()
	for _, c := range scriptcase.Load(t, worktreeAuditFixtures) {
		if c.Name != name {
			continue
		}
		tweak(&c)
		root := prepareWorktreeAuditCase(t, c)
		c.Argv = append(append([]string(nil), c.Argv...), "--json")
		code, out, errOut := runWorktreeAuditCase(t, c, root)
		return code, strings.ReplaceAll(out, root, "{root}"), errOut
	}
	t.Fatalf("no case %q in %s", name, worktreeAuditFixtures)
	return 0, "", ""
}

const (
	auditRowMain = `{"name":"main","local":true,"remote":false,"worktree":"{root}","orphan_dir":null,"pr_number":null,"pr_state":null,` +
		`"unpushed":null,"dirty":null,"last_session":null,"session_id":null,"live":false,"locked":false,"lock_pid":null,"lock_reason":null,"port_block":null,` +
		`"verdict":{"rank":1,"icon":"🔒","text":"never touch","modifiers":[],"safe":false,"label":"🔒 never touch"}}`
	auditRowWorktrees = `{"name":"worktrees","local":false,"remote":false,"worktree":null,"orphan_dir":"{root}/.claude/worktrees/worktrees","pr_number":null,"pr_state":null,` +
		`"unpushed":null,"dirty":null,"last_session":null,"session_id":null,"live":false,"locked":false,"lock_pid":null,"lock_reason":null,"port_block":null,` +
		`"verdict":{"rank":1,"icon":"🔒","text":"never touch","modifiers":[],"safe":false,"label":"🔒 never touch"}}`
	auditRowOpen = `{"name":"feat-open","local":true,"remote":false,"worktree":"{root}/.claude/worktrees/feat-open","orphan_dir":null,"pr_number":12,"pr_state":"open",` +
		`"unpushed":1,"dirty":true,"last_session":null,"session_id":null,"live":false,"locked":false,"lock_pid":null,"lock_reason":null,"port_block":null,` +
		`"verdict":{"rank":3,"icon":"⛔","text":"save first","modifiers":[],"safe":false,"label":"⛔ save first"}}`
	auditRowMerged = `{"name":"issue-9-x","local":true,"remote":false,"worktree":"{root}/.claude/worktrees/issue-9-x","orphan_dir":null,"pr_number":9,"pr_state":"merged",` +
		`"unpushed":1,"dirty":false,"last_session":null,"session_id":null,"live":false,"locked":false,"lock_pid":null,"lock_reason":null,"port_block":"20009",` +
		`"verdict":{"rank":6,"icon":"✅","text":"safe to remove","modifiers":["squash-merge"],"safe":true,"label":"✅ safe to remove [squash-merge]"}}`
	auditRowOrphan = `{"name":"stale-leftover","local":false,"remote":false,"worktree":null,"orphan_dir":"{root}/.claude/worktrees/stale-leftover","pr_number":null,"pr_state":null,` +
		`"unpushed":null,"dirty":null,"last_session":null,"session_id":null,"live":false,"locked":false,"lock_pid":null,"lock_reason":null,"port_block":null,` +
		`"verdict":{"rank":9,"icon":"❓","text":"orphan — manual","modifiers":[],"safe":false,"label":"❓ orphan — manual"}}`
)

// The default view: the cleanup rows with their verdict, in the order of the text table. Every
// field of a row is pinned by a non-zero value in at least one row.
func TestWorktreeAuditJSON(t *testing.T) {
	code, out, errOut := runAuditJSON(t, "test_cleanup_on_a_real_repo")

	want := `{"cleanup":[` + strings.Join([]string{auditRowMain, auditRowWorktrees, auditRowOpen, auditRowMerged, auditRowOrphan}, ",") + "]}\n"
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if out != want {
		t.Errorf("stdout\n got %s\nwant %s", out, want)
	}
}

// Every view flag gives the data of its own view under its own key, and the exit contracts that
// lighthouse-close-issue reads stay as they are with --json.
func TestWorktreeAuditJSONViews(t *testing.T) {
	for _, tc := range []struct {
		name, caseName string
		code           int
		prefix         string
	}{
		{"cleanup", "test_cleanup_on_a_real_repo", 0, `{"cleanup":[`},
		{"sessions empty", "test_missing_sessions_dir_is_no_sessions[command]", 0, `{"sessions":[]}` + "\n"},
		{"origin empty", "test_origin_and_kpi_on_a_real_repo[origin]", 0, `{"origin":[]}` + "\n"},
		{"kpi", "test_origin_and_kpi_on_a_real_repo[kpi]", 0, `{"kpi":{"worktrees":1,"safe":1,"remote_branches":0,"warn":0}}` + "\n"},
		{"only cleanable", "test_main_exitcode[merged pr exits 0]", 0, `{"only":{"branch":"issue-9-x","cleanable":true,"reason":"",`},
		{"only open pr", "test_main_exitcode[open pr exits 1]", 1, `{"only":{"branch":"issue-9-x","cleanable":false,"reason":"`},
		{"only unknown", "test_main_exitcode[unknown branch exits 1]", 1, `{"only":{"branch":"gone","cleanable":false,"reason":"branch gone not found","rows":[],"commands":[]}}` + "\n"},
		{"issue", "test_main_exit_0_with_blocks", 0, `{"issue":{"number":9,"lookup_ok":true,"reason":"","branches":[{"branch":"issue-9-x","cleanable":true,`},
		{"issue lookup failed", "test_main_exit_2_on_failed_lookup", 2, `{"issue":{"number":9,"lookup_ok":false,"reason":"PR lookup for issue #9 failed","branches":[]}}` + "\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runAuditJSON(t, tc.caseName)

			if code != tc.code {
				t.Errorf("exit code = %d, want %d; stdout %q stderr %q", code, tc.code, out, errOut)
			}
			if !strings.HasPrefix(out, tc.prefix) {
				t.Errorf("stdout %q lacks the prefix %q", out, tc.prefix)
			}
			if strings.Count(out, "\n") != 1 || !strings.HasSuffix(out, "\n") {
				t.Errorf("stdout %q is not one line", out)
			}
		})
	}
}

// The commands of a cleanable --only are in the JSON, as in the text, and the own-cwd reason is
// kept: the exit code of --only does not depend on --json.
func TestWorktreeAuditJSONOnlyCarriesRowAndCommands(t *testing.T) {
	code, out, _ := runAuditJSON(t, "test_main_exitcode[merged pr exits 0]")

	want := `{"only":{"branch":"issue-9-x","cleanable":true,"reason":"","rows":[` + strings.ReplaceAll(auditRowMerged, `"port_block":"20009"`, `"port_block":null`) +
		`],"commands":["git worktree remove \"{root}/.claude/worktrees/issue-9-x\"","git branch -D issue-9-x"]}}` + "\n"
	if code != 0 || out != want {
		t.Errorf("exit %d, stdout\n got %s\nwant %s", code, out, want)
	}
}

// Wrong combinations stay an error with --json, and print no JSON.
func TestWorktreeAuditJSONKeepsFlagErrors(t *testing.T) {
	for _, argv := range [][]string{{"--json", "--cleanup", "--sessions"}, {"--json", "--issue", "x"}} {
		top := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
		top.AddCommand(newWorktreeAuditCommand(worktreeAuditEnvWith(newForgeOpener(func(string) string { return "" }, ""))))
		var out, errOut bytes.Buffer
		top.SetOut(&out)
		top.SetErr(&errOut)
		top.SetArgs(append([]string{"worktree-audit"}, argv...))

		code := execute(top, &errOut)

		if code != 2 || out.Len() != 0 {
			t.Errorf("%v: exit %d, stdout %q, stderr %q; want exit 2 and no stdout", argv, code, out.String(), errOut.String())
		}
	}
}
