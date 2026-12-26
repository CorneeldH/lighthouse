package issuestate

import (
	"context"
	"fmt"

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

// planWait decides, before the label edit, which comment goes with it: the marker of w when a
// date is set, FormNone when blocked_external is set without a date over an earlier trusted
// date, otherwise none (""). Only the last case reads the comments.
func (t target) planWait(ctx context.Context, nr int, key string, w waitdate.Wait, set bool) (string, error) {
	if set {
		name, _ := Name(key, t.labels)
		return waitdate.Render(w) + "\n\n" + waitSentence(w, name), nil
	}
	if key != keyBlockedExternal {
		return "", nil
	}
	trusted, err := waitdate.TrustedComments(ctx, t.f, nr, waitdate.NewTrust(t.f))
	if err != nil {
		return "", fmt.Errorf("could not check an earlier date, nothing was changed: %w", err)
	}
	if _, _, ok := waitdate.Current(trusted); !ok {
		return "", nil
	}
	return waitdate.Render(waitdate.Wait{Form: waitdate.FormNone}) + "\n\n" + noDateSentence, nil
}

// postWait writes the planned comment after the label edit; it returns the output suffix for w
// only once the comment is written.
func (t target) postWait(ctx context.Context, nr int, body string, w waitdate.Wait, set bool) (string, error) {
	if body == "" {
		return "", nil
	}
	if _, err := t.f.CreateComment(ctx, nr, body); err != nil {
		return "", err
	}
	if set {
		return waitSuffix(w), nil
	}
	return "", nil
}
