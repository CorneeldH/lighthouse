package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/questionstat"
	"github.com/CorneeldH/lighthouse/internal/store"
)

const fixtureProjects = "../questionstat/testdata/projects"

// constClassifier places every item in one kind.
type constClassifier questionstat.Kind

func (c constClassifier) Classify(context.Context, questionstat.Item) (questionstat.Kind, error) {
	return questionstat.Kind(c), nil
}

func testQuestionsEnv(t *testing.T, cwd string) (questionsEnv, string) {
	t.Helper()
	dbPath := filepath.Join(t.TempDir(), "x.db")
	return questionsEnv{
		Cwd:        cwd,
		Getenv:     func(string) string { return "" },
		Home:       t.TempDir(),
		Classifier: constClassifier(questionstat.KindTechnical),
		Now:        func() time.Time { return time.Date(2026, 12, 26, 12, 0, 0, 0, time.UTC) },
		OpenDB:     func(ctx context.Context) (*store.Store, error) { return store.Open(ctx, dbPath) },
	}, dbPath
}

func runQuestions(t *testing.T, env questionsEnv, args ...string) (string, string, error) {
	t.Helper()
	cmd := newQuestionsMeasureCommand(env)
	var out, errOut bytes.Buffer
	cmd.SetOut(&out)
	cmd.SetErr(&errOut)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return out.String(), errOut.String(), err
}

func scoreRows(t *testing.T, dbPath string) int {
	t.Helper()
	st, err := store.Open(context.Background(), dbPath)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = st.Close() }()
	var n int
	if err := st.DB.QueryRow(`SELECT count(*) FROM scores WHERE subject_kind = 'question'`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

// Red when the output of measure carries a question, an option, an answer or a project name.
func TestMeasureOutputHasOnlyCounts(t *testing.T) {
	env, _ := testQuestionsEnv(t, t.TempDir())
	out, _, err := runQuestions(t, env, "--transcripts", fixtureProjects, "--sample", "3")
	if err != nil {
		t.Fatal(err)
	}
	for _, leak := range []string{"Which", "colour", "Colour", "Red", "Blue", "Round", "Square", "my own words", "proj-a", "invented"} {
		if strings.Contains(out, leak) {
			t.Errorf("output contains %q:\n%s", leak, out)
		}
	}
	for _, want := range []string{"technical", "recommended=1", "other_option=1", "no_recommendation=", "unknown"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
}

// Red when a second --write-scores adds rows, or when an item without recommendation or answer,
// or of kind unknown, is written.
func TestMeasureWriteScoresIdempotent(t *testing.T) {
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "lighthouse.toml"), []byte("[forge]\nrepo = \"o/r\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env, dbPath := testQuestionsEnv(t, cwd)
	for i := 0; i < 2; i++ {
		if _, _, err := runQuestions(t, env, "--transcripts", fixtureProjects, "--write-scores"); err != nil {
			t.Fatalf("run %d: %v", i, err)
		}
	}
	// colour and shape have a recommendation and an answer: two scores each.
	if n := scoreRows(t, dbPath); n != 4 {
		t.Errorf("scores = %d, want 4", n)
	}
	unknown, dbPath2 := testQuestionsEnv(t, cwd)
	unknown.Classifier = constClassifier(questionstat.KindUnknown)
	if _, _, err := runQuestions(t, unknown, "--transcripts", fixtureProjects, "--write-scores"); err != nil {
		t.Fatal(err)
	}
	if n := scoreRows(t, dbPath2); n != 0 {
		t.Errorf("scores of unknown kind = %d, want 0", n)
	}
}

// Red when --issue-comments does not feed the controller questions into the counts.
func TestMeasureIssueComments(t *testing.T) {
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, "lighthouse.toml"), []byte("[forge]\nrepo = \"o/r\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	env, _ := testQuestionsEnv(t, cwd)
	body := protocol.RenderQuestion(protocol.QuestionMeta{Issue: 1, Session: "s"}, protocol.QuestionFields{
		Phase: "p", Task: "t", Where: "w", What: "x", Questions: []protocol.Question{{
			Question: "Secret topic?", Options: []protocol.Option{{Text: "Alpha", Recommended: true}, {Text: "Beta"}},
		}}}, "en")
	env.IssueComments = func(context.Context, string) ([][]protocol.Comment, error) {
		return [][]protocol.Comment{{{ID: 7, Body: body}, {ID: 8, Body: "1a"}}}, nil
	}
	out, _, err := runQuestions(t, env, "--transcripts", t.TempDir(), "--issue-comments")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "recommended=1") || strings.Contains(out, "Secret") || strings.Contains(out, "Alpha") {
		t.Errorf("output = %s", out)
	}
}

func TestRightsDefaultsAsk(t *testing.T) {
	cwd := t.TempDir()
	env, _ := testQuestionsEnv(t, cwd)
	run := func() (string, string) {
		cmd := newQuestionsRightsCommand(env)
		var out, errOut bytes.Buffer
		cmd.SetOut(&out)
		cmd.SetErr(&errOut)
		cmd.SetArgs(nil)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		return out.String(), errOut.String()
	}
	out, _ := run()
	if want := "technical ask\ninteraction ask\nmodel ask\n"; out != want {
		t.Errorf("no file: %q, want %q", out, want)
	}
	toml := "[question_rights]\ntechnical = \"self\"\nmodel = \"maybe\"\n"
	if err := os.WriteFile(filepath.Join(cwd, "lighthouse.toml"), []byte(toml), 0o644); err != nil {
		t.Fatal(err)
	}
	out, errOut := run()
	if want := "technical self\ninteraction ask\nmodel ask\n"; out != want {
		t.Errorf("with settings: %q, want %q", out, want)
	}
	if !strings.Contains(errOut, "model") {
		t.Errorf("stderr = %q, want a note on model", errOut)
	}
}

// Red when the share counts a message with an AskUserQuestion, ignores the limit N, or prints text.
func TestChatSampleShare(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "proj-x")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	asst := func(blocks string) string {
		return `{"type":"assistant","message":{"role":"assistant","content":[` + blocks + `]}}` + "\n"
	}
	text := func(s string) string { return `{"type":"text","text":"` + s + `"}` }
	ask := `{"type":"tool_use","id":"t","name":"AskUserQuestion","input":{"questions":[]}}`
	first := asst(text("Mijn voorkeur is optie B")) + asst(text("I recommend option A")) +
		asst(text("I recommend this")+","+ask) + asst(text("plain answer"))
	if err := os.WriteFile(filepath.Join(dir, "a.jsonl"), []byte(first), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "b.jsonl"), []byte(asst(text("I recommend more"))), 0o644); err != nil {
		t.Fatal(err)
	}
	env, _ := testQuestionsEnv(t, t.TempDir())
	out, _, err := runQuestions(t, env, "--transcripts", root, "--chat-sample", "1")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "chat_sample: transcripts=1 messages=4 preference=2 share=50%") {
		t.Errorf("output = %s", out)
	}
	for _, leak := range []string{"voorkeur", "option B", "proj-x"} {
		if strings.Contains(out, leak) {
			t.Errorf("output contains %q", leak)
		}
	}
}

// Red when --sample prints no row number for an own_text answer, or prints its text.
func TestMeasureSampleRows(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "proj-y")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	lines := `{"message":{"role":"assistant","content":[{"type":"tool_use","id":"toolu_Z","name":"AskUserQuestion","input":{"questions":[{"question":"Zebra topic?","options":[{"label":"Stripe (Recommended)"},{"label":"Dot"}]}]}}]}}` + "\n" +
		`{"message":{"role":"user","content":[{"type":"tool_result","tool_use_id":"toolu_Z","content":"ok"}]},"toolUseResult":{"answers":{"Zebra topic?":"something secret"}}}` + "\n"
	if err := os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(lines), 0o644); err != nil {
		t.Fatal(err)
	}
	env, _ := testQuestionsEnv(t, t.TempDir())
	out, _, err := runQuestions(t, env, "--transcripts", root, "--sample", "5")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "own_text=1") || !strings.Contains(out, "sample row 1 id ") {
		t.Errorf("output = %s", out)
	}
	for _, leak := range []string{"Zebra", "Stripe", "secret", "proj-y"} {
		if strings.Contains(out, leak) {
			t.Errorf("output contains %q", leak)
		}
	}
}
