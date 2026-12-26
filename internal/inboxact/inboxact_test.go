package inboxact

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

const (
	issueNr    = 7
	questionID = 80
	// The default label names of a repo without [labels].
	labelAction  = "needs-action"
	labelSession = "needs-session"
	// Logins: the bot posts the questions, alice may answer, mallory and stranger may not.
	bot      = "bot"
	alice    = "alice"
	mallory  = "mallory"
	stranger = "stranger"
	postURL  = "https://forge/7#c81"
	// stackReason is the refusal of an issue outside the needs_action stack.
	stackReason = "#7 staat niet in de stapel needs_action"
	// A 🤖 Vraag with two sub-questions, as RenderQuestion writes it.
	choiceQuestion = "🤖 Vraag · #7 · fase p · taak t\n\n**Vraag 1:** Welke kleur?\n- **1a)** Rood\n- **1b)** Blauw\n\n" +
		"**Vraag 2:** Welke maat?\n- **2a)** Klein\n- **2b)** Groot\n\n**Max 1 comment als reactie.**"
	// A 🤖 Vraag that asks for an act, without options.
	doQuestion = "🤖 Vraag\nneed: do\n\nZet de secret DEPLOY_KEY."
	// The controller's hands 🤖 Vraag, as postHandsQuestion writes it: a reason and one question.
	handsQuestion = "🤖 Vraag · #7 t ([link](u)) · fase ?\nneed: do\nreason: reason_pusher_off\nrestart: handoff:63\n\n" +
		"**Waar het staat:** w\n**Wat er speelt:** x\n**Vraag:** Zet de pusher aan.\n- **a)** gedaan *(aanbevolen)*\n- **b)** geef terug\n\n" +
		"**Max 1 comment als reactie.**"
	// The pusher's 🤖 Vraag: a sha and no session footer.
	pusherQuestion = "🤖 Vraag\nneed: do\nsha: abc123\n\nMag de workflow mee?"
)

// fakeForge is the forge of one open issue 7 with labels and comments. It checks the issue
// number of every call; a method it does not override panics through the nil embed.
type fakeForge struct {
	forge.Forge
	closed   bool
	labels   []string
	comments []protocol.Comment
	// acks are the logins that put a 🚀 on a comment, by comment id.
	acks map[int64][]string
	// fail is returned by every write, ackErr by Acknowledgers.
	fail, ackErr error

	posted []string
	edits  []forge.IssueEdit
}

func (f *fakeForge) check(nr int) error {
	if nr != issueNr {
		return errors.New("unexpected issue")
	}
	return nil
}

func (f *fakeForge) Issue(_ context.Context, nr int) (forge.Issue, error) {
	state := "open"
	if f.closed {
		state = "closed"
	}
	return forge.Issue{Number: issueNr, State: state, Labels: slices.Clone(f.labels)}, f.check(nr)
}

func (f *fakeForge) BlockedBy(_ context.Context, nr int) ([]forge.Blocker, error) {
	return nil, f.check(nr)
}

func (f *fakeForge) Comments(_ context.Context, nr int) ([]protocol.Comment, error) {
	return slices.Clone(f.comments), f.check(nr)
}

func (f *fakeForge) Acknowledgers(_ context.Context, nr int, id int64) ([]string, error) {
	if err := cmpOr(f.check(nr), f.ackErr); err != nil {
		return nil, err
	}
	return f.acks[id], nil
}

// cmpOr is the first non-nil error.
func cmpOr(errs ...error) error {
	for _, err := range errs {
		if err != nil {
			return err
		}
	}
	return nil
}

func (f *fakeForge) CreateComment(_ context.Context, nr int, body string) (protocol.Comment, error) {
	if err := cmpOr(f.check(nr), f.fail); err != nil {
		return protocol.Comment{}, err
	}
	f.posted = append(f.posted, body)
	c := protocol.Comment{ID: int64(questionID + len(f.posted)), Author: alice, Body: body, URL: postURL}
	f.comments = append(f.comments, c)
	return c, nil
}

func (f *fakeForge) EditIssue(_ context.Context, nr int, e forge.IssueEdit) (forge.Issue, error) {
	if err := cmpOr(f.check(nr), f.fail); err != nil {
		return forge.Issue{}, err
	}
	f.edits = append(f.edits, e)
	f.labels = slices.DeleteFunc(f.labels, func(s string) bool { return slices.Contains(e.RemoveLabels, s) })
	return forge.Issue{Number: issueNr, Labels: slices.Clone(f.labels)}, nil
}

// question is the 🤖 Vraag comment with id questionID, by the bot.
func question(body string) protocol.Comment {
	return protocol.Comment{ID: questionID, Author: bot, Body: body}
}

// reply is a later comment by author.
func reply(id int64, author, body string) protocol.Comment {
	return protocol.Comment{ID: id, Author: author, Body: body}
}

// open is an open issue with needs_action and the given comments.
func open(comments ...protocol.Comment) *fakeForge {
	return &fakeForge{labels: []string{labelAction}, comments: comments}
}

// testEnv is the Env of a repo without [labels] on f, as login; bot and alice are trusted.
func testEnv(t *testing.T, f *fakeForge, login string) Env {
	t.Helper()
	path := filepath.Join(t.TempDir(), "lighthouse.toml")
	if err := os.WriteFile(path, []byte("[forge]\nrepo = \"Owner/repo\"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return Env{
		State: issuestate.Env{
			Config: func() (*config.Config, error) { return &config.Config{Path: path, Repo: "Owner/repo"}, nil },
			Forge:  func(context.Context) (forge.Forge, error) { return f, nil },
			Run:    func(context.Context, string, int) (string, error) { return "", nil },
		},
		Login:   func(context.Context) (string, error) { return login, nil },
		Trusted: func(_ context.Context, l string) (bool, error) { return l == bot || l == alice, nil },
	}
}

// answerReq is an answer to the question with id questionID on issue 7.
func answerReq(choice []int, free string, confirm bool) AnswerRequest {
	return AnswerRequest{Issue: issueNr, QuestionID: questionID, Choice: choice, Free: free, Confirm: confirm}
}

// wantRefused fails unless the action was refused with a Refusal whose reason holds every part of
// want, and f saw no comment and no label edit.
func wantRefused(t *testing.T, f *fakeForge, res Result, err error, want ...string) {
	t.Helper()
	var r *Refusal
	if !errors.Is(err, ErrRefused) || !errors.As(err, &r) {
		t.Fatalf("err = %v; want a Refusal", err)
	}
	if res.Posted || res.Reason == "" || res.Reason != r.Reason {
		t.Errorf("Result = %+v, Refusal reason %q; want not posted with that reason", res, r.Reason)
	}
	for _, part := range want {
		if !strings.Contains(res.Reason, part) {
			t.Errorf("Reason %q lacks %q", res.Reason, part)
		}
	}
	if len(f.posted) != 0 || len(f.edits) != 0 {
		t.Errorf("refused, yet posted %q and edited %+v", f.posted, f.edits)
	}
}

// wantPosted fails unless exactly body was posted and the result says so.
func wantPosted(t *testing.T, f *fakeForge, res Result, err error, body string) {
	t.Helper()
	if err != nil {
		t.Fatalf("err = %v; want none", err)
	}
	if !res.Posted || res.URL != postURL || res.Reason != "" {
		t.Errorf("Result = %+v; want posted at %s", res, postURL)
	}
	if !slices.Equal(f.posted, []string{body}) || len(f.edits) != 0 {
		t.Errorf("posted %q, edits %+v; want only %q", f.posted, f.edits, body)
	}
}

// Classification: logic. Red when Answer posts another text than RenderAnswer of the chosen
// options, or posts nothing.
func TestAnswerPostsFixedAnswer(t *testing.T) {
	f := open(question(choiceQuestion))
	res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq([]int{1, 0}, "", false))
	wantPosted(t, f, res, err, "1. Welke kleur? → Blauw\n2. Welke maat? → Klein")
}

// Classification: logic. Red when the answer to the controller's hands question is anything but
// the bare option text tick matches: a numbered line with the give-back option is read as done.
func TestAnswerHandsQuestionPostsBareOption(t *testing.T) {
	for choice, want := range []string{"gedaan", "geef terug"} {
		f := open(question(handsQuestion))
		res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq([]int{choice}, "", false))
		wantPosted(t, f, res, err, want)
	}
}

// Classification: logic. Red when Answer posts an answer that does not fit the question: too few
// choices for the sub-questions, a choice out of range, or an empty free answer.
func TestAnswerRefusesBadAnswer(t *testing.T) {
	const (
		choiceReason = "het antwoord past niet bij de Vraag op #7: kies per deelvraag één van de opties"
		freeReason   = "het antwoord past niet bij de Vraag op #7: geef een antwoord in tekst dat niet met 🤖 of een lighthouse-marker begint"
	)
	for name, tc := range map[string]struct {
		body   string
		choice []int
		free   string
		want   string
	}{
		"one choice for two questions": {choiceQuestion, []int{1}, "", choiceReason},
		"choice out of range":          {choiceQuestion, []int{0, 2}, "", choiceReason},
		"empty free answer":            {doQuestion, nil, "  ", freeReason},
		"free answer is a header":      {doQuestion, nil, "🤖 Klaar", freeReason},
	} {
		t.Run(name, func(t *testing.T) {
			f := open(question(tc.body))
			res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq(tc.choice, tc.free, false))
			wantRefused(t, f, res, err)
			if res.Reason != tc.want {
				t.Errorf("Reason = %q; want %q", res.Reason, tc.want)
			}
		})
	}
}

// Classification: logic. Red when Answer posts for a login without a trusted role (AC5), or the
// reason stops naming the login and the setting.
func TestAnswerRefusesWithoutRole(t *testing.T) {
	f := open(question(doQuestion))
	res, err := Answer(context.Background(), testEnv(t, f, mallory), answerReq(nil, "klaar", false))
	wantRefused(t, f, res, err, mallory, "[dispatch] answer_permissions")
}

// Classification: logic. Red when Role trusts a login the trust check refuses, or the other way.
func TestRole(t *testing.T) {
	for login, want := range map[string]bool{alice: true, mallory: false} {
		got, ok, err := Role(context.Background(), testEnv(t, open(), login))
		if err != nil || got != login || ok != want {
			t.Errorf("Role as %s = %q, %v, %v; want %q, %v", login, got, ok, err, login, want)
		}
	}
}

// Classification: logic. Red when Answer answers a question the UI did not show: the open
// question has another id than the request names.
func TestAnswerRefusesStaleQuestion(t *testing.T) {
	f := open(question(doQuestion))
	req := answerReq(nil, "klaar", false)
	req.QuestionID = questionID - 1
	res, err := Answer(context.Background(), testEnv(t, f, alice), req)
	wantRefused(t, f, res, err)
}

// Classification: logic. Red when Answer posts a second answer to a question a trusted author
// already answered.
func TestAnswerRefusesAnswered(t *testing.T) {
	f := open(question(doQuestion), reply(81, alice, "klaar"))
	res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq(nil, "nog eens", false))
	wantRefused(t, f, res, err, "al beantwoord")
}

// Classification: logic. Red when Answer posts on a closed issue or on one that is not in the
// needs_action stack (AC4).
func TestAnswerRefusesClosedOrWrongStack(t *testing.T) {
	for name, tc := range map[string]struct {
		f    *fakeForge
		want string
	}{
		"closed":        {&fakeForge{closed: true, labels: []string{labelAction}, comments: []protocol.Comment{question(doQuestion)}}, "#7 is gesloten"},
		"needs_session": {&fakeForge{labels: []string{labelSession}}, stackReason},
		"ready":         {&fakeForge{}, stackReason},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Answer(context.Background(), testEnv(t, tc.f, alice), answerReq(nil, "klaar", false))
			wantRefused(t, tc.f, res, err, tc.want)
		})
	}
}

// pointQuestions are the 🤖 Vragen the dispatcher answers itself, per point.
var pointQuestions = map[string]string{
	protocol.PointWorkflowMerge:   "🤖 Vraag\nneed: do\npoint: workflow-merge\npr: 5\nhead: abc\n\nMergen?",
	protocol.PointDecisionsChange: "🤖 Vraag\nneed: do\npoint: decisions-change\npr: 5\nhead: abc\n\nAkkoord?",
	protocol.PointCIRerun:         "🤖 Vraag\nneed: do\npoint: ci-rerun\npr: 5\nhead: abc\njob: test\n\nOpnieuw?",
}

// Classification: logic. Red when Answer or Done answers a point question from the UI: tick
// skips the serve login's comment there, so the answer would be lost.
func TestAnswerRefusesPointQuestion(t *testing.T) {
	for point, body := range pointQuestions {
		t.Run(point, func(t *testing.T) {
			f := open(question(body))
			res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq(nil, "ja", true))
			wantRefused(t, f, res, err, "#417")
			res, err = Done(context.Background(), testEnv(t, f, alice), issueNr, questionID)
			wantRefused(t, f, res, err, "#417")
		})
	}
}

// Classification: logic. Red when Answer classifies the comments before it drops the untrusted
// ones: the stranger's reply then counts as an answer and Answer refuses.
func TestAnswerFiltersUntrustedComments(t *testing.T) {
	f := open(question(doQuestion), reply(81, stranger, "klaar hoor"))
	res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq(nil, "klaar", false))
	wantPosted(t, f, res, err, "klaar")
}

// Classification: logic. Red when an answer that grants rights is posted without Confirm, or the
// reason stops naming the issue and the sha, or a confirmed one is refused.
func TestAnswerNeedsConfirmForRights(t *testing.T) {
	f := open(question(pusherQuestion))
	res, err := Answer(context.Background(), testEnv(t, f, alice), answerReq(nil, "ja", false))
	wantRefused(t, f, res, err, "#7", "abc123")
	res, err = Answer(context.Background(), testEnv(t, f, alice), answerReq(nil, "ja", true))
	wantPosted(t, f, res, err, "ja")
}

// Classification: logic. Red when Done on an open need: do question posts another text than
// `gedaan`, posts nothing, or edits the labels.
func TestDoneQuestionNeedDo(t *testing.T) {
	f := open(question(doQuestion))
	res, err := Done(context.Background(), testEnv(t, f, alice), issueNr, questionID)
	wantPosted(t, f, res, err, "gedaan")
}

// Classification: logic. Red when Done answers a question it may not: one that grants rights or
// is a point question (tick would read `gedaan` as consent), a decide question, a stale id, or
// without a trusted role.
func TestDoneRefusesRightsQuestion(t *testing.T) {
	for name, tc := range map[string]struct {
		body  string
		id    int64
		login string
		want  string
	}{
		"pusher":     {pusherQuestion, questionID, alice, "bevestig"},
		"merge":      {pointQuestions[protocol.PointWorkflowMerge], questionID, alice, "#417"},
		"decide":     {choiceQuestion, questionID, alice, "#7"},
		"stale id":   {doQuestion, questionID + 5, alice, "#7"},
		"no role":    {doQuestion, questionID, mallory, mallory},
		"no open id": {doQuestion, 0, alice, "#7"},
	} {
		t.Run(name, func(t *testing.T) {
			f := open(question(tc.body))
			res, err := Done(context.Background(), testEnv(t, f, tc.login), issueNr, tc.id)
			wantRefused(t, f, res, err, tc.want)
		})
	}
}

// Classification: logic. Red when Done without a question removes more than needs_action, or
// nothing (AC2).
func TestDoneRemovesLabelKeepsOthers(t *testing.T) {
	f := &fakeForge{labels: []string{labelAction, labelSession}}
	res, err := Done(context.Background(), testEnv(t, f, alice), issueNr, 0)
	if err != nil || !res.Posted || res.Reason != "" {
		t.Fatalf("Done = %+v, %v; want done", res, err)
	}
	if len(f.edits) != 1 || !slices.Equal(f.edits[0].RemoveLabels, []string{labelAction}) || len(f.edits[0].AddLabels) != 0 {
		t.Errorf("edits = %+v; want one that removes only %s", f.edits, labelAction)
	}
	if !slices.Equal(f.labels, []string{labelSession}) || len(f.posted) != 0 {
		t.Errorf("labels %q, posted %q; want [%s] and no comment", f.labels, f.posted, labelSession)
	}
}

// Classification: logic. Red when Done takes an issue out of a stack it is not in: no
// needs_action label, a closed issue, or a question id while none is open.
func TestDoneRefusesNotInStack(t *testing.T) {
	for name, tc := range map[string]struct {
		f  *fakeForge
		id int64
	}{
		"no needs_action":     {&fakeForge{labels: []string{labelSession}}, 0},
		"closed":              {&fakeForge{closed: true, labels: []string{labelAction}}, 0},
		"answered meanwhile":  {open(question(doQuestion), reply(81, alice, "klaar")), questionID},
		"id without question": {open(), questionID},
	} {
		t.Run(name, func(t *testing.T) {
			res, err := Done(context.Background(), testEnv(t, tc.f, alice), issueNr, tc.id)
			wantRefused(t, tc.f, res, err, "#7")
		})
	}
}

// rocketed is a reply by alice that carries one 🚀.
func rocketed() protocol.Comment {
	c := reply(81, alice, "klaar")
	c.Rockets = 1
	return c
}

// Classification: logic. Red when a 🚀 of someone other than the token's login hides an answer:
// tick still reads that answer, so a second one must be refused. A 🚀 of the token's login (alice
// here) marks the reply processed, as tick reads it, and the question stays open.
func TestAnswerCountsOnlyTheTokensRocket(t *testing.T) {
	third := open(question(doQuestion), rocketed())
	third.acks = map[int64][]string{81: {mallory}}
	res, err := Answer(context.Background(), testEnv(t, third, alice), answerReq(nil, "nog eens", false))
	wantRefused(t, third, res, err, "al beantwoord")

	token := open(question(doQuestion), rocketed())
	token.acks = map[int64][]string{81: {mallory, alice}}
	res, err = Answer(context.Background(), testEnv(t, token, alice), answerReq(nil, "nog eens", false))
	wantPosted(t, token, res, err, "nog eens")
}

var errBoom = errors.New("boom")

// Classification: logic. Red when a failed login, trust check, 🚀 read or write is swallowed or
// turned into a refusal instead of coming back as the error.
func TestActionsReturnForgeErrors(t *testing.T) {
	for name, tc := range map[string]struct {
		f   *fakeForge
		env func(*Env)
		act func(context.Context, Env) (Result, error)
	}{
		"login":         {open(question(doQuestion)), func(e *Env) { e.Login = func(context.Context) (string, error) { return "", errBoom } }, doneQuestion},
		"trust":         {open(question(doQuestion)), func(e *Env) { e.Trusted = func(context.Context, string) (bool, error) { return false, errBoom } }, doneQuestion},
		"acknowledgers": {&fakeForge{labels: []string{labelAction}, comments: []protocol.Comment{question(doQuestion), rocketed()}, ackErr: errBoom}, nil, doneQuestion},
		"comment":       {&fakeForge{labels: []string{labelAction}, comments: []protocol.Comment{question(doQuestion)}, fail: errBoom}, nil, doneQuestion},
		"label":         {&fakeForge{labels: []string{labelAction}, fail: errBoom}, nil, doneLabel},
	} {
		t.Run(name, func(t *testing.T) {
			env := testEnv(t, tc.f, alice)
			if tc.env != nil {
				tc.env(&env)
			}
			res, err := tc.act(context.Background(), env)
			if !errors.Is(err, errBoom) || errors.Is(err, ErrRefused) || res.Posted {
				t.Errorf("= %+v, %v; want the error %v, not posted", res, err, errBoom)
			}
		})
	}
}

// doneQuestion reports the question with id questionID on issue 7 done.
func doneQuestion(ctx context.Context, env Env) (Result, error) {
	return Done(ctx, env, issueNr, questionID)
}

// doneLabel reports issue 7 done without a question.
func doneLabel(ctx context.Context, env Env) (Result, error) { return Done(ctx, env, issueNr, 0) }
