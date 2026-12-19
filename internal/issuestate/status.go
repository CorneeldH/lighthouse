package issuestate

import (
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// StatusKeys are the label keys of the status axis (label mode), in the order of the board statuses
// To do, In progress, Controller. At most one of these labels stands on an issue.
var StatusKeys = []string{"status_todo", "status_in_progress", "status_controller"}

// StatusName is the label name of the status key in l; ok is false for an unknown key or an empty
// name.
func StatusName(key string, l repoconfig.Labels) (name string, ok bool) {
	switch key {
	case "status_todo":
		name = l.StatusToDo
	case "status_in_progress":
		name = l.StatusInProgress
	case "status_controller":
		name = l.StatusController
	}
	return name, name != ""
}

// BoardStatus is the board status name of a status key, or "" for an unknown key.
func BoardStatus(key string) string {
	switch key {
	case "status_todo":
		return "To do"
	case "status_in_progress":
		return "In progress"
	case "status_controller":
		return "Controller"
	}
	return ""
}

// StatusLabels is the status label names that are in names (case-insensitively, in the spelling
// of names), in StatusKeys order.
func StatusLabels(names []string, l repoconfig.Labels) []string {
	var out []string
	for _, k := range StatusKeys {
		if n, ok := StatusName(k, l); ok {
			if have, found := repoconfig.FoldIndex(names, n); found {
				out = append(out, have)
			}
		}
	}
	return out
}

// SetStatusEdit is the label edit for moving an issue to boardStatus ("To do", "In progress",
// "Controller" or "Done"). Add is the new status label when it is missing, Remove is every other
// status label that is present; Done removes them all and adds none. Any other name is an error.
// Unlike SetLabel, Add and Remove hold label names (3-controller), not keys (blocked_issue).
func SetStatusEdit(current []string, boardStatus string, l repoconfig.Labels) (LabelEdit, error) {
	add, remove, err := l.StatusEdit(current, boardStatus)
	if err != nil {
		return LabelEdit{}, err
	}
	return LabelEdit{Add: add, Remove: remove}, nil
}
