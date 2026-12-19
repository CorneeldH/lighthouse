package forge_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// contractLabels are the status label names of the label-mode fixtures.
var contractLabels = repoconfig.Labels{StatusToDo: "to-do", StatusInProgress: "in-progress", StatusController: "controller"}

// labelOfStatus is the label that stands for the lighthouse status; Done and "" have none.
func labelOfStatus(t *testing.T, status string) string {
	t.Helper()
	switch status {
	case "To do":
		return contractLabels.StatusToDo
	case "In progress":
		return contractLabels.StatusInProgress
	case "Controller":
		return contractLabels.StatusController
	}
	t.Fatalf("label mode has no label for status %q", status)
	return ""
}

// statusOfLabels is the lighthouse status of the one status label issue number carries, "" for
// none; two labels fail the test.
func statusOfLabels(t *testing.T, f forge.Forge, number int) string {
	t.Helper()
	is, err := f.Issue(t.Context(), number)
	if err != nil {
		t.Fatalf("Issue(%d): %v", number, err)
	}
	var found []string
	for _, status := range []string{"To do", "In progress", "Controller"} {
		if slices.Contains(is.Labels, labelOfStatus(t, status)) {
			found = append(found, status)
		}
	}
	if len(found) > 1 {
		t.Fatalf("issue #%d carries several status labels: %s", number, strings.Join(found, ", "))
	}
	if len(found) == 0 {
		return ""
	}
	return found[0]
}

// unmappedLabels are the two status labels PutOnBoardUnmapped gives an issue in label mode, and
// the StatusName they make together.
func unmappedLabels() (labels []string, name string) {
	labels = []string{contractLabels.StatusToDo, contractLabels.StatusInProgress}
	return labels, strings.Join(labels, ", ")
}
