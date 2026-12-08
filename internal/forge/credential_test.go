package forge

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

func credCtx(t *testing.T) context.Context {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), CredentialTimeout)
	t.Cleanup(cancel)
	return ctx
}

// stubs installs glab and git stubs; an empty script makes glab a "not found" (exit 127), so a
// real glab behind sleep's directory on PATH never takes part.
func stubs(t *testing.T, glab, git string) string {
	t.Helper()
	stubbin.RequirePOSIX(t, "credential stubs")
	dir := t.TempDir()
	if glab == "" {
		glab = "exit 127"
	}
	stubbin.MakeScript(t, dir, "glab", glab)
	if git != "" {
		stubbin.MakeScript(t, dir, "git", git)
	}
	stubbin.Only(t, dir, "sleep", "cat")
	return dir
}

func TestCredentialPassword(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"plain", "protocol=https\nhost=h\nusername=oauth2\npassword=tok\n", "tok"},
		{"crlf", "password=tok\r\n", "tok"},
		{"empty", "password=\n", ""},
		{"absent", "username=u\n", ""},
		{"last wins", "password=a\npassword=b\n", "b"},
	}
	for _, tt := range tests {
		if got := credentialPassword(tt.in); got != tt.want {
			t.Errorf("%s: credentialPassword(%q) = %q, want %q", tt.name, tt.in, got, tt.want)
		}
	}
}

func TestGitLabCredentialTokenFromGlab(t *testing.T) {
	stubs(t, "echo password=from-glab", "echo password=from-git")
	if got := GitLabCredentialToken(credCtx(t), "gitlab.com"); got != "from-glab" {
		t.Errorf("got %q, want from-glab", got)
	}
}

func TestGitLabCredentialTokenFallsThroughToGit(t *testing.T) {
	stubs(t, "exit 1", "echo password=from-git")
	if got := GitLabCredentialToken(credCtx(t), "gitlab.com"); got != "from-git" {
		t.Errorf("got %q, want from-git", got)
	}
}

func TestGitLabCredentialTokenWithoutGlab(t *testing.T) {
	stubs(t, "", "echo password=from-git")
	if got := GitLabCredentialToken(credCtx(t), "gitlab.com"); got != "from-git" {
		t.Errorf("got %q, want from-git", got)
	}
}

func TestGitLabCredentialTokenNone(t *testing.T) {
	stubs(t, "exit 1", "exit 1")
	if got := GitLabCredentialToken(credCtx(t), "gitlab.com"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
}

func TestGitLabCredentialTokenEmptyPasswordIsNoToken(t *testing.T) {
	stubs(t, "echo password=", "echo password=from-git")
	if got := GitLabCredentialToken(credCtx(t), "gitlab.com"); got != "from-git" {
		t.Errorf("got %q, want from-git", got)
	}
}

// Fails if a helper may open a prompt (VS Code askpass, GCM) or gets other input than the host.
func TestGitLabCredentialTokenInputAndEnv(t *testing.T) {
	stubbin.RequirePOSIX(t, "credential stubs")
	out := t.TempDir()
	gitOut := filepath.Join(out, "git.txt")
	glabOut := filepath.Join(out, "glab.txt")
	rec := func(file string) string {
		return `{ echo "ARGS=$*"; cat; echo "ENV=GIT_TERMINAL_PROMPT=$GIT_TERMINAL_PROMPT GIT_ASKPASS=[$GIT_ASKPASS] SSH_ASKPASS=[$SSH_ASKPASS] GCM_INTERACTIVE=$GCM_INTERACTIVE"; } > ` + stubbin.Quote(file) + "\nexit 1\n"
	}
	dir := t.TempDir()
	stubbin.MakeScript(t, dir, "glab", rec(glabOut))
	stubbin.MakeScript(t, dir, "git", rec(gitOut))
	stubbin.Only(t, dir, "sleep", "cat")
	t.Setenv("GIT_ASKPASS", "/vscode/askpass.sh")
	t.Setenv("SSH_ASKPASS", "/x")

	GitLabCredentialToken(credCtx(t), "")
	env := "ENV=GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=[] SSH_ASKPASS=[] GCM_INTERACTIVE=never\n"
	check := func(file, want string) {
		t.Helper()
		b, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		if string(b) != want {
			t.Errorf("%s = %q, want %q", filepath.Base(file), b, want)
		}
	}
	check(gitOut, "ARGS=-c core.askPass= -c credential.interactive=never credential fill\nprotocol=https\nhost=gitlab.com\n\n"+env)
	check(glabOut, "ARGS=auth git-credential get\nprotocol=https\nhost=gitlab.com\n\n"+env)

	GitLabCredentialToken(credCtx(t), "git.example.org")
	check(glabOut, "ARGS=auth git-credential get\nprotocol=https\nhost=git.example.org\n\n"+env)
}

// Fails if glab and git each get their own 5 s: one context covers the whole chain.
func TestGitLabCredentialTokenSharesOneDeadline(t *testing.T) {
	dir := t.TempDir()
	mg, mt := filepath.Join(dir, "glab.ran"), filepath.Join(dir, "git.ran")
	stubs(t, ": > "+stubbin.Quote(mg)+"; exec sleep 10", ": > "+stubbin.Quote(mt)+"; exec sleep 10")
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	start := time.Now()
	if got := GitLabCredentialToken(ctx, "gitlab.com"); got != "" {
		t.Errorf("got %q, want empty", got)
	}
	if d := time.Since(start); d > 3*time.Second {
		t.Errorf("took %v, want under 3s", d)
	}
	if _, err := os.Stat(mg); err != nil {
		t.Errorf("glab stub did not run: %v", err)
	}
}
