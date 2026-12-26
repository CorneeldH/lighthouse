package issuestate

import (
	"context"
	"errors"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/procrun"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
)

// usage is the line for a wrong number or key; exit 1, without a forge call.
const usage = "state: usage: lighthouse state show <nr> | label <nr> <key> | return <nr> <key> | restore <nr> | answer <nr> --question <id> [--choice 0,1] [--text \"...\"] [--confirm] | done <nr> [--question <id>]; key is one of "

// boardSkipped is the board line of return in a repo without [forge.board].
const boardSkipped = "board: skipped — no [forge.board] configured"

// Env is what the `lighthouse state` commands need from the outside: the config loader (exit 2
// on its error), the opener of the repo's forge and the run state of an issue. Run gives the
// state of the run of issue nr in repo ("open", "parked", or "" without a run); it lives outside
// this package, so the tick in internal/dispatch can import issuestate without a cycle.
type Env struct {
	Config func() (*config.Config, error)
	Forge  func(ctx context.Context) (forge.Forge, error)
	Run    func(ctx context.Context, repo string, nr int) (string, error)
}

// target is what every command reads before it calls the forge.
type target struct {
	cfg    *config.Config
	labels repoconfig.Labels
	f      forge.Forge
}

// open loads the config and the labels and opens the forge (load). It writes the error line and
// returns the exit code: 2 for a config error, 1 for a forge error.
func open(ctx context.Context, env Env, out io.Writer) (target, int) {
	t, code, err := load(ctx, env)
	if err != nil {
		fail(out, err, "")
		return target{}, code
	}
	return t, 0
}

// configError is a config problem as the error line names it.
func configError(msg string) error {
	return errors.New(procrun.PyName(&procrun.ConfigError{Msg: msg}))
}

// load loads the config and the labels and opens the forge. On an error it returns the exit code
// that goes with it: 2 for a config or token error, 1 for another forge error.
func load(ctx context.Context, env Env) (target, int, error) {
	cfg, err := env.Config()
	if err != nil {
		return target{}, 2, configError(err.Error())
	}
	repo, err := repoconfig.LoadFile(cfg.Path)
	if err != nil {
		return target{}, 2, configError(err.Error())
	}
	if cfg.Board != nil && cfg.Repo == "" {
		return target{}, 2, configError(cfg.Path + ": [forge.board] needs forge.repo")
	}
	f, err := env.Forge(ctx)
	var te *forge.TokenError
	if errors.As(err, &te) {
		return target{}, 2, err
	}
	if err != nil {
		return target{}, 1, err
	}
	return target{cfg: cfg, labels: repo.Labels, f: f}, 0, nil
}

// fail writes the error line with hint appended and returns exit 1.
func fail(out io.Writer, err error, hint string) int {
	_, _ = fmt.Fprintf(out, "state: ERROR — %s%s\n", strings.ReplaceAll(err.Error(), "\n", "; "), hint)
	return 1
}

// parse reads the issue number and, with key true, checks the key; a wrong one writes the usage
// line.
func parse(nrArg, keyArg string, key bool, out io.Writer) (int, bool) {
	nr, err := strconv.Atoi(nrArg)
	if err != nil || nr < 1 || (key && !slices.Contains(Keys, keyArg)) {
		_, _ = fmt.Fprintln(out, usage+strings.Join(Keys, ", "))
		return 0, false
	}
	return nr, true
}

// ShowDoc is the state of one issue as `state show --json` prints it.
type ShowDoc struct {
	Issue   int    `json:"issue"`
	State   string `json:"state"`
	Blocked bool   `json:"blocked"`
}

// Show writes the state of issue nrArg: `state: #<nr> <state>`. With emit set it hands the
// ShowDoc to emit on success instead of writing that line; error lines stay text on out.
func Show(ctx context.Context, env Env, nrArg string, out io.Writer, emit func(ShowDoc) error) int {
	nr, ok := parse(nrArg, "", false, out)
	if !ok {
		return 1
	}
	t, code := open(ctx, env, out)
	if code != 0 {
		return code
	}
	in, err := t.input(ctx, env, nr)
	if err != nil {
		return fail(out, err, "")
	}
	r := Of(in, t.labels)
	if emit != nil {
		if err := emit(ShowDoc{Issue: nr, State: string(r.State), Blocked: r.Blocked}); err != nil {
			return fail(out, err, "")
		}
		return 0
	}
	suffix := ""
	if r.Blocked {
		suffix = ", blocked"
	}
	_, _ = fmt.Fprintf(out, "state: #%d %s%s\n", nr, r.State, suffix)
	return 0
}

// hasStatus reports whether the repo has a status to read and set: a board, or label mode
// (forge.status = "labels").
func (t target) hasStatus() bool {
	return t.cfg.Board != nil || t.cfg.StatusMode == config.StatusModeLabels
}

// input reads the Input of issue nr from the forge, the board (when configured) and the runs.
func (t target) input(ctx context.Context, env Env, nr int) (Input, error) {
	in, _, err := t.read(ctx, env, nr, nil)
	return in, err
}

// read is input over the comments filter returns, and returns those comments too; a nil filter
// keeps every comment.
func (t target) read(ctx context.Context, env Env, nr int, filter Filter) (Input, []protocol.Comment, error) {
	is, err := t.f.Issue(ctx, nr)
	if err != nil {
		return Input{}, nil, err
	}
	in := Input{Closed: is.State == "closed", Labels: is.Labels}
	if in.Blockers, err = t.f.BlockedBy(ctx, nr); err != nil {
		return Input{}, nil, err
	}
	if t.hasStatus() {
		it, ok, err := t.f.IssueItem(ctx, nr)
		if err != nil {
			return Input{}, nil, err
		}
		if ok {
			in.Status = it.EffectiveStatus()
		}
	}
	comments, err := keptComments(ctx, t.f, nr, filter)
	if err != nil {
		return Input{}, nil, err
	}
	if st := protocol.Classify(comments); st.State == protocol.StateQuestion {
		in.OpenQuestion = true
		fields, _ := protocol.ParseQuestion(st.Comment.Body)
		in.QuestionNeed = protocol.NeedOf(fields)
	}
	if in.Run, err = env.Run(ctx, t.cfg.Repo, nr); err != nil {
		return Input{}, nil, err
	}
	return in, comments, nil
}

// refuseClosed reads only the issue and, when it is closed, writes the error line and returns
// exit 1: a closed issue gets no label and no board move. It returns the labels of an open issue
// and 0.
func (t target) refuseClosed(ctx context.Context, nr int, out io.Writer) ([]string, int) {
	is, err := t.f.Issue(ctx, nr)
	if err != nil {
		return nil, fail(out, err, "")
	}
	if is.State == "closed" {
		return nil, fail(out, fmt.Errorf("issue #%d is closed", nr), "")
	}
	return is.Labels, 0
}

// labelLine is `label: #<nr> <names> (+<add>, -<remove>)`, or `label: #<nr> keeps <names>`
// without an edit; names are the marks of the issue after the edit, in Keys order.
func labelLine(nr int, after []string, e LabelEdit, l repoconfig.Labels) string {
	var names []string
	for _, k := range Marks(after, l) {
		if n, _ := Name(k, l); !slices.Contains(names, n) {
			names = append(names, n)
		}
	}
	var parts []string
	for _, a := range e.Add {
		parts = append(parts, "+"+a)
	}
	for _, r := range e.Remove {
		parts = append(parts, "-"+r)
	}
	if len(parts) == 0 {
		return fmt.Sprintf("label: #%d keeps %s", nr, strings.Join(names, ", "))
	}
	return fmt.Sprintf("label: #%d %s (%s)", nr, strings.Join(names, ", "), strings.Join(parts, ", "))
}

// afterEdit is current with e applied.
func afterEdit(current []string, e LabelEdit) []string {
	var out []string
	for _, n := range current {
		if !slices.Contains(e.Remove, n) {
			out = append(out, n)
		}
	}
	return append(out, e.Add...)
}

// halfWriteHint is appended to the error of a label edit that may have landed half.
const halfWriteHint = "; run it again to finish the label edit"

// labelFailure writes the error of a failed label edit; an edit that was sent may have landed
// half, so it asks to run the command again.
func labelFailure(out io.Writer, e LabelEdit, err error) int {
	if len(e.Add) > 0 || len(e.Remove) > 0 {
		return fail(out, err, halfWriteHint)
	}
	return fail(out, err, "")
}

// Label sets blocking label keyArg on issue nrArg with the rank rule.
func Label(ctx context.Context, env Env, nrArg, keyArg string, out io.Writer) int {
	nr, ok := parse(nrArg, keyArg, true, out)
	if !ok {
		return 1
	}
	t, code := open(ctx, env, out)
	if code != 0 {
		return code
	}
	before, code := t.refuseClosed(ctx, nr, out)
	if code != 0 {
		return code
	}
	e, err := Apply(ctx, t.f, nr, keyArg, t.labels)
	if err != nil {
		return labelFailure(out, e, err)
	}
	_, _ = fmt.Fprintln(out, labelLine(nr, afterEdit(before, e), e, t.labels))
	moved, err := DemoteIfInProgress(ctx, t.f, nr, keyArg, t.labels, t.hasStatus())
	if err != nil {
		return fail(out, err, "")
	}
	if moved {
		_, _ = fmt.Fprintf(out, "board: #%d %s → %s\n", nr, statusInProgress, ToDo)
	}
	return 0
}

// GiveBack gives issue nrArg back with blocking label keyArg: the label line, then the board line.
func GiveBack(ctx context.Context, env Env, nrArg, keyArg string, out io.Writer) int {
	nr, ok := parse(nrArg, keyArg, true, out)
	if !ok {
		return 1
	}
	t, code := open(ctx, env, out)
	if code != 0 {
		return code
	}
	before, code := t.refuseClosed(ctx, nr, out)
	if code != 0 {
		return code
	}
	r, err := Return(ctx, t.f, nr, keyArg, t.labels, t.hasStatus())
	if !r.Labeled {
		return labelFailure(out, r.Label, err)
	}
	_, _ = fmt.Fprintln(out, labelLine(nr, afterEdit(before, r.Label), r.Label, t.labels))
	switch {
	case err != nil:
		return fail(out, err, "")
	case !t.hasStatus():
		_, _ = fmt.Fprintln(out, boardSkipped)
	case !r.OnBoard:
		_, _ = fmt.Fprintf(out, "board: #%d is not on the board\n", nr)
	case r.From == ToDo:
		_, _ = fmt.Fprintf(out, "board: #%d stays %s\n", nr, ToDo)
	default:
		from := r.From
		if from == "" {
			from = "without status"
		}
		_, _ = fmt.Fprintf(out, "board: #%d %s → %s\n", nr, from, ToDo)
	}
	return 0
}

// RestoreAction puts back the needs_action a block saved on issue nrArg (Restore):
// `restore: #<nr> needs_action terug`, or `restore: #<nr> niets te doen` when there is nothing
// to restore.
func RestoreAction(ctx context.Context, env Env, nrArg string, out io.Writer) int {
	nr, ok := parse(nrArg, "", false, out)
	if !ok {
		return 1
	}
	t, code := open(ctx, env, out)
	if code != 0 {
		return code
	}
	restored, err := Restore(ctx, t.f, nr, t.labels)
	if err != nil {
		return fail(out, err, "")
	}
	result := "niets te doen"
	if restored {
		result = "needs_action terug"
	}
	_, _ = fmt.Fprintf(out, "restore: #%d %s\n", nr, result)
	return 0
}
