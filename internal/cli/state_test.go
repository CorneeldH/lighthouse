package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/forge/forgetest"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const stateLabels = "\n[labels]\nneeds_session = \"3-needs-session\"\nneeds_action = \"3-needs-action\"\n"

// stateToml writes a lighthouse.toml for Owner/repo with extra appended; board adds a GitHub
// board PVT_test whose To do option is opt-todo.
func stateToml(t *testing.T, extra string, board bool) {
	t.Helper()
	text := "[forge]\nrepo = \"Owner/repo\"\n" + extra
	if board {
		text += "\n[forge.board]\nproject_number = 1\nproject_id = \"PVT_test\"\nstatus_field_id = \"FIELD_test\"\n\n" +
			"[forge.board.status_options]\n\"To do\" = \"opt-todo\"\n\"In progress\" = \"opt-progress\"\nDone = \"opt-done\"\n" +
			"\"On hold\" = \"opt-hold\"\nController = \"opt-ctrl\"\n"
	}
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(toml, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_TOML", toml)
}

// stateServer is a fake GitHub with open issue 7 carrying labels, on the board at status
// (option ID and name) when status is not "".
func stateServer(t *testing.T, labels []string, optionID, status string) *forgetest.Server {
	t.Helper()
	srv := forgetest.New(t)
	srv.ProjectID = "PVT_test"
	var ls []any
	for _, l := range labels {
		ls = append(ls, map[string]any{"name": l})
	}
	srv.Issues = map[int]map[string]any{7: {"number": 7, "title": "x", "state": "open", "labels": ls}}
	srv.BlockedBy = map[int][]map[string]any{7: {}}
	if status != "" {
		srv.BoardNodes = []map[string]any{{"id": "PVTI_a", "content": map[string]any{"number": 7, "repository": map[string]any{"nameWithOwner": "Owner/repo"}},
			"fieldValues": map[string]any{"nodes": []any{map[string]any{"optionId": optionID, "name": status,
				"field": map[string]any{"id": "FIELD_test"}}}}}}
	}
	return srv
}

// runState runs `lighthouse state args...` against srv with runs as the run reader.
func runState(t *testing.T, srv *forgetest.Server, runs []dispatch.RunView, args ...string) (int, string, string) {
	t.Helper()
	o := newForgeOpener(func(string) string { return "" }, srv.URL())
	o.tokenFallback = func(context.Context, string, string) string { return "gh-token" }
	cmd := newStateCommandWith(o, func(_ context.Context, repo string, nr int) (string, error) {
		for _, r := range runs {
			if r.Repo == repo && r.Issue == nr {
				return r.State, nil
			}
		}
		return "", nil
	})
	cmd.SilenceUsage, cmd.SilenceErrors = true, true // as under the root command
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	code := execute(cmd, &errOut)
	return code, out.String(), errOut.String()
}

// stateWrites is the method and path of every write request the server got.
func stateWrites(srv *forgetest.Server) []string {
	var out []string
	for _, p := range srv.Posts {
		if p.Path != "/graphql" {
			out = append(out, p.Method+" "+p.Path)
		}
	}
	return out
}

func TestStateShow(t *testing.T) {
	for _, tc := range []struct {
		name             string
		labels           []string
		optionID, status string
		blockers         []map[string]any
		runs             []dispatch.RunView
		want             string
	}{
		{name: "In progress is active", optionID: "opt-progress", status: "In progress", want: "state: #7 active\n"},
		{name: "open blocker does not keep needs_action from showing", labels: []string{"3-needs-action"}, optionID: "opt-todo", status: "To do",
			blockers: []map[string]any{{"number": 5, "state": "open"}}, want: "state: #7 needs_action\n"},
		{name: "open blocker on a Controller issue keeps it ready", optionID: "opt-ctrl", status: "Controller",
			blockers: []map[string]any{{"number": 5, "state": "open"}}, want: "state: #7 ready, blocked\n"},
		{name: "parked run is active", optionID: "opt-todo", status: "To do",
			runs: []dispatch.RunView{{Repo: "Owner/repo", Issue: 8, State: "open"}, {Repo: "Owner/repo", Issue: 7, State: "parked"}},
			want: "state: #7 active\n"},
		{name: "active with needs_action needs a human", labels: []string{"3-needs-action"}, optionID: "opt-ctrl", status: "Controller",
			want: "state: #7 needs_action\n"},
		{name: "not on the board", labels: []string{"3-needs-session"}, want: "state: #7 needs_session\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, stateLabels, true)
			srv := stateServer(t, tc.labels, tc.optionID, tc.status)
			if tc.blockers != nil {
				for _, b := range tc.blockers {
					b["repository_url"] = srv.URL() + "/repos/Owner/repo"
				}
				srv.BlockedBy[7] = tc.blockers
			}
			code, out, errOut := runState(t, srv, tc.runs, "show", "7")
			if code != 0 || out != tc.want || errOut != "" {
				t.Errorf("state show 7 = %d, %q, stderr %q; want 0, %q", code, out, errOut, tc.want)
			}
			if w := stateWrites(srv); len(w) != 0 {
				t.Errorf("writes = %v, want none", w)
			}
		})
	}
}

func TestStateLabelAddsNeedsSessionAndKeepsTheRest(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, []string{"3-needs-action", "2-area:x"}, "opt-todo", "To do")
	code, out, errOut := runState(t, srv, nil, "label", "7", "needs_session")
	if want := "label: #7 3-needs-session, 3-needs-action (+3-needs-session)\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("state label = %d, %q, stderr %q; want 0, %q", code, out, errOut, want)
	}
	want := []string{"POST /repos/Owner/repo/issues/7/labels"}
	if got := stateWrites(srv); !reflect.DeepEqual(got, want) {
		t.Errorf("writes = %v, want %v", got, want)
	}
	if got := srv.Posts[0].Body["labels"]; !reflect.DeepEqual(got, []any{"3-needs-session"}) {
		t.Errorf("POST labels = %v, want [3-needs-session]", got)
	}
}

// Review focus 4: needs_session next to blocked-issue loses nothing and the line names both.
func TestStateLabelNeedsSessionKeepsABlockAndNamesBoth(t *testing.T) {
	stateToml(t, stateLabels+"blocked_issue = \"3-blocked-issue\"\n", true)
	srv := stateServer(t, []string{"3-blocked-issue"}, "opt-todo", "To do")
	code, out, _ := runState(t, srv, nil, "label", "7", "needs_session")
	if want := "label: #7 3-needs-session, 3-blocked-issue (+3-needs-session)\n"; code != 0 || out != want {
		t.Errorf("state label = %d, %q; want 0, %q", code, out, want)
	}
	for _, w := range stateWrites(srv) {
		if strings.HasPrefix(w, "DELETE") {
			t.Errorf("write %q removed a label", w)
		}
	}
}

func TestStateLabelKeepsWhatIsThere(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, []string{"3-needs-session"}, "opt-todo", "To do")
	code, out, _ := runState(t, srv, nil, "label", "7", "needs_session")
	if want := "label: #7 keeps 3-needs-session\n"; code != 0 || out != want {
		t.Errorf("state label = %d, %q; want 0, %q", code, out, want)
	}
	if w := stateWrites(srv); len(w) != 0 {
		t.Errorf("writes = %v, want none", w)
	}
}

func TestStateRefusesBeforeTheForge(t *testing.T) {
	for _, tc := range []struct {
		name  string
		extra string
		args  []string
		code  int
		out   string // prefix of the one line on stdout
	}{
		{"unknown key", stateLabels, []string{"label", "7", "needs-action"}, 1, "state: usage: "},
		{"unknown key on return", stateLabels, []string{"return", "7", "blocked"}, 1, "state: usage: "},
		{"not a number", stateLabels, []string{"show", "x7"}, 1, "state: usage: "},
		{"not a number on restore", stateLabels, []string{"restore", "x7"}, 1, "state: usage: "},
		{"empty label name in lighthouse.toml", "\n[labels]\nneeds_action = \"\"\n", []string{"label", "7", "needs_action"}, 2,
			"state: ERROR — ConfigError: "},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, tc.extra, true)
			srv := stateServer(t, nil, "opt-todo", "To do")
			code, out, _ := runState(t, srv, nil, tc.args...)
			if code != tc.code || !strings.HasPrefix(out, tc.out) || strings.Count(out, "\n") != 1 {
				t.Errorf("state %v = %d, %q; want %d and one line starting %q", tc.args, code, out, tc.code, tc.out)
			}
			if len(srv.Posts) != 0 || srv.Count("/repos/Owner/repo/issues/7") != 0 {
				t.Errorf("forge requests: posts %v, issue reads %d; want none", srv.Posts, srv.Count("/repos/Owner/repo/issues/7"))
			}
		})
	}
}

func TestStateReturnFromController(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, nil, "opt-ctrl", "Controller")
	code, out, errOut := runState(t, srv, nil, "return", "7", "needs_action")
	want := "label: #7 3-needs-action (+3-needs-action)\nboard: #7 Controller → To do\n"
	if code != 0 || out != want || errOut != "" {
		t.Errorf("state return = %d, %q, stderr %q; want 0, %q", code, out, errOut, want)
	}
	if len(srv.StatusSets) != 1 || srv.StatusSets[0]["option"] != "opt-todo" || srv.StatusSets[0]["item"] != "PVTI_a" {
		t.Errorf("StatusSets = %v, want one to opt-todo on PVTI_a", srv.StatusSets)
	}
}

func TestStateReturnBoardLines(t *testing.T) {
	for _, tc := range []struct {
		name             string
		board            bool
		optionID, status string
		want             string
	}{
		{"already To do", true, "opt-todo", "To do", "board: #7 stays To do\n"},
		{"not on the board", true, "", "", "board: #7 is not on the board\n"},
		{"no board configured", false, "opt-ctrl", "Controller", "board: skipped — no [forge.board] configured\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, stateLabels, tc.board)
			srv := stateServer(t, nil, tc.optionID, tc.status)
			code, out, errOut := runState(t, srv, nil, "return", "7", "needs_action")
			want := "label: #7 3-needs-action (+3-needs-action)\n" + tc.want
			if code != 0 || out != want || errOut != "" {
				t.Errorf("state return = %d, %q, stderr %q; want 0, %q", code, out, errOut, want)
			}
			if len(srv.StatusSets) != 0 {
				t.Errorf("StatusSets = %v, want none", srv.StatusSets)
			}
		})
	}
}

func TestStateLabelHalfWriteAsksToRunAgain(t *testing.T) {
	stateToml(t, stateLabels+"blocked_issue = \"3-blocked-issue\"\nblocked_external = \"3-blocked-external\"\n", true)
	srv := stateServer(t, []string{"3-blocked-external"}, "opt-todo", "To do")
	srv.Fail = map[string]int{"DELETE /repos/Owner/repo/issues/7/labels/3-blocked-external": 500}
	code, out, _ := runState(t, srv, nil, "label", "7", "blocked_issue")
	if code != 1 || !strings.HasPrefix(out, "state: ERROR — ") || !strings.HasSuffix(out, "; run it again to finish the label edit\n") {
		t.Errorf("state label = %d, %q; want 1 and an ERROR line that asks to run it again", code, out)
	}
}

// The default run reader opens the database without the serve lock: it works next to a serve.
func TestStateRunsOpenNextToAServe(t *testing.T) {
	path := filepath.Join(t.TempDir(), "lighthouse.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	if _, err := dbRunState(path)(context.Background(), "Owner/repo", 7); err != nil {
		t.Errorf("dbRunState next to an open store: %v", err)
	}
}

// Red when Show stops writing "needs_action" for an open 🤖 Vraag on an active issue.
func TestStateShowReportsOpenQuestionNeedsAction(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, nil, "opt-ctrl", "Controller")
	srv.Comments = map[int][]map[string]any{7: {{"id": 1, "body": "🤖 Vraag\n\nWelke kant op?", "user": map[string]any{"login": "lh-bot"}}}}
	code, out, errOut := runState(t, srv, nil, "show", "7")
	if want := "state: #7 needs_action\n"; code != 0 || out != want || errOut != "" {
		t.Errorf("state show 7 = %d, %q, stderr %q; want 0, %q", code, out, errOut, want)
	}
}

// Red when a missing token stops being exit 2 (as forgeOpenWith gives for forge commands).
func TestStateMissingTokenExitCode(t *testing.T) {
	stateToml(t, stateLabels, true)
	t.Setenv("GH_TOKEN", "")
	t.Setenv("GITHUB_TOKEN", "")
	srv := stateServer(t, nil, "opt-todo", "To do")
	o := newForgeOpener(func(string) string { return "" }, srv.URL())
	cmd := newStateCommandWith(o, func(context.Context, string, int) (string, error) { return "", nil })
	cmd.SilenceUsage, cmd.SilenceErrors = true, true
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs([]string{"show", "7"})
	if code := execute(cmd, &errOut); code != 2 {
		t.Errorf("state show without token = %d, %q; want 2", code, out.String())
	}
}

// Red when dbRunState goes back to store.OpenShared: that creates and migrates the database.
func TestDBRunStateDoesNotCreateAMissingDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "lighthouse.db")
	got, err := dbRunState(path)(context.Background(), "Owner/repo", 7)
	if err != nil || got != "" {
		t.Errorf("dbRunState on a missing database = %q, %v; want \"\", nil", got, err)
	}
	if _, err := os.Stat(filepath.Dir(path)); !os.IsNotExist(err) {
		t.Errorf("stat %s: %v; want the directory not to exist", filepath.Dir(path), err)
	}
}

// `state restore` puts back the needs_action a block saved, once the block is gone, and closes
// the marker; without an open marker it does nothing and writes nothing. A block label that stands
// does not hold the conversion back: needs_action stands next to it and the block label stays.
func TestStateRestore(t *testing.T) {
	for _, tc := range []struct {
		name   string
		labels []string
		marker bool
		want   string
		writes []string
	}{
		{"open marker, block gone", []string{"2-area:x"}, true, "restore: #7 needs_action terug\n",
			[]string{"POST /repos/Owner/repo/issues/7/labels", "POST /repos/Owner/repo/issues/7/comments"}},
		{"no marker", nil, false, "restore: #7 niets te doen\n", nil},
		{"block still there", []string{"3-blocked-external"}, true, "restore: #7 needs_action terug\n",
			[]string{"POST /repos/Owner/repo/issues/7/labels", "POST /repos/Owner/repo/issues/7/comments"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stateToml(t, stateLabels+"blocked_external = \"3-blocked-external\"\n", true)
			srv := stateServer(t, tc.labels, "opt-todo", "To do")
			if tc.marker {
				srv.Comments = map[int][]map[string]any{7: {{"body": legacyPendingMarker,
					"created_at": "2026-12-26T10:00:00Z", "user": map[string]any{"login": "bot"}}}}
			}
			code, out, errOut := runState(t, srv, nil, "restore", "7")
			if code != 0 || out != tc.want || errOut != "" {
				t.Errorf("state restore = %d, %q, stderr %q; want 0, %q", code, out, errOut, tc.want)
			}
			if got := stateWrites(srv); !reflect.DeepEqual(got, tc.writes) {
				t.Errorf("writes = %v, want %v", got, tc.writes)
			}
		})
	}
}

const (
	stateDoQuestion = "🤖 Vraag\nneed: do\n\nZet de secret DEPLOY_KEY."
	stateActionLbl  = "3-needs-action"
)

// answerState is a fake GitHub with issue 7 in needs_action over an open need: do Vraag
// (comment id 1, by "bot"), a host.toml that trusts the admin role, and "bot" as the token login.
func answerState(t *testing.T, question ...string) *forgetest.Server {
	t.Helper()
	hostToml := filepath.Join(t.TempDir(), "host.toml")
	if err := os.WriteFile(hostToml, []byte("[dispatch]\nanswer_permissions = [\"admin\"]\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("LIGHTHOUSE_HOST_TOML", hostToml)
	stateToml(t, stateLabels, false)
	srv := stateServer(t, []string{stateActionLbl}, "", "")
	srv.Login = "bot"
	srv.Roles = map[string]string{"bot": "admin"}
	body := stateDoQuestion
	if len(question) > 0 {
		body = question[0]
	}
	srv.AddComment(7, "bot", body) // the first comment of the fake: id 1
	return srv
}

// lastBody is the body of the last comment on issue 7.
func lastBody(srv *forgetest.Server) string {
	posted := bodies(srv, 7)
	return posted[len(posted)-1]
}

// Classification: logic. Red when `state answer` posts no comment, or another text than the
// answer to the open Vraag.
func TestStateAnswerPostsComment(t *testing.T) {
	srv := answerState(t)
	code, out, errOut := runState(t, srv, nil, "answer", "7", "--question", "1", "--text", "klaar")
	if code != 0 || errOut != "" {
		t.Fatalf("state answer = %d, %q, stderr %q; want 0", code, out, errOut)
	}
	if got, want := stateWrites(srv), []string{"POST /repos/Owner/repo/issues/7/comments"}; !reflect.DeepEqual(got, want) {
		t.Errorf("writes = %v, want %v", got, want)
	}
	if got := lastBody(srv); got != "klaar" {
		t.Errorf("posted body = %q, want %q", got, "klaar")
	}
}

// Classification: logic. Red when a refusal does not print its reason on stdout with exit 1, or
// writes anything.
func TestStateAnswerRefusalExit1(t *testing.T) {
	srv := answerState(t)
	code, out, _ := runState(t, srv, nil, "answer", "7", "--question", "2", "--text", "klaar")
	if want := "de Vraag op #7 is niet meer de open Vraag: laad de inbox opnieuw\n"; code != 1 || out != want {
		t.Errorf("state answer = %d, %q; want 1, %q", code, out, want)
	}
	if got := stateWrites(srv); got != nil {
		t.Errorf("writes = %v, want none", got)
	}
}

// Classification: logic. Red when `state done` with a question does not post `gedaan`, or
// `state done` without one does not take needs_action off and keep the rest.
func TestStateDoneRemovesLabel(t *testing.T) {
	srv := answerState(t)
	srv.Comments = nil
	srv.Issues = stateServer(t, []string{stateActionLbl, "2-area:x"}, "", "").Issues
	code, out, errOut := runState(t, srv, nil, "done", "7")
	if code != 0 || errOut != "" {
		t.Fatalf("state done = %d, %q, stderr %q; want 0", code, out, errOut)
	}
	// Only needs_action is deleted: 2-area:x is neither deleted nor rewritten.
	if got, want := stateWrites(srv), []string{"DELETE /repos/Owner/repo/issues/7/labels/" + stateActionLbl}; !reflect.DeepEqual(got, want) {
		t.Errorf("writes = %v, want %v", got, want)
	}
}

func TestStateDoneQuestionPostsGedaan(t *testing.T) {
	srv := answerState(t)
	code, out, errOut := runState(t, srv, nil, "done", "7", "--question", "1")
	if code != 0 {
		t.Fatalf("state done = %d, %q, stderr %q; want 0", code, out, errOut)
	}
	if got := lastBody(srv); got != "gedaan" {
		t.Errorf("posted body = %q, want gedaan", got)
	}
}

const (
	stateChoiceQuestion = "🤖 Vraag · #7 · fase p · taak t\n\n**Vraag 1:** Welke kleur?\n- **1a)** Rood\n- **1b)** Blauw\n\n" +
		"**Vraag 2:** Welke maat?\n- **2a)** Klein\n- **2b)** Groot\n\n**Max 1 comment als reactie.**"
	statePusherQuestion = "🤖 Vraag\nneed: do\nsha: abc123\n\nMag de workflow mee?"
)

// Classification: logic. Red when --choice, --confirm or --text is dropped from the request, or
// a refusal writes: each row is one answer to a Vraag and what lands (a comment, or a refusal
// with exit 1 and nothing written).
func TestStateAnswerFlags(t *testing.T) {
	for _, tc := range []struct {
		name     string
		question string
		args     []string
		code     int
		posted   string // the comment body that lands; "" when nothing may
	}{
		{"choice", stateChoiceQuestion, []string{"--choice", "1,0"}, 0, "1. Welke kleur? → Blauw\n2. Welke maat? → Klein"},
		{"choice out of range", stateChoiceQuestion, []string{"--choice", "1,5"}, 1, ""},
		{"rights without confirm", statePusherQuestion, []string{"--text", "ja"}, 1, ""},
		{"rights with confirm", statePusherQuestion, []string{"--text", "ja", "--confirm"}, 0, "ja"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := answerState(t, tc.question)
			code, out, _ := runState(t, srv, nil, append([]string{"answer", "7", "--question", "1"}, tc.args...)...)
			if code != tc.code {
				t.Fatalf("state answer = %d, %q; want %d", code, out, tc.code)
			}
			if tc.posted == "" {
				if got := stateWrites(srv); got != nil || out == "" {
					t.Errorf("writes = %v, stdout %q; want no write and a reason", got, out)
				}
				return
			}
			if got := lastBody(srv); got != tc.posted {
				t.Errorf("posted body = %q, want %q", got, tc.posted)
			}
		})
	}
}

// Classification: logic. Red when a config error stops being exit 2, before any forge call.
func TestStateAnswerConfigErrorExit2(t *testing.T) {
	for _, tc := range []struct{ name, toml string }{
		{"missing lighthouse.toml", filepath.Join(t.TempDir(), "none.toml")},
		{"empty label name", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := answerState(t)
			if tc.toml != "" {
				t.Setenv("LIGHTHOUSE_TOML", tc.toml)
			} else {
				stateToml(t, "\n[labels]\nneeds_action = \"\"\n", false)
			}
			code, out, errOut := runState(t, srv, nil, "answer", "7", "--question", "1", "--text", "klaar")
			if code != 2 || len(srv.Posts) != 0 {
				t.Errorf("state answer = %d, %q, stderr %q, posts %v; want 2 and no write", code, out, errOut, srv.Posts)
			}
		})
	}
}

// stateLabelCommand is the `label` subcommand of `state`.
func stateLabelCommand(t *testing.T) *cobra.Command {
	t.Helper()
	for _, c := range newStateCommandWith(newDefaultForgeOpener(), dbRunState("")).Commands() {
		if c.Name() == "label" {
			return c
		}
	}
	t.Fatal("no label command")
	return nil
}

// Red when the flags are missing from state label or the help stops naming them.
func TestStateLabelHasWaitFlags(t *testing.T) {
	label := stateLabelCommand(t)
	for _, f := range []string{"until", "check-on"} {
		if label.Flags().Lookup(f) == nil {
			t.Errorf("state label has no --%s", f)
		}
		if !strings.Contains(label.Short+label.Long, "--"+f) {
			t.Errorf("Short and Long of state label do not name --%s", f)
		}
	}
}

// Red when both flags together are not exit 2 before the forge.
func TestStateLabelBothWaitFlagsIsExit2(t *testing.T) {
	stateToml(t, stateLabels, true)
	srv := stateServer(t, nil, "opt-todo", "To do")
	code, out, _ := runState(t, srv, nil, "label", "7", "blocked_external", "--until", "2999-01-01", "--check-on", "2999-01-02")
	if code != 2 || !strings.HasPrefix(out, "state: ERROR — ") {
		t.Errorf("both flags = %d, %q; want 2 and an ERROR line", code, out)
	}
	if len(srv.Posts) != 0 || srv.Count("/repos/Owner/repo/issues/7") != 0 {
		t.Errorf("forge requests: posts %v; want none", srv.Posts)
	}
}

// legacyPendingMarker is the marker comment older versions wrote when a block replaced needs_action.
const legacyPendingMarker = `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` + "\nDe handeling blijft bewaard; needs_action komt terug zodra de blokkade weg is."
