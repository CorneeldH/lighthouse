package cli

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"strconv"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/brakefaults"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// brakeEnv is what `lighthouse brake` takes from its surroundings, so a test can replace it.
type brakeEnv struct {
	DBPath   func() (string, error) // the default path of lighthouse.db, replaced by --db
	HostToml string                 // the host.toml with [dispatch] fault_alert_after and the node names
	Now      func() time.Time
}

func defaultBrakeEnv() brakeEnv {
	return brakeEnv{DBPath: store.DefaultPath, HostToml: hostconfig.Path(), Now: time.Now}
}

// newBrakeCommand is `lighthouse brake faults|seen`.
func newBrakeCommand(env brakeEnv) *cobra.Command {
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyParentJSON, annExample, whyParentExample),
		Use:         "brake faults|seen",
		Short:       "List the brake faults nobody has seen yet, or mark one seen",
		Long: "A brake closes when a measurement fails (usage, memory, node markers). A fault that lasted\n" +
			"at least [dispatch] fault_alert_after is listed until it is marked seen.\n\n" +
			"Exit: 0 done, also when nothing is listed | 1 a fault that cannot be marked or a\n" +
			"database error | 2 wrong usage.",
		Args: func(cmd *cobra.Command, args []string) error {
			return usageErr(fmt.Errorf("%s: a subcommand is required: faults or seen", cmd.CommandPath()))
		},
		RunE: func(*cobra.Command, []string) error { return nil },
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.AddCommand(newBrakeFaultsCommand(env), newBrakeSeenCommand(env))
	return cmd
}

func newBrakeFaultsCommand(env brakeEnv) *cobra.Command {
	var db string
	var asJSON bool
	cmd := &cobra.Command{
		Use:     "faults [--db <path>] [--json]",
		Short:   "List the brake faults to look at, one line each",
		Long:    "List the brake faults to look at, one line each, or with --json as a JSON array.\n\nExit: 0 listed, also when nothing is listed | 1 a host.toml or database error | 2 wrong usage.",
		Example: "  lighthouse brake faults --json",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) > 0 {
				return usageErr(fmt.Errorf("%s: unrecognized arguments: %v", cmd.CommandPath(), args))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, _ []string) error {
			return withBrakeDB(cmd.Context(), env, db, func(h *sql.DB) error {
				cfg, err := hostconfig.LoadDispatch(env.HostToml)
				if err != nil {
					return err
				}
				list, err := brakefaults.Visible(cmd.Context(), h, cfg.FaultAlertAfter, nodeNames(cfg), env.Now())
				if err != nil {
					return err
				}
				return writeBrakeFaults(cmd.OutOrStdout(), list, asJSON)
			})
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&db, "db", "", "the path of lighthouse.db; default the one tick and serve use")
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the list as a JSON array")
	return cmd
}

// writeBrakeFaults prints list as JSON, or as one line per fault.
func writeBrakeFaults(out io.Writer, list []brakefaults.Fault, asJSON bool) error {
	if asJSON {
		return writeJSON(out, list)
	}
	if len(list) == 0 {
		_, err := fmt.Fprintln(out, "no brake faults")
		return err
	}
	for _, f := range list {
		line, err := brakeFaultLine(f)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintln(out, line); err != nil {
			return err
		}
	}
	return nil
}

// brakeFaultLine is the one-line form of f: closed since, or recovered after.
func brakeFaultLine(f brakefaults.Fault) (string, error) {
	head := fmt.Sprintf("%d %s", f.ID, f.Brake)
	if f.NodeName != "" {
		head += " " + f.NodeName
	}
	if f.EndedAt == "" {
		line := fmt.Sprintf("%s: closed since %s, last checked %s: %s", head, f.StartedAt, f.CheckedAt, f.Reason)
		if f.Stale {
			line += "; tick stalled"
		}
		return line, nil
	}
	started, err := time.Parse(time.RFC3339, f.StartedAt)
	if err != nil {
		return "", fmt.Errorf("fault %d started_at: %w", f.ID, err)
	}
	ended, err := time.Parse(time.RFC3339, f.EndedAt)
	if err != nil {
		return "", fmt.Errorf("fault %d ended_at: %w", f.ID, err)
	}
	return fmt.Sprintf("%s: recovered at %s after %s: %s", head, f.EndedAt, ended.Sub(started).Round(time.Second), f.Reason), nil
}

func newBrakeSeenCommand(env brakeEnv) *cobra.Command {
	var db string
	cmd := &cobra.Command{
		Annotations: agentNotes(annJSON, whyWritesJSON, annExit, whyParentExit),
		Use:         "seen [--db <path>] <id>",
		Example:     "  lighthouse brake seen 5",
		Short:       "Mark a brake fault seen",
		Long: "A recovered fault is marked seen. An open fault is marked only when its tick stalled; it\n" +
			"is then closed at its last check. An open fault of a running tick, or an unknown or\n" +
			"already seen one, is refused with exit 1 and nothing is written.",
		Args: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return usageErr(fmt.Errorf("%s: expected one fault id, got %d arguments", cmd.CommandPath(), len(args)))
			}
			if _, err := strconv.ParseInt(args[0], 10, 64); err != nil {
				return usageErr(fmt.Errorf("%s: not a fault id: %q", cmd.CommandPath(), args[0]))
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			id, _ := strconv.ParseInt(args[0], 10, 64)
			return withBrakeDB(cmd.Context(), env, db, func(h *sql.DB) error {
				if err := brakefaults.MarkSeen(cmd.Context(), h, id, env.Now()); err != nil {
					return seenError(id, err)
				}
				_, err := fmt.Fprintf(cmd.OutOrStdout(), "marked fault %d seen\n", id)
				return err
			})
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().StringVar(&db, "db", "", "the path of lighthouse.db; default the one tick and serve use")
	return cmd
}

// seenError words a refusal of MarkSeen for the user.
func seenError(id int64, err error) error {
	switch {
	case errors.Is(err, brakefaults.ErrStillOpen):
		return fmt.Errorf("fault %d is still open and the tick is running; nothing marked", id)
	case errors.Is(err, brakefaults.ErrUnknown):
		return fmt.Errorf("fault %d is unknown or already seen; nothing marked", id)
	}
	return err
}

// withBrakeDB runs f on lighthouse.db at path, else the default of env, opened without the
// single-server lock so it works next to a running serve.
func withBrakeDB(ctx context.Context, env brakeEnv, path string, f func(*sql.DB) error) error {
	return withSharedDB(ctx, func() (string, error) {
		if path != "" {
			return path, nil
		}
		return env.DBPath()
	}, f)
}
