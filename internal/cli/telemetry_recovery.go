// This file carries `lighthouse telemetry recovery`: the sample of merged PRs,
// the hand labels on it and the report that compares them with the heuristic.

package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
	"github.com/CorneeldH/lighthouse/internal/telemetry/recovery"
	"github.com/CorneeldH/lighthouse/internal/telemetry/validation"
)

// recoveryOpts are the flags of the recovery subcommands.
type recoveryOpts struct {
	repoDir, db, sample string
}

// newTelemetryRecoveryCommand is the `lighthouse telemetry recovery` group.
func newTelemetryRecoveryCommand(env measureRecoveryEnv) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "recovery",
		Short: "Validate the Recovered heuristic against hand labels",
		Args:  cobra.NoArgs,
	}
	cmd.AddCommand(newRecoverySampleCommand(env), newRecoveryLabelCommand(env), newRecoveryReportCommand())
	return usageSelf(cmd)
}

// recoveryLeaf adds what the three subcommands share: no arguments, --db,
// --sample, and exit 2 for wrong usage and 1 for any other error.
func recoveryLeaf(cmd *cobra.Command, o *recoveryOpts, run func(*cobra.Command) error) *cobra.Command {
	cmd.Args = func(cmd *cobra.Command, args []string) error {
		if len(args) != 0 {
			return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
		}
		return nil
	}
	cmd.RunE = func(cmd *cobra.Command, _ []string) error {
		err := run(cmd)
		var ee *exitError
		if err == nil || errors.As(err, &ee) {
			return err
		}
		return &exitError{code: 1, err: err}
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&o.db, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().StringVar(&o.sample, "sample", validation.DefaultSample, "the name of the sample")
	return cmd
}

func addRepoDirFlag(cmd *cobra.Command, o *recoveryOpts) {
	cmd.Flags().StringVar(&o.repoDir, "repo-dir", ".", "the checkout of the repo")
}

// open loads the repo of o and opens the database.
func (o recoveryOpts) open(ctx context.Context) (repoconfig.Repo, *store.Store, error) {
	repo, err := repoconfig.Load(o.repoDir)
	if err != nil {
		return repo, nil, err
	}
	path, err := o.dbPath()
	if err != nil {
		return repo, nil, err
	}
	st, err := store.OpenShared(ctx, path)
	return repo, st, err
}

func (o recoveryOpts) dbPath() (string, error) {
	if o.db != "" {
		return o.db, nil
	}
	return store.DefaultPath()
}

// newRecoverySampleCommand is `lighthouse telemetry recovery sample`.
func newRecoverySampleCommand(env measureRecoveryEnv) *cobra.Command {
	var o recoveryOpts
	var perClass int
	var seed int64
	cmd := &cobra.Command{
		Example:     "  lighthouse telemetry recovery sample --repo-dir .",
		Annotations: agentNotes(annJSON, "it stores the sample in lighthouse.db and prints one line of counts"),
		Use:         "sample [--repo-dir <path>] [--per-class N] [--seed N] [--sample <name>] [--db <path>]",
		Short:       "Draw a sample of measured PRs to label",
		Long: "Draw, from the PRs of the repo whose recovery window has ended, the same number with and\n" +
			"without a repair by the heuristic, and store them in lighthouse.db. A stored sample is only\n" +
			"topped up: it keeps its PRs and its seed. The output gives counts, never which PR is in\n" +
			"which group. Run lighthouse measure-recovery first.\n\n" +
			"Exit: 0 drawn | 1 nothing measured, or a config or database error | 2 wrong usage.",
	}
	addRepoDirFlag(cmd, &o)
	cmd.Flags().IntVar(&perClass, "per-class", validation.DefaultPerClass, "the number of PRs per group")
	cmd.Flags().Int64Var(&seed, "seed", 829, "the seed of the draw")
	return recoveryLeaf(cmd, &o, func(cmd *cobra.Command) error {
		if perClass < 1 {
			return usageErr(fmt.Errorf("argument --per-class: %d is below 1", perClass))
		}
		ctx := cmd.Context()
		repo, st, err := o.open(ctx)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		s, err := validation.Draw(ctx, st.DB, repo.Slug, o.sample, perClass, seed, env.Now())
		if err != nil {
			return err
		}
		positive := 0
		for _, p := range s.PRs {
			if p.Recovered {
				positive++
			}
		}
		_, err = fmt.Fprintf(cmd.OutOrStdout(), "%s: %d PRs (%d + %d) from %d + %d\n", s.Repo,
			len(s.PRs), positive, len(s.PRs)-positive, s.PopulationRecovered, s.PopulationNone)
		return err
	})
}

// newRecoveryLabelCommand is `lighthouse telemetry recovery label`.
func newRecoveryLabelCommand(env measureRecoveryEnv) *cobra.Command {
	var o recoveryOpts
	cmd := &cobra.Command{
		Example:     "  lighthouse telemetry recovery label --repo-dir .",
		Annotations: agentNotes(annJSON, "an interactive session: a human judges each PR at a terminal", annStdin, "prompt"),
		Use:         "label [--repo-dir <path>] [--sample <name>] [--db <path>]",
		Short:       "Judge the sampled PRs by hand",
		Long: "Show for each sampled PR without a human label what happened within 7 days after its\n" +
			"merge, and ask for a label: none, fix, revert or reopen. Each answer is stored at once, so\n" +
			"a later run goes on where this one stopped. The clone is fetched first.\n\n" +
			"Exit: 0 done or stopped | 1 no terminal, no sample, or a config, git, forge or database\n" +
			"error | 2 wrong usage.",
	}
	addRepoDirFlag(cmd, &o)
	return recoveryLeaf(cmd, &o, func(cmd *cobra.Command) error {
		if !prompt.IsTerminal(cmd.InOrStdin()) {
			return errors.New("label needs a terminal: a human judges these")
		}
		return runRecoveryLabel(cmd.Context(), env, o, cmd.InOrStdin(), cmd.OutOrStdout())
	})
}

const recoveryLabelIntro = `Judge per PR whether it needed a recovery within 7 days after the merge: a change after the
merge that was needed because the merged PR did something wrong or broke something.
Ordinary follow-up work in the same file does not count.
Labels: none, fix, revert, reopen. If several apply: revert > reopen > fix.
`

// labeller asks a human for the labels of the sample of one repo.
type labeller struct {
	env    measureRecoveryEnv
	db     *sql.DB
	sample validation.Sample
	src    telemetry.GitSource
	issues func(ctx context.Context, pr int, mergedAt time.Time) ([]telemetry.BugIssue, error)
	url    string // of the pull requests of the repo
	in     *prompt.Reader
	out    io.Writer
}

func runRecoveryLabel(ctx context.Context, env measureRecoveryEnv, o recoveryOpts, in io.Reader, out io.Writer) error {
	repo, st, err := o.open(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	sample, err := validation.Load(ctx, st.DB, repo.Slug, o.sample)
	if errors.Is(err, validation.ErrNoSample) {
		return fmt.Errorf("%w: run `lighthouse telemetry recovery sample` first", err)
	}
	if err != nil {
		return err
	}
	f, err := env.open(ctx, repo)
	if err != nil {
		return err
	}
	if err := recovery.FetchBranch(ctx, repo.Dir, repo.DefaultBranch); err != nil {
		return err
	}
	host := repo.Host
	if host == "" {
		host = "github.com"
	}
	l := labeller{
		env: env, db: st.DB, sample: sample,
		src:    telemetry.GitSource{Dir: repo.Dir, Branch: "origin/" + repo.DefaultBranch, ReopenList: telemetry.ForgeReopens(f)},
		issues: telemetry.ForgeAllIssues(f),
		url:    "https://" + host + "/" + repo.Slug + "/pull/",
		in:     prompt.NewReader(in), out: out,
	}
	return l.run(ctx)
}

// run goes through the unlabelled PRs in draw order until the rater stops.
func (l labeller) run(ctx context.Context) error {
	done, err := validation.Labels(ctx, l.db, l.sample.Repo, telemetry.AnnotatorHuman)
	if err != nil {
		return err
	}
	unlabelled := func(p validation.PR) bool { _, ok := done[p.PR]; return !ok }
	if !slices.ContainsFunc(l.sample.PRs, unlabelled) {
		_, err := fmt.Fprintf(l.out, "all %d PRs are labelled\n", len(l.sample.PRs))
		return err
	}
	if _, err := io.WriteString(l.out, recoveryLabelIntro); err != nil {
		return err
	}
	for i, p := range l.sample.PRs {
		if !unlabelled(p) {
			continue
		}
		if quit, err := l.judge(ctx, i+1, p); quit || err != nil {
			return err
		}
	}
	return nil
}

// judge shows PR number i of the sample, asks for its label and stores it; quit
// is true when the rater stops.
func (l labeller) judge(ctx context.Context, i int, p validation.PR) (quit bool, err error) {
	evidence, err := l.gather(ctx, p)
	if err != nil {
		return false, err
	}
	head := fmt.Sprintf("\n[%d/%d] PR #%d %s%d\n", i, len(l.sample.PRs), p.PR, l.url, p.PR)
	if _, err := io.WriteString(l.out, head+evidenceText(evidence)); err != nil {
		return false, err
	}
	kind, quit := l.ask(evidence)
	if quit || kind == "" {
		return quit, nil
	}
	return false, validation.RecordLabel(ctx, l.db, l.sample.Repo, l.sample.Name, p.PR, kind,
		telemetry.AnnotatorHuman, l.env.Now())
}

func (l labeller) gather(ctx context.Context, p validation.PR) (validation.Evidence, error) {
	src := l.src
	src.Issues = func(ctx context.Context, pr int) ([]telemetry.BugIssue, error) {
		return l.issues(ctx, pr, p.MergedAt)
	}
	return validation.Gather(ctx, src, p.PR, p.Issue, p.MergedAt)
}

var recoveryAnswers = map[string]validation.Kind{
	"n": validation.KindNone, "f": validation.KindFix, "r": validation.KindRevert, "o": validation.KindReopen,
}

// ask reads until the answer is a label, a skip ("") or a stop; the end of the
// input stops too.
func (l labeller) ask(e validation.Evidence) (kind validation.Kind, quit bool) {
	for {
		answer, eof := l.in.Answer(l.out, "n)one f)ix r)evert o)pened-again m)ore s)kip q)uit > ")
		switch {
		case eof || answer == "q":
			return "", true
		case answer == "s":
			return "", false
		case answer == "m":
			_, _ = io.WriteString(l.out, "other commits:\n"+commitLines(e, e.Others))
		case recoveryAnswers[answer] != "":
			return recoveryAnswers[answer], false
		}
	}
}

// evidenceText is what the rater sees of one PR.
func evidenceText(e validation.Evidence) string {
	var b strings.Builder
	b.WriteString(e.Title + "\nfiles:\n")
	for _, f := range e.Merge.Files {
		b.WriteString("  " + f + "\n")
	}
	b.WriteString("related commits (* shares a file):\n" + commitLines(e, e.Related))
	b.WriteString("issues that mention the PR:\n")
	for _, is := range e.Issues {
		fmt.Fprintf(&b, "  %s #%d %s\n", is.CreatedAt.UTC().Format(time.DateOnly), is.Number, is.Title)
	}
	b.WriteString("reopenings of its issue:\n")
	for _, r := range e.Reopens {
		closer := "hand or a commit"
		if r.Closer != 0 {
			closer = "#" + strconv.Itoa(r.Closer)
		}
		fmt.Fprintf(&b, "  %s, closed before by %s\n", r.At.UTC().Format(time.DateOnly), closer)
	}
	fmt.Fprintf(&b, "other commits in the window: %d\n", len(e.Others))
	return b.String()
}

func commitLines(e validation.Evidence, commits []telemetry.Commit) string {
	var b strings.Builder
	for _, c := range commits {
		mark := " "
		if e.SharesFile(c) {
			mark = "*"
		}
		fmt.Fprintf(&b, "  %s %s %.7s %s\n", mark, c.At.UTC().Format(time.DateOnly), c.SHA, c.Subject)
	}
	return b.String()
}

// newRecoveryReportCommand is `lighthouse telemetry recovery report`.
func newRecoveryReportCommand() *cobra.Command {
	var o recoveryOpts
	var asJSON bool
	cmd := &cobra.Command{
		Example: "  lighthouse telemetry recovery report\n  lighthouse telemetry recovery report --json",
		Use:     "report [--sample <name>] [--db <path>] [--json]",
		Short:   "Compare the heuristic with the hand labels, per repo",
		Long: "Print per repo of the sample how far it is labelled, the agreement of the heuristic with\n" +
			"the hand labels (raw and weighted to the population), Cohen's kappa with its 95% interval\n" +
			"and a line to paste. Until every sampled PR is labelled it prints the progress only. It\n" +
			"prints no PR numbers and no titles. The database is never written.\n\n" +
			"Exit: 0 printed | 1 a database error, also a missing database | 2 wrong usage.",
	}
	cmd.Flags().BoolVar(&asJSON, "json", false, "print JSON")
	return recoveryLeaf(cmd, &o, func(cmd *cobra.Command) error {
		ctx := cmd.Context()
		path, err := o.dbPath()
		if err != nil {
			return err
		}
		st, err := store.OpenReadOnlyLive(ctx, path)
		if err != nil {
			return err
		}
		defer func() { _ = st.Close() }()
		reports, err := validation.Reports(ctx, st.DB, o.sample)
		if err != nil {
			return err
		}
		if asJSON {
			return printJSON(cmd.OutOrStdout(), reports)
		}
		text := fmt.Sprintf("no sample %q: run `lighthouse telemetry recovery sample` first\n", o.sample)
		if len(reports) > 0 {
			blocks := make([]string, len(reports))
			for i, r := range reports {
				blocks[i] = reportText(r)
			}
			text = strings.Join(blocks, "\n")
		}
		_, err = io.WriteString(cmd.OutOrStdout(), text)
		return err
	})
}

// reportText is the block of one repo; its last line is the one to paste.
func reportText(r validation.Report) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s (sample %s): %d/%d labelled\n", r.Repo, r.Sample, r.Labeled, r.Total)
	if !r.Validated {
		return b.String() + notValidatedLine(r)
	}
	fmt.Fprintf(&b, "raw       %s\nweighted  %s\n", cellsText(r.Counts), cellsText(r.Weighted))
	fmt.Fprintf(&b, "verdict: %s", r.Verdict)
	if r.ExtraLabels > 0 {
		fmt.Fprintf(&b, " (about %d extra labels)", r.ExtraLabels)
	}
	var kinds []string
	for _, k := range slices.Sorted(maps.Keys(r.Kinds)) {
		kinds = append(kinds, fmt.Sprintf("%s %d", k, r.Kinds[k]))
	}
	fmt.Fprintf(&b, "\nkinds: %s\n", strings.Join(kinds, ", "))
	for _, route := range slices.Sorted(maps.Keys(r.Routes)) {
		fmt.Fprintf(&b, "route %s: %s\n", route, cellsText(r.Routes[route]))
	}
	if r.Kappa == nil {
		b.WriteString(notValidatedLine(r))
	} else {
		fmt.Fprintf(&b, "%s: kappa %.2f (95%% %.2f–%.2f), %s\n", r.Repo, *r.Kappa, *r.Low, *r.High, r.Date)
	}
	return b.String()
}

func notValidatedLine(r validation.Report) string {
	return fmt.Sprintf("%s: niet gevalideerd (%d/%d)\n", r.Repo, r.Labeled, r.Total)
}

func cellsText(c validation.Cells) string {
	return fmt.Sprintf("TP %.4g  FP %.4g  FN %.4g  TN %.4g", c.TP, c.FP, c.FN, c.TN)
}
