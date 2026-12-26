// Package inboxact carries out what a human does with an item of the inbox outside the forge:
// answer a 🤖 Vraag, or report it or a needs_action label done. Each action reads the issue live
// first and is refused, without writing anything, when what the UI showed no longer holds.
package inboxact

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/issuestate"
	"github.com/CorneeldH/lighthouse/internal/protocol"
)

// doneText is the answer Done posts on a need: do question; tick reads it as the act done.
const doneText = "gedaan"

// The reasons of a refusal, in Dutch: a human reads them in the UI and the CLI.
const (
	reasonNoRole       = "%s mag geen Vragen beantwoorden: die rol staat niet in [dispatch] answer_permissions"
	reasonClosed       = "#%d is gesloten"
	reasonNotInStack   = "#%d staat niet in de stapel needs_action"
	reasonNoQuestion   = "op #%d staat geen open Vraag meer"
	reasonStale        = "de Vraag op #%d is niet meer de open Vraag: laad de inbox opnieuw"
	reasonAnswered     = "de Vraag op #%d is al beantwoord"
	reasonPoint        = "op deze Vraag op #%d leest de dispatcher alleen een antwoord van de forge: beantwoord deze Vraag op de forge, tot #417"
	reasonBadChoice    = "het antwoord past niet bij de Vraag op #%d: kies per deelvraag één van de opties"
	reasonBadFree      = "het antwoord past niet bij de Vraag op #%d: geef een antwoord in tekst dat niet met 🤖 of een lighthouse-marker begint"
	reasonRights       = "een antwoord op #%d geeft rechten op commit %s: bevestig het antwoord"
	reasonDoneRights   = "een antwoord op #%d geeft rechten: geef het via beantwoorden en bevestig het"
	reasonDoneDecide   = "de Vraag op #%d vraagt een keuze, geen gedaan: beantwoord hem"
	reasonOpenQuestion = "op #%d staat een open Vraag: meld die Vraag gedaan of beantwoord hem"
)

// Env is what the actions need from the outside: the state reader of the repo, the login of the
// token that writes, and the trust check of an author ([dispatch] answer_permissions, as
// dispatch.Trust.Trusted gives it). Trusted filters the comments too, as the dispatcher does.
type Env struct {
	State   issuestate.Env
	Login   func(ctx context.Context) (string, error)
	Trusted func(ctx context.Context, login string) (bool, error)
}

// AnswerRequest is an answer to the 🤖 Vraag with comment id QuestionID on issue Issue: with
// options one option index per sub-question in Choice, without options the text Free. Confirm
// confirms an answer that grants rights.
type AnswerRequest struct {
	Issue      int
	QuestionID int64
	Choice     []int
	Free       string
	Confirm    bool
}

// Result is the outcome of an action. Posted is true when the action landed (an answer posted,
// or the needs_action label taken off); URL is that of a posted comment. Reason is a Dutch
// sentence when Posted is false.
type Result struct {
	Posted bool
	URL    string
	Reason string
}

// ErrRefused is what every Refusal is (errors.Is): the action was refused, nothing was written.
var ErrRefused = errors.New("inboxact: refused")

// Refusal is a refused action with its Dutch Reason.
type Refusal struct {
	Reason string
}

func (r *Refusal) Error() string { return "inboxact: refused: " + r.Reason }

// Is makes a Refusal match ErrRefused.
func (r *Refusal) Is(target error) bool { return target == ErrRefused }

// refused is the Result and the Refusal of reason.
func refused(reason string) (Result, error) {
	return Result{Reason: reason}, &Refusal{Reason: reason}
}

// Role reports the login of the token and whether its role may answer: the same trust check as
// the dispatcher's.
func Role(ctx context.Context, env Env) (login string, ok bool, err error) {
	if login, err = env.Login(ctx); err != nil {
		return "", false, err
	}
	ok, err = env.Trusted(ctx, login)
	return login, ok, err
}

// live is the checked live read both actions start from.
type live struct {
	snap   issuestate.Snapshot
	status protocol.Status
}

// begin checks the role, reads issue nr live over the trusted comments and checks that it is
// open. A refusal comes back as a reason; err is a failed read.
func begin(ctx context.Context, env Env, nr int) (live, string, error) {
	login, ok, err := Role(ctx, env)
	if err != nil {
		return live{}, "", err
	}
	if !ok {
		return live{}, fmt.Sprintf(reasonNoRole, login), nil
	}
	snap, err := issuestate.Read(ctx, env.State, nr, counted(env, login))
	if err != nil {
		return live{}, "", err
	}
	if snap.Input.Closed {
		return live{}, fmt.Sprintf(reasonClosed, nr), nil
	}
	return live{snap: snap, status: protocol.Classify(snap.Comments)}, "", nil
}

// counted is the comments the dispatcher counts (dispatch.trustedComments): those of trusted
// authors, with a 🚀 only where token, the login that writes, put one. Classify treats a reply
// with any 🚀 as processed; a 🚀 of someone else must not hide an answer that tick still reads.
func counted(env Env, token string) issuestate.Filter {
	return func(ctx context.Context, f forge.Forge, nr int, all []protocol.Comment) ([]protocol.Comment, error) {
		out := make([]protocol.Comment, 0, len(all))
		for _, c := range all {
			ok, err := env.Trusted(ctx, c.Author)
			if err != nil {
				return nil, err
			}
			if !ok {
				continue
			}
			if c.Rockets, err = tokenRockets(ctx, f, nr, c, token); err != nil {
				return nil, err
			}
			out = append(out, c)
		}
		return out, nil
	}
}

// tokenRockets is 1 when token put a 🚀 on comment c of issue nr, else 0; it asks the forge only
// for a comment with a 🚀.
func tokenRockets(ctx context.Context, f forge.Forge, nr int, c protocol.Comment, token string) (int, error) {
	if c.Rockets == 0 {
		return 0, nil
	}
	logins, err := f.Acknowledgers(ctx, nr, c.ID)
	if err != nil || !slices.Contains(logins, token) {
		return 0, err
	}
	return 1, nil
}

// question checks that the open question of issue nr is the one with comment id and that the UI
// may answer it; "" when so, else the reason.
func (l live) question(nr int, id int64) string {
	st := l.status
	switch {
	case st.Header.Kind == protocol.KindQuestion && st.Comment.ID == id && len(st.Answers) > 0:
		return fmt.Sprintf(reasonAnswered, nr)
	case st.State != protocol.StateQuestion:
		return fmt.Sprintf(reasonNoQuestion, nr)
	case st.Comment.ID != id:
		return fmt.Sprintf(reasonStale, nr)
	case protocol.IsPointQuestion(st.Header):
		// Tick reads the answer through firstReadable, which skips the serve login's comments.
		return fmt.Sprintf(reasonPoint, nr)
	}
	return ""
}

// Answer posts the answer of req to the open 🤖 Vraag, after a live check: a trusted role, an
// open issue in needs_action, req.QuestionID the open question and not a point question, an
// answer that fits it, and Confirm for an answer that grants rights. On a refusal it writes
// nothing and returns a Refusal.
func Answer(ctx context.Context, env Env, req AnswerRequest) (Result, error) {
	l, reason, err := begin(ctx, env, req.Issue)
	if err != nil {
		return Result{}, err
	}
	if reason == "" && l.snap.State.State != issuestate.NeedsAction {
		reason = fmt.Sprintf(reasonNotInStack, req.Issue)
	}
	if reason == "" {
		reason = l.question(req.Issue, req.QuestionID)
	}
	if reason != "" {
		return refused(reason)
	}
	fields, _ := protocol.ParseQuestion(l.status.Comment.Body)
	text, err := protocol.RenderAnswer(fields, req.Choice, req.Free)
	if err != nil {
		return refused(fmt.Sprintf(badAnswer(fields), req.Issue))
	}
	if protocol.GrantsRights(l.status.Header) && !req.Confirm {
		return refused(fmt.Sprintf(reasonRights, req.Issue, l.status.Header.Fields["sha"]))
	}
	return post(ctx, l.snap.Forge, req.Issue, text)
}

// Done reports issue nr done. With questionID it answers that open need: do 🤖 Vraag with
// `gedaan`, so tick lets the run go on; a question that grants rights, a point question and a
// decide question are refused. Without one (0) it takes the needs_action label off an open
// issue that carries it and has no open question, and keeps every other label. On a refusal it
// writes nothing and returns a Refusal.
func Done(ctx context.Context, env Env, nr int, questionID int64) (Result, error) {
	l, reason, err := begin(ctx, env, nr)
	if err != nil {
		return Result{}, err
	}
	if reason == "" {
		reason = l.doneGate(nr, questionID)
	}
	if reason != "" {
		return refused(reason)
	}
	if questionID != 0 {
		return post(ctx, l.snap.Forge, nr, doneText)
	}
	if _, err := issuestate.ClearAction(ctx, l.snap.Forge, nr, l.snap.Labels); err != nil {
		return Result{}, err
	}
	return Result{Posted: true}, nil
}

// doneGate is the reason Done refuses issue nr with questionID, or "" when it may go on.
func (l live) doneGate(nr int, questionID int64) string {
	if questionID == 0 {
		switch {
		case l.status.State == protocol.StateQuestion:
			return fmt.Sprintf(reasonOpenQuestion, nr)
		case !slices.Contains(l.snap.Input.Labels, l.snap.Labels.NeedsAction):
			return fmt.Sprintf(reasonNotInStack, nr)
		}
		return ""
	}
	if reason := l.question(nr, questionID); reason != "" {
		return reason
	}
	fields, _ := protocol.ParseQuestion(l.status.Comment.Body)
	switch {
	case protocol.GrantsRights(l.status.Header):
		// Tick would read `gedaan` on the pusher's question as consent (KindPushRecover).
		return fmt.Sprintf(reasonDoneRights, nr)
	case protocol.NeedOf(fields) != protocol.NeedDo:
		return fmt.Sprintf(reasonDoneDecide, nr)
	}
	return ""
}

// badAnswer is the reason format for an answer RenderAnswer refuses on fields: the protocol error
// is English, the reason a human reads is Dutch. A question with options wants a choice each.
func badAnswer(fields protocol.QuestionFields) string {
	for _, q := range fields.Questions {
		if len(q.Options) > 0 {
			return reasonBadChoice
		}
	}
	return reasonBadFree
}

// post posts body on issue nr and reports it posted.
func post(ctx context.Context, f forge.Forge, nr int, body string) (Result, error) {
	c, err := f.CreateComment(ctx, nr, body)
	if err != nil {
		return Result{}, err
	}
	return Result{Posted: true, URL: c.URL}, nil
}
