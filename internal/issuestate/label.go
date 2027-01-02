package issuestate

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// The label keys of the state commands. The two wait keys are exported for a fix text that names
// `lighthouse state label <nr> <key>`.
const (
	keyNeedsSession    = "needs_session"
	KeyBlockedIssue    = "blocked_issue"
	KeyBlockedExternal = "blocked_external"
	keyNeedsAction     = "needs_action"
)

// Keys are the label keys of the state commands, in the order Marks lists them. blocked_issue
// outranks blocked_external; needs_action and needs_session stand apart, next to a block.
var Keys = []string{keyNeedsSession, KeyBlockedIssue, KeyBlockedExternal, keyNeedsAction}

// Name is the label name of key in l; ok is false for an unknown key or an empty name.
func Name(key string, l repoconfig.Labels) (name string, ok bool) {
	switch key {
	case keyNeedsSession:
		name = l.NeedsSession
	case KeyBlockedIssue:
		name = l.BlockedIssue
	case KeyBlockedExternal:
		name = l.BlockedExternal
	case keyNeedsAction:
		name = l.NeedsAction
	}
	return name, name != ""
}

// keyError is the error for a key that Name does not know or that has no name.
func keyError(key string) error {
	return fmt.Errorf("unknown or empty blocking label key %q (one of %s)", key, strings.Join(Keys, ", "))
}

// Marks is the keys of the blocking and human labels on names, in Keys order. Two keys that share
// one label name both appear. A label whose configured name is empty never matches.
func Marks(names []string, l repoconfig.Labels) []string {
	var keys []string
	for _, k := range Keys {
		if n, ok := Name(k, l); ok && slices.Contains(names, n) {
			keys = append(keys, k)
		}
	}
	return keys
}

// LabelEdit is the edit of the blocking labels of an issue, in label names.
type LabelEdit struct {
	Add, Remove []string
}

// SetLabel applies the rank rule. needs_session and needs_action only add their label: a block
// label and needs_action stand side by side, the block is applied at display time (#1298).
// blocked_issue removes blocked_external, and blocked_external adds nothing when blocked_issue
// is already there. Add is empty when current already has the label. A label that shares its
// name with the wanted one is never removed. An unknown key or a key without a name is an error.
func SetLabel(current []string, wantKey string, l repoconfig.Labels) (LabelEdit, error) {
	want, ok := Name(wantKey, l)
	if !ok {
		return LabelEdit{}, keyError(wantKey)
	}
	e := removals(current, wantKey, want, l)
	if wantKey == KeyBlockedExternal && hasKey(current, KeyBlockedIssue, l) {
		return e, nil
	}
	if !slices.Contains(current, want) {
		e.Add = []string{want}
	}
	return e, nil
}

// hasKey reports whether current holds the label of key.
func hasKey(current []string, key string, l repoconfig.Labels) bool {
	n, ok := Name(key, l)
	return ok && slices.Contains(current, n)
}

// losers is, per wanted key, the keys whose labels it removes, in Remove order.
var losers = map[string][]string{
	KeyBlockedIssue: {KeyBlockedExternal},
}

// removals is the Remove part of the edit for wantKey (label name want). A loser that shares
// its name with want is never removed.
func removals(current []string, wantKey, want string, l repoconfig.Labels) LabelEdit {
	var e LabelEdit
	for _, key := range losers[wantKey] {
		n, _ := Name(key, l)
		if n == want || !hasKey(current, key, l) || slices.Contains(e.Remove, n) {
			continue
		}
		e.Remove = append(e.Remove, n)
	}
	return e
}

// Apply reads issue nr, applies SetLabel and sends one EditIssue with Add and Remove, or none
// when both are empty. Before the edit it closes an open legacy pending marker when the key is
// needs_action (settlePending); it never writes a new marker. On an error it returns the intended
// LabelEdit with the error; a second Apply with the same key finishes a half-written edit.
func Apply(ctx context.Context, f forge.Forge, nr int, wantKey string, l repoconfig.Labels) (LabelEdit, error) {
	return apply(ctx, f, nr, wantKey, l, false)
}

// apply is Apply; with dropFired a blocked_external also removes the needs_action on the issue,
// the prompt a check_on fire set. Label passes it after a fire: a new date (or none) ends it.
func apply(ctx context.Context, f forge.Forge, nr int, wantKey string, l repoconfig.Labels, dropFired bool) (LabelEdit, error) {
	if _, ok := Name(wantKey, l); !ok {
		return LabelEdit{}, keyError(wantKey)
	}
	is, err := f.Issue(ctx, nr)
	if err != nil {
		return LabelEdit{}, err
	}
	e, err := SetLabel(is.Labels, wantKey, l)
	if err != nil {
		return LabelEdit{}, err
	}
	if dropFired && wantKey == KeyBlockedExternal {
		e = dropNeedsAction(e, is.Labels, l)
	}
	if err := settlePending(ctx, f, nr, wantKey); err != nil {
		return e, err
	}
	if len(e.Add) == 0 && len(e.Remove) == 0 {
		return e, nil
	}
	if _, err := f.EditIssue(ctx, nr, forge.IssueEdit{AddLabels: e.Add, RemoveLabels: e.Remove}); err != nil {
		return e, err
	}
	return e, nil
}

// dropNeedsAction adds the needs_action label to the Remove of e when current holds it.
func dropNeedsAction(e LabelEdit, current []string, l repoconfig.Labels) LabelEdit {
	if n, ok := Name(keyNeedsAction, l); ok && slices.Contains(current, n) && !slices.Contains(e.Remove, n) {
		e.Remove = append(e.Remove, n)
	}
	return e
}

// ClearAction takes the needs_action label off issue nr, the work being done, and sends one
// EditIssue, or none when the label is not there. It first closes an open pending marker, with
// a comment that says the action was reported done. Other labels stay. On an error it returns
// the intended LabelEdit with the error; a second call finishes a half-written edit.
func ClearAction(ctx context.Context, f forge.Forge, nr int, l repoconfig.Labels) (LabelEdit, error) {
	name, ok := Name(keyNeedsAction, l)
	if !ok {
		return LabelEdit{}, keyError(keyNeedsAction)
	}
	is, err := f.Issue(ctx, nr)
	if err != nil {
		return LabelEdit{}, err
	}
	var e LabelEdit
	if slices.Contains(is.Labels, name) {
		e.Remove = []string{name}
	}
	if err := closePending(ctx, f, nr, clearedComment); err != nil {
		return e, err
	}
	if len(e.Remove) == 0 {
		return e, nil
	}
	if _, err := f.EditIssue(ctx, nr, forge.IssueEdit{RemoveLabels: e.Remove}); err != nil {
		return e, err
	}
	return e, nil
}
