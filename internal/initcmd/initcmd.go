// Package initcmd runs `lighthouse init` and `lighthouse init --upgrade`: load the
// packages, decide per unit against the manifest, show a diff per file, ask, write.
//
// Nothing is written without approval or --yes. A locally changed unit refuses the
// whole run unless --force is given (spec, decision 4); a file under a retired directory
// stays and is reported instead (see retiredRoots).
package initcmd

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"runtime"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
	"github.com/pmezard/go-difflib/difflib"

	"github.com/CorneeldH/lighthouse/internal/agentsmd"
	"github.com/CorneeldH/lighthouse/internal/automemory"
	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/deps"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/gitpath"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	labelsync "github.com/CorneeldH/lighthouse/internal/labels"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/pins"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/reconcile"
	"github.com/CorneeldH/lighthouse/internal/settings"
	"github.com/CorneeldH/lighthouse/internal/version"
	"github.com/CorneeldH/lighthouse/internal/wordcount"
	"github.com/CorneeldH/lighthouse/internal/worktreeroot"
	"github.com/CorneeldH/lighthouse/pack"
)

// execBits is whether this file system keeps exec bits. NTFS does not: every file reads as
// 0o666, so restoring 0o755 would be proposed at every `init --upgrade` (#559).
var execBits = runtime.GOOS != "windows"

const (
	settingsPath = ".claude/settings.json"
	agentsMDPath = "AGENTS.md"
	claudeMDPath = "CLAUDE.md"
	configPath   = "lighthouse.toml"
)

// Options configures one run.
type Options struct {
	Dir                 string // working directory; the root comes from git rev-parse --show-toplevel
	Upgrade, Force, Yes bool
	// Local installs so that git status shows nothing (#1065): every file stays out of the
	// tracked tree. It is written to lighthouse.toml as `[init] local = true`, which a later
	// --upgrade follows without the flag.
	Local bool
	// files are the files of this run that a local install moves; execute and uninstall set it
	// from Local and lighthouse.toml.
	files files
	// WorktreeOnly writes nothing outside the worktree root. It skips every write that reaches
	// beyond root: the secret-scan block in the pre-push hook of the shared git dir
	// (reconcilePrePush), host.toml in the home directory (offerHost, offerAgentsview), the
	// label sync on the forge (syncLabels) and the security settings on the forge
	// (applySecurity). The reads stay.
	WorktreeOnly        bool
	Labels              bool                                                                // --labels: propose the label taxonomy file, [labels] and [paths] labels
	CreateLabels        bool                                                                // --create-labels (with --labels): create the missing labels on the remote
	Direction           bool                                                                // --direction: seed the missing direction documents and their [paths] keys
	SyncLabels          func(root string, create bool, out, errw io.Writer) error           // nil means labels.Sync with the forge of LabelForge
	LabelForge          func(root string) forge.Forge                                       // opens the forge of the labels; nil, or a nil result, means labels are printed, not created
	SecurityForge       func(root, repo string) forge.Forge                                 // opens the forge of repo (owner/name) for the security settings; nil, or a nil result, means no forge
	Level               string                                                              // --level: the level to set; "" means lighthouse.toml, else strict (light on a first init)
	Now                 func() time.Time                                                    // nil means time.Now
	AddPacks, DropPacks []string                                                            // --pack and --no-pack (plan M0 (c), design choice 6)
	ForgeHosts          []string                                                            // --forge-host: hosts of self-hosted GitLab instances
	Policy              string                                                              // --policy: the policy source to pin at its newest commit (policy.go)
	PolicyUpdate        bool                                                                // --policy-update: with --yes, move the pinned commit to the newest one
	Audit               func(root string, out, errOut io.Writer)                            // read-only agent audit, run after the files are written; nil means none
	CheckHooks          func(root string, errOut io.Writer)                                 // hook check, run after the files are written and also on No changes.; nil means none
	ImportsBaseline     func(root string, out, errOut io.Writer)                            // records the undeclared imports of a first init as the imports baseline; nil means none
	LintCheck           func(root string, out, errOut io.Writer)                            // lint check, run right after CheckHooks and also on No changes.; nil means none
	AuditOnUpgrade      bool                                                                // --audit: also run Audit after --upgrade, not only after the first init
	Version             string                                                              // "" means version.String()
	Packs               fs.FS                                                               // holds <name>/...; nil means pack.Files
	PinEnv              func(root string) pins.Env                                          // nil measures with real commands and the real installed_plugins.json
	Deps                deps.Checker                                                        // nil fields mean deps.Default()
	Lookup              packs.Lookup                                                        // config values for workflow placeholders; nil reads the proposed lighthouse.toml with internal/config
	CountWords          func([]byte) (int, error)                                           // nil means wordcount.Count
	HostTOML            string                                                              // "" means $LIGHTHOUSE_HOST_TOML, else ~/.config/lighthouse/host.toml
	AgentsViewURL       string                                                              // --agentsview-url; "" means http://127.0.0.1:8080
	ProbeAgentsView     func(ctx context.Context, url string) (bool, error)                 // nil means no probe: agentsview counts as unreachable; the cli wires agentsview.Probe
	ReadUserEnv         func() (endpoint, protocol string, headerNames []string, err error) // the OTLP env of the user settings (CLAUDE_CONFIG_DIR or ~/.claude) (header names only, never a value); nil reads the real file
	ReadUserAttributes  func() (string, error)                                              // OTEL_RESOURCE_ATTRIBUTES of the user settings (CLAUDE_CONFIG_DIR or ~/.claude); nil reads the real file
	UserSettings        func() (string, error)                                              // the path of the user settings of Claude Code; nil means <CLAUDE_CONFIG_DIR or ~/.claude>/settings.json
	StateDir            func() (string, error)                                              // the dispatch state directory; nil means collect.DispatchStateDir over the environment
	HasSystemd          func() bool                                                         // whether systemd --user answers; nil asks the real systemctl
	UnitDir             func() (string, error)                                              // the systemd user unit directory; nil means ~/.config/systemd/user
	LookPath            func(string) (string, error)                                        // finds otelcol-contrib; nil means exec.LookPath
	Hostname            func() (string, error)                                              // nil means os.Hostname
	TailscaleIP         func() (string, error)                                              // nil runs `tailscale ip -4`
	In                  io.Reader
	Out, Err            io.Writer
}

// stampLine names the version written into the manifest and the binary that wrote it. When a
// later `lighthouse version` disagrees with the stamp, another binary ran init (#679).
func stampLine(v string) string {
	exe, err := os.Executable()
	if err != nil {
		exe = "unknown binary"
	}
	return fmt.Sprintf("Stamped %s by %s.", v, exe)
}

// planned is the new state of one path: nil content means delete.
type planned struct {
	old, new   []byte
	existed    bool
	delete     bool
	unreadable error       // CLAUDE.md only: the read failed; the file is left alone
	mode       fs.FileMode // 0 keeps the mode of an existing file, or 0o644 for a new one
}

// Run executes init or --upgrade and returns the exit code: 0 done or nothing to do,
// 1 refused, declined or failed.
func Run(o Options) int {
	if o.Version == "" {
		o.Version = version.String()
	}
	if o.Packs == nil {
		o.Packs = pack.Files
	}
	if o.Deps.LookPath == nil || o.Deps.Run == nil {
		o.Deps = deps.Default()
	}
	if o.CountWords == nil {
		o.CountWords = wordcount.Count
	}
	if o.In == nil {
		o.In = strings.NewReader("")
	}
	if o.HostTOML == "" {
		o.HostTOML = hostconfig.Path()
	}
	if o.AgentsViewURL = strings.TrimRight(o.AgentsViewURL, "/"); o.AgentsViewURL == "" {
		o.AgentsViewURL = defaultAgentsViewURL
	}
	if o.Hostname == nil {
		o.Hostname = os.Hostname
	}
	if o.TailscaleIP == nil {
		o.TailscaleIP = tailscaleIP
	}
	if err := execute(o); err != nil {
		_, _ = fmt.Fprintf(o.Err, "lighthouse init: %v\n", err)
		return 1
	}
	return 0
}

var errDeclined = errors.New("nothing written")

// showDiffs prints the diff of every changed path.
func showDiffs(o Options, plan map[string]*planned, paths []string) {
	for _, p := range paths {
		printDiff(o.Out, p, plan[p])
	}
}

// confirm reports whether to go on: --yes, otherwise the answer of ask.
func confirm(o Options, ask func() bool) bool {
	return o.Yes || ask()
}

// applyAll applies every changed path with apply, stopping at the first error.
func applyAll(root string, plan map[string]*planned, paths []string, apply func(root, rel string, p *planned) error) error {
	for _, p := range paths {
		if err := apply(root, p, plan[p]); err != nil {
			return err
		}
	}
	return nil
}

func execute(o Options) error {
	if err := checkInitFlags(o); err != nil {
		return err
	}
	if !o.WorktreeOnly {
		var err error
		if o, err = seedWorktree(o); err != nil {
			return err
		}
	}
	root, m, initialized, err := openRepo(o)
	if err != nil {
		return err
	}
	if o, err = localRun(o, root); err != nil {
		return err
	}
	all, err := loadAll(o.Packs, o.Version)
	if err != nil {
		return err
	}
	chosen, notes, err := choosePacks(o, root, all, m, initialized)
	if err != nil {
		return err
	}
	names, desired, reqs, chosenPacks := collectChosen(all, chosen)
	corePack := all["core"]
	reportPacks(o, all, chosen, m, initialized, notes)
	// A level with the labels flag acts as --labels on a first init or a switch;
	// --create-labels is never implied.
	lvFiles := levelFiles(chosenPacks)
	if !o.Labels && levelSetsLabels(o, root, initialized, lvFiles) {
		o.Labels = true
	}
	labelsPath, err := labelsPathFor(o, root)
	if err != nil {
		return err
	}
	direction := wantsDirection(root, o)
	// Like the labels flag, the glossary stand is known before lighthouse.toml is planned: it
	// decides whether the [paths] glossary key is proposed.
	glossary := glossaryWanted(o, root, initialized, lvFiles, corePack.GlossaryTemplate)
	tables, haveRepo, kind, repo, err := configTables(root, chosenPacks, labelsPath, direction, glossary, o.ForgeHosts)
	if err != nil {
		return err
	}
	lookup := lookupOf(o, root, tables)
	sec, err := securityFor(o, root, kind, repo, names, lookup)
	if err != nil {
		return err
	}
	desired = fillInstalledWorkflows(o, root, m, desired, kind, lookup)
	desired = applySecurityUnit(desired, sec.decision.Unit, installedFile(root, m))
	resolved, haveLevels, writeLevel, err := resolveLevels(o, root, initialized, lvFiles, desired)
	if err != nil {
		return err
	}
	desired, reqs, err = applyLevels(o, root, lvFiles, desired, reqs, resolved, haveLevels)
	if err != nil {
		return err
	}
	reportMissingDeps(o, reqs, kind)
	desired = localUnits(o, root, desired)
	o.files.exclude = localExclude(o, desired, worktreeValue(lookup))
	changes, err := unitChanges(o, root, desired, m)
	if err != nil {
		return err
	}
	reportLocalSkips(o, initialized)

	scan := secretScanSetup(o.Packs, resolved)
	dep := readDependabotKey(lookup, kind)
	seeds := seeding{labelsPath: labelsPath, labelsTemplate: corePack.LabelsTemplate, direction: direction, dependabot: kind == "github", dependabotOff: dep.off, dependabotUnreadable: dep.unreadable, directionTemplates: corePack.DirectionTemplates, writeLevel: writeLevel, memoryStand: resolved.Stand("memory-gate"), worktreeValue: worktreeValue(lookup), secretScanStand: scan.scan, sensitiveRefsStand: scan.sensitiveRefs, glossary: glossary, glossaryTemplate: corePack.GlossaryTemplate}
	plan, err := buildPlan(o, root, names, desired, changes, tables, haveRepo, seeds)
	if err != nil {
		return err
	}
	paths := changedPaths(plan)
	in := prompt.NewReader(o.In)
	levelLine := ""
	if haveLevels {
		levelLine = levelSummary(lvFiles, resolved.Level)
	}
	noChanges, err := writePlan(o, root, in, plan, paths, lookup, labelsPath, levelLine, sec)
	if err != nil {
		return err
	}
	// The block is no file of the plan (.git/hooks is not tracked): it follows the plan, applied or empty.
	installBlock(o, root, scan.shipped, scan.block, scan.template)
	reportAfterWrite(o, root, lookup, desired, plan, resolved.Stand("commit-test-gate"))
	runAudit(o, root, initialized, len(paths))
	runImportsBaseline(o, root, initialized, len(paths))
	syncLabels(o, root)
	return finishOffers(o, in, root, repo, noChanges)
}

// unitChanges decides per unit against the manifest and the files of the run, and refuses a
// tracked unit file of a local run and every locally modified unit (unless --force).
func unitChanges(o Options, root string, desired []packs.Unit, m manifest.Manifest) ([]reconcile.Change, error) {
	if err := refuseTrackedUnits(o, root, desired); err != nil {
		return nil, err
	}
	cur, err := current(root, o.files, desired, m)
	if err != nil {
		return nil, err
	}
	changes := forgiveIgnoredMissing(root, reconcile.Plan(desired, m, cur))
	changes = forgiveLocalWorktree(o, root, changes)
	return changes, refuseConflicts(o, changes)
}

// finishOffers asks the host, agentsview and OTel questions and, when nothing changed and
// nothing failed, ends the output with `No changes.`: the reports and notes above it come first.
// repo is the [forge] repo of the run, for the OTel env.
func finishOffers(o Options, in *prompt.Reader, root, repo string, noChanges bool) error {
	if o.WorktreeOnly {
		return finishQuietly(o, noChanges)
	}
	if err := offerHost(o, in); err != nil {
		return err
	}
	if err := offerAgentsview(o, in); err != nil {
		return err
	}
	if err := offerOtelCollector(o, in); err != nil {
		return err
	}
	wrote, err := offerOtelEnv(o, in, root, repo)
	if err != nil {
		return err
	}
	if noChanges && !wrote {
		_, _ = fmt.Fprintln(o.Out, "No changes.")
	}
	return nil
}

// finishQuietly ends a WorktreeOnly run: host.toml lives in the home directory, so nothing is offered.
func finishQuietly(o Options, noChanges bool) error {
	if noChanges {
		_, _ = fmt.Fprintln(o.Out, "No changes.")
	}
	return nil
}

// checkInitFlags rejects the flag combinations that make no sense.
func checkInitFlags(o Options) error {
	if o.CreateLabels && !o.Labels {
		return errors.New("--create-labels needs --labels")
	}
	if o.AuditOnUpgrade && !o.Upgrade {
		return errors.New("--audit needs --upgrade")
	}
	return nil
}

// openRepo finds the repository root and its manifest, and checks that init or --upgrade
// fits the state of the repository.
func openRepo(o Options) (root string, m manifest.Manifest, initialized bool, err error) {
	root, err = repoRoot(o.Dir)
	if err != nil {
		return "", m, false, err
	}
	m, err = manifest.Read(root)
	initialized = true
	if errors.Is(err, fs.ErrNotExist) {
		initialized = false
	} else if err != nil {
		return "", m, false, err
	}
	if err := refuseConversion(o, root, initialized); err != nil {
		return "", m, false, err
	}
	switch {
	case o.Upgrade && !initialized:
		return "", m, false, errors.New("this repository is not initialized; run `lighthouse init` first")
	case !o.Upgrade && initialized:
		return "", m, false, errors.New("this repository is already initialized; use `lighthouse init --upgrade`")
	}
	return root, m, initialized, nil
}

// collectChosen gathers the names, units, requirements and packs of the chosen packages.
func collectChosen(all map[string]packs.Pack, chosen []choice) (names []string, desired []packs.Unit, reqs []packs.Requirement, chosenPacks []packs.Pack) {
	names = make([]string, 0, len(chosen))
	for _, c := range chosen {
		names = append(names, c.Name)
		desired = append(desired, all[c.Name].Units...)
		reqs = append(reqs, all[c.Name].Requires...)
	}
	for _, c := range chosen {
		chosenPacks = append(chosenPacks, all[c.Name])
	}
	return names, desired, reqs, chosenPacks
}

// labelsPathFor is the labels file of this run, "" without --labels.
func labelsPathFor(o Options, root string) (string, error) {
	if !o.Labels {
		return "", nil
	}
	return labelsTarget(root)
}

// fillInstalledWorkflows drops the units of the other forge, places the PR template and
// fills the workflow placeholders, keeping the installed copy of a unit the manifest lists.
func fillInstalledWorkflows(o Options, root string, m manifest.Manifest, desired []packs.Unit, kind string, lookup packs.Lookup) []packs.Unit {
	if o.files.local {
		return dropForgeFiles(desired)
	}
	return fillWorkflows(o.Err, placePRTemplate(dropWorkflows(desired, kind), kind), lookup, installedFile(root, m))
}

// installedFile reads the installed copy of a file unit the manifest lists; false when the
// manifest does not list it or the file cannot be read.
func installedFile(root string, m manifest.Manifest) func(rel string) ([]byte, bool) {
	return func(rel string) ([]byte, bool) {
		if _, listed := m.Lookup(packs.Key{Kind: packs.KindFile, Path: rel}); !listed {
			return nil, false
		}
		b, ok, err := readFile(root, rel)
		return b, ok && err == nil
	}
}

// applyLevels narrows the units and requirements to the resolved level, and notes a switch.
// Without levels every component is on: the markers are stripped, nothing is dropped.
func applyLevels(o Options, root string, lvFiles map[string]levels.File, desired []packs.Unit, reqs []packs.Requirement, resolved levels.Resolved, haveLevels bool) ([]packs.Unit, []packs.Requirement, error) {
	var err error
	if haveLevels {
		if desired, err = selectUnits(desired, lvFiles, resolved, o.Err); err != nil {
			return nil, nil, err
		}
		desired = filterBlockingUnits(desired, resolved)
		if desired, err = filterOnFailureUnits(desired, lvFiles, resolved); err != nil {
			return nil, nil, err
		}
	}
	desired = filterBlockUnits(desired, resolved)
	if !haveLevels {
		return desired, reqs, nil
	}
	now := o.Now
	if now == nil {
		now = time.Now
	}
	prev, found, err := levels.ReadInstalled(root)
	if err != nil {
		return nil, nil, err
	}
	if found && switched(prev, found, resolved.Level) {
		_, _ = fmt.Fprintf(o.Err, "level: switching from %s to %s\n", prev.Level, resolved.Level)
	}
	desired = append(desired, componentsUnit(resolved, installedSince(prev, found, resolved.Level, now)))
	return desired, levelRequires(reqs, resolved), nil
}

// reportMissingDeps names every tool the chosen packages need that is not installed.
func reportMissingDeps(o Options, reqs []packs.Requirement, kind string) {
	for _, miss := range o.Deps.Check(mergeRequires(forgeRequires(reqs, kind))) {
		_, _ = fmt.Fprintf(o.Err, "missing dependency: %s (needed by: %s)\n", miss.Tool, strings.Join(miss.NeededBy, ", "))
	}
}

// lookupOf is the config lookup of the run: o.Lookup, else the proposed lighthouse.toml.
func lookupOf(o Options, root string, tables []projectconfig.Table) packs.Lookup {
	if o.Lookup != nil {
		return o.Lookup
	}
	return (&goLookup{root: root, tables: tables}).lookup
}

// runImportsBaseline records the imports baseline after a first init that wrote files.
func runImportsBaseline(o Options, root string, initialized bool, written int) {
	if o.ImportsBaseline != nil && !initialized && written > 0 {
		o.ImportsBaseline(root, o.Out, o.Err)
	}
}

// runAudit runs the audit after a first init that wrote files, or after --upgrade --audit.
func runAudit(o Options, root string, initialized bool, written int) {
	if o.Audit != nil && (!initialized && written > 0 || o.Upgrade && o.AuditOnUpgrade) {
		_, _ = fmt.Fprintln(o.Out)
		o.Audit(root, o.Out, o.Err)
	}
}

// forgiveIgnoredMissing turns the conflict of a file that is missing and that git ignores into a
// replace: an ignored file never reaches a commit, so a fresh worktree lacks it, and that is no
// local change. A missing file git does not ignore stays a conflict (deleted on purpose).
func forgiveIgnoredMissing(root string, changes []reconcile.Change) []reconcile.Change {
	var idx []int
	var paths []string
	for i, c := range changes {
		if c.Action == reconcile.Conflict && c.Key.Kind == packs.KindFile && c.Desired != nil && !c.Current.Present {
			idx = append(idx, i)
			paths = append(paths, c.Key.Path)
		}
	}
	if len(paths) == 0 {
		return changes
	}
	cmd := exec.Command("git", "-C", root, "check-ignore", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(paths, "\x00") + "\x00")
	out, _ := cmd.Output() // exit 1: nothing ignored
	ignored := map[string]bool{}
	for _, p := range strings.Split(string(out), "\x00") {
		ignored[p] = true
	}
	for _, i := range idx {
		if ignored[changes[i].Key.Path] {
			changes[i].Action = reconcile.Replace
		}
	}
	return changes
}

// refuseConflicts prints every locally modified unit and refuses when there is one; --force
// overwrites them instead.
func refuseConflicts(o Options, changes []reconcile.Change) error {
	if o.Force {
		return nil
	}
	var conflicts []reconcile.Change
	for _, c := range changes {
		if c.Action == reconcile.Conflict && !keptRetired(c) {
			conflicts = append(conflicts, c)
		}
	}
	if len(conflicts) == 0 {
		return nil
	}
	for _, c := range conflicts {
		printConflict(o.Out, c)
	}
	return fmt.Errorf("refused: %d locally modified unit(s); rerun with --force to overwrite", len(conflicts))
}

// changedPaths are the paths of the plan that change, sorted.
func changedPaths(plan map[string]*planned) []string {
	paths := make([]string, 0, len(plan))
	for p, pl := range plan {
		if pl.changes() {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	return paths
}

// writePlan shows the plan and the security settings and, after one confirmation, writes the
// files and sets the settings. levelLine is the level summary to print after a write, "" without
// levels.
func writePlan(o Options, root string, in *prompt.Reader, plan map[string]*planned, paths []string, lookup packs.Lookup, labelsPath, levelLine string, sec securityRun) (noChanges bool, err error) {
	settings := sec.decision.Settings
	if len(paths) == 0 && len(settings) == 0 {
		reportBudget(o, plan, lookup)
		return true, writeLocalExclude(o, root)
	}
	showDiffs(o, plan, paths)
	reportBudget(o, plan, lookup)
	printSecurityBlock(o.Out, settings)
	if skipDiffForLabels(o, root, labelsPath) {
		// --create-labels is the approval for the labels, not for this diff, and the taxonomy is
		// already on disk: ask nothing and leave the diff unwritten; the caller creates the labels.
		_, _ = fmt.Fprintln(o.Out, "Diff not applied: --create-labels only creates the labels. Rerun without it (or with --yes) to apply the diff.")
		return false, nil
	}
	if !confirm(o, func() bool { return in.Confirm(o.Out, "Apply these changes? [y/N] ") }) {
		return false, errDeclined
	}
	if err := writeFiles(o, root, plan, paths, levelLine); err != nil {
		return false, err
	}
	if o.WorktreeOnly {
		return false, nil
	}
	if set := applySecurity(o, sec.forge, settings); set > 0 {
		_, _ = fmt.Fprintf(o.Out, "Set %d setting(s).\n", set)
	}
	return false, nil
}

// writeFiles applies the changed paths of the plan and reports them; no paths writes nothing.
func writeFiles(o Options, root string, plan map[string]*planned, paths []string, levelLine string) error {
	if len(paths) == 0 {
		return nil
	}
	if err := writeLocalExclude(o, root); err != nil {
		return err
	}
	if err := applyAll(root, plan, paths, apply); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Wrote %d file(s).\n", len(paths))
	_, _ = fmt.Fprintln(o.Out, stampLine(o.Version))
	if levelLine != "" {
		_, _ = fmt.Fprintln(o.Out, levelLine)
	}
	return nil
}

// skipDiffForLabels reports whether --create-labels replaces the diff question: the flag is set,
// --yes is not (that one approves the diff itself) and the label taxonomy is already on disk.
func skipDiffForLabels(o Options, root, labelsPath string) bool {
	if !o.CreateLabels || o.Yes {
		return false
	}
	_, onDisk, err := readFile(root, labelsPath)
	return onDisk && err == nil
}

// reportAfterWrite prints the warnings and notes that follow a run, written or not. testGate is the
// resolved stand of commit-test-gate.
func reportAfterWrite(o Options, root string, lookup packs.Lookup, desired []packs.Unit, plan map[string]*planned, testGate levels.Stand) {
	warnSyncFolder(o.Err, root, lookup)
	warnMissingScripts(o.Err, root, o.files.settings())
	// With commit-test-gate off the gate never runs, so "fails at every commit" would be noise.
	if cmd, ok, err := lookup("test_gate.command"); err == nil && ok && testGate != levels.StandOff {
		warnPytestGate(o.Err, root, cmd)
	}
	if !o.files.local {
		// A local install is ignored on purpose: the exclude block hides every path it writes.
		warnIgnored(o.Err, root, desired, plan)
	}
	warnTrackedWorkPaths(o.Err, root, lookup)
	reportPins(o, root)
	noteFoundMemory(o.Err, root)
	if o.CheckHooks != nil {
		o.CheckHooks(root, o.Err)
	}
	if o.LintCheck != nil {
		o.LintCheck(root, o.Out, o.Err)
	}
}

// installBlock reconciles the secret-scan block when the pack ships it; WorktreeOnly leaves the
// shared git dir alone.
func installBlock(o Options, root string, shipped bool, stand levels.Stand, block string) {
	if shipped && !o.WorktreeOnly {
		reconcilePrePush(root, stand, block, o)
	}
}

// syncLabels synchronises the taxonomy with the forge, with --labels and not WorktreeOnly; a
// failure is a warning, never an error.
func syncLabels(o Options, root string) {
	if !o.Labels || o.WorktreeOnly {
		return
	}
	sync := o.SyncLabels
	if sync == nil {
		var f forge.Forge
		if o.LabelForge != nil {
			f = o.LabelForge(root)
		}
		sync = func(root string, create bool, out, errw io.Writer) error {
			return labelsync.Sync(root, create, f, out, errw)
		}
	}
	if err := sync(root, o.CreateLabels, o.Out, o.Err); err != nil {
		_, _ = fmt.Fprintln(o.Err, "warning: labels: not synchronised")
	}
}

// noteFoundMemory tells on w how many auto-memory files Claude Code keeps for this repository,
// found through the main checkout so a worktree counts too. It is a hint, not a check: a failure
// is silent.
func noteFoundMemory(w io.Writer, root string) {
	home, err := os.UserHomeDir()
	if err != nil {
		home = ""
	}
	main, err := automemory.MainCheckout(root)
	if err != nil {
		return
	}
	res, err := automemory.Scan(automemory.ConfigDir(os.Getenv, home), main)
	if err != nil || len(res.Files) == 0 {
		return
	}
	_, _ = fmt.Fprintf(w, "note: %d auto-memory files found for this repo; move them with /lighthouse-migrate-memory\n", len(res.Files))
}

// reportPins measures the plugin and tool pins of lighthouse.toml against what is installed here
// and reports every deviation and error on stderr, like a missing dependency: report, never stop,
// and nothing on stdout or in the exit code. It makes no network call.
func reportPins(o Options, root string) {
	env := pins.Env{Root: root}
	if o.PinEnv != nil {
		env = o.PinEnv(root)
	}
	env.Git, env.Releases, env.HTTPGet = nil, nil, nil
	drift := pins.Drift(pins.Check(context.Background(), env, pins.CheckOptions{Local: true}))
	if len(drift) == 0 {
		return
	}
	_, _ = fmt.Fprintln(o.Err, "pins: local installation differs from lighthouse.toml:")
	pins.RenderText(o.Err, drift)
}

// reportPacks says which packages this run installs (plan M0 (c), design choice 7): on
// init one line before the diff; on --upgrade only what is added or removed, so an
// upgrade without changes still prints exactly "No changes.".
func reportPacks(o Options, all map[string]packs.Pack, chosen []choice, m manifest.Manifest, initialized bool, notes []string) {
	if !initialized {
		parts := make([]string, len(chosen))
		for i, c := range chosen {
			parts[i] = c.String()
		}
		_, _ = fmt.Fprintf(o.Out, "Packages: %s\n", strings.Join(parts, ", "))
	} else {
		before := m.Packages
		if len(before) == 0 {
			before = []string{"core"}
		}
		for _, c := range chosen {
			if !slices.Contains(before, c.Name) {
				_, _ = fmt.Fprintf(o.Out, "Adding package %s.\n", c.Name)
			}
		}
		for _, n := range before {
			if slices.ContainsFunc(chosen, func(c choice) bool { return c.Name == n }) {
				continue
			}
			_, _ = fmt.Fprintf(o.Out, "Removing package %s.\n", n)
			if len(all[n].Config) > 0 {
				notes = append(notes, fmt.Sprintf("lighthouse.toml: the keys package %s added stay; remove them by hand if you no longer want them", n))
			}
		}
	}
	for _, n := range notes {
		_, _ = fmt.Fprintln(o.Err, n)
	}
}

func (p planned) changes() bool {
	switch {
	case p.delete:
		return p.existed
	case !p.existed:
		return p.new != nil
	default:
		return !bytes.Equal(p.old, p.new) || p.mode != 0
	}
}

// warnSyncFolder warns, never blocks, when the main checkout or the resolved `worktree.root` lies in
// a folder a sync client manages: such a client corrupts a .git directory and the worktrees below it.
func warnSyncFolder(w io.Writer, root string, lookup func(string) (string, bool, error)) {
	repo, err := worktreeroot.MainCheckout(root)
	if err != nil {
		repo = root
	}
	value := ""
	if v, ok, err := lookup("worktree.root"); err == nil && ok {
		value = v
	}
	wt := worktreeroot.Resolve(repo, value)
	repoProvider, repoSync := worktreeroot.InSyncFolder(repo)
	if repoSync {
		_, _ = fmt.Fprintf(w, "warning: %s lies in a %s sync folder; a sync client corrupts a .git directory, so keep the repository outside it. Where the worktrees go is set by `[worktree] root` in lighthouse.toml\n", repo, repoProvider)
	}
	if p, ok := worktreeroot.InSyncFolder(wt); ok && (!repoSync || !worktreeroot.Contains(repo, wt)) {
		_, _ = fmt.Fprintf(w, "warning: the worktree root %s lies in a %s sync folder; a sync client corrupts worktrees. Set `[worktree] root` in lighthouse.toml to a folder outside it\n", wt, p)
	}
}

// worktreeValue is `[worktree] root` as configured, "" when it is not set or cannot be read.
func worktreeValue(lookup func(string) (string, bool, error)) string {
	if v, ok, err := lookup("worktree.root"); err == nil && ok {
		return v
	}
	return ""
}

func repoRoot(dir string) (string, error) {
	out, err := exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel").Output()
	if err != nil {
		return "", fmt.Errorf("%s is not a git repository (or git failed)", dir)
	}
	return gitpath.Native(string(out)), nil
}

func writes(a reconcile.Action, force bool) bool {
	return a == reconcile.Add || a == reconcile.Replace || (force && a == reconcile.Conflict)
}

// seeding is what buildPlan seeds besides the units: files that are the project's once written.
type seeding struct {
	labelsPath           string // "" without --labels
	labelsTemplate       []byte
	direction            bool   // wantsDirection
	dependabot           bool   // the forge is github
	dependabotOff        bool   // [init] dependabot = false
	dependabotUnreadable string // why init.dependabot could not be read, "" when it could
	directionTemplates   map[string][]byte
	writeLevel           string       // the level to write into lighthouse.toml, "" when it stays
	memoryStand          levels.Stand // the stand of memory-gate; on when no level names it
	worktreeValue        string       // `[worktree] root` as configured, "" for the default
	secretScanStand      levels.Stand // the stand of secret-scan; on seeds .gitleaks.toml, "" when the packs do not ship it
	sensitiveRefsStand   levels.Stand // the stand of sensitive-refs; on seeds .sensitive-refs.toml, "" when the packs do not ship it
	glossary             bool         // the glossary component is on and the core package ships the template
	glossaryTemplate     []byte
}

func buildPlan(o Options, root string, names []string, desired []packs.Unit, changes []reconcile.Change, tables []projectconfig.Table, haveRepo bool, seeds seeding) (map[string]*planned, error) {
	plan := map[string]*planned{}
	load := func(rel string) (*planned, error) {
		if p, ok := plan[rel]; ok {
			return p, nil
		}
		b, ok, err := readFile(root, rel)
		if err != nil {
			return nil, err
		}
		p := &planned{old: b, new: b, existed: ok}
		plan[rel] = p
		return p, nil
	}

	wants, err := planChanges(o, root, load, changes)
	if err != nil {
		return nil, err
	}
	var add created.Created
	if err := planSettings(o, root, load, desired, wants, seeds.memoryStand, &add); err != nil {
		return nil, err
	}
	if err := planConfig(o, load, desired, tables, haveRepo, seeds.writeLevel); err != nil {
		return nil, err
	}
	if err := planProjectFiles(o, root, plan, load, desired, seeds, &add); err != nil {
		return nil, err
	}
	recordCreatedFiles(o, plan, &add)
	if err := planCreated(root, load, add); err != nil {
		return nil, err
	}
	if err := planManifest(o, load, names, desired); err != nil {
		return nil, err
	}
	return plan, nil
}

// planProjectFiles plans the files of the project a normal install writes besides the units:
// CLAUDE.md, .gitattributes, .gitignore and the seeds. A local install writes none of them.
func planProjectFiles(o Options, root string, plan map[string]*planned, load func(string) (*planned, error), desired []packs.Unit, seeds seeding, add *created.Created) error {
	if o.files.local {
		return nil
	}
	if err := planClaudeMD(o, plan, load); err != nil {
		return err
	}
	if err := planGitFiles(root, load, seeds.worktreeValue, add); err != nil {
		return err
	}
	return planSeeds(root, o, desired, load, seeds, add)
}

// recordCreatedFiles records in add the files this run creates outside the units, so uninstall
// removes them: those of a normal install in Files, the local files of a local install in
// LocalFiles, with the lines of its exclude block.
func recordCreatedFiles(o Options, plan map[string]*planned, add *created.Created) {
	isNew := func(rel string) bool { p := plan[rel]; return p != nil && !p.existed && p.new != nil }
	shared := []string{configPath, agentsMDPath, claudeMDPath, settingsPath, gitattributesPath, gitignorePath}
	if o.files.local {
		shared = []string{configPath}
		for _, rel := range []string{o.files.instructions(), o.files.settings()} {
			if isNew(rel) {
				add.LocalFiles = append(add.LocalFiles, rel)
			}
		}
		add.ExcludeLines = o.files.exclude
	}
	for _, rel := range shared {
		if isNew(rel) {
			add.Files = append(add.Files, rel)
		}
	}
}

// settingsWants is what the changes ask of settings.json: whether a hook changed, and the
// permission rules to add and to drop.
type settingsWants struct {
	hooksTouched bool
	allowWant    []string
	allowDrop    []string
}

// planChanges applies the file and block changes to the plan and collects what the hook and
// permission changes ask of settings.json.
func planChanges(o Options, root string, load func(string) (*planned, error), changes []reconcile.Change) (settingsWants, error) {
	var w settingsWants
	for _, c := range changes {
		switch c.Key.Kind {
		case packs.KindFile:
			if err := planFileChange(o, root, load, c); err != nil {
				return w, err
			}
		case packs.KindBlock:
			if err := planBlockChange(o, load, c); err != nil {
				return w, err
			}
		case packs.KindHook:
			w.hooksTouched = true
		case packs.KindPermission:
			switch {
			case c.Desired != nil && writes(c.Action, o.Force):
				w.allowWant = append(w.allowWant, c.Key.ID)
			case c.Desired == nil && (c.Action == reconcile.Remove || o.Force) && packs.IsLighthouseRule(c.Key.ID):
				// A rule outside the pattern is the project's, even when a
				// (hand-edited) manifest names it (decision 22).
				w.allowDrop = append(w.allowDrop, c.Key.ID)
			}
		}
	}
	return w, nil
}

// planFileChange plans the content, the mode or the removal of one file unit.
func planFileChange(o Options, root string, load func(string) (*planned, error), c reconcile.Change) error {
	p, err := load(c.Key.Path)
	if err != nil {
		return err
	}
	switch {
	case c.Desired != nil && (writes(c.Action, o.Force) || c.Action == reconcile.Adopt && !bytes.Equal(c.Current.Content, c.Desired.Content)):
		p.new, p.mode = c.Desired.Content, c.Desired.Mode
	case keptRetired(c):
		_, _ = fmt.Fprintf(o.Err, "warning: %s is changed locally; lighthouse no longer installs it, so it stays as it is and is no longer managed\n", c.Key.Path)
	case c.Desired == nil && (c.Action == reconcile.Remove || o.Force):
		p.delete = true
	case execBits && c.Desired != nil && c.Desired.Mode == 0o755 && p.existed:
		if info, err := os.Stat(filepath.Join(root, filepath.FromSlash(c.Key.Path))); err == nil && info.Mode().Perm()&0o111 == 0 {
			p.mode = 0o755
		}
	}
	return nil
}

// planBlockChange sets or removes one block of AGENTS.md, or of CLAUDE.local.md in a local install.
func planBlockChange(o Options, load func(string) (*planned, error), c reconcile.Change) error {
	p, err := load(o.files.instructions())
	if err != nil {
		return err
	}
	switch {
	case c.Desired != nil && writes(c.Action, o.Force):
		p.new, err = agentsmd.Set(p.new, c.Key.ID, c.Desired.Content)
	case c.Desired == nil && (c.Action == reconcile.Remove || o.Force):
		p.new, err = agentsmd.Remove(p.new, c.Key.ID)
	}
	return err
}

// planSettings brings settings.json (settings.local.json in a local install) to the hooks,
// permissions, language and auto-memory setting of this run, and records in add which keys init
// created.
func planSettings(o Options, root string, load func(string) (*planned, error), desired []packs.Unit, w settingsWants, memoryStand levels.Stand, add *created.Created) error {
	replyLanguage := settings.ResponseLanguage(projectLanguage(root))
	rel := o.files.settings()
	p, err := load(rel)
	if err != nil {
		return err
	}
	doc, _, err := readSettings(root, rel)
	if err != nil {
		return err
	}
	if doc == nil {
		doc = orderedjson.NewObject()
	}
	before := settingsKeysPresent(doc)
	if w.hooksTouched {
		var want []packs.Registration
		for _, u := range desired {
			if u.Kind == packs.KindHook {
				want = append(want, *u.Hook)
			}
		}
		if err := settings.Apply(doc, want); err != nil {
			return err
		}
	}
	if err := settings.ApplyAllow(doc, w.allowWant, w.allowDrop); err != nil {
		return err
	}
	if kept := settings.ApplyLanguage(doc, replyLanguage); kept != "" {
		_, _ = fmt.Fprintf(o.Err, "warning: %s has language %q; [project] language asks for %q, so it stays as it is\n", rel, kept, replyLanguage)
	}
	changed, kept := settings.ApplyAutoMemory(doc, string(memoryStand))
	noteAutoMemory(o, changed, kept)
	settings.ApplyPlugin(doc, settings.SuperpowersPlugin)
	settings.ApplyAutoModeSetupOff(doc)
	recordCreatedKeys(add, before, settingsKeysPresent(doc), replyLanguage)
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return err
	}
	if !p.existed || !jsonEqual(p.old, out) {
		p.new = out
	}
	return nil
}

// noteAutoMemory says what init did, or left alone, of an autoMemoryEnabled the project had.
func noteAutoMemory(o Options, changed bool, kept any) {
	switch {
	case changed && kept != nil:
		_, _ = fmt.Fprintf(o.Err, "note: %s had autoMemoryEnabled %v; memory-gate is on, so it is now false\n", o.files.settings(), kept)
	case kept != nil:
		_, _ = fmt.Fprintf(o.Err, "warning: %s has autoMemoryEnabled %v; memory-gate is at log, so it stays and auto-memory stays on\n", o.files.settings(), kept)
	}
}

// recordCreatedKeys records in add the settings keys that are present after the run and were not before.
func recordCreatedKeys(add *created.Created, before, after map[string]bool, replyLanguage string) {
	for _, k := range createdSettingsKeys {
		if after[k] && !before[k] {
			add.SettingsKeys = append(add.SettingsKeys, k)
		}
	}
	if after["language"] && !before["language"] {
		add.SettingsLanguage = replyLanguage
	}
}

// planClaudeMD plans CLAUDE.md only when init creates AGENTS.md as well.
func planClaudeMD(o Options, plan map[string]*planned, load func(string) (*planned, error)) error {
	agents, err := load(agentsMDPath)
	if err != nil {
		return err
	}
	claude, err := load(claudeMDPath)
	if err != nil {
		// An unreadable CLAUDE.md is left alone; the budget report says so.
		claude = &planned{existed: true, unreadable: err}
		plan[claudeMDPath] = claude
	}
	switch {
	case !agents.existed && !claude.existed:
		claude.new = []byte("@AGENTS.md\n")
	case claude.existed && claude.unreadable == nil && !hasLine(claude.old, "@AGENTS.md"):
		_, _ = fmt.Fprintln(o.Err, "warning: CLAUDE.md does not import AGENTS.md; add a line `@AGENTS.md` so Claude Code reads the lighthouse rules")
	}
	return nil
}

// planGitFiles plans .gitattributes and, for the worktree root and the work directory git does not
// ignore yet, .gitignore.
func planGitFiles(root string, load func(string) (*planned, error), worktreeValue string, add *created.Created) error {
	ga, err := load(gitattributesPath)
	if err != nil {
		return err
	}
	ga.new = ensureGitattributes(ga.old)
	add.Gitattributes = missingGitattributes(ga.old)

	return planIgnoreRules(root, load, []string{worktreeIgnoreRule(worktreeValue), workIgnoreRule}, add)
}

// planIgnoreRules plans .gitignore with each rule that git does not ignore yet; "" is no rule.
func planIgnoreRules(root string, load func(string) (*planned, error), rules []string, add *created.Created) error {
	gi, err := load(gitignorePath)
	if err != nil {
		return err
	}
	for _, rule := range rules {
		// git decides, not the text of .gitignore: `.claude/` or a global ignore file counts too.
		if rule == "" || gitIgnores(root, rule) {
			continue
		}
		gi.new = ensureGitignore(gi.new, rule)
		add.Gitignore = append(add.Gitignore, rule)
	}
	return nil
}

// planSeeds plans the files that are the project's once written: the label taxonomy, the
// direction documents, the glossary and the dependabot configuration.
func planSeeds(root string, o Options, desired []packs.Unit, load func(string) (*planned, error), seeds seeding, add *created.Created) error {
	if seeds.labelsPath != "" && seeds.labelsTemplate != nil {
		// Seed once: the file is the project's after this, so it is not in the manifest.
		p, err := load(seeds.labelsPath)
		if err != nil {
			return err
		}
		if p.existed {
			_, _ = fmt.Fprintf(o.Err, "labels: %s present\n", seeds.labelsPath)
		} else {
			p.new, p.mode = seeds.labelsTemplate, 0o644
		}
	}
	if seeds.direction {
		if err := directionPlan(root, o, seeds.directionTemplates, headingsOf(desired), load); err != nil {
			return err
		}
	}
	if err := seedGlossary(o, seeds, load, add); err != nil {
		return err
	}
	if seeds.dependabot {
		if err := dependabotPlan(root, o, seeds.dependabotOff, seeds.dependabotUnreadable, load); err != nil {
			return err
		}
	}
	return scanSeedsPlan(seeds, load)
}

// planManifest plans the manifest of what this run installs.
func planManifest(o Options, load func(string) (*planned, error), names []string, desired []packs.Unit) error {
	mp, err := load(manifest.Path)
	if err != nil {
		return err
	}
	// Every pack rule points into a lighthouse directory (packs.Load checks it), so
	// it is lighthouse's, also when the project already had it (decision 22).
	nm := manifest.Manifest{Version: o.Version, Packages: names}
	for _, u := range desired {
		nm.Units = append(nm.Units, manifest.Entry{
			Kind: u.Kind, Path: u.Path, ID: u.ID, Package: u.Package, Version: o.Version,
			SHA256: manifest.Sum(u.Content),
		})
	}
	mp.new = manifest.Encode(nm)
	return nil
}

// createdSettingsKeys are the settings.json keys init can add, in the order they are recorded.
var createdSettingsKeys = []string{"language", "hooks", "permissions", "permissions.allow", "autoMemoryEnabled", "enabledPlugins." + settings.SuperpowersPlugin, autoModeSetupKey}

// autoModeSetupKey is the created.toml settings key of the auto-mode-setup override init sets.
const autoModeSetupKey = "skillOverrides." + settings.AutoModeSetupSkill

// settingsKeysPresent reports which of createdSettingsKeys doc has.
func settingsKeysPresent(doc *orderedjson.Object) map[string]bool {
	has := map[string]bool{}
	for _, k := range []string{"language", "hooks", "permissions", "autoMemoryEnabled"} {
		_, has[k] = doc.Get(k)
	}
	if v, ok := doc.Get("permissions"); ok {
		if perms, isObj := v.(*orderedjson.Object); isObj {
			_, has["permissions.allow"] = perms.Get("allow")
		}
	}
	if v, ok := doc.Get("enabledPlugins"); ok {
		if plugins, isObj := v.(*orderedjson.Object); isObj {
			_, has["enabledPlugins."+settings.SuperpowersPlugin] = plugins.Get(settings.SuperpowersPlugin)
		}
	}
	if v, ok := doc.Get("skillOverrides"); ok {
		if overrides, isObj := v.(*orderedjson.Object); isObj {
			_, has[autoModeSetupKey] = overrides.Get(settings.AutoModeSetupSkill)
		}
	}
	return has
}

// planCreated grows .lighthouse/created.toml with add. It only grows: nothing is
// removed, and nothing is written when add brings nothing new.
func planCreated(root string, load func(string) (*planned, error), add created.Created) error {
	have, found, err := created.Read(root)
	if err != nil {
		return err
	}
	merged := have.Merge(add)
	if found && bytes.Equal(created.Encode(merged), created.Encode(have)) {
		return nil
	}
	if !found && merged.Empty() {
		return nil
	}
	p, err := load(created.Path)
	if err != nil {
		return err
	}
	p.new = created.Encode(merged)
	return nil
}

// jsonEqual reports whether a and b hold the same JSON with the same key order,
// so a file that only differs in whitespace is not rewritten.
func jsonEqual(a, b []byte) bool {
	va, err := orderedjson.Parse(a)
	if err != nil {
		return false
	}
	ma, err := orderedjson.Marshal(va)
	return err == nil && bytes.Equal(ma, b)
}

func hasLine(b []byte, line string) bool {
	for _, l := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(l) == line {
			return true
		}
	}
	return false
}

// projectLanguage is `[project] language` of the existing lighthouse.toml, or "" when
// the file, the key or a parse is missing. The default "en" that init proposes for a
// new file needs no setting, so the proposal is not read here.
func projectLanguage(root string) string {
	var ex struct {
		Project struct {
			Language string `toml:"language"`
		} `toml:"project"`
	}
	b, err := os.ReadFile(filepath.Join(root, configPath))
	if err != nil {
		return ""
	}
	if _, err := toml.Decode(string(b), &ex); err != nil {
		return ""
	}
	return ex.Project.Language
}

// existingForge is the part of an existing lighthouse.toml that decides which hosts are known.
type existingForge struct {
	Forge struct {
		Kind string `toml:"kind"`
		Repo string `toml:"repo"`
		Host string `toml:"host"`
	} `toml:"forge"`
}

// configTables are the tables lighthouse.toml should have: the core tables, then the
// fragments of the chosen packages in their order (plan M0 (c), design choice 4). A
// non-empty labelsPath adds the label tables, with that path in [paths] labels; direction adds
// the [paths] keys of the direction documents; glossary adds [paths] glossary. A GitLab
// host is known from extraHosts or from forge.host of an existing lighthouse.toml. kind
// is the existing [forge] kind, else the kind of the remote, else "". repo is the existing
// [forge] repo, else the repo of the remote, else "".
func configTables(root string, chosen []packs.Pack, labelsPath string, direction, glossary bool, extraHosts []string) ([]projectconfig.Table, bool, string, string, error) {
	var ex existingForge
	if b, err := os.ReadFile(filepath.Join(root, configPath)); err == nil {
		if _, err := toml.Decode(string(b), &ex); err != nil {
			ex = existingForge{}
		}
	}
	hosts := append([]string{}, extraHosts...)
	if ex.Forge.Host != "" {
		hosts = append(hosts, ex.Forge.Host)
	}
	var forge projectconfig.Forge
	haveRepo := false
	if url, err := exec.Command("git", "-C", root, "remote", "get-url", "origin").Output(); err == nil {
		forge, haveRepo = projectconfig.ForgeFromRemote(strings.TrimSpace(string(url)), hosts)
	}
	// AppendMissing never overwrites: next to an existing kind that differs from the
	// remote's, a proposed repo or host would give a config the reader rejects or one
	// that points at the wrong forge. Propose no forge then.
	if ex.Forge.Kind != "" && ex.Forge.Kind != forge.Kind {
		forge, haveRepo = projectconfig.Forge{}, false
	}
	core := coreTables(forge, haveRepo, labelsPath, direction, glossary)
	// kind: the kind that lighthouse.toml has or gets; "" when neither is known.
	kind := ex.Forge.Kind
	if kind == "" {
		kind = forge.Kind
	}
	repo := ex.Forge.Repo
	if repo == "" && haveRepo {
		repo = forge.Repo
	}
	tables, err := mergeTables(core, chosen)
	return tables, haveRepo, kind, repo, err
}

// coreTables are the tables of lighthouse itself: the core ones, then those of the optional
// documents this run seeds.
func coreTables(forge projectconfig.Forge, haveRepo bool, labelsPath string, direction, glossary bool) []projectconfig.Table {
	core := projectconfig.CoreTables(forge, haveRepo)
	if labelsPath != "" {
		core = append(core, projectconfig.LabelTables(labelsPath)...)
	}
	if direction {
		core = append(core, projectconfig.DirectionTables()...)
	}
	if glossary {
		core = append(core, projectconfig.GlossaryTables()...)
	}
	return append(core, projectconfig.WorkTables()...)
}

// mergeTables joins core and the fragments of chosen per table name, in order. A key
// that two of them give is an error: which value wins would depend on the order.
func mergeTables(core []projectconfig.Table, chosen []packs.Pack) ([]projectconfig.Table, error) {
	var out []projectconfig.Table
	at := map[string]int{}      // table name -> index in out
	from := map[string]string{} // table.key -> package
	add := func(pkg string, tables []projectconfig.Table) error {
		for _, t := range tables {
			i, ok := at[t.Name]
			if !ok {
				at[t.Name] = len(out)
				out = append(out, projectconfig.Table{Name: t.Name})
				i = len(out) - 1
			}
			for _, kv := range t.Keys {
				path := t.Name + "." + kv.Key
				if other, ok := from[path]; ok {
					return fmt.Errorf("lighthouse.toml: %s comes from both package %s and package %s", path, other, pkg)
				}
				from[path] = pkg
				out[i].Keys = append(out[i].Keys, kv)
			}
		}
		return nil
	}
	if err := add("core", core); err != nil {
		return nil, err
	}
	for _, p := range chosen {
		if err := add(p.Name, p.Config); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// proposeConfig returns lighthouse.toml as init will leave it: old plus what tables
// has and old lacks.
func proposeConfig(old []byte, tables []projectconfig.Table) (out []byte, manual []string, err error) {
	out, _, manual, err = projectconfig.AppendMissing(old, tables)
	return out, manual, err
}

// removeRemovedKeys drops the keys of config.RemovedKeys that have no Hint from src and
// reports each on w.
func removeRemovedKeys(w io.Writer, src []byte) ([]byte, error) {
	out, removed, err := projectconfig.RemoveKeys(src, config.RemovedKeys)
	if err != nil {
		return nil, err
	}
	for _, k := range removed {
		_, _ = fmt.Fprintf(w, "lighthouse.toml: [%s] %s verwijderd (niet meer gelezen sinds %s)\n", k.Table, k.Key, k.Version)
	}
	warnRemainingRemoved(w, out)
	return out, nil
}

// warnRemainingRemoved names the removed keys (without Hint) that src still defines after
// RemoveKeys, in a form it does not handle (dotted or quoted): they stay, to be removed by hand.
func warnRemainingRemoved(w io.Writer, src []byte) {
	var v map[string]any
	md, err := toml.Decode(string(src), &v)
	if err != nil {
		return
	}
	for _, k := range config.RemovedKeys {
		if k.Hint == "" && md.IsDefined(k.Table, k.Key) {
			_, _ = fmt.Fprintf(w, "warning: lighthouse.toml: sleutel %s.%s is verwijderd; haal hem met de hand weg, init --upgrade raakt hem in deze schrijfwijze niet aan\n", k.Table, k.Key)
		}
	}
}

func planConfig(o Options, load func(string) (*planned, error), desired []packs.Unit, tables []projectconfig.Table, haveRepo bool, writeLevel string) error {
	p, err := load(configPath)
	if err != nil {
		return err
	}
	base := p.old
	if o.Upgrade {
		installed := func(rel string) bool {
			for _, u := range desired {
				if u.Kind == packs.KindFile && u.Path == rel {
					return true
				}
			}
			return false
		}
		migrated, before, after, stale := migrateGateCommand(p.old, installed)
		reportGateCommand(o.Err, before, after, stale)
		base = migrated
		if base, err = removeRemovedKeys(o.Err, base); err != nil {
			return err
		}
	}
	out, manual, err := proposeConfig(base, tables)
	if err != nil {
		return err
	}
	if o.Local {
		if out, err = projectconfig.SetKey(out, localKey, "true"); err != nil {
			return err
		}
	}
	if writeLevel != "" {
		if out, err = projectconfig.SetTopLevel(out, "level", strconv.Quote(writeLevel)); err != nil {
			return err
		}
	}
	if out, err = planPolicy(o, out); err != nil {
		return err
	}
	p.new = out
	if !haveRepo {
		var v map[string]any
		md, err := toml.Decode(string(out), &v)
		if err == nil && !md.IsDefined("forge", "repo") {
			_, _ = fmt.Fprintln(o.Err, "warning: no GitHub or GitLab remote 'origin': [forge] not proposed in lighthouse.toml; skills that need the forge will fail until you add it")
		}
	}
	for _, k := range manual {
		_, _ = fmt.Fprintf(o.Err, "warning: lighthouse.toml: add %s by hand; its table is not a plain [section]\n", k)
	}
	return nil
}

func printConflict(w io.Writer, c reconcile.Change) {
	what := c.Key.Path
	if c.Key.ID != "" {
		what += " [" + c.Key.ID + "]"
	}
	_, _ = fmt.Fprintf(w, "conflict: %s %s is changed locally\n", c.Key.Kind, what)
	var want []byte
	if c.Desired != nil {
		want = c.Desired.Content
	}
	from := "a/" + c.Key.Path + " (local)"
	if !c.Current.Present {
		from = "/dev/null (deleted locally)"
	}
	_, _ = fmt.Fprint(w, unified(c.Current.Content, want, from, "b/"+c.Key.Path+" (package)"))
}

func printDiff(w io.Writer, path string, p *planned) {
	from, to := "a/"+path, "b/"+path
	if !p.existed {
		from = "/dev/null"
	}
	newContent := p.new
	if p.delete {
		to, newContent = "/dev/null", nil
	}
	if p.mode != 0 && p.existed && bytes.Equal(p.old, newContent) {
		_, _ = fmt.Fprintf(w, "mode %s: %o\n", path, p.mode)
		return
	}
	_, _ = fmt.Fprint(w, unified(p.old, newContent, from, to))
}

// lines splits text for difflib; empty text is no lines, not one empty line.
func lines(b []byte) []string {
	if len(b) == 0 {
		return nil
	}
	return difflib.SplitLines(string(b))
}

func unified(a, b []byte, from, to string) string {
	text, err := difflib.GetUnifiedDiffString(difflib.UnifiedDiff{
		A:        lines(a),
		B:        lines(b),
		FromFile: from,
		ToFile:   to,
		Context:  3,
	})
	if err != nil {
		return fmt.Sprintf("--- %s\n+++ %s\n(diff failed: %v)\n", from, to, err)
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	return text
}

func apply(root, rel string, p *planned) error {
	path := filepath.Join(root, filepath.FromSlash(rel))
	if p.delete {
		if err := os.Remove(path); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		return removeEmptyParents(root, rel)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	mode := p.mode
	if mode == 0 {
		mode = 0o644
		if info, err := os.Stat(path); err == nil {
			mode = info.Mode().Perm()
		}
	}
	if err := os.WriteFile(path, p.new, mode); err != nil {
		return err
	}
	return os.Chmod(path, mode)
}

// installRoots are the directories init installs units under. They stay when they empty.
var installRoots = []string{".claude/skills", ".agents/skills", ".claude/agents", strings.TrimSuffix(packs.HookDir, "/")}

// retiredRoots are directories an older lighthouse installed into and no package installs
// into now. Removing their last file removes the root too. A locally changed file there
// is the project's: upgrade leaves it in place and stops tracking it, where elsewhere it
// refuses the run (spec zonder-python, §8).
var retiredRoots = []string{".lighthouse/lib"}

// keptRetired says whether c is a locally changed file under a retired root that no
// package installs any more.
func keptRetired(c reconcile.Change) bool {
	if c.Key.Kind != packs.KindFile || c.Desired != nil || c.Action != reconcile.Conflict {
		return false
	}
	for _, r := range retiredRoots {
		if strings.HasPrefix(c.Key.Path, r+"/") {
			return true
		}
	}
	return false
}

// removeEmptyParents removes the directories that removing rel left empty, from its parent
// upward. It stops at the first directory with an entry in it and at the install root, which
// stays; a retired root goes too. A directory whose only entry is a __pycache__ directory counts as empty: Python
// writes it next to the hook scripts, and it is no content of ours or the project's. A rel outside every install root is left alone.
func removeEmptyParents(root, rel string) error {
	rel = filepath.ToSlash(rel)
	var stop string
	for _, r := range installRoots {
		if strings.HasPrefix(rel, r+"/") {
			stop = r
			break
		}
	}
	for _, r := range retiredRoots {
		if strings.HasPrefix(rel, r+"/") {
			stop = path.Dir(r)
			break
		}
	}
	if stop == "" {
		return nil
	}
	for dir := path.Dir(rel); dir != stop && dir != "." && dir != "/"; dir = path.Dir(dir) {
		abs := filepath.Join(root, filepath.FromSlash(dir))
		entries, err := os.ReadDir(abs)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		if len(entries) == 1 && entries[0].IsDir() && entries[0].Name() == "__pycache__" {
			if err := os.RemoveAll(filepath.Join(abs, "__pycache__")); err != nil {
				return err
			}
		} else if len(entries) > 0 {
			return nil
		}
		if err := os.Remove(abs); err != nil {
			return err
		}
	}
	return nil
}

// warnMissingScripts reports each hook command that runs a script under the project
// directory that does not exist.
func warnMissingScripts(w io.Writer, root, rel string) {
	doc, _, err := readSettings(root, rel)
	if err != nil || doc == nil {
		return
	}
	cmds, err := settings.Commands(doc)
	if err != nil {
		return
	}
	for _, c := range cmds {
		var rest string
		switch {
		case strings.HasPrefix(c, `"$CLAUDE_PROJECT_DIR"/`):
			rest = strings.TrimPrefix(c, `"$CLAUDE_PROJECT_DIR"/`)
		case strings.HasPrefix(c, "$CLAUDE_PROJECT_DIR/"):
			rest = strings.TrimPrefix(c, "$CLAUDE_PROJECT_DIR/")
		default:
			continue
		}
		script, _, _ := strings.Cut(rest, " ")
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(script))); err != nil {
			_, _ = fmt.Fprintf(w, "warning: %s: a hook runs %s, which does not exist\n", rel, script)
		}
	}
}

// warnIgnored reports every path init installs or writes that git ignores: such a file
// works locally but never reaches a commit, so another clone lacks it. It checks the
// desired file and settings paths and everything the plan writes, also on a run without
// changes. A tracked file is never reported. One line per ignoring rule.
func warnIgnored(w io.Writer, root string, desired []packs.Unit, plan map[string]*planned) {
	seen := map[string]bool{}
	var paths []string
	add := func(p string) {
		if !seen[p] {
			seen[p] = true
			paths = append(paths, p)
		}
	}
	for _, u := range desired {
		add(u.Path)
	}
	for p := range plan {
		add(p)
	}
	sort.Strings(paths)
	var exists []string
	for _, p := range paths {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(p))); err == nil {
			exists = append(exists, p)
		}
	}
	if len(exists) == 0 {
		return
	}
	cmd := exec.Command("git", "-C", root, "check-ignore", "-v", "-z", "--stdin")
	cmd.Stdin = strings.NewReader(strings.Join(exists, "\x00") + "\x00")
	out, _ := cmd.Output() // exit 1: nothing ignored
	fields := strings.Split(string(out), "\x00")
	type rule struct{ src, line, pattern string }
	var order []rule
	byRule := map[rule][]string{}
	for i := 0; i+3 < len(fields); i += 4 {
		r := rule{fields[i], fields[i+1], fields[i+2]}
		if strings.HasPrefix(r.pattern, "!") {
			continue // a negation: the path is not ignored
		}
		if _, ok := byRule[r]; !ok {
			order = append(order, r)
		}
		byRule[r] = append(byRule[r], fields[i+3])
	}
	for _, r := range order {
		ps := byRule[r]
		more := ""
		if len(ps) > 1 {
			more = fmt.Sprintf(" (and %d more path(s) under this rule)", len(ps)-1)
		}
		fix := ignoreFix(r.src, r.pattern, ps)
		_, _ = fmt.Fprintf(w, "warning: %s is ignored by git (%s:%s:%s)%s; it will not be committed, so other clones lack it; %s, or a fresh worktree lacks it (init --upgrade there writes it again)\n", ps[0], r.src, r.line, r.pattern, more, fix)
	}
}

// ignoreFix is the advice part of the ignored-path warning for one rule.
func ignoreFix(src, pattern string, paths []string) string {
	if lines := dirIgnoreAdvice(pattern, paths); lines != nil {
		// git cannot re-include a file below an ignored directory with a bare `!<path>`.
		return fmt.Sprintf("git cannot re-include a file below an ignored directory with a bare `!` line, so after the rule %s in %s add these lines after it, in this order: `%s`; then commit the files", pattern, src, strings.Join(lines, "` `"))
	}
	if strings.ContainsAny(pattern, "*?[") {
		return "a `!` line does not re-include below this pattern, so replace the pattern itself by a rule that leaves the path out, then commit the file"
	}
	return "remove the rule or add a `!` exception for the path and commit the file"
}

// ignoredDirName returns the anchor ("" or "/") and the name of the directory that a `dir/` or
// `/dir/` pattern, with or without the trailing slash (one plain path segment), ignores.
func ignoredDirName(pattern string) (anchor, dir string, ok bool) {
	dir = strings.TrimPrefix(pattern, "/")
	if dir != pattern {
		anchor = "/"
	}
	dir = strings.TrimSuffix(dir, "/") // the slash is optional: every installed path is below the directory
	if dir == "" || strings.ContainsAny(dir, "/*?[]!\\ #") {
		return "", "", false
	}
	return anchor, dir, true
}

// dirIgnoreAdvice returns the gitignore lines that bring paths back below a directory that a
// `dir/` or `/dir/` rule ignores, or nil for any other pattern. Git cannot re-include a file
// whose parent directory is ignored, so the lines go level by level: the directory itself,
// everything directly in it, then each entry init installed there. Proven with real git in
// TestWarnIgnoredAdviceSilencesCheckIgnore.
func dirIgnoreAdvice(pattern string, paths []string) []string {
	anchor, dir, ok := ignoredDirName(pattern)
	if !ok {
		return nil
	}
	lines := []string{"!" + anchor + dir + "/", anchor + dir + "/*"}
	seen := map[string]bool{}
	for _, p := range paths {
		rest, ok := strings.CutPrefix(p, dir+"/")
		if !ok {
			return nil // the rule matches a directory elsewhere in the tree: no advice
		}
		first, below, _ := strings.Cut(rest, "/")
		entry := "!" + anchor + dir + "/" + first
		if below != "" {
			entry += "/"
		}
		if !seen[entry] {
			seen[entry] = true
			lines = append(lines, entry)
		}
	}
	return lines
}

// labelsTarget is where the taxonomy file goes: [paths] labels of an existing
// lighthouse.toml, else the default. A path that leaves the repo or is not clean is an
// error, so nothing is written outside it.
func labelsTarget(root string) (string, error) {
	target := projectconfig.DefaultLabelsPath
	b, ok, err := readFile(root, configPath)
	if err != nil {
		return "", err
	}
	if ok {
		var cfg struct {
			Paths struct {
				Labels string `toml:"labels"`
			} `toml:"paths"`
		}
		md, err := toml.Decode(string(b), &cfg)
		if err != nil {
			return "", fmt.Errorf("lighthouse.toml: %w", err)
		}
		// A key that is set but empty is an error, not "absent": AppendMissing keeps it,
		// and the label script would reject it after the seed.
		if md.IsDefined("paths", "labels") {
			target = cfg.Paths.Labels
		}
	}
	if err := safeRel("paths.labels", target); err != nil {
		return "", err
	}
	return target, nil
}
