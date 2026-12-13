package cli

import (
	"bufio"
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
	// nothing to read and step 3 refuses.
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
	runs, _, err := dispatch.LoadView(ctx, st.DB, []string{repo})
	return runs, true, err
}

func newLabelsCommand() *cobra.Command { return newLabelsCommandWith(defaultLabelsEnv()) }

func newLabelsCommandWith(env labelsEnv) *cobra.Command {
	cmd := &cobra.Command{Use: "labels", Short: "Maintain the labels of this repo"}
	var stage string
	var olds []string
	var yes bool
	migrate := &cobra.Command{
		Use:   "migrate",
		Short: "Move needs_shaping, needs_decision and needs_testing to needs_session and needs_action",
		Long: "One-off migration of a repo to needs_session and needs_action. Stage files rewrites the taxonomy file\n" +
			"([paths].labels) and [labels] of lighthouse.toml. Stage forge relabels the issues, sets blocked_issue,\n" +
			"proposes To do for stuck In progress issues and deletes the old labels; it needs the tick paused\n" +
			"(lighthouse pause), takes tick.lock, shows the plan, asks to confirm (--yes skips the question), reads\n" +
			"the forge again and then writes. Stage all does both. After [labels] is rewritten, stage forge needs\n" +
			"--old needs_shaping=<name> (repeatable) to name the old labels; without it the built-in names are used\n" +
			"and a run that finds nothing says so on stderr. Without needs_session or needs_action in [labels] the new\n" +
			"names follow the old ones: a name ending in needs-shaping gives the same prefix plus needs-session\n" +
			"(3-needs-shaping gives 3-needs-session), needs-testing likewise gives needs-action; any other old name\n" +
			"gives the built-in default. Exit 2 on a config error.",
		Args: cobra.NoArgs,
		RunE: func(c *cobra.Command, _ []string) error {
			return runLabelsMigrate(c, env, stage, olds, yes)
		},
	}
	migrate.Flags().StringVar(&stage, "stage", "all", "all, files or forge")
	migrate.Flags().StringArrayVar(&olds, "old", nil, "old label name as key=name, key one of needs_shaping, needs_decision, needs_testing")
	migrate.Flags().BoolVar(&yes, "yes", false, "skip the confirmation question, not the preview")
	cmd.AddCommand(migrate)
	return cmd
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
	keys     labelmigrate.LabelsKeys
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
	if stage == "files" {
		return m.writeFiles()
	}
	return m.migrateForge(stage == "all")
}

// readLabelMigration reads the config and the old names; every failure is a config error, exit 2.
func readLabelMigration(cmd *cobra.Command, env labelsEnv, olds []string, yes bool) (*labelMigration, error) {
	tomlPath, err := env.TomlPath()
	if err != nil {
		return nil, configErr(err)
	}
	old, err := labelmigrate.ReadOldNames(tomlPath)
	if err != nil {
		return nil, configErr(err)
	}
	keys, err := labelmigrate.ReadLabelsKeys(tomlPath)
	if err != nil {
		return nil, configErr(err)
	}
	if err := applyOld(&old, olds); err != nil {
		return nil, configErr(err)
	}
	repo, src, err := loadRepoForMigration(tomlPath, old, keys)
	if err != nil {
		return nil, configErr(err)
	}
	return &labelMigration{cmd: cmd, env: env, out: cmd.OutOrStdout(), olds: olds, yes: yes,
		tomlPath: tomlPath, old: old, keys: keys, repo: repo, src: src}, nil
}

// rewriteFiles computes the new taxonomy file and lighthouse.toml, writing nothing.
func (m *labelMigration) rewriteFiles() error {
	l := m.repo.Labels
	var err error
	// Step 4 is read first: a taxonomy file that cannot be read stops everything.
	if m.repo.Paths.Labels != "" {
		m.taxPath = filepath.Join(m.repo.Dir, m.repo.Paths.Labels)
		if m.taxSrc, err = os.ReadFile(m.taxPath); err != nil {
			return fmt.Errorf("cannot read the taxonomy file: %w", err)
		}
		if m.taxNew, err = labelmigrate.RewriteTaxonomy(m.taxSrc, m.old, l.NeedsSession, l.NeedsAction); err != nil {
			return err
		}
	}
	m.tomlNew, err = labelmigrate.RewriteLabelsTableHands(m.src, l.NeedsSession, derivedHands(m.keys, l))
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

// migrateForge is the forge write phase, from the lock to the end. withFiles writes the files
// between the first steps and the deletion of the old labels.
func (m *labelMigration) migrateForge(withFiles bool) error {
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
	lookup, err := m.runLookup()
	if err != nil {
		return err
	}
	plan, err := m.confirmedPlan(f, lookup)
	if err != nil {
		return err
	}
	var deletes, rest []labelmigrate.Step
	for _, s := range plan {
		if s.Kind == labelmigrate.KindDeleteLabel {
			deletes = append(deletes, s)
		} else {
			rest = append(rest, s)
		}
	}
	// Spec order: steps 1-3, then the files (4, 5), then the old labels go (6).
	if err := labelmigrate.Execute(ctx, f, rest, m.out); err != nil {
		return err
	}
	if withFiles {
		if err := m.writeFiles(); err != nil {
			return err
		}
	}
	return labelmigrate.Execute(ctx, f, deletes, m.out)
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

// runLookup reads the runs of the repo; an open run stops the migration. Without a database
// there is no lookup (nil).
func (m *labelMigration) runLookup() (labelmigrate.RunLookup, error) {
	runs, haveDB, err := m.env.Runs(m.cmd.Context(), m.repo.Slug)
	if err != nil {
		return nil, fmt.Errorf("read runs: %w", err)
	}
	for _, r := range runs {
		if r.State == "open" {
			return nil, fmt.Errorf("run of #%d is open: wait until it ends or parks", r.Issue)
		}
	}
	if !haveDB {
		return nil, nil
	}
	return func(n int) (string, error) {
		for _, r := range runs {
			if r.Issue == n {
				return r.State, nil
			}
		}
		return "", nil
	}, nil
}

// confirmedPlan builds the forge plan, shows it and asks to confirm, then reads the forge again.
func (m *labelMigration) confirmedPlan(f forge.Forge, lookup labelmigrate.RunLookup) ([]labelmigrate.Step, error) {
	ctx := m.cmd.Context()
	plan, err := labelmigrate.BuildPlan(ctx, f, m.old, m.repo.Labels, lookup, m.repo.Board != nil)
	if err != nil {
		return nil, err
	}
	if len(plan) == 0 {
		_, _ = fmt.Fprintln(m.out, "forge: nothing to do")
		m.warnBuiltInOldNames()
		return plan, nil
	}
	_, _ = fmt.Fprintf(m.out, "forge plan, %d steps:\n", len(plan))
	for _, s := range plan {
		_, _ = fmt.Fprintf(m.out, "  %s\n", s)
	}
	if !m.yes && !confirm(m.cmd.InOrStdin(), m.out) {
		return nil, errors.New("aborted: nothing was written")
	}
	// Read the forge again: it may have changed since the preview, and the lock holds from here.
	return labelmigrate.BuildPlan(ctx, f, m.old, m.repo.Labels, lookup, m.repo.Board != nil)
}

// warnBuiltInOldNames says on stderr that a run which found nothing used the built-in old names.
func (m *labelMigration) warnBuiltInOldNames() {
	if m.keys.Old || len(m.olds) != 0 {
		return
	}
	// Once the files are written the old keys are gone, so the old names are the built-in
	// defaults; a repo with other names would see nothing to do although the old labels remain.
	_, _ = fmt.Fprintf(m.cmd.ErrOrStderr(), "warning: [labels] has no old keys and no --old was given, so the old names are the built-in %s, %s and %s; none of them is on the forge. If the forge still has the old labels under other names, run again with --old needs_shaping=<name> (and needs_decision, needs_testing).\n",
		m.old.Shaping, m.old.Decision, m.old.Testing)
}

func confirm(in io.Reader, out io.Writer) bool {
	_, _ = fmt.Fprint(out, "Apply this plan? [y/N] ")
	line, _ := bufio.NewReader(in).ReadString('\n')
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		return true
	}
	return false
}

func applyOld(old *labelmigrate.OldNames, olds []string) error {
	for _, kv := range olds {
		k, v, ok := strings.Cut(kv, "=")
		if !ok || v == "" {
			return fmt.Errorf("--old %q is not key=name", kv)
		}
		switch k {
		case "needs_shaping":
			old.Shaping = v
		case "needs_decision":
			old.Decision = v
		case "needs_testing":
			old.Testing = v
		default:
			return fmt.Errorf("--old key %q is not needs_shaping, needs_decision or needs_testing", k)
		}
	}
	return nil
}

// deriveName replaces the suffix oldSuffix of oldName by newSuffix, so a prefix such as `3-` is
// kept; any other oldName gives def.
func deriveName(oldName, oldSuffix, newSuffix, def string) string {
	if p, ok := strings.CutSuffix(oldName, oldSuffix); ok {
		return p + newSuffix
	}
	return def
}

// derivedHands is the needs_action name RewriteLabelsTableHands must write: the derived one when
// [labels] has no needs_action and it differs from the built-in default, "" otherwise.
func derivedHands(keys labelmigrate.LabelsKeys, l repoconfig.Labels) string {
	if keys.Hands || l.NeedsAction == repoconfig.DefaultLabels().NeedsAction {
		return ""
	}
	return l.NeedsAction
}

// loadRepoForMigration loads the lighthouse.toml at path although it still holds the removed
// [labels] keys: the old lines are dropped in memory first. Without needs_session or needs_action in
// the file their names follow the old ones (`3-needs-shaping` gives `3-needs-session`). It returns
// the config, with Dir the directory of path, and the file as it is.
func loadRepoForMigration(path string, old labelmigrate.OldNames, keys labelmigrate.LabelsKeys) (repoconfig.Repo, []byte, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return repoconfig.Repo{}, nil, err
	}
	def := repoconfig.DefaultLabels()
	mind := deriveName(old.Shaping, "needs-shaping", "needs-session", def.NeedsSession)
	clean, err := labelmigrate.RewriteLabelsTable(src, mind)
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
	if !keys.Mind {
		repo.Labels.NeedsSession = mind
	}
	if !keys.Hands {
		repo.Labels.NeedsAction = deriveName(old.Testing, "needs-testing", "needs-action", def.NeedsAction)
	}
	return repo, src, nil
}

func writeKeepMode(path string, data []byte) error {
	mode := os.FileMode(0o644)
	if info, err := os.Stat(path); err == nil {
		mode = info.Mode().Perm()
	}
	return os.WriteFile(path, data, mode)
}
