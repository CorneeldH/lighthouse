package forge

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
)

// labelSetStatus is SetStatus in label mode: it reads the labels of the issue, works out the
// edit with Labels.StatusEdit and writes it in one update with add_labels and remove_labels.
// Done removes every status label and does not close the issue. A status without a label is
// an error before any request, and an edit that changes nothing writes nothing.
func (g *GitLab) labelSetStatus(ctx context.Context, item BoardItem, status string) error {
	if err := g.configured(); err != nil {
		return err
	}
	if _, _, err := g.LabelStatus.StatusEdit(nil, status); err != nil {
		return err
	}
	if item.Issue <= 0 {
		return fmt.Errorf("forge: no issue to set the status of")
	}
	current, err := g.Issue(ctx, item.Issue)
	if err != nil {
		return err
	}
	add, remove, err := g.LabelStatus.StatusEdit(current.Labels, status)
	if err != nil {
		return err
	}
	put := map[string]any{}
	if len(add) > 0 {
		put["add_labels"] = labelList(add)
	}
	if len(remove) > 0 {
		put["remove_labels"] = labelList(remove)
	}
	if len(put) == 0 {
		return nil
	}
	_, err = g.do(ctx, http.MethodPut, g.projectPath("/issues/"+strconv.Itoa(item.Issue)), nil, put, nil)
	return err
}
