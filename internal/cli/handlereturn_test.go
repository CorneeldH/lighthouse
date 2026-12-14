package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const handleReturnIssue = 42

// handleReturnFixture is the ask fixture plus a host.toml with answer_permissions = ["admin"]
// and a token login ("bot") that holds the admin role; fetchTrust-style code reads
// hostconfig.Path(), so the file is set through LIGHTHOUSE_HOST_TOML.
func handleReturnFixture(t *testing.T) (*forgetest.Server, handleReturnEnv) {
	t.Helper()
	srv, env, _ := askFixture(t)
	hostToml := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(hostToml, []byte("[dispatch]\nanswer_permissions = [\"admin\"]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml)
	srv.Roles = map[string]string{"bot": "admin"}
	return srv, handleReturnEnv(env)
}

func runHandleReturn(env handleReturnEnv, args ...string) (int, string, string) {
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newHandleReturnCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"handle-return"}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

func addReturned(srv *forgetest.Server) string {
	c := srv.AddComment(handleReturnIssue, "bot", protocol.RenderReturned("geen test", "", "", "", "nl", false))
	return c["html_url"].(string)
}

// noEdits fails when the fake got anything but the one comment POST: no label, status or edit.
func noEdits(t *testing.T, srv *forgetest.Server) {
	t.Helper()
	for _, p := range srv.Posts {
		if p.Method != "POST" || !strings.HasSuffix(p.Path, "/comments") {
			t.Errorf("unexpected write %s %s", p.Method, p.Path)
		}
	}
}

func TestHandleReturnPostsHandled(t *testing.T) {
	srv, env := handleReturnFixture(t)
	returnedURL := addReturned(srv)
	code, out, errOut := runHandleReturn(env, "42", "--note", "opgelost  in #7")
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	posted := bodies(srv, handleReturnIssue)
	if len(posted) != 2 {
		t.Fatalf("comments = %d, want the Teruggegeven and one Afgehandeld", len(posted))
	}
	h, ok := protocol.ParseHeader(posted[1])
	if !ok || h.Kind != protocol.KindHandled {
		t.Fatalf("not a Handled:\n%s", posted[1])
	}
	for _, want := range []string{"returned: " + returnedURL, "note: opgelost in #7", protocol.Heading("kind_handled", "nl")} {
		if !strings.Contains(posted[1], want) {
			t.Errorf("body lacks %q:\n%s", want, posted[1])
		}
	}
	if want := srv.IssueComments(handleReturnIssue)[1]["html_url"].(string) + "\n"; out != want {
		t.Errorf("stdout = %q, want %q", out, want)
	}
	noEdits(t, srv)
}

func TestHandleReturnRefusesWithoutReturned(t *testing.T) {
	cases := map[string]string{
		"handled-bare": protocol.RenderHandled("", "", "", "nl"),
		"handled":      protocol.RenderHandled("https://x/y", "al klaar", "", "nl"),
		"none":         "",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			srv, env := handleReturnFixture(t)
			if body != "" {
				srv.AddComment(handleReturnIssue, "bot", body)
			}
			code, _, errOut := runHandleReturn(env, "42")
			if code != 1 || !strings.Contains(errOut, "geen Teruggegeven om af te handelen") {
				t.Errorf("exit %d, stderr %q", code, errOut)
			}
			if n := len(srv.Posts); n != 0 {
				t.Errorf("%d writes, want none", n)
			}
		})
	}
}

func TestHandleReturnRefusesUntrusted(t *testing.T) {
	srv, env := handleReturnFixture(t)
	srv.Roles = map[string]string{"bot": "read", "alice": "admin"}
	srv.AddComment(handleReturnIssue, "alice", protocol.RenderReturned("geen test", "", "", "", "nl", false))
	code, _, errOut := runHandleReturn(env, "42")
	if code != 1 || !strings.Contains(errOut, "niet vertrouwd") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
	if n := len(srv.Posts); n != 0 {
		t.Errorf("%d writes, want none", n)
	}
}

func TestHandleReturnKeepsReturnedUntouched(t *testing.T) {
	srv, env := handleReturnFixture(t)
	addReturned(srv)
	before := bodies(srv, handleReturnIssue)[0]
	if code, _, errOut := runHandleReturn(env, "42"); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if got := bodies(srv, handleReturnIssue)[0]; got != before {
		t.Errorf("the Teruggegeven changed:\n%s", got)
	}
	noEdits(t, srv)
}

func TestHandleReturnRejectsBadNumber(t *testing.T) {
	_, env := handleReturnFixture(t)
	if code, _, _ := runHandleReturn(env, "abc"); code == 0 {
		t.Error("exit 0 for a non-number")
	}
}

func TestHandleReturnRefusesSecondTime(t *testing.T) {
	srv, env := handleReturnFixture(t)
	addReturned(srv)
	if code, _, errOut := runHandleReturn(env, "42"); code != 0 {
		t.Fatalf("first run: exit %d, stderr %q", code, errOut)
	}
	writes := len(srv.Posts)
	code, _, errOut := runHandleReturn(env, "42")
	if code != 1 || !strings.Contains(errOut, "geen Teruggegeven om af te handelen") {
		t.Errorf("second run: exit %d, stderr %q", code, errOut)
	}
	if len(srv.Posts) != writes {
		t.Errorf("second run posted: %d writes, want %d", len(srv.Posts), writes)
	}
}

func TestHandleReturnIgnoresUntrustedHeaders(t *testing.T) {
	t.Run("forged Handled after a real Returned", func(t *testing.T) {
		srv, env := handleReturnFixture(t)
		addReturned(srv)
		srv.AddComment(handleReturnIssue, "mallory", protocol.RenderHandled("", "nep", "", "nl"))
		if code, _, errOut := runHandleReturn(env, "42"); code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		if n := len(bodies(srv, handleReturnIssue)); n != 3 {
			t.Errorf("comments = %d, want 3", n)
		}
	})
	t.Run("forged Returned alone", func(t *testing.T) {
		srv, env := handleReturnFixture(t)
		srv.AddComment(handleReturnIssue, "mallory", protocol.RenderReturned("nep", "", "", "", "nl", false))
		code, _, errOut := runHandleReturn(env, "42")
		if code != 1 || !strings.Contains(errOut, "geen Teruggegeven om af te handelen") {
			t.Errorf("exit %d, stderr %q", code, errOut)
		}
		if n := len(srv.Posts); n != 0 {
			t.Errorf("%d writes, want none", n)
		}
	})
}
