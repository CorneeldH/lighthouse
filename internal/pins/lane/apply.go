package lane

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// laneCloseComment is the comment the lane leaves when it closes an item itself.
const laneCloseComment = "De lane sluit dit item: de pin heeft het niet meer nodig."

// ItemContent is what the caller rendered for the item an Apply creates or updates. Body
// carries the marker. Branch is the head of a PR; Base its target branch.
type ItemContent struct {
	Title, Body string
	Branch      string
	Base        string
}

// Applier executes the actions Decide returned against the forge. It never merges, and
// creates no board item, milestone or closing reference: a lane item is an issue or a draft PR
// only.
type Applier struct {
	F forge.Forge
}

// Apply executes actions for the pin key in order. A failed action does not stop the next
// one, nor the caller's next pin: the errors are joined, each naming key.
func (a Applier) Apply(ctx context.Context, key string, actions []Action, content ItemContent) error {
	_, err := a.ApplyCreated(ctx, key, actions, content)
	return err
}

// ApplyCreated is Apply that also returns the item the last successful Create made, or nil when
// there was none.
func (a Applier) ApplyCreated(ctx context.Context, key string, actions []Action, content ItemContent) (*forge.Item, error) {
	var errs []error
	var created *forge.Item // the item the last successful Create made
	for _, act := range actions {
		var err error
		switch act.Op {
		case Create:
			created, err = a.applyCreate(ctx, key, act, content, created)
		case Update:
			if err = checkMarker(key, content); err == nil {
				err = a.update(ctx, act, content)
			}
		case CloseByLane:
			err = a.applyClose(ctx, act, created)
		default:
			err = fmt.Errorf("unknown action %d", act.Op)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("pin %s: %w", key, err))
		}
	}
	return created, errors.Join(errs...)
}

// applyCreate makes the item; prev stays the "last created" when the Create fails.
func (a Applier) applyCreate(ctx context.Context, key string, act Action, c ItemContent, prev *forge.Item) (*forge.Item, error) {
	if err := checkMarker(key, c); err != nil {
		return prev, err
	}
	it, err := a.create(ctx, act, c)
	if err != nil {
		return prev, err
	}
	return &it, nil
}

// applyClose closes an item, naming its replacement when there is one.
func (a Applier) applyClose(ctx context.Context, act Action, created *forge.Item) error {
	switch {
	case act.AfterCreate && created == nil:
		// The replacement was not made: closing the old item would leave the pin without one.
		return nil
	case act.AfterCreate:
		return a.closeByLane(ctx, act.Item, a.ref(*created))
	case act.Keep.Number != 0:
		return a.closeByLane(ctx, act.Item, a.ref(act.Keep))
	default:
		return a.closeByLane(ctx, act.Item, "")
	}
}

// checkMarker refuses a body that does not carry the pin marker of key (a pin marker or a check
// marker): writing it would wipe the marker and orphan the item.
func checkMarker(key string, c ItemContent) error {
	if k, _, _, ok := ParseMarker(c.Body); ok && k == key {
		return nil
	}
	if k, _, _, ok := ParseCheckMarker(c.Body); ok && k == key {
		return nil
	}
	return errors.New("body lacks the pin marker of this pin")
}

// ref is how an item is named in a comment: #n, or !n for a merge request on GitLab.
func (a Applier) ref(it forge.Item) string {
	if it.IsPR && a.F.Kind() == "gitlab" {
		return fmt.Sprintf("!%d", it.Number)
	}
	return fmt.Sprintf("#%d", it.Number)
}

func (a Applier) create(ctx context.Context, act Action, c ItemContent) (forge.Item, error) {
	if act.Kind == KindPR {
		pr, err := a.F.CreatePR(ctx, forge.NewPR{Title: c.Title, Body: c.Body, Head: c.Branch, Base: c.Base, Draft: true})
		return forge.Item{Number: pr.Number, IsPR: true}, err
	}
	is, err := a.F.CreateIssue(ctx, forge.NewIssue{Title: c.Title, Body: c.Body})
	return forge.Item{Number: is.Number}, err
}

// update rewrites the body and, for a PR or a check issue with a rendered title that differs from
// the forge's, the title first. A failed title leaves the body (and so the marker's target)
// untouched, so the next run plans the Update again instead of keeping a stale title for good. A
// check issue gets title and body in one EditIssue; the other issues keep their title, as before
// the check track.
func (a Applier) update(ctx context.Context, act Action, c ItemContent) error {
	if !act.Item.IsPR {
		if act.Kind == KindCheck && c.Title != "" && c.Title != act.Item.Title {
			_, err := a.F.EditIssue(ctx, act.Item.Number, forge.IssueEdit{Title: &c.Title, Body: &c.Body})
			return err
		}
		return a.F.UpdateIssueBody(ctx, act.Item.Number, c.Body)
	}
	if c.Title != "" && c.Title != act.Item.Title {
		if err := a.F.UpdatePRTitle(ctx, act.Item.Number, c.Title); err != nil {
			return err
		}
	}
	return a.F.UpdatePRBody(ctx, act.Item.Number, c.Body)
}

// closeByLane writes LaneClosedMarker into the body first, because FindByMarker and Decide only
// see the body, and then closes with a comment that names successor when not empty. A failed marker write leaves the item open.
func (a Applier) closeByLane(ctx context.Context, it forge.Item, successor string) error {
	comment := laneCloseComment
	if successor != "" {
		comment += " Opgevolgd door " + successor + "."
	}
	body := it.Body
	if !strings.Contains(body, LaneClosedMarker) {
		body += "\n" + LaneClosedMarker + "\n"
	}
	if it.IsPR {
		if err := a.F.UpdatePRBody(ctx, it.Number, body); err != nil {
			return err
		}
		return a.F.ClosePR(ctx, it.Number, comment)
	}
	if err := a.F.UpdateIssueBody(ctx, it.Number, body); err != nil {
		return err
	}
	return a.F.CloseIssue(ctx, it.Number, comment)
}
