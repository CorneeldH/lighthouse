package issuestate

import (
	"context"
	"fmt"
	"slices"

	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/waitdate"
)

const noDateSentence = "Zetten zonder datum laat de eerdere datum vervallen."

// waitSentence is the Dutch line under the marker of w; label is the name of the label.
func waitSentence(w waitdate.Wait, label string) string {
	if w.Form == waitdate.FormCheckOn {
		return fmt.Sprintf("Controle op %s; de tick vraagt dan om na te gaan hoe het staat.", w.Date)
	}
	return fmt.Sprintf("Blokkade tot en met %s; de tick haalt %s daarna weg.", w.Date, label)
}

// waitSuffix is what labelLine gets behind it for w: `, until <date>` or `, check on <date>`.
func waitSuffix(w waitdate.Wait) string {
	if w.Form == waitdate.FormCheckOn {
		return ", check on " + w.Date
	}
	return ", until " + w.Date
}

// waitPlan is what Label decides before the label edit. body is the comment to post after it
// ("" for none). discard says that the needs_action on the issue was set by a check_on fire and
// is removed with the new block. skipped says that blocked_issue keeps blocked_external off, so no date is set.
type waitPlan struct {
	body             string
	discard, skipped bool
}

// planWait decides, before the label edit, what goes with it. Only blocked_external has a plan;
// with blocked_issue on the issue (before) it is skipped. Otherwise it reads the comments: a
// fired check_on prompt is discarded (firedPrompt), and the comment is the marker of w when a
// date is set, FormNone over an earlier trusted date, otherwise none. A failed read changes nothing.
func (t target) planWait(ctx context.Context, nr int, key string, before []string, w waitdate.Wait, set bool) (waitPlan, error) {
	if key != KeyBlockedExternal {
		return waitPlan{}, nil
	}
	if hasKey(before, KeyBlockedIssue, t.labels) {
		return waitPlan{skipped: true}, nil
	}
	all, trusted, err := t.readComments(ctx, nr)
	if err != nil {
		return waitPlan{}, fmt.Errorf("could not check an earlier date, nothing was changed: %w", err)
	}
	p := waitPlan{discard: firedPrompt(all, trusted)}
	_, _, current := waitdate.Current(trusted)
	switch {
	case set:
		name, _ := Name(key, t.labels)
		p.body = waitdate.Render(w) + "\n\n" + waitSentence(w, name)
	case current:
		p.body = waitdate.Render(waitdate.Wait{Form: waitdate.FormNone}) + "\n\n" + noDateSentence
	}
	return p, nil
}

// readComments reads every comment of issue nr and the trusted ones among them.
func (t target) readComments(ctx context.Context, nr int) (all, trusted []protocol.Comment, err error) {
	all, err = t.f.Comments(ctx, nr)
	if err != nil {
		return nil, nil, fmt.Errorf("comments of #%d: %w", nr, err)
	}
	trusted, err = waitdate.NewTrust(t.f).Filter(ctx, all)
	return all, trusted, err
}

// firedPrompt reports whether the newest trusted wait marker is a check_on that the tick has
// fired (a fired marker for its date after it): the needs_action on the issue is then the prompt
// of that fire, not an action to save. Discarding removes that needs_action with the new block;
// a legacy marker open before the fire stays open, so Restore still brings its action back. The fired marker
// counts whoever wrote it, since the tick login is not known here; a forged one can only keep
// a new marker from being written.
func firedPrompt(all, trusted []protocol.Comment) bool {
	w, marker, ok := waitdate.Current(trusted)
	if !ok || w.Form != waitdate.FormCheckOn {
		return false
	}
	i := slices.IndexFunc(all, func(c protocol.Comment) bool { return c.ID == marker.ID })
	return i >= 0 && slices.ContainsFunc(all[i+1:], func(c protocol.Comment) bool {
		d, ok := waitdate.ParseFired(c.Body)
		return ok && d == w.Date
	})
}

// skippedLine is the notice when a date was asked for but blocked_issue keeps blocked_external off.
const skippedLine = "\nlabel: #%d krijgt geen datum: blocked_external is niet gezet, want blocked_issue staat erop"

// postWait writes the planned comment after the label edit; it returns the output suffix for w
// only once the comment is written, or the skipped notice when a date was asked for in vain.
func (t target) postWait(ctx context.Context, nr int, p waitPlan, w waitdate.Wait, set bool) (string, error) {
	if p.skipped && set {
		return fmt.Sprintf(skippedLine, nr), nil
	}
	if p.body == "" {
		return "", nil
	}
	if _, err := t.f.CreateComment(ctx, nr, p.body); err != nil {
		return "", err
	}
	if set {
		return waitSuffix(w), nil
	}
	return "", nil
}
