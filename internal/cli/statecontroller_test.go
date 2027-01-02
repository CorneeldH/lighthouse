package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/boardstart"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

// weekEnd is the measured reset: ahead of the clock the command reads.
var weekEnd = time.Now().Add(48 * time.Hour).UTC().Truncate(time.Second)

// controllerServer is stateServer with issue 7 on To do and the token login bot as role.
func controllerServer(t *testing.T, role string) *forgetest.Server {
	t.Helper()
	host := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(host, []byte("[dispatch]\nanswer_permissions = [\"admin\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", host)
	srv := stateServer(t, nil, "opt-todo", "To do")
	srv.Login = "bot"
	srv.Roles = map[string]string{"bot": role}
	return srv
}

// runController runs `state controller 7 args...` with weekEnd as the measured reset.
func runController(srv *forgetest.Server, args ...string) (int, string, string) {
	return runControllerAt(srv, weekEnd, append([]string{"7"}, args...)...)
}

func runControllerAt(srv *forgetest.Server, reset time.Time, args ...string) (int, string, string) {
	o := newForgeOpener(func(string) string { return "" }, srv.URL())
	o.tokenFallback = func(context.Context, string, string) string { return "gh-token" }
	env := issuestate.Env{Config: boardstart.LoadConfig, Forge: forgeOpenWith(o, loadRepoAtConfigPath)}
	cmd := newStateControllerCommand(newInboxEnv(o, env), func() time.Time { return reset })
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	return execute(cmd, &errOut), out.String(), errOut.String()
}

// choice is the after_week choice the tick would read from the comments of issue 7.
func choice(srv *forgetest.Server) (waitdate.AfterWeek, bool) {
	var all []protocol.Comment
	for _, body := range bodies(srv, 7) {
		all = append(all, protocol.Comment{Body: body, CreatedAt: time.Now().UTC().Format(time.RFC3339)})
	}
	return waitdate.CurrentAfterWeek(all)
}

// assertHandover checks the choice the tick would read (until weekEnd when it waits) and the one
// status set.
func assertHandover(t *testing.T, srv *forgetest.Server, wantWaits bool, option string) {
	t.Helper()
	w, waits := choice(srv)
	if waits != wantWaits || waits && !w.Reset.Equal(weekEnd) {
		t.Errorf("choice = %+v, %v; want waits %v until %v", w, waits, wantWaits, weekEnd)
	}
	if len(srv.StatusSets) != 1 || srv.StatusSets[0]["option"] != option {
		t.Errorf("status sets = %v, want one %s", srv.StatusSets, option)
	}
}

// Red when a mode sets the wrong status, forgets the marker, or leaves an earlier choice standing.
func TestStateControllerOnBoard(t *testing.T) {
	for _, tc := range []struct {
		name    string
		earlier bool
		args    []string
		option  string
		waits   bool
		added   int
	}{
		{"after the week", false, []string{"--after-week"}, "opt-ctrl", true, 1},
		{"directly", false, nil, "opt-ctrl", false, 0},
		{"directly after an earlier choice", true, nil, "opt-ctrl", false, 1},
		{"back to To do", true, []string{"--withdraw"}, "opt-todo", false, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, "", true)
			srv := controllerServer(t, "admin")
			if tc.earlier {
				srv.AddComment(7, "bot", waitdate.RenderAfterWeek(weekEnd))
			}
			before := len(bodies(srv, 7))
			code, _, errOut := runController(srv, tc.args...)
			if code != 0 {
				t.Fatalf("exit %d, stderr %q", code, errOut)
			}
			if got := len(bodies(srv, 7)) - before; got != tc.added {
				t.Errorf("%d new comments, want %d", got, tc.added)
			}
			assertHandover(t, srv, tc.waits, tc.option)
		})
	}
}

// Red when label mode sets no Controller label or posts no marker.
func TestStateControllerInLabelMode(t *testing.T) {
	stateToml(t, "status = \"labels\"\n", false)
	srv := controllerServer(t, "admin")
	srv.BoardNodes = nil
	code, out, errOut := runController(srv, "--after-week")
	if code != 0 || !strings.Contains(out, "#7 Controller, after the week") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if _, waits := choice(srv); !waits {
		t.Error("no after_week choice on the issue")
	}
	writes := stateWrites(srv)
	if !slices.ContainsFunc(writes, func(w string) bool {
		return strings.Contains(w, "/issues/7/labels") || strings.HasSuffix(w, "/issues/7")
	}) {
		t.Errorf("no label write in %v", writes)
	}
}

// Red when a refused call writes anything: an unread choice would let the tick start at once.
func TestStateControllerRefusesBeforeAnyWrite(t *testing.T) {
	for _, tc := range []struct {
		name, role, want string
		change           func(*forgetest.Server)
	}{
		{"untrusted login", "write", "not trusted", func(*forgetest.Server) {}},
		{"active blocker off the board", "admin", "blocked by", func(s *forgetest.Server) {
			s.BoardNodes = nil
			s.BlockedBy[7] = []map[string]any{{"number": 5, "state": "open"}}
		}},
		{"closed issue", "admin", "#7 is closed", func(s *forgetest.Server) { s.Issues[7]["state"] = "closed" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, "", true)
			srv := controllerServer(t, tc.role)
			tc.change(srv)
			code, _, errOut := runController(srv, "--after-week")
			if code != 1 || !strings.Contains(errOut, tc.want) {
				t.Errorf("exit %d, stderr %q; want 1 and %q", code, errOut, tc.want)
			}
			if w := stateWrites(srv); len(w) != 0 || len(srv.StatusSets) != 0 {
				t.Errorf("writes %v, status sets %v; want none", w, srv.StatusSets)
			}
		})
	}
}

// Red when a reset that already passed is stored: the tick would start the issue a week early.
func TestStateControllerDropsAPassedReset(t *testing.T) {
	stateToml(t, "", true)
	srv := controllerServer(t, "admin")
	code, out, errOut := runControllerAt(srv, time.Now().Add(-time.Minute), "7", "--after-week")
	if code != 0 || !strings.Contains(out, "not measured yet") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if w, waits := choice(srv); !waits || !w.Reset.IsZero() {
		t.Errorf("choice = %+v, %v; want one without a reset", w, waits)
	}
}

// Red when a wrong number reaches the forge or names another command's usage.
func TestStateControllerRejectsBadNumber(t *testing.T) {
	stateToml(t, "", true)
	srv := controllerServer(t, "admin")
	for _, nr := range []string{"abc", "0"} {
		code, _, errOut := runControllerAt(srv, weekEnd, nr)
		if code != 1 || !strings.Contains(errOut, "controller <nr>") || len(srv.Posts) != 0 {
			t.Errorf("%s: exit %d, stderr %q, %d writes", nr, code, errOut, len(srv.Posts))
		}
	}
}
