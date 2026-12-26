package cli

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/mutation"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

const (
	mutationScoreName = "test.mutation.score"
	mutationSource    = "mutation"
	// mutationSchemaVersion is the schema_version of the gremlins report the parser was written for.
	mutationSchemaVersion = 1
)

// mutationEnv is what `lighthouse telemetry mutation` takes from its surroundings, so a test can replace it.
type mutationEnv struct {
	DBPath func() (string, error)
	Now    func() time.Time
}

func defaultMutationEnv() mutationEnv {
	return mutationEnv{DBPath: store.DefaultPath, Now: time.Now}
}

type mutationOpts struct {
	Package, Report, RepoDir, DB string
	AsJSON                       bool
}

// mutationResult is the output of one run. Score is nil when nothing was measurable.
type mutationResult struct {
	Package       string   `json:"package"`
	SchemaVersion int      `json:"schema_version"`
	Score         *float64 `json:"score"`
	SourceID      string   `json:"source_id,omitempty"`
	SubjectID     string   `json:"subject_id,omitempty"`
	// Written is false when the day already had a record: Score is then the stored value.
	Written bool `json:"written"`
}

// newTelemetryMutationCommand is `lighthouse telemetry mutation --package <path> --report <file> [--json]`.
func newTelemetryMutationCommand(env mutationEnv) *cobra.Command {
	opts := mutationOpts{}
	cmd := &cobra.Command{
		Example: "  lighthouse telemetry mutation --package internal/pusher --report gremlins.json\n" +
			"  lighthouse telemetry mutation --package internal/pusher --report gremlins.json --json",
		Use:   "mutation --package <path> --report <file> [--json] [--repo-dir <path>] [--db <path>]",
		Short: "Write the mutation score of one Go package to lighthouse.db",
		Long: "Read a gremlins JSON report of one package and write test.mutation.score (killed / (killed +\n" +
			"lived), 0 to 1) with the package as dimension, under the subject cli-<repo-slug>-<time>. The\n" +
			"report must cover that one package. Running again on the same day writes nothing new and prints the stored value, marked al gemeten.\n\n" +
			"One line: <package>: test.mutation.score=<score> (schema_version <n>), or <package>: niets te\n" +
			"meten (schema_version <n>) when no mutant was killed or lived (no record is written). A\n" +
			"schema_version other than 1 adds a line starting with waarschuwing. --json prints one JSON\n" +
			"object instead.\n\n" +
			"Exit: 0 written, or nothing to measure | 1 an unreadable report or a database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return usageErr(fmt.Errorf("%s: takes no arguments, got %d", cmd.CommandPath(), len(args)))
			}
			if opts.Package == "" || opts.Report == "" {
				return usageErr(fmt.Errorf("%s: --package and --report are required", cmd.CommandPath()))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			res, err := runMutation(cmd.Context(), env, opts)
			if err != nil {
				return &exitError{code: 1, err: err}
			}
			return writeMutationResult(cmd.OutOrStdout(), res, opts.AsJSON)
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&opts.Package, "package", "", "the Go package the report covers, for example internal/pusher")
	cmd.Flags().StringVar(&opts.Report, "report", "", "the gremlins JSON report")
	cmd.Flags().StringVar(&opts.RepoDir, "repo-dir", ".", "the checkout of the repo that is measured")
	cmd.Flags().StringVar(&opts.DB, "db", "", "the database; default the lighthouse.db of the state directory")
	cmd.Flags().BoolVar(&opts.AsJSON, "json", false, "print the result as JSON")
	return cmd
}

// runMutation reads the report and, when it has a score, records it.
func runMutation(ctx context.Context, env mutationEnv, opts mutationOpts) (mutationResult, error) {
	opts.Package = path.Clean(filepath.ToSlash(opts.Package))
	res := mutationResult{Package: opts.Package}
	f, err := os.Open(opts.Report)
	if err != nil {
		return res, fmt.Errorf("open report: %w", err)
	}
	defer func() { _ = f.Close() }()
	rep, err := mutation.ParseReport(f)
	if err != nil {
		return res, fmt.Errorf("%s: %w", opts.Report, err)
	}
	res.SchemaVersion = rep.SchemaVersion
	score, ok := rep.Efficacy()
	if !ok {
		return res, nil
	}
	repoDir, err := filepath.Abs(opts.RepoDir)
	if err != nil {
		return res, err
	}
	repo, err := repoconfig.Load(repoDir)
	if err != nil {
		return res, err
	}
	now := env.Now()
	res.Score = &score
	res.SourceID = repo.Slug + ":" + now.UTC().Format(time.DateOnly) + ":" + mutationScoreName + ":" + opts.Package
	res.SubjectID = "cli-" + repo.Slug + "-" + now.UTC().Format(time.RFC3339)
	return res, storeMutationScore(ctx, env, opts, &res, repo.Slug, now)
}

// storeMutationScore writes the score of res as one record.
func storeMutationScore(ctx context.Context, env mutationEnv, opts mutationOpts, res *mutationResult, slug string, now time.Time) error {
	dbPath := opts.DB
	if dbPath == "" {
		p, err := env.DBPath()
		if err != nil {
			return err
		}
		dbPath = p
	}
	st, err := store.OpenShared(ctx, dbPath)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()
	if stored, found, err := storedMutationScore(ctx, st, res.SourceID); err != nil {
		return err
	} else if found {
		res.Score = &stored
		return nil
	}
	res.Written = true
	return telemetry.RecordScore(ctx, st.DB, telemetry.ScoreRecord{
		Origin:      telemetry.Origin{Source: mutationSource, SourceID: res.SourceID, RecordedAt: now},
		Repo:        slug,
		Name:        mutationScoreName,
		Dimension:   opts.Package,
		SubjectKind: telemetry.SubjectCLIRun,
		SubjectID:   res.SubjectID,
		Value:       res.Score,
		Annotator:   telemetry.AnnotatorCode,
	})
}

// storedMutationScore is the value already recorded under sourceID, if any.
func storedMutationScore(ctx context.Context, st *store.Store, sourceID string) (float64, bool, error) {
	var v float64
	err := st.DB.QueryRowContext(ctx, `SELECT value FROM scores WHERE source = ? AND source_id = ?`, mutationSource, sourceID).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return v, err == nil, err
}

func writeMutationResult(w io.Writer, res mutationResult, asJSON bool) error {
	if asJSON {
		enc := json.NewEncoder(w)
		enc.SetIndent("", "  ")
		return enc.Encode(res)
	}
	var sb strings.Builder
	switch {
	case res.Score == nil:
		fmt.Fprintf(&sb, "%s: niets te meten (schema_version %d)\n", res.Package, res.SchemaVersion)
	case !res.Written:
		fmt.Fprintf(&sb, "%s: al gemeten: %s=%.4f (opgeslagen waarde, schema_version %d)\n", res.Package, mutationScoreName, *res.Score, res.SchemaVersion)
	default:
		fmt.Fprintf(&sb, "%s: %s=%.4f (schema_version %d)\n", res.Package, mutationScoreName, *res.Score, res.SchemaVersion)
	}
	if res.SchemaVersion != mutationSchemaVersion {
		fmt.Fprintf(&sb, "waarschuwing: schema_version %d, de parser is voor %d geschreven; controleer het rapport\n",
			res.SchemaVersion, mutationSchemaVersion)
	}
	_, err := io.WriteString(w, sb.String())
	return err
}
