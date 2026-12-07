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
