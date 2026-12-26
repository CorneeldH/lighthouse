package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/dispatch"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/labelmigrate"
	"github.com/CorneeldH/lighthouse/internal/park"
	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/store"
)

// labelsEnv is what `lighthouse labels migrate` takes from its surroundings, so a test can
// replace it.
type labelsEnv struct {
	Getenv   func(string) string
	TomlPath func() (string, error)
	// Open opens the forge of repo.
	Open func(ctx context.Context, repo repoconfig.Repo) (forge.Forge, error)
	// Runs returns the runs of repo and whether a runs database exists; without one there is
	// nothing to read, so no run is open.
	Runs func(ctx context.Context, repo string) (runs []dispatch.RunView, haveDB bool, err error)
}

func defaultLabelsEnv() labelsEnv {
	o := newDefaultForgeOpener()
	return labelsEnv{
		Getenv:   os.Getenv,
		TomlPath: config.Path,
		Open: func(ctx context.Context, repo repoconfig.Repo) (forge.Forge, error) {
			return forgeOpenWith(o, func() (repoconfig.Repo, error) { return repo, nil })(ctx)
		},
		Runs: dbRuns,
	}
}

// dbRuns reads the runs of repo from the default database without creating or migrating it.
func dbRuns(ctx context.Context, repo string) ([]dispatch.RunView, bool, error) {
	p, err := store.DefaultPath()
	if err != nil {
		return nil, false, err
	}
	if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, err
	}
	st, err := store.OpenShared(ctx, p)
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = st.Close() }()
	runs, _, _, err := dispatch.LoadView(ctx, st.DB, []string{repo})
	return runs, true, err
}

func newLabelsCommand() *cobra.Command { return newLabelsCommandWith(defaultLabelsEnv()) }

func newLabelsCommandWith(env labelsEnv) *cobra.Command {
	cmd := &cobra.Command{Use: "labels", Short: "Maintain the labels of this repo"}
	var stage string
	var olds []string
	var yes bool
	migrate := &cobra.Command{
		Use:         "migrate",
		Annotations: agentNotes(annStdin, "prompt", annJSON, "it renames labels on the forge and rewrites config files after a confirmation"),
		Short:       "Rename needs_mind and needs_hands to needs_session and needs_action",
		Long: "One-off migration of a repo to needs_session and needs_action. Stage forge renames the two labels in place\n" +
			"on the forge, so every issue keeps its label; it needs the tick paused (lighthouse pause), takes tick.lock,\n" +
			"refuses while a run is open, shows the plan, asks to confirm (--yes skips the question), reads the forge\n" +
			"again, renames and checks that both new labels exist. Stage files rewrites the taxonomy file ([paths].labels)\n" +
			"and [labels] of lighthouse.toml: the keys needs_mind and needs_hands become needs_session and needs_action,\n" +
			"a value ending in needs-mind or needs-hands keeps its prefix (3-needs-mind gives 3-needs-session), any other\n" +
			"value keeps its name. Stage all does the forge first, then the files. Stage files alone makes lighthouse init\n" +
			"report the new labels as missing: do not follow that before the merge, the forge rename creates them.\n" +
			"A run that finds nothing to rename, with no old key in [labels] and no --old, says so on stderr; name the\n" +
			"old label with --old needs_mind=<name> (repeatable, also needs_hands=<name>). A pair with both names on the\n" +
			"forge, or with neither, stops the run before any write.\n\n" +
			"Exit: 0 migrated, or nothing to rename | 1 refused at the question, a running tick or open run,\n" +
			"or a forge or file error | 2 an unknown flag, a config error, a bad --stage or --old.",
		Example: "  lighthouse labels migrate --stage forge    # after lighthouse pause\n" +
			"  lighthouse labels migrate --stage files --yes",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runLabelsMigrate(c, env, stage, olds, yes)
		},
	}
	migrate.Flags().StringVar(&stage, "stage", "all", "all, files or forge")
	migrate.Flags().StringArrayVar(&olds, "old", nil, "old label name as key=name, key needs_mind or needs_hands")
	migrate.Flags().BoolVar(&yes, "yes", false, "skip the confirmation question, not the preview")
	cmd.AddCommand(migrate)
	return usageExit(cmd)
}

func configErr(err error) error { return &exitError{code: forgeExitUsage, err: err} }

// labelMigration is what runLabelsMigrate reads before it writes anything: the config, the old
// names and the rewritten files.
type labelMigration struct {
	cmd      *cobra.Command
	env      labelsEnv
	out      io.Writer
	olds     []string
	yes      bool
	tomlPath string
	old      labelmigrate.OldNames
	named    bool // [labels] named an old label
	repo     repoconfig.Repo
	src      []byte // lighthouse.toml as it is
	taxPath  string
	taxSrc   []byte
	taxNew   []byte
	tomlNew  []byte
}

func runLabelsMigrate(cmd *cobra.Command, env labelsEnv, stage string, olds []string, yes bool) error {
	if !slices.Contains([]string{"all", "files", "forge"}, stage) {
		return configErr(fmt.Errorf("--stage %q is not all, files or forge", stage))
	}
	m, err := readLabelMigration(cmd, env, olds, yes)
	if err != nil {
		return err
	}
	if stage != "forge" {
		if err := m.rewriteFiles(); err != nil {
			return err
		}
	}
	if stage != "files" {
		if err := m.migrateForge(); err != nil {
			return err
		}
	}
	if stage == "forge" {
		return nil
	}
	if err := m.writeFiles(); err != nil {
		return err
	}
	if stage == "files" {
		_, _ = fmt.Fprintln(m.out, "note: until the forge is renamed, lighthouse init reports the new labels as missing; do not follow that before the merge, the forge rename creates them.")
	}
	return nil
}

// readLabelMigration reads the config and the old names; every failure is a config error, exit 2.
func readLabelMigration(cmd *cobra.Command, env labelsEnv, olds []string, yes bool) (*labelMigration, error) {
	tomlPath, err := env.TomlPath()
	if err != nil {
		return nil, configErr(err)
	}
	old, named, err := labelmigrate.ReadOldNames(tomlPath)
	if err != nil {
		return nil, configErr(err)
	}
	if err := applyOld(&old, olds); err != nil {
		return nil, configErr(err)
	}
	repo, src, err := loadRepoForMigration(tomlPath)
	if err != nil {
		return nil, configErr(err)
	}
	return &labelMigration{cmd: cmd, env: env, out: cmd.OutOrStdout(), olds: olds, yes: yes,
		tomlPath: tomlPath, old: old, named: named, repo: repo, src: src}, nil
}

// rewriteFiles computes the new taxonomy file and lighthouse.toml, writing nothing.
func (m *labelMigration) rewriteFiles() error {
	l := m.repo.Labels
	var err error
	// The taxonomy file is read first: a file that cannot be read stops everything.
	if m.repo.Paths.Labels != "" {
		m.taxPath = filepath.Join(m.repo.Dir, m.repo.Paths.Labels)
		if m.taxSrc, err = os.ReadFile(m.taxPath); err != nil {
			return fmt.Errorf("cannot read the taxonomy file: %w", err)
		}
		if m.taxNew, err = labelmigrate.RewriteTaxonomy(m.taxSrc, m.old, l.NeedsSession, l.NeedsAction); err != nil {
			return err
		}
	}
	m.tomlNew, err = labelmigrate.RewriteLabelsTable(m.src)
	return err
}

// writeFiles writes the files that changed: the taxonomy file first, then lighthouse.toml.
func (m *labelMigration) writeFiles() error {
	if m.taxPath != "" && string(m.taxNew) != string(m.taxSrc) {
		if err := writeKeepMode(m.taxPath, m.taxNew); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(m.out, "wrote %s\n", m.taxPath)
	}
	if string(m.tomlNew) != string(m.src) {
		if err := writeKeepMode(m.tomlPath, m.tomlNew); err != nil {
			return err
		}
		_, _ = fmt.Fprintf(m.out, "wrote %s\n", m.tomlPath)
	}
	return nil
}

// migrateForge is the forge phase, from the lock to the end: plan, confirm, rename, verify.
func (m *labelMigration) migrateForge() error {
	ctx := m.cmd.Context()
	lock, err := m.lockPaused()
	if err != nil {
		return err
	}
	defer func() { _ = lock.Close() }()
	f, err := m.env.Open(ctx, m.repo)
	if err != nil {
		return err
	}
	if err := m.runLookup(); err != nil {
		return err
	}
	plan, err := m.confirmedPlan(f)
	if err != nil {
		return err
	}
	return labelmigrate.Execute(ctx, f, plan, m.repo.Labels, m.out)
}

// lockPaused takes tick.lock and checks that the tick is paused; the caller closes the lock.
func (m *labelMigration) lockPaused() (*os.File, error) {
	lockPath, err := tickLockPath(m.env.Getenv)
	if err != nil {
		return nil, err
	}
	lock, err := flock.TryLock(lockPath)
	if errors.Is(err, flock.ErrHeld) {
		return nil, errors.New("tick is running; pause and retry")
	}
	if err != nil {
		return nil, fmt.Errorf("take tick.lock: %w", err)
	}
	pausePath, err := park.PauseFile(m.env.Getenv)
	if err == nil {
		if _, paused := park.ReadPause(pausePath, time.Now()); !paused {
			err = errors.New("the tick is not paused: run lighthouse pause first")
		}
	}
	if err != nil {
		_ = lock.Close()
		return nil, err
	}
	return lock, nil
}

// runLookup reads the runs of the repo; an open run stops the migration, because the old binary
// could put the old label back after the rename.
func (m *labelMigration) runLookup() error {
	runs, _, err := m.env.Runs(m.cmd.Context(), m.repo.Slug)
	if err != nil {
		return fmt.Errorf("read runs: %w", err)
	}
	for _, r := range runs {
		if r.State == "open" {
			return fmt.Errorf("run of #%d is open: wait until it ends or parks", r.Issue)
		}
	}
	return nil
}

// confirmedPlan builds the forge plan, shows it and asks to confirm, then reads the forge again.
func (m *labelMigration) confirmedPlan(f forge.Forge) ([]labelmigrate.Step, error) {
	ctx := m.cmd.Context()
	plan, err := labelmigrate.BuildPlan(ctx, f, m.old, m.repo.Labels)
	if err != nil {
		return nil, err
	}
	if len(plan) == 0 {
		_, _ = fmt.Fprintln(m.out, "forge: nothing to do")
		m.warnBuiltInOldNames()
		return plan, nil
	}
	_, _ = fmt.Fprintf(m.out, "forge plan, %d renames:\n", len(plan))
	for _, s := range plan {
		_, _ = fmt.Fprintf(m.out, "  %s\n", s)
	}
	if !m.yes && !prompt.NewReader(m.cmd.InOrStdin()).Confirm(m.out, "Apply this plan? [y/N] ") {
		return nil, errors.New("aborted: nothing was written")
	}
	// Read the forge again: it may have changed since the preview, and the lock holds from here.
	return labelmigrate.BuildPlan(ctx, f, m.old, m.repo.Labels)
}

// warnBuiltInOldNames says on stderr that a run which found nothing used the built-in old names.
func (m *labelMigration) warnBuiltInOldNames() {
	if m.named || len(m.olds) != 0 {
		return
	}
	// Once the files are written the old keys are gone, so the old names are the built-in
	// defaults; a repo with other names would see nothing to do although the old labels remain.
	_, _ = fmt.Fprintf(m.cmd.ErrOrStderr(), "warning: [labels] names no old label and no --old was given, so the old names are the built-in %s and %s; if the forge still has the old labels under other names, run again with --old needs_mind=<name> (and needs_hands=<name>).\n",
		m.old.Mind, m.old.Hands)
}

func applyOld(old *labelmigrate.OldNames, olds []string) error {
	for _, kv := range olds {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || v == "" {
			return fmt.Errorf("--old %q is not key=name", kv)
		}
		switch k {
		case "needs_mind":
			old.Mind = v
		case "needs_hands":
			old.Hands = v
		default:
			return fmt.Errorf("--old key %q is not needs_mind or needs_hands", k)
		}
	}
	return nil
}

// loadRepoForMigration loads the lighthouse.toml at path although it still holds the removed
// [labels] keys: they are renamed in memory first, so the new names follow the old ones
// (`3-needs-mind` gives `3-needs-session`). It returns the config, with Dir the directory of
// path, and the file as it is.
func loadRepoForMigration(path string) (repoconfig.Repo, []byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return repoconfig.Repo{}, nil, err
	}
	clean, err := labelmigrate.RewriteLabelsTable(src)
	if err != nil {
		return repoconfig.Repo{}, nil, err
	}
	tmp, err := os.MkdirTemp("", "lighthouse-labels-")
	if err != nil {
		return repoconfig.Repo{}, nil, err
	}
	defer func() { _ = os.RemoveAll(tmp) }()
	p := filepath.Join(tmp, "lighthouse.toml")
	if err := os.WriteFile(p, clean, 0o600); err != nil {
		return repoconfig.Repo{}, nil, err
	}
	repo, err := repoconfig.LoadFile(p)
	if err != nil {
		return repoconfig.Repo{}, nil, err
	}
	repo.Dir = filepath.Dir(path)
	return repo, src, nil
}

func writeKeepMode(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, data, mode)
}
