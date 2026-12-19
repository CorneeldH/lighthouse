package cli

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newHubCommand(r.env()))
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
	r.write(r.hostToml, "[hub]\nurl = \""+url+"\"\nmachine = \""+laptopName+"\"\ntoken_file = \""+token+"\"\n")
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
