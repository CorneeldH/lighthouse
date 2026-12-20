package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// trajectoryForge is the part of a forge that trajectory reads.
type trajectoryForge interface {
	Issue(ctx context.Context, number int) (forge.Issue, error)
}

// trajectoryEnv is what `lighthouse trajectory` takes from its surroundings, so a test can
// replace it.
type trajectoryEnv struct {
	Getenv        func(string) string
	Now           func() time.Time
	TokenFallback func(ctx context.Context, kind, host string) string // the last-resort token of a kind; "" when there is none
	// Open opens the forge of repo; nil: the forge of the repo through forgeOpener.
	Open func(ctx context.Context, repo repoconfig.Repo) (trajectoryForge, error)
}

func defaultTrajectoryEnv() trajectoryEnv {
	return trajectoryEnv{Getenv: os.Getenv, Now: time.Now, TokenFallback: forgeTokenFallback}
}

func (e trajectoryEnv) open(ctx context.Context, repo repoconfig.Repo) (trajectoryForge, error) {
	if e.Open != nil {
		return e.Open(ctx, repo)
	}
	o := newForgeOpener(e.Getenv, "")
	o.tokenFallback = e.TokenFallback
	rf, err := o.forRepo(ctx, repo)
	if err != nil {
		return nil, err
	}
	return rf.Forge, nil
}

// newTrajectoryCommand is `lighthouse trajectory <issue> [--repo-dir <path>] [--db <path>]`.
func newTrajectoryCommand(env trajectoryEnv) *cobra.Command {
	var repoDir, dbPath string
	var asJSON bool
	cmd := &cobra.Command{
		Annotations: agentNotes(annExample, todoExample),
		Use:         "trajectory <issue> [--repo-dir <path>] [--db <path>] [--json]",
		Short:       "Show the questions, answers, takeovers and wait time of one trajectory",
		Long: "Show, for the trajectory of an issue, when each question, answer and takeover was and how\n" +
			"the time of the trajectory divides over its causes: active, human, usage, ci_review,\n" +
			"pickup and, when present, unexplained. A moment derived from a run instead of stored\n" +
			"says estimate; a question without answer says unanswered. Each cause line ends in\n" +
			"measured, estimate or running; an active line that may include CI and review time says\n" +
			"so. The repo comes from the lighthouse.toml in --repo-dir (default .); the issue is read\n" +
			"from the forge for its closing time. With --json it prints one line of JSON with the same\n" +
			"moments and causes (durations in seconds, causes in the order above) instead.\n\n" +
			"Exit: 0 printed | 1 a config, forge or database error, or no trajectory for the issue |\n" +
			"2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageErr(fmt.Errorf("%s: takes one issue number, got %d arguments", cmd.CommandPath(), len(args)))
			}
			if n, err := strconv.Atoi(args[0]); err != nil || n < 1 {
				return usageErr(fmt.Errorf("%s: %q is not an issue number", cmd.CommandPath(), args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			issue, _ := strconv.Atoi(args[0])
			if err := runTrajectory(cmd.Context(), env, repoDir, dbPath, issue, asJSON, cmd.OutOrStdout()); err != nil {
				return &exitError{code: 1, err: err}
			}
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&repoDir, "repo-dir", ".", "the clone of the repo")
	cmd.Flags().StringVar(&dbPath, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the timeline as one line of JSON")
	return cmd
}

func runTrajectory(ctx context.Context, env trajectoryEnv, dir, dbPath string, issue int, asJSON bool, out io.Writer) error {
	repo, err := repoconfig.Load(dir)
	if err != nil {
		return err
	}
	if dbPath == "" {
		if dbPath, err = store.DefaultPath(); err != nil {
			return err
		}
	}
	st, err := store.OpenShared(ctx, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	id, ok, err := telemetry.FindTrajectoryID(ctx, st.DB, repo.Slug, issue)
	if err != nil {
		return err
	}
	if !ok {
		return fmt.Errorf("no trajectory for issue %d", issue)
	}
	f, err := env.open(ctx, repo)
	if err != nil {
		return err
	}
	is, err := f.Issue(ctx, issue)
	if err != nil {
		return fmt.Errorf("trajectory: read issue %d: %w", issue, err)
	}
	tl, err := telemetry.LoadTimeline(ctx, st.DB, id, is.ClosedAt, env.Now())
	if err != nil {
		return err
	}
	if asJSON {
		return writeJSON(out, newTrajectoryDoc(tl))
	}
	_, err = io.WriteString(out, formatTimeline(tl))
	return err
}

// trajectoryDoc is the --json form of the timeline. It is not the /api/telemetry/trajectories/{id}
// body (report.Detail: runs, sessions, reviews, a by_cause of bare seconds): that is the whole
// record, this is what `trajectory` prints. Durations are seconds; by_cause is a list in causeOrder
// so the order is fixed; a cause without time is absent, as in the text.
type trajectoryDoc struct {
	Window    trajectoryWindowDoc  `json:"window"`
	Questions []trajectoryQuestion `json:"questions"`
	Answers   []trajectoryMoment   `json:"answers"`
	Takeovers []trajectoryMoment   `json:"takeovers"`
	ByCause   []trajectoryCauseDoc `json:"by_cause"`
}

type trajectoryWindowDoc struct {
	Start time.Time `json:"start"`
	End   time.Time `json:"end"`
}

// trajectoryMoment is one answer or takeover; Reason is for takeovers only.
type trajectoryMoment struct {
	At        time.Time `json:"at"`
	RunID     int64     `json:"run_id,omitempty"`
	SessionID int64     `json:"session_id,omitempty"`
	Estimate  bool      `json:"estimate"`
	Reason    string    `json:"reason,omitempty"`
}

// trajectoryQuestion is a question: a moment that may have no answer yet.
type trajectoryQuestion struct {
	At         time.Time `json:"at"`
	RunID      int64     `json:"run_id,omitempty"`
	SessionID  int64     `json:"session_id,omitempty"`
	Estimate   bool      `json:"estimate"`
	Unanswered bool      `json:"unanswered"`
}

type trajectoryCauseDoc struct {
	Cause             telemetry.Cause `json:"cause"`
	Duration          float64         `json:"duration"` // seconds
	Estimate          bool            `json:"estimate"`
	Running           bool            `json:"running"`
	InclusiveCIReview bool            `json:"inclusive_ci_review"`
}

func newTrajectoryDoc(tl telemetry.TrajectoryTimeline) trajectoryDoc {
	d := trajectoryDoc{
		Window:    trajectoryWindowDoc{Start: tl.Window.Start.UTC(), End: tl.Window.End.UTC()},
		Questions: make([]trajectoryQuestion, 0, len(tl.Questions)),
		Answers:   trajectoryMoments(tl.Answers),
		Takeovers: trajectoryMoments(tl.Takeovers),
		ByCause:   []trajectoryCauseDoc{},
	}
	for _, m := range tl.Questions {
		d.Questions = append(d.Questions, trajectoryQuestion{At: m.At.UTC(), RunID: m.RunID,
			SessionID: m.SessionID, Estimate: m.Estimate, Unanswered: !m.Answered})
	}
	for _, c := range causeOrder {
		if t, ok := tl.ByCause[c]; ok {
			d.ByCause = append(d.ByCause, trajectoryCauseDoc{Cause: c, Duration: t.Duration.Seconds(),
				Estimate: t.Estimate, Running: t.Running, InclusiveCIReview: t.InclusiveCIReview})
		}
	}
	return d
}

func trajectoryMoments(ms []telemetry.Moment) []trajectoryMoment {
	out := make([]trajectoryMoment, 0, len(ms))
	for _, m := range ms {
		out = append(out, trajectoryMoment{At: m.At.UTC(), RunID: m.RunID, SessionID: m.SessionID,
			Estimate: m.Estimate, Reason: m.Reason})
	}
	return out
}

// causeOrder is the fixed order of the cause lines: the precedence of the timeline.
var causeOrder = []telemetry.Cause{
	telemetry.CauseActive, telemetry.CauseHuman, telemetry.CauseUsage,
	telemetry.CauseCIReview, telemetry.CausePickup, telemetry.CauseUnexplained,
}

func formatTimeline(tl telemetry.TrajectoryTimeline) string {
	var b strings.Builder
	moments := func(name string, ms []telemetry.Moment, question bool) {
		for _, m := range ms {
			fmt.Fprintf(&b, "%s %s", name, m.At.UTC().Format(time.RFC3339))
			if m.Estimate {
				b.WriteString(" estimate")
			}
			if question && !m.Answered {
				b.WriteString(" unanswered")
			}
			if m.Reason != "" {
				fmt.Fprintf(&b, " %s", m.Reason)
			}
			b.WriteByte('\n')
		}
	}
	moments("question", tl.Questions, true)
	moments("answer", tl.Answers, false)
	moments("takeover", tl.Takeovers, false)
	for _, c := range causeOrder {
		t, ok := tl.ByCause[c]
		if !ok {
			continue
		}
		kind := "measured"
		switch {
		case t.Running:
			kind = "running"
		case t.Estimate:
			kind = "estimate"
		}
		fmt.Fprintf(&b, "%s %s %s", c, t.Duration.Round(time.Second), kind)
		if t.InclusiveCIReview {
			b.WriteString(" incl. ci_review")
		}
		b.WriteByte('\n')
	}
	return b.String()
}
