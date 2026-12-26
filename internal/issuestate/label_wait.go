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

// postWait writes the wait marker comment after a label edit and returns the suffix for the
// output line. With a date it posts that date; without one, only on blocked_external with an
// earlier trusted date, it posts FormNone so the earlier date lapses.
func (t target) postWait(ctx context.Context, nr int, key string, w waitdate.Wait, set bool) (string, error) {
	if set {
		name, _ := Name(key, t.labels)
		_, err := t.f.CreateComment(ctx, nr, waitdate.Render(w)+"\n\n"+waitSentence(w, name))
		return waitSuffix(w), err
	}
	if key != keyBlockedExternal {
		return "", nil
	}
	trusted, err := waitdate.TrustedComments(ctx, t.f, nr, waitdate.NewTrust(t.f))
	if err != nil {
		return "", err
	}
	if _, _, ok := waitdate.Current(trusted); !ok {
		return "", nil
	}
	_, err = t.f.CreateComment(ctx, nr, waitdate.Render(waitdate.Wait{Form: waitdate.FormNone})+"\n\n"+noDateSentence)
	return "", err
}
