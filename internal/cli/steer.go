package cli

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/hubsync"
	"github.com/CorneeldH/lighthouse/internal/levellog"
	"github.com/CorneeldH/lighthouse/internal/levelreport"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/steer"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// hubUnreadableNote starts the note of a hub database that cannot be read.
const hubUnreadableNote = "hub: hub database unreadable, own count only: "

// steerNoHubNote tells a machine without [hub] url how to set one.
const steerNoHubNote = "no hub set: set [hub] url in host.toml to send this log to a hub (docs/install.md#send-to-a-hub)"

// buildSteer is the Steer report of the repo at root, for the route and `lighthouse steer`. db is
// the hub database, nil off the hub or when it does not exist. An unreadable hub database gives
// the own counts and a note, never an error.
func buildSteer(ctx context.Context, root, slug string, hub hostconfig.Hub, db *sql.DB, now time.Time) (steer.SteerReport, error) {
	lrep, err := levelreport.Build(root, time.Time{})
	if err != nil {
		return steer.SteerReport{}, err
	}
	in := newSteerInput(slug, lrep, hub, now)
	if lrep.Installed {
		if err := readSteerSources(ctx, root, db, hub, &in); err != nil {
			return steer.SteerReport{}, err
		}
	}
	return steer.Build(in), nil
}

// newSteerInput is the input without the log and the hub database: the scope and what it notes.
func newSteerInput(slug string, lrep levelreport.LevelReport, hub hostconfig.Hub, now time.Time) steer.Input {
	in := steer.Input{Repo: slug, Level: lrep, Now: now, OwnName: cmp.Or(hub.Machine, defaultHubName), Scope: steerScope(hub)}
	in.Notes = steerScopeNotes(in.Scope, hub)
	if in.Scope == steer.ScopeWork {
		in.Hub = hub.URL
	}
	return in
}

// readSteerSources reads the own log and, on the hub, the hub database, from the installed since.
func readSteerSources(ctx context.Context, root string, db *sql.DB, hub hostconfig.Hub, in *steer.Input) error {
	since, err := time.Parse(time.RFC3339, in.Level.Since)
	if err != nil {
		return err
	}
	if err := readOwnSteer(root, since, in); err != nil {
		return err
	}
	if in.Scope == steer.ScopeHub {
		readHubSteer(ctx, db, in.Repo, since, hub, in)
	}
	return nil
}

// steerScope is where the report comes from: the hub, a work machine that sends to one, or a
// machine on its own.
func steerScope(hub hostconfig.Hub) string {
	switch {
	case onHub(hub):
		return steer.ScopeHub
	case hub.URL != "":
		return steer.ScopeWork
	}
	return steer.ScopeLocal
}

// steerScopeNotes are the notes that say what the report leaves out for scope.
func steerScopeNotes(scope string, hub hostconfig.Hub) []string {
	switch scope {
	case steer.ScopeWork:
		return []string{"this machine sends to " + hub.URL + "; open Steer on the hub for all machines"}
	case steer.ScopeLocal:
		return []string{steerNoHubNote}
	}
	return nil
}

// readOwnSteer fills the own counts and lines of in from the log of root, read once, from since.
func readOwnSteer(root string, since time.Time, in *steer.Input) error {
	all, _, err := levellog.Entries(root, levellog.Filter{Since: since})
	if err != nil {
		return err
	}
	in.OwnCounts = map[string]int{}
	in.OwnEntries = map[string][]levellog.Entry{}
	for _, e := range slices.Backward(all) { // newest first
		in.OwnCounts[e.Component]++
		in.OwnEntries[e.Component] = append(in.OwnEntries[e.Component], e)
	}
	return nil
}

// readHubSteer fills the hub parts of in. The other machines' counts come from hubsync.Level
// without the own log: steer.Build adds that itself, so the own machine counts once.
func readHubSteer(ctx context.Context, db *sql.DB, slug string, since time.Time, hub hostconfig.Hub, in *steer.Input) {
	for name := range hub.Machines {
		in.ConfiguredMachines = append(in.ConfiguredMachines, name)
	}
	if db == nil {
		return
	}
	rep, err := hubsync.Level(ctx, db, slug, since, nil, in.OwnName)
	if err == nil {
		in.HubMachines, in.HubCounts = rep.Machines, rep.Counts
		in.HubEntries, err = hubsync.LevelEntries(ctx, db, slug, since, steer.MaxEntries)
	}
	if err != nil {
		in.HubMachines, in.HubCounts, in.HubEntries = nil, nil, nil
		in.Notes = append(in.Notes, hubUnreadableNote+err.Error())
	}
}

// newSteerCommand is `lighthouse steer`: the stand, the log per machine and what each component
// prevents, for this repo.
func newSteerCommand() *cobra.Command {
	var asJSON bool
	cmd := &cobra.Command{
		Use:   "steer",
		Short: "Show per component the stand, the log of every machine and what it prevents",
		Long: "Show per component the stand, the log of every machine and what it prevents.\n\n" +
			"Exit: 0 printed | 1 an error: no git repository, an unreadable config or log | 2 wrong usage.",
		Example: "  lighthouse steer --json",
		Args:    usageArgs(cobra.NoArgs),
		RunE: func(cmd *cobra.Command, _ []string) error {
			rep, err := steerFromCWD(cmd.Context())
			if err != nil {
				return err
			}
			if asJSON {
				return writeJSON(cmd.OutOrStdout(), rep)
			}
			writeSteerText(cmd.OutOrStdout(), rep)
			return nil
		},
	}
	cmd.SetFlagErrorFunc(func(_ *cobra.Command, err error) error { return usageErr(err) })
	cmd.Flags().BoolVar(&asJSON, "json", false, "print the report as one JSON document")
	return cmd
}

// steerFromCWD builds the report of the repo of the working directory, opening the hub database
// read-only on the hub.
func steerFromCWD(ctx context.Context) (steer.SteerReport, error) {
	root, err := config.RepoRoot()
	if err != nil {
		return steer.SteerReport{}, err
	}
	repo, err := repoconfig.Load(root)
	if err != nil {
		return steer.SteerReport{}, err
	}
	hub, hubErr := hostconfig.LoadHub(hostconfig.Path())
	var db *sql.DB
	var openNote string
	if onHub(hub) {
		var closeDB func()
		db, closeDB, openNote = openSteerDB(ctx)
		defer closeDB()
	}
	return steerReport(ctx, root, repo.Slug, hub, hubErr, db, openNote)
}

// steerReport is buildSteer plus the notes of the machine: openNote (the hub database that did not
// open) and the refusal of the last send. The route and `lighthouse steer` both give this report.
func steerReport(ctx context.Context, root, slug string, hub hostconfig.Hub, hubErr error, db *sql.DB, openNote string) (steer.SteerReport, error) {
	rep, err := buildSteer(ctx, root, slug, hub, db, time.Now())
	if err != nil {
		return steer.SteerReport{}, err
	}
	if hubErr != nil {
		// A broken [hub] is not "no hub": the config note says it, the no-hub note would contradict it.
		rep.Notes = slices.DeleteFunc(rep.Notes, func(n string) bool { return n == steerNoHubNote })
	}
	for _, n := range []string{openNote, refusalNote(hub, hubErr)} {
		if n != "" {
			rep.Notes = append(rep.Notes, n)
		}
	}
	return rep, nil
}

// openSteerDB opens the hub database read-only. A missing one is no database and no note; one
// that cannot be opened is a note.
func openSteerDB(ctx context.Context) (db *sql.DB, closeDB func(), note string) {
	path, err := store.DefaultPath()
	if err == nil {
		var st *store.Store
		if st, err = store.OpenReadOnly(ctx, path); err == nil {
			return st.DB, func() { _ = st.Close() }, ""
		}
	}
	if errors.Is(err, fs.ErrNotExist) {
		return nil, func() {}, ""
	}
	return nil, func() {}, hubUnreadableNote + err.Error()
}

// writeSteerText renders the report as a compact table and its notes.
func writeSteerText(out io.Writer, rep steer.SteerReport) {
	if !rep.Installed {
		_, _ = fmt.Fprintln(out, "not installed: run lighthouse init")
	}
	for _, r := range rep.Rows {
		_, _ = fmt.Fprintf(out, "%s  %s  %s  %s\n", r.Name, r.Stand, steerLogText(r), r.Prevents)
	}
	for _, n := range rep.Notes {
		_, _ = fmt.Fprintln(out, n)
	}
}

// steerLogText is the log column: the count per machine that sent lines, "-" when none did.
func steerLogText(r steer.SteerRow) string {
	var parts []string
	for _, c := range r.Log {
		if c.Count != nil {
			parts = append(parts, fmt.Sprintf("%s %d", c.Machine, *c.Count))
		}
	}
	return cmp.Or(strings.Join(parts, " · "), "-")
}
