package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const (
	hubToken      = "secret-token-1"
	hubRepoSlug   = "o/r"
	hubVersion    = "hub-test-1"
	hubRefusal    = "token unknown"
	hubNotSetLine = "hub: niet ingesteld\n"
)

// runHub runs `lighthouse hub send` with the rig's environment.
func (r *tcRig) runHub(args ...string) (int, string, string) {
	r.t.Helper()
	return r.runHubWith(r.env(), args...)
}

// runHubWith runs `lighthouse hub send` with env.
func (r *tcRig) runHubWith(env collectEnv, args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newHubCommand(env))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"hub", "send"}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

// sendTo points the rig at a hub: a host.toml whose [hub] sends to url as laptop, with the token
// in a file of its own. It isolates the logbook directory too.
func (r *tcRig) sendTo(url string) {
	r.t.Helper()
	r.t.Setenv("XDG_STATE_HOME", r.t.TempDir())
	token := filepath.Join(r.t.TempDir(), "token")
	r.write(token, hubToken+"\n")
	r.hostToml = filepath.Join(r.t.TempDir(), "host.toml")
	r.write(r.hostToml, fmt.Sprintf("[hub]\nurl = %q\nmachine = %q\ntoken_file = %q\n", url, laptopName, token))
}

// statusHub is a hub that answers every request with code and body, and counts the requests.
func statusHub(t *testing.T, code int, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var n atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		n.Add(1)
		w.WriteHeader(code)
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	return srv, &n
}

// realHub is the hub's own ingest handler over a database of its own, accepting laptop.
func realHub(t *testing.T) (*httptest.Server, *store.Store) {
	t.Helper()
	st := openHubDB(t)
	token := filepath.Join(t.TempDir(), "laptop.token")
	if err := os.WriteFile(token, []byte(hubToken), 0o600); err != nil {
		t.Fatal(err)
	}
	hub := hostconfig.Hub{Machine: defaultHubName, Machines: map[string]hostconfig.HubMachine{laptopName: {TokenFile: token}}}
	srv := httptest.NewServer(hubsync.NewHandler(hubsync.HandlerDeps{Hub: hub, DB: st.DB, Version: hubVersion}))
	t.Cleanup(srv.Close)
	return srv, st
}

func countRows(t *testing.T, st *store.Store, query string, args ...any) int {
	t.Helper()
	var n int
	if err := st.DB.QueryRow(query, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return n
}

// Classification: cli-output and config; the surface is `lighthouse hub send` without [hub] url.
// It fails when the command errors, stays silent, or tries to send without a hub.
func TestHubSendNoURL(t *testing.T) {
	r := newTCRig(t)
	r.hostToml = filepath.Join(t.TempDir(), "absent.toml")
	code, out, errOut := r.runHub(r.base()...)
	if code != 0 || out != hubNotSetLine || errOut != "" {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errOut, hubNotSetLine)
	}
}

// Classification: cli-output; the surface is the exit code and the one line of a refusal. It fails
// when a 403 exits 0, when the line lacks the status or the detail, spans more lines, or shows the
// token.
func TestHubSendRefusedExit1(t *testing.T) {
	r := newTCRig(t)
	srv, _ := statusHub(t, http.StatusForbidden, hubRefusal)
	r.sendTo(srv.URL)
	if err := levellog.Append(r.repo, "md-link-check", "broken link", tcBase); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := r.runHub(r.base()...)
	if code != 1 {
		t.Fatalf("exit %d, want 1 (stdout %q, stderr %q)", code, out, errOut)
	}
	if want := "lighthouse: hub weigert: 403 " + hubRefusal + "\n"; errOut != want || out != "" {
		t.Errorf("stdout %q, stderr %q; want stderr %q", out, errOut, want)
	}
	if strings.Contains(out+errOut, hubToken) {
		t.Error("the output shows the token")
	}
}

// Classification: io/filesystem across a real hub; the surface is what the hub database holds
// after `hub send`. It fails when the command does not export the rows of --db, sends no logbook
// line of --repo-dir, sends a line twice, or moves no cursor (the second send resends).
func TestHubSendEndToEndAgainstHandler(t *testing.T) {
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("collect exit %d: %s", code, errOut)
	}
	srv, hub := realHub(t)
	r.sendTo(srv.URL)
	if err := levellog.Append(r.repo, "md-link-check", "broken link", tcBase); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := r.runHub(r.base()...)
	if code != 0 || !strings.HasSuffix(out, " items en 1 logregels gestuurd\n") {
		t.Fatalf("exit %d, stdout %q, stderr %q", code, out, errOut)
	}
	if n := countRows(t, hub, `SELECT count(*) FROM sessions`); n != 1 {
		t.Errorf("hub sessions = %d, want 1", n)
	}
	if n := countRows(t, hub, `SELECT count(*) FROM hub_levellog WHERE machine = ? AND repo = ?`, laptopName, hubRepoSlug); n != 1 {
		t.Errorf("hub log lines of laptop in %s = %d, want 1", hubRepoSlug, n)
	}
	if code, out, _ := r.runHub(r.base()...); code != 0 || out != "hub: 0 items en 0 logregels gestuurd\n" {
		t.Errorf("second send: exit %d, stdout %q; want nothing left to send", code, out)
	}
}

// Classification: pure-logic; the surface is the rows-cursor key of a database. It fails when
// another --db shares the cursor of the default database, or the default gets a key of its own.
func TestHubDBKey(t *testing.T) {
	def := filepath.Join(t.TempDir(), "lighthouse.db")
	if got := hubDBKey(def, def); got != "" {
		t.Errorf("default database key = %q, want empty", got)
	}
	other := hubDBKey(filepath.Join(t.TempDir(), "x.db"), def)
	if len(other) != 16 || strings.ContainsAny(other, `/\`) {
		t.Errorf("other database key = %q, want 16 hex characters", other)
	}
	if other == hubDBKey(filepath.Join(t.TempDir(), "y.db"), def) {
		t.Error("two databases share a key")
	}
}

func homeAt(dir string) func() (string, error) { return func() (string, error) { return dir, nil } }

func homeFails() (string, error) { return "", errors.New("no home") }

// Classification: pure-logic; the surface is the home directory scrubbed from what is sent. It
// fails when a relative or empty HOME is used, when a lookup's relative or failed answer is taken,
// or when the order of the lookups is not kept.
func TestSendHome(t *testing.T) {
	for name, tc := range map[string]struct {
		home    string
		lookups []func() (string, error)
		want    string
	}{
		"absolute HOME":  {"/home/a", []func() (string, error){homeAt("/home/b")}, "/home/a"},
		"relative HOME":  {"rel/home", []func() (string, error){homeFails, homeAt("/home/b")}, "/home/b"},
		"unset HOME":     {"", []func() (string, error){homeAt("rel"), homeAt("/home/c"), homeAt("/home/d")}, "/home/c"},
		"nothing usable": {"", []func() (string, error){homeFails, homeAt("")}, ""},
	} {
		t.Run(name, func(t *testing.T) {
			getenv := func(k string) string {
				if k == "HOME" {
					return tc.home
				}
				return ""
			}
			if got := sendHome(getenv, tc.lookups); got != tc.want {
				t.Errorf("sendHome = %q, want %q", got, tc.want)
			}
		})
	}
}

// Classification: cli-output; the surface is `hub send` without any home directory. It fails when
// it sends anyway (home paths would go out unscrubbed), or exits 0.
func TestHubSendWithoutHome(t *testing.T) {
	r := newTCRig(t)
	srv, calls := statusHub(t, http.StatusOK, "{}")
	r.sendTo(srv.URL)
	if err := levellog.Append(r.repo, "md-link-check", "broken link", tcBase); err != nil {
		t.Fatal(err)
	}
	env := r.env()
	getenv := env.Getenv
	env.Getenv = func(k string) string {
		if k == "HOME" {
			return ""
		}
		return getenv(k)
	}
	env.HomeLookups = []func() (string, error){homeFails}
	code, _, errOut := r.runHubWith(env, r.base()...)
	if want := "lighthouse: hub: home-map onbekend, niet gestuurd\n"; code != 1 || errOut != want || calls.Load() != 0 {
		t.Errorf("exit %d, stderr %q, %d requests; want 1, %q and none", code, errOut, calls.Load(), want)
	}
}

// Classification: pure-logic over git; the surface is the logbooks a send reads. It fails when a
// worktree that shares the main checkout's logbook is listed a second time.
func TestHubLogReposDedupesWorktrees(t *testing.T) {
	r := newTCRig(t)
	mrGit(t, r.repo, nil, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	mrGit(t, r.repo, nil, "worktree", "add", "-q", "-b", "fix-x", filepath.Join(filepath.Dir(r.repo), "wt"))
	got, err := hubLogRepos(context.Background(), r.repo, hubRepoSlug)
	if err != nil {
		t.Fatal(err)
	}
	if want := []hubsync.LogRepo{{Root: r.repo, Slug: hubRepoSlug}}; !reflect.DeepEqual(got, want) {
		t.Errorf("hubLogRepos = %+v, want %+v", got, want)
	}
}
