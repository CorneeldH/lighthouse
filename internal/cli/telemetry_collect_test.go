package cli

import (
	"bytes"
	"context"
	"database/sql"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

var tcBase = time.Date(2026, 11, 24, 10, 0, 0, 0, time.UTC)

// tcRig is a HOME with Claude project folders, a repo with a lighthouse.toml and a database.
type tcRig struct {
	t     *testing.T
	home  string
	repo  string
	db    string
	state string
	now   time.Time
	// clock, when set, is the time of the pass instead of now.
	clock func() time.Time
	after func()
	// hostToml is the host config of the pass; "" is none.
	hostToml string
	// hubTimeout caps the send at the end of the pass; 0 is the default.
	hubTimeout time.Duration
}

func newTCRig(t *testing.T) *tcRig {
	t.Helper()
	// git reports worktree paths resolved and a session records its cwd resolved (getcwd), so the
	// rig works below the resolved temp dir: on macOS t.TempDir() lies under the /var symlink.
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	r := &tcRig{t: t, home: filepath.Join(root, "home"), repo: filepath.Join(root, "repo"),
		db: filepath.Join(root, "l.db"), state: filepath.Join(root, "state"), now: tcBase.Add(5 * time.Hour)}
	if err := os.MkdirAll(r.repo, 0o700); err != nil {
		t.Fatal(err)
	}
	mrGit(t, r.repo, nil, "init", "-q", "-b", "main")
	r.write(filepath.Join(r.repo, "lighthouse.toml"), "[forge]\nrepo = \"o/r\"\n")
	return r
}

func (r *tcRig) write(path, content string) {
	r.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

// tcLine is a user line, or an assistant line when id is set; every line carries its cwd.
func tcLine(sid, cwd string, min int, id string) string {
	ts := tcBase.Add(time.Duration(min) * time.Minute).Format(time.RFC3339Nano)
	if id == "" {
		return fmt.Sprintf(`{"type":"user","sessionId":%q,"cwd":%q,"gitBranch":"main","timestamp":%q,"message":{"role":"user","content":"hello"}}`, sid, cwd, ts)
	}
	return fmt.Sprintf(`{"type":"assistant","sessionId":%q,"cwd":%q,"gitBranch":"main","timestamp":%q,"version":"2.1.0","message":{"id":%q,"model":"claude-sonnet-5-5","content":[{"type":"text","text":"x"}],"usage":{"input_tokens":10,"output_tokens":5,"cache_read_input_tokens":100,"cache_creation_input_tokens":20}}}`, sid, cwd, ts, id)
}

// project writes one transcript of session sid into the project folder name under HOME.
func (r *tcRig) project(name, sid, cwd string, lines ...string) string {
	path := filepath.Join(r.home, ".claude", "projects", name, sid+".jsonl")
	r.write(path, strings.Join(lines, "\n")+"\n")
	return path
}

func (r *tcRig) env() collectEnv {
	return collectEnv{
		Getenv: func(k string) string {
			switch k {
			case "HOME":
				return r.home
			case "LIGHTHOUSE_STATE_DIR":
				return r.state
			}
			return ""
		},
		HostToml:   r.hostToml,
		HubTimeout: r.hubTimeout,
		Now: func() time.Time {
			if r.clock != nil {
				return r.clock()
			}
			return r.now
		},
		AfterMeasure: func() {
			if r.after != nil {
				r.after()
			}
		},
	}
}

func (r *tcRig) run(args ...string) (int, string, string) {
	r.t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.AddCommand(newTelemetryCommand(r.env()))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.SetArgs(append([]string{"telemetry", "collect"}, args...))
	return execute(root, &errOut), out.String(), errOut.String()
}

func (r *tcRig) base(extra ...string) []string {
	return append([]string{"--repo-dir", r.repo, "--db", r.db}, extra...)
}

func (r *tcRig) query(q string, args ...any) []string {
	r.t.Helper()
	db, err := sql.Open("sqlite", r.db)
	if err != nil {
		r.t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	rows, err := db.Query(q, args...)
	if err != nil {
		r.t.Fatalf("%s: %v", q, err)
	}
	defer func() { _ = rows.Close() }()
	var out []string
	for rows.Next() {
		var s sql.NullString
		if err := rows.Scan(&s); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, s.String)
	}
	sort.Strings(out)
	return out
}

func TestCollectFindsWorktreeTranscripts(t *testing.T) {
	r := newTCRig(t)
	root := filepath.Dir(r.repo)
	linked := filepath.Join(root, "linked-wt")
	mrGit(t, r.repo, nil, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	mrGit(t, r.repo, nil, "worktree", "add", "-q", "-b", "fix-x", linked)
	removed := filepath.Join(root, "worktrees", "github", "github.com", "O", "R", "work-issue-9-x")
	cases := []struct{ dir, sid, cwd string }{
		{"-repo", "s-repo", filepath.Join(r.repo, "internal")},
		{"-repo--claude-worktrees-a", "s-root", filepath.Join(r.repo, ".claude", "worktrees", "a")},
		{"-linked", "s-linked", linked},    // a git worktree outside the worktree root
		{"plain-name", "s-forge", removed}, // a removed kenn-forge worktree, no name prefix
		{"-other", "s-other", filepath.Join(root, "elsewhere", "other-project")},
		{"-lookalike", "s-look", filepath.Join(root, "x", "o", "other", "r")}, // o and r not contiguous
		{"-look2", "s-look2", filepath.Join(root, "x", "o", "r-other")},       // r-other is not r
		{"-look3", "s-look3", filepath.Join(root, "x", "other", "r")},         // other/r is not o/r
	}
	for _, c := range cases {
		r.project(c.dir, c.sid, c.cwd, tcLine(c.sid, c.cwd, 0, ""), tcLine(c.sid, c.cwd, 1, "m-"+c.sid))
	}
	code, out, errOut := r.run(r.base()...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	got := r.query(`SELECT session_key FROM sessions`)
	want := []string{"s-forge", "s-linked", "s-repo", "s-root"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("sessions = %v, want %v\n%s", got, want, out)
	}
	if strings.Contains(out, "s-other") || strings.Contains(out, "s-look") {
		t.Errorf("an unrelated transcript was collected:\n%s", out)
	}
}

// Two repos share one absolute worktree.root: collecting for repo A must not take the sessions
// of repo B, but still finds A's own git worktree below that root.
func TestCollectSharedAbsoluteWorktreeRoot(t *testing.T) {
	r := newTCRig(t)
	shared := filepath.Join(filepath.Dir(r.repo), "shared-wt")
	r.write(filepath.Join(r.repo, "lighthouse.toml"), "[forge]\nrepo = \"o/r\"\n\n[worktree]\nroot = "+fmt.Sprintf("%q", shared)+"\n")
	mrGit(t, r.repo, nil, "-c", "user.name=T", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init")
	own := filepath.Join(shared, "issue-12-a")
	mrGit(t, r.repo, nil, "worktree", "add", "-q", "-b", "issue-12-a", own)
	foreign := filepath.Join(shared, "issue-12-b") // a worktree of another repo
	for _, c := range []struct{ dir, sid, cwd string }{
		{"-own", "s-own", own},
		{"-foreign", "s-foreign", foreign},
	} {
		r.project(c.dir, c.sid, c.cwd, tcLine(c.sid, c.cwd, 0, ""), tcLine(c.sid, c.cwd, 1, "m-"+c.sid))
	}
	if code, out, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	got := r.query(`SELECT session_key FROM sessions`)
	if strings.Join(got, ",") != "s-own" {
		t.Errorf("sessions = %v, want only s-own", got)
	}
}

func TestCollectExitCodes(t *testing.T) {
	r := newTCRig(t)
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Errorf("clean run: exit %d, stderr %q", code, errOut)
	}
	if code, _, _ := r.run(append(r.base(), "extra")...); code != 2 {
		t.Errorf("argument: exit %d, want 2", code)
	}
	if code, _, _ := r.run(append(r.base(), "--no-such-flag")...); code != 2 {
		t.Errorf("unknown flag: exit %d, want 2", code)
	}
	r.write(filepath.Join(r.repo, "lighthouse.toml"), "[forge\nrepo = ")
	if code, _, _ := r.run(r.base()...); code != 1 {
		t.Errorf("broken lighthouse.toml: exit %d, want 1", code)
	}
}

func TestCollectPrintsSkipReason(t *testing.T) {
	r := newTCRig(t)
	// A transcript with a cwd but no user or assistant line: nothing to store.
	path := r.project("-repo", "s-bad", r.repo, fmt.Sprintf(`{"type":"summary","cwd":%q}`, r.repo), "not json {")
	code, out, errOut := r.run(r.base()...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if want := "skip " + path + ": transcript has no lines\n"; !strings.Contains(out, want) {
		t.Errorf("output lacks %q:\n%s", want, out)
	}
	if n := r.query(`SELECT count(*) FROM sessions`); n[0] != "0" {
		t.Errorf("sessions = %v, want none", n)
	}
	if n := r.query(`SELECT count(*) FROM setups`); n[0] != "0" {
		t.Errorf("setups = %v, want none", n)
	}
}

func TestCollectDryRunLeavesOldSchemaAlone(t *testing.T) {
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	s, err := store.OpenShared(context.Background(), r.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB.Exec(`PRAGMA user_version = 10`); err != nil {
		t.Fatal(err)
	}
	_ = s.Close()
	snapshot := func() string {
		var b strings.Builder
		ents, _ := os.ReadDir(filepath.Dir(r.db))
		for _, e := range ents {
			data, _ := os.ReadFile(filepath.Join(filepath.Dir(r.db), e.Name()))
			fmt.Fprintf(&b, "%s %x\n", e.Name(), data)
		}
		return b.String()
	}
	before := snapshot()
	code, out, errOut := r.run(r.base("--dry-run")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if after := snapshot(); after != before {
		ents, _ := os.ReadDir(filepath.Dir(r.db))
		for _, e := range ents {
			t.Log(e.Name())
		}
		t.Errorf("the database directory changed under --dry-run")
	}
	if v := r.query(`PRAGMA user_version`); v[0] != "10" {
		t.Errorf("user_version = %v after --dry-run, want 10", v)
	}
	if _, err := os.Stat(r.state); err == nil {
		t.Errorf("--dry-run created the state directory %s (a sidecar)", r.state)
	}
	if !strings.Contains(out, "s1.jsonl") {
		t.Errorf("--dry-run did not name the transcript it found:\n%s", out)
	}
}

func TestCollectDryRunWithoutDatabase(t *testing.T) {
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	code, out, errOut := r.run(r.base("--dry-run")...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "does not exist") || !strings.Contains(out, "s1.jsonl") {
		t.Errorf("output lacks the missing database or the found transcript:\n%s", out)
	}
	if _, err := os.Stat(r.db); err == nil {
		t.Error("--dry-run created the database")
	}
}

func TestCollectDryRunWritesNothing(t *testing.T) {
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("first pass: exit %d, %q", code, errOut)
	}
	r.project("-repo", "s2", r.repo, tcLine("s2", r.repo, 0, ""), tcLine("s2", r.repo, 1, "m2"))
	if code, out, errOut := r.run(r.base("--dry-run")...); code != 0 || !strings.Contains(out, "s2.jsonl") {
		t.Fatalf("dry run: exit %d, %q, %q", code, out, errOut)
	}
	if got := r.query(`SELECT session_key FROM sessions`); strings.Join(got, ",") != "s1" {
		t.Errorf("sessions = %v after a dry run, want only s1", got)
	}
}

func TestCollectGrowingTranscript(t *testing.T) {
	r := newTCRig(t)
	path := r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	// The file grows after the size is measured: this pass leaves the new lines, the next takes them.
	r.after = func() {
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o600)
		if err != nil {
			t.Error(err)
			return
		}
		_, _ = f.WriteString(tcLine("s1", r.repo, 2, "m2") + "\n")
		_ = f.Close()
		r.after = nil
	}
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("first pass: exit %d, %q", code, errOut)
	}
	if got := r.query(`SELECT output_tokens FROM usage`); strings.Join(got, ",") != "5" {
		t.Errorf("output_tokens after the first pass = %v, want one message (5)", got)
	}
	if got := r.query(`SELECT recorded_at FROM usage`); got[0] != r.now.Format(time.RFC3339Nano) {
		t.Errorf("recorded_at = %v, want the moment before reading %s", got, r.now.Format(time.RFC3339Nano))
	}
	r.now = r.now.Add(time.Minute)
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("second pass: exit %d, %q", code, errOut)
	}
	if got := r.query(`SELECT output_tokens FROM usage`); strings.Join(got, ",") != "10" {
		t.Errorf("output_tokens after the second pass = %v, want both messages (10)", got)
	}
}

func TestCollectSkipsVanishedAndUnreadable(t *testing.T) {
	r := newTCRig(t)
	gone := r.project("-repo", "s-gone", r.repo, tcLine("s-gone", r.repo, 0, ""), tcLine("s-gone", r.repo, 1, "m1"))
	locked := r.project("-repo", "s-locked", r.repo, tcLine("s-locked", r.repo, 0, ""), tcLine("s-locked", r.repo, 1, "m3"))
	r.project("-repo", "s-ok", r.repo, tcLine("s-ok", r.repo, 0, ""), tcLine("s-ok", r.repo, 1, "m2"))
	// s-gone is the first session of the pass: it vanishes after its size is measured.
	r.after = func() {
		_ = os.Remove(gone)
		r.after = nil
	}
	if os.Getuid() != 0 {
		if err := os.Chmod(locked, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(locked, 0o600) })
	}
	code, out, errOut := r.run(r.base()...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q, stdout %q", code, errOut, out)
	}
	if !strings.Contains(out, "skip "+gone+":") {
		t.Errorf("no skip line for the vanished transcript:\n%s", out)
	}
	if os.Getuid() != 0 && !strings.Contains(out, "skip "+locked+":") {
		t.Errorf("no skip line for the unreadable transcript:\n%s", out)
	}
	if got := r.query(`SELECT session_key FROM sessions`); !strings.Contains(strings.Join(got, ","), "s-ok") {
		t.Errorf("the readable transcript was not processed: %v", got)
	}
}

// writeTCRecord writes a finished plan review record of o/r#7 with review_mode fallback into the
// data directory root.
func writeTCRecord(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "plan-review", "issue-7-plan", "20261124T1000")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	body := `{"chain_key": "issue-7-plan", "review_mode": "fallback", "trajectory": {"repo": "o/r", "issue": 7},
		"prompt_sha256": "p1", "written_at": "2026-11-24T10:05:00+00:00"}`
	if err := os.WriteFile(filepath.Join(dir, "record.json"), []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
}

// The records come from the data directory of the injected environment, never from the HOME of
// the process: an injected HOME decides the XDG fallback, and no HOME means no records.
func TestCollectDeploymentReadsInjectedDataDir(t *testing.T) {
	home := t.TempDir()
	writeTCRecord(t, filepath.Join(home, ".local", "share", "lighthouse", "review-records"))
	env := map[string]string{"HOME": home}
	reviews, settings := collectDeployment(func(k string) string { return env[k] }, "", repoconfig.Repo{})
	if len(reviews) != 1 || reviews[0].Issue != 7 || reviews[0].Mode != "fallback" {
		t.Errorf("reviews under the injected HOME = %+v; want the one record of o/r#7", reviews)
	}
	if settings != nil {
		t.Errorf("settings without [controller] = %v; want nil", settings)
	}

	data := t.TempDir()
	writeTCRecord(t, data)
	env = map[string]string{"LIGHTHOUSE_DATA": data, "HOME": t.TempDir()}
	if reviews, _ := collectDeployment(func(k string) string { return env[k] }, "", repoconfig.Repo{}); len(reviews) != 1 {
		t.Errorf("reviews in LIGHTHOUSE_DATA = %+v; want 1", reviews)
	}

	if reviews, _ := collectDeployment(func(string) string { return "" }, "", repoconfig.Repo{}); reviews != nil {
		t.Errorf("reviews without HOME, LIGHTHOUSE_DATA or XDG_DATA_HOME = %+v; want none", reviews)
	}
}

// runCollect takes the host config from collectEnv.HostToml, not from the host of the process.
func TestCollectEnvCarriesHostToml(t *testing.T) {
	if got := defaultCollectEnv().HostToml; got != hostconfig.Path() {
		t.Errorf("default HostToml = %q; want %q", got, hostconfig.Path())
	}
	if got := newTCRig(t).env().HostToml; got != "" {
		t.Errorf("rig HostToml = %q; want none", got)
	}
}

// Red when a pass leaves the NULL cost of a now-priced model alone because its transcript is
// gone (a row from before the price): collect reprices from the stored tokens.
func TestCollectRepricesNullCost(t *testing.T) {
	r := newTCRig(t)
	path := r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	db, err := sql.Open("sqlite", r.db)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE usage SET cost = NULL, cost_kind = NULL`); err != nil {
		t.Fatal(err)
	}
	_ = db.Close()
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := r.run(r.base()...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	// sonnet: 10 input x 2.0 + 5 output x 10.0 + 100 cache read x 0.10 + 20 cache write x 4.0 (1h).
	if got := r.query(`SELECT printf('%.2f %s', cost * 1000000, cost_kind) FROM usage`); len(got) != 1 || got[0] != "160.00 estimate" {
		t.Errorf("usage = %v, want [160.00 estimate]", got)
	}
	if !strings.Contains(out, "repriced 1 usage row\n") {
		t.Errorf("output lacks the reprice line:\n%s", out)
	}
}

// hubCollectRig is a rig with one transcript of the repo, ready to collect.
func hubCollectRig(t *testing.T) *tcRig {
	t.Helper()
	r := newTCRig(t)
	r.project("-repo", "s1", r.repo, tcLine("s1", r.repo, 0, ""), tcLine("s1", r.repo, 1, "m1"))
	return r
}

// Classification: cli-output across a real hub; the surface is what collect sends at the end and
// its last line. It fails when collect does not send with [hub] url set, or says nothing about it.
func TestCollectSendsAfterCollectWhenHubSet(t *testing.T) {
	r := hubCollectRig(t)
	srv, hub := realHub(t)
	r.sendTo(srv.URL)
	code, out, errOut := r.run(r.base()...)
	if code != 0 {
		t.Fatalf("exit %d, stderr %q", code, errOut)
	}
	if n := countRows(t, hub, `SELECT count(*) FROM sessions`); n != 1 {
		t.Errorf("hub sessions = %d, want 1", n)
	}
	if !strings.HasSuffix(out, " items en 0 logregels gestuurd\n") {
		t.Errorf("output lacks the send line at the end:\n%s", out)
	}
}

// Classification: cli-output; the surface is the exit code and output of collect when the hub
// fails. It fails when a 500 or a refusal turns collect red, or the failure is not one line.
func TestCollectIgnoresHubFailure(t *testing.T) {
	for name, tc := range map[string]struct {
		code int
		want string
	}{
		"500": {http.StatusInternalServerError, "hub: status 500: boom\n"},
		"403": {http.StatusForbidden, "hub weigert: 403 boom\n"},
	} {
		t.Run(name, func(t *testing.T) {
			r := hubCollectRig(t)
			srv, _ := statusHub(t, tc.code, "boom")
			r.sendTo(srv.URL)
			code, out, errOut := r.run(r.base()...)
			if code != 0 || errOut != "" {
				t.Fatalf("exit %d, stderr %q; want 0", code, errOut)
			}
			if !strings.HasSuffix(out, tc.want) || strings.Count("\n"+out, "\nhub") != 1 {
				t.Errorf("output does not end in %q:\n%s", tc.want, out)
			}
		})
	}
}

// Classification: cli-output; the surface is the requests the hub gets during collect --dry-run.
// It fails when a dry run sends, or prints a send line.
func TestCollectDryRunDoesNotSend(t *testing.T) {
	r := hubCollectRig(t)
	if code, _, errOut := r.run(r.base()...); code != 0 {
		t.Fatalf("collect exit %d: %s", code, errOut)
	}
	srv, calls := statusHub(t, http.StatusOK, "{}")
	r.sendTo(srv.URL)
	code, out, _ := r.run(r.base("--dry-run")...)
	if code != 0 || calls.Load() != 0 || strings.Contains("\n"+out, "\nhub") {
		t.Errorf("exit %d, %d requests, output:\n%s", code, calls.Load(), out)
	}
}

// Classification: cli-output; the surface is the whole output of collect apart from the
// agentsview status line and the comparison's skipped line that follows from it (a host.toml
// that won't parse rightly makes that status unknown). It
// fails when a host.toml whose [hub] has no url (the hub itself) changes the output of the same pass.
func TestCollectWithoutHubUnchanged(t *testing.T) {
	pass := func(hostBody string) string {
		r := hubCollectRig(t)
		if hostBody != "" {
			r.hostToml = filepath.Join(t.TempDir(), "host.toml")
			r.write(r.hostToml, hostBody)
		}
		code, out, errOut := r.run(r.base()...)
		if code != 0 {
			t.Fatalf("exit %d, stderr %q", code, errOut)
		}
		var kept []string
		for _, ln := range strings.Split(out, "\n") {
			if !strings.HasPrefix(ln, "agentsview: ") && !strings.HasPrefix(ln, "compare: skipped (") {
				kept = append(kept, ln)
			}
		}
		return strings.ReplaceAll(strings.Join(kept, "\n"), filepath.Dir(r.repo), "<rig>")
	}
	without := pass("")
	for name, body := range map[string]string{
		"hub-side [hub]":             "[hub]\nmachine = \"hub\"\n[hub.machines." + laptopName + "]\ntoken_file = \"/run/t\"\n",
		"host.toml that won't parse": "[dispatch\nrepos = ",
	} {
		if with := pass(body); with != without {
			t.Errorf("output with a %s:\n%s\nwant as without:\n%s", name, with, without)
		}
	}
}

// Classification: cli-output; the surface is collect against a hub that never answers. It fails
// when the send has no deadline (the pass hangs), turns collect red, or says nothing about it.
func TestCollectHubTimeout(t *testing.T) {
	r := hubCollectRig(t)
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, req *http.Request) {
		select {
		case <-req.Context().Done():
		case <-release:
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) }) // runs first: the handler returns before Close waits on it
	r.sendTo(srv.URL)
	r.hubTimeout = 50 * time.Millisecond
	start := time.Now()
	code, out, errOut := r.run(r.base()...)
	if code != 0 || errOut != "" {
		t.Fatalf("exit %d, stderr %q; want 0", code, errOut)
	}
	if want := "hub: time-out na 50ms, de volgende keer gaat alles mee\n"; !strings.HasSuffix(out, want) {
		t.Errorf("output does not end in %q:\n%s", want, out)
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Errorf("collect took %s against a hub that hangs", took)
	}
}
