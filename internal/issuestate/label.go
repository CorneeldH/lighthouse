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
// outranks blocked_external, and needs_action excludes both blocks; needs_session stands apart.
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

// LabelEdit is the edit of the blocking labels of an issue, in label names. SavedAction is true
// when Remove holds needs_action because a block replaces it: the caller then marks the saved action.
type LabelEdit struct {
	Add, Remove []string
	SavedAction bool
}

// SetLabel applies the exclusion and rank rules. needs_session only adds its label. needs_action
// removes every blocked_issue and blocked_external label. blocked_issue and blocked_external remove
// needs_action (SavedAction); blocked_issue also removes blocked_external, and blocked_external adds
// nothing when blocked_issue is already there. Add is empty when current already has the label.
// A label that shares its name with the wanted one is never removed. An unknown key or a key
// without a name is an error.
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
	keyNeedsAction:     {KeyBlockedIssue, KeyBlockedExternal},
	KeyBlockedIssue:    {KeyBlockedExternal, keyNeedsAction},
	KeyBlockedExternal: {keyNeedsAction},
}

// removals is the Remove part of the edit for wantKey (label name want). A loser that shares
// its name with want is never removed. SavedAction is set when needs_action is removed.
func removals(current []string, wantKey, want string, l repoconfig.Labels) LabelEdit {
	var e LabelEdit
	for _, key := range losers[wantKey] {
		n, _ := Name(key, l)
		if n == want || !hasKey(current, key, l) || slices.Contains(e.Remove, n) {
			continue
		}
		e.Remove = append(e.Remove, n)
		e.SavedAction = e.SavedAction || key == keyNeedsAction
	}
	return e
}

// Apply reads issue nr, applies SetLabel and sends one EditIssue with Add and Remove, or none
// when both are empty. Before the edit it writes the pending marker the edit needs
// (settlePending): a block that replaces needs_action saves the action in a marker comment, and
// needs_action closes an open one. On an error it returns the intended LabelEdit with the error;
// a second Apply with the same key finishes a half-written edit and posts no second marker.
func Apply(ctx context.Context, f forge.Forge, nr int, wantKey string, l repoconfig.Labels) (LabelEdit, error) {
	return apply(ctx, f, nr, wantKey, l, false)
}

// apply is Apply; with discard a needs_action the edit removes is not saved: SavedAction stays
// false and no pending marker is written. Label passes it for the needs_action a check_on fire set.
func apply(ctx context.Context, f forge.Forge, nr int, wantKey string, l repoconfig.Labels, discard bool) (LabelEdit, error) {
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
	e.SavedAction = e.SavedAction && !discard
	if err := settlePending(ctx, f, nr, wantKey, e); err != nil {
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
