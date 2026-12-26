package issuestate

import (
	"context"
	"encoding/json"
	"regexp"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// The kinds of the pending markers. A pending_action marker says that a block replaced the
// needs_action label; a pending_action_restored marker closes it. The last one decides.
const (
	kindPending  = "pending_action"
	kindRestored = "pending_action_restored"
)

// The comments of the pending markers: the marker on line 1, then one sentence for the reader.
// clearedComment closes the marker as restoredComment does, for a done report (ClearAction).
const (
	restoredLine    = `<!-- lighthouse: {"kind":"pending_action_restored"} -->`
	pendingComment  = `<!-- lighthouse: {"kind":"pending_action","key":"needs_action"} -->` + "\nDe handeling blijft bewaard; needs_action komt terug zodra de blokkade weg is."
	restoredComment = restoredLine + "\nDe bewaarde handeling is afgesloten; needs_action staat weer op het issue of is door een mens gezet."
	clearedComment  = restoredLine + "\nDe bewaarde handeling is afgesloten; needs_action is als gedaan gemeld en van het issue gehaald."
)

// pendingLine is the marker line, the same `<!-- lighthouse: {json} -->` form as an artefact.
var pendingLine = regexp.MustCompile(`^<!-- lighthouse: (\{.*\}) -->$`)

// PendingMarker is the comment that marks the saved action of an issue, the marker on line 1.
func PendingMarker() string { return pendingComment }

// pendingRestoredMarker is the comment that closes the pending marker.
func pendingRestoredMarker() string { return restoredComment }

// pendingKind is the pending marker kind on the first line of body; "" for any other comment,
// an artefact comment included.
func pendingKind(body string) string {
	first, _, _ := strings.Cut(strings.TrimSpace(body), "\n")
	m := pendingLine.FindStringSubmatch(strings.TrimSpace(first))
	if m == nil {
		return ""
	}
	var meta struct {
		Kind string `json:"kind"`
	}
	if json.Unmarshal([]byte(m[1]), &meta) != nil || (meta.Kind != kindPending && meta.Kind != kindRestored) {
		return ""
	}
	return meta.Kind
}

// PendingOpen reports whether the last pending marker in comments is a pending_action marker.
func PendingOpen(comments []protocol.Comment) bool {
	for _, c := range slices.Backward(comments) {
		if k := pendingKind(c.Body); k != "" {
			return k == kindPending
		}
	}
	return false
}

// settlePending writes the marker an Apply of wantKey with edit e needs, before its label edit:
// a pending marker when e saves the action and none is open, a restored marker when a human
// sets needs_action while one is open. It reads the comments only for those two cases.
func settlePending(ctx context.Context, f forge.Forge, nr int, wantKey string, e LabelEdit) error {
	if !e.SavedAction && wantKey != keyNeedsAction {
		return nil
	}
	cs, err := f.Comments(ctx, nr)
	if err != nil {
		return err
	}
	open := PendingOpen(cs)
	switch {
	case e.SavedAction && !open:
		_, err = f.CreateComment(ctx, nr, pendingComment)
	case wantKey == keyNeedsAction && open:
		_, err = f.CreateComment(ctx, nr, restoredComment)
	}
	return err
}

// closePending posts closing when the pending marker of issue nr is open, and nothing otherwise.
func closePending(ctx context.Context, f forge.Forge, nr int, closing string) error {
	cs, err := f.Comments(ctx, nr)
	if err != nil || !PendingOpen(cs) {
		return err
	}
	_, err = f.CreateComment(ctx, nr, closing)
	return err
}

// Restore puts needs_action back on issue nr when its pending marker is open and neither block
// label is there; it then closes the marker. Only the labels count: an open blocked_by relation
// does not keep the action away. restored is false, with no write, when there is nothing to do.
// The label goes first: a failed closing comment leaves the marker open, and a second Restore
// finishes it.
func Restore(ctx context.Context, f forge.Forge, nr int, l repoconfig.Labels) (restored bool, err error) {
	name, ok := Name(keyNeedsAction, l)
	if !ok {
		return false, keyError(keyNeedsAction)
	}
	is, err := f.Issue(ctx, nr)
	if err != nil || hasKey(is.Labels, keyBlockedIssue, l) || hasKey(is.Labels, keyBlockedExternal, l) {
		return false, err
	}
	cs, err := f.Comments(ctx, nr)
	if err != nil || !PendingOpen(cs) {
		return false, err
	}
	if !slices.Contains(is.Labels, name) {
		if _, err := f.EditIssue(ctx, nr, forge.IssueEdit{AddLabels: []string{name}}); err != nil {
			return false, err
		}
	}
	if _, err := f.CreateComment(ctx, nr, restoredComment); err != nil {
		return false, err
	}
	return true, nil
}
