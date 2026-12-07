package forge

import (
	"context"
	"os"
	"os/exec"
	"strings"
	"time"
)

// CredentialTimeout is the time the whole credential chain of GitLabCredentialToken gets; the
// caller puts it on the context.
const CredentialTimeout = 5 * time.Second

// GitLabCredentialToken asks glab and then git for a token for host ("" is DefaultGitLabHost),
// both through the git credential protocol. The first non-empty password wins; every failure
// (tool missing, exit code, no password, deadline of ctx) gives "". Both steps share ctx, and
// neither may open a prompt.
func GitLabCredentialToken(ctx context.Context, host string) string {
	if host == "" {
		host = DefaultGitLabHost
	}
	in := "protocol=https\nhost=" + host + "\n\n"
	if tok := runCredential(ctx, in, "glab", "auth", "git-credential", "get"); tok != "" {
		return tok
	}
	return runCredential(ctx, in, "git", "-c", "core.askPass=", "-c", "credential.interactive=never", "credential", "fill")
}

// runCredential runs one credential command with stdin and returns its password, or "".
func runCredential(ctx context.Context, stdin, name string, args ...string) string {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.Stdin = strings.NewReader(stdin)
	cmd.Env = append(os.Environ(),
		"GIT_TERMINAL_PROMPT=0", "GIT_ASKPASS=", "SSH_ASKPASS=", "GCM_INTERACTIVE=never")
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return credentialPassword(string(out))
}

// credentialPassword returns the value of the last password= line of out, trimmed, or "".
func credentialPassword(out string) string {
	pw := ""
	for _, line := range strings.Split(out, "\n") {
		if v, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), "password="); ok {
			pw = strings.TrimSpace(v)
		}
	}
	return pw
}
