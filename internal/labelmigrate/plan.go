package labelmigrate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// KindRename is the only step kind: rename a label in place, so every issue keeps it.
const KindRename = "rename"

// Step is one change on the forge: rename the label Old to New.
type Step struct {
	Kind     string
	Old, New string
}

// BuildPlan reads the forge and returns the renames still needed to move it from the old label
// names to the names in l. A pair whose new name is on the forge already needs nothing, so a
// repeated run, or one after a failure half-way, holds only what is left. A pair with both
// names on the forge, or with neither, is an error and the plan is empty: the forge writes
// nothing then. Planning reads the label list only.
func BuildPlan(ctx context.Context, f forge.Forge, old OldNames, l repoconfig.Labels) ([]Step, error) {
	existing, err := f.Labels(ctx)
	if err != nil {
		return nil, fmt.Errorf("labelmigrate: labels: %w", err)
	}
	var steps []Step
	var errs []error
	for _, p := range [][2]string{{old.Mind, l.NeedsSession}, {old.Hands, l.NeedsAction}} {
		from, to := p[0], p[1]
		hasOld, hasNew := slices.Contains(existing, from), slices.Contains(existing, to)
		switch {
		case from == to && hasNew, from != to && hasNew && !hasOld:
		case from != to && hasOld && hasNew:
			errs = append(errs, fmt.Errorf("both %s and %s exist on the forge; merge or delete one by hand, then run again", from, to))
		case from != to && hasOld:
			steps = append(steps, Step{Kind: KindRename, Old: from, New: to})
		case from == to:
			errs = append(errs, fmt.Errorf("label %s does not exist on the forge; name the old label with --old needs_mind=<name> or --old needs_hands=<name>", to))
		default:
			errs = append(errs, fmt.Errorf("neither %s nor %s exists on the forge; name the old label with --old needs_mind=<name> or --old needs_hands=<name>", from, to))
		}
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("labelmigrate: %w", err)
	}
	return steps, nil
}

// Execute runs the renames and stops at the first error, writing one line per step to out. It
// then reads the labels again and fails unless the forge holds both new names, so an empty plan
// is a check too.
func Execute(ctx context.Context, f forge.Forge, steps []Step, l repoconfig.Labels, out io.Writer) error {
	for _, s := range steps {
		if err := f.RenameLabel(ctx, s.Old, s.New); err != nil {
			return fmt.Errorf("labelmigrate: %s: %w", s, err)
		}
		if _, err := fmt.Fprintln(out, s); err != nil {
			return err
		}
	}
	existing, err := f.Labels(ctx)
	if err != nil {
		return fmt.Errorf("labelmigrate: labels: %w", err)
	}
	var missing []string
	for _, n := range []string{l.NeedsSession, l.NeedsAction} {
		if !slices.Contains(existing, n) {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("labelmigrate: after the renames the forge lacks %s", strings.Join(missing, " and "))
	}
	return nil
}

// String is the one-line form of a step, as Execute prints it.
func (s Step) String() string { return fmt.Sprintf("%s %s -> %s", s.Kind, s.Old, s.New) }
