package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/sensitiverefs"
)

// Classification: io (temp host and state directories) through syncSensitiveRefsLists, the guard
// and the tick. These tests fail if the tick stops copying the name list of a repo whose component
// is on, writes no marker for a list it cannot read, leaves a copy of a repo whose component is
// off, puts content or a path in its line; if the guard of a run without host.toml ignores the
// copy, allows a write without one, or leaves no note for the dispatcher; and if the tick starts a
// run of a repo whose list is missing instead of deferring it in the Queue.

const srSecret = "Initech"

// srSyncRepo is a repo dir with the sensitive-refs component at stand (nil: no components.toml).
func srSyncRepo(t *testing.T, slug string, stand *string) repoconfig.Repo {
	t.Helper()
	dir := t.TempDir()
	if stand != nil {
		srWrite(t, filepath.Join(dir, ".lighthouse", "components.toml"), *stand)
	}
	return repoconfig.Repo{Slug: slug, Dir: dir}
}

func TestSyncSensitiveRefsLists_CopiesAndMarks(t *testing.T) {
	hostDir, state := t.TempDir(), t.TempDir()
	env := tickEnv{HostToml: filepath.Join(hostDir, "host.toml"), StateDir: state,
		Getenv: func(string) string { return "" }}
	on, broken, off := srSyncRepo(t, "o/on", srStand("on")), srSyncRepo(t, "o/broken", srStand("on")), srSyncRepo(t, "o/off", srStand("off"))
	none, unreadable := srSyncRepo(t, "o/none", nil), srSyncRepo(t, "o/dir", srStand("on"))
	// A list path that is a directory: the OS error names the path, the line must not.
	if err := os.MkdirAll(sensitiverefs.ListPath(hostDir, "o/dir"), 0o700); err != nil {
		t.Fatal(err)
	}
	srWrite(t, sensitiverefs.ListPath(hostDir, "o/on"), "# list\nclient: "+srSecret+"\n")
	srWrite(t, sensitiverefs.ListPath(hostDir, "o/broken"), srSecret+" without kind\n")
	srWrite(t, sensitiverefs.ListPath(hostDir, "o/off"), "client: "+srSecret+"\n")
	srWrite(t, sensitiverefs.ListPath(state, "o/off"), "client: old\n")

	var errOut bytes.Buffer
	missing, failed := syncSensitiveRefsLists(env, []repoconfig.Repo{on, broken, off, none, unreadable}, &errOut)
	want := map[string]bool{"o/broken": true, "o/dir": true}
	if !failed || !reflect.DeepEqual(missing, want) {
		t.Errorf("missing %v, failed %v; want %v, failed", missing, failed, want)
	}
	srAssertCopies(t, state)
	line := errOut.String()
	if !strings.Contains(line, "o/broken") || !strings.Contains(line, "line 1") || !strings.Contains(line, "o/dir: name list unreadable") {
		t.Errorf("errOut = %q, want the repos, the line number and the unreadable list", line)
	}
	for _, leak := range []string{srSecret, hostDir, state} {
		if strings.Contains(line, leak) {
			t.Errorf("errOut shows %q: %q", leak, line)
		}
	}
}

// srAssertCopies checks the state directory after the sync of TestSyncSensitiveRefsLists_CopiesAndMarks:
// a copy of o/on at its path, a marker for o/broken, nothing for o/off and o/none.
func srAssertCopies(t *testing.T, state string) {
	t.Helper()
	if got, err := sensitiverefs.LoadStateList(state, "o/on"); err != nil || len(got) != 1 || got[0].Value != srSecret {
		t.Errorf("copy of o/on = %v, %v", got, err)
	}
	if copyPath := filepath.Join(state, sensitiveRefsListDir, "o__on.txt"); !srExists(copyPath) {
		t.Errorf("copy not at %s", copyPath)
	}
	if _, err := sensitiverefs.LoadStateList(state, "o/broken"); err == nil {
		t.Error("o/broken: the marker reads as a list")
	}
	for _, slug := range []string{"o/off", "o/none"} {
		if srExists(sensitiverefs.ListPath(state, slug)) {
			t.Errorf("%s: copy present, want none", slug)
		}
	}
}

func srExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// srRunEnv is the environment of a controller run in a devcontainer: no host.toml, a state
// directory and a session.
func srRunEnv(state string) func(string) string {
	vars := map[string]string{"LIGHTHOUSE_STATE_DIR": state, "LIGHTHOUSE_CONTROLLER_RUN": "11111111-2222-4333-8444-555555555555",
		"LIGHTHOUSE_HOST_TOML": filepath.Join(state, "no-such", "host.toml")}
	return func(k string) string { return vars[k] }
}

func TestGuard_RunUsesStateCopy(t *testing.T) {
	// The host list holds srTestName; the copy holds srSecret: the run must use the copy.
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	srWrite(t, sensitiverefs.ListPath(state, "Acme/widgets"), "client: "+srSecret+"\n")
	g := sensitiveRefsGuard(project, "Acme/widgets", srRunEnv(state))
	err := srCheck(g, context.Background(), false, "ask "+srSecret)
	if err == nil || !strings.Contains(err.Error(), "comment:1: client") || strings.Contains(err.Error(), srSecret) {
		t.Errorf("err = %v, want comment:1: client without the name", err)
	}
	note, rerr := dispatch.ReadSensitiveRefs(state, "11111111-2222-4333-8444-555555555555")
	if rerr != nil || note == nil || note.Kind != dispatch.SensitiveRefsRefused || note.Count != 1 {
		t.Errorf("note = %+v, %v; want one refused write", note, rerr)
	}
	if err := srCheck(g, context.Background(), false, "ask "+srTestName); err != nil {
		t.Errorf("a name only on the host list: %v, want allowed", err)
	}
}

func TestGuard_RunWithoutCopyIsCouldNotCheck(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	for name, content := range map[string]string{"no copy": "", "marker": sensitiverefs.StateMarker + "\"name list missing\"\n"} {
		t.Run(name, func(t *testing.T) {
			if content != "" {
				srWrite(t, sensitiverefs.ListPath(state, "Acme/widgets"), content)
			}
			g := sensitiveRefsGuard(project, "Acme/widgets", srRunEnv(state))
			err := srCheck(g, context.Background(), false, "harmless")
			if err == nil || !strings.Contains(err.Error(), "COULD NOT CHECK") || strings.Contains(err.Error(), state) {
				t.Errorf("err = %v, want COULD NOT CHECK without the path", err)
			}
			note, rerr := dispatch.ReadSensitiveRefs(state, "11111111-2222-4333-8444-555555555555")
			if rerr != nil || note == nil || note.Kind != dispatch.SensitiveRefsCouldNotCheck {
				t.Errorf("note = %+v, %v; want could_not_check", note, rerr)
			}
		})
	}
}

// Outside a controller run the guard leaves no note, also when it refuses.
func TestGuard_NoNoteOutsideRun(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	t.Setenv("LIGHTHOUSE_STATE_DIR", state)
	g := sensitiveRefsGuard(project, "Acme/widgets", os.Getenv)
	if err := srCheck(g, context.Background(), false, srTestName); err == nil {
		t.Fatal("the name was allowed")
	}
	if entries, _ := os.ReadDir(filepath.Join(state, "runs")); len(entries) != 0 {
		t.Errorf("notes = %v, want none outside a controller run", entries)
	}
}

func TestQueueShowsReasonWhenListMissing(t *testing.T) {
	dir := repoDir(t, completeRepo)
	srWrite(t, filepath.Join(dir, ".lighthouse", "components.toml"), *srStand("on"))
	env, db := tickFixture(t, dir)
	srv, w := startable(t, &env)
	var errOut bytes.Buffer
	if err := tick(context.Background(), env, db, &errOut); err == nil {
		t.Errorf("tick = nil, want red: the name list is missing\n%s", errOut.String())
	}
	if p := writes(srv); len(p) != 0 || len(w.spawned()) != 0 {
		t.Errorf("writes %v, spawns %v; want none while the list is missing", p, w.spawned())
	}
	rows := deferredRows(t, openStore(t, db), "o/r")
	if len(rows) != 1 || !strings.Contains(rows["7"], `"reason":"`+dispatch.DeferSensitiveRefsMissing+`"`) {
		t.Errorf("deferred rows = %v, want issue 7 with %q", rows, dispatch.DeferSensitiveRefsMissing)
	}
	if !strings.Contains(errOut.String(), "lighthouse: sensitive-refs o/r: name list missing") {
		t.Errorf("errOut = %q, want the missing list of o/r", errOut.String())
	}
}

// Fails when a tick in which no repo has the component on prints a line or turns red because the
// state directory does not resolve: that tick must behave as before the component.
func TestSyncSensitiveRefsLists_AllOffIsSilent(t *testing.T) {
	env := tickEnv{HostToml: filepath.Join(t.TempDir(), "host.toml"), Getenv: func(string) string { return "" }}
	repos := []repoconfig.Repo{srSyncRepo(t, "o/off", srStand("off")), srSyncRepo(t, "o/none", nil)}
	var errOut bytes.Buffer
	missing, failed := syncSensitiveRefsLists(env, repos, &errOut)
	if failed || len(missing) != 0 || errOut.Len() != 0 {
		t.Errorf("missing %v, failed %v, errOut %q; want nothing", missing, failed, errOut.String())
	}
	// With an on repo the same unresolvable state directory is loud.
	repos = append(repos, srSyncRepo(t, "o/on", srStand("on")))
	if missing, failed := syncSensitiveRefsLists(env, repos, &errOut); !failed || !missing["o/on"] || errOut.Len() == 0 {
		t.Errorf("on: missing %v, failed %v, errOut %q; want o/on missing and a line", missing, failed, errOut.String())
	}
}

// Fails when the guard of a forge command reads the process environment instead of the opener's:
// the opener here is a controller run without host.toml, whose state copy holds srSecret.
func TestGuard_UsesOpenerEnvironment(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	srWrite(t, sensitiverefs.ListPath(state, "Acme/widgets"), "client: "+srSecret+"\n")
	run := srRunEnv(state)
	getenv := func(k string) string {
		if v := run(k); v != "" {
			return v
		}
		return srTestEnv(k)
	}
	srv := srServer(t)
	code, out, errOut := srForgeRunEnv(srv, project, getenv, "issue", "comment", "7", "--body-file", bodyFile(t, "ask "+srSecret+"\n"))
	srRefused(t, srv, true, code, out, errOut, srSecret)
}

// srControllerEnv is srRunEnv(state) over srTestEnv: a controller run without host.toml whose
// forge opener has a token.
func srControllerEnv(state string) func(string) string {
	run := srRunEnv(state)
	return func(k string) string {
		if v := run(k); v != "" {
			return v
		}
		return srTestEnv(k)
	}
}

// Fails when a write the guard refused leaves its body in the run's directory (a post-failed
// note, which the tick would also repost every tick), or leaves no sensitive-refs note.
func TestGuard_RefusedCommentLeavesNoBody(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	srWrite(t, sensitiverefs.ListPath(state, "Acme/widgets"), "client: "+srSecret+"\n")
	srv := srServer(t)
	body := "handoff for " + srSecret + " and more\n"
	code, out, errOut := srForgeRunEnv(srv, project, srControllerEnv(state), "issue", "comment", "7", "--body-file", bodyFile(t, body))
	srRefused(t, srv, true, code, out, errOut, srSecret)
	runDir := filepath.Join(state, "runs", "11111111-2222-4333-8444-555555555555")
	entries, err := os.ReadDir(runDir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
		if data, _ := os.ReadFile(filepath.Join(runDir, e.Name())); strings.Contains(string(data), srSecret) {
			t.Errorf("%s holds the refused body", e.Name())
		}
	}
	if !reflect.DeepEqual(names, []string{"sensitive-refs.json"}) {
		t.Errorf("run dir = %v, want only sensitive-refs.json", names)
	}
}

// Fails when a sensitive-refs note that cannot be written is silent, or its line shows a value or
// the state path.
func TestGuard_NoteWriteFailureIsLoud(t *testing.T) {
	project := srGuardProject(t, srStand("on"), true)
	state := t.TempDir()
	srWrite(t, sensitiverefs.ListPath(state, "Acme/widgets"), "client: "+srSecret+"\n")
	// runs/ is a file: the note cannot be written.
	srWrite(t, filepath.Join(state, "runs"), "")
	g := sensitiveRefsGuard(project, "Acme/widgets", srRunEnv(state)).(*srGuard)
	var errOut bytes.Buffer
	g.stderr = &errOut
	if err := srCheck(g, context.Background(), false, "ask "+srSecret); err == nil {
		t.Fatal("the name was allowed")
	}
	line := errOut.String()
	if !strings.Contains(line, "COULD NOT CHECK") || strings.Contains(line, state) || strings.Contains(line, srSecret) {
		t.Errorf("stderr = %q, want one COULD NOT CHECK line without path or value", line)
	}
}
