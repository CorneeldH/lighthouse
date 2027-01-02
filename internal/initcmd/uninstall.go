package initcmd

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"github.com/CorneeldH/lighthouse/internal/agentsmd"
	"github.com/CorneeldH/lighthouse/internal/created"
	"github.com/CorneeldH/lighthouse/internal/hostconfig"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/otelenv"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/prompt"
	"github.com/CorneeldH/lighthouse/internal/reconcile"
	"github.com/CorneeldH/lighthouse/internal/settings"
)

// Uninstall removes what init installed and recorded; returns 0 done, 1 refused, declined or failed.
//
// Every unit of the manifest gets an empty desired state, so reconcile gives Remove for
// an untouched or missing unit and Conflict for a locally changed one, the rule of
// `init --upgrade`. A conflict refuses the whole run unless --force. Nothing is written
// before the diff is shown and the question answered (or --yes).
func Uninstall(o Options) int {
	if o.In == nil {
		o.In = strings.NewReader("")
	}
	if err := uninstall(o); err != nil {
		_, _ = fmt.Fprintf(o.Err, "lighthouse uninstall: %v\n", err)
		return 1
	}
	return 0
}

func uninstall(o Options) error {
	root, err := repoRoot(o.Dir)
	if err != nil {
		return err
	}
	m, err := manifest.Read(root)
	if errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("lighthouse is not installed here (%s not found)", manifest.Path)
	}
	if err != nil {
		return err
	}
	// Read before planning: lighthouse.toml goes in this run, and a local install whose
	// lighthouse.toml is gone is recognised by created.toml.
	local, err := localMode(Options{}, root)
	if err != nil {
		return err
	}
	f := files{local: local}
	cur, err := current(root, f, nil, m)
	if err != nil {
		return err
	}
	changes := reconcile.Plan(nil, m, cur)
	if !o.Force {
		// Unlike --upgrade there is no keptRetired exception: uninstall would remove it.
		var conflicts []reconcile.Change
		for _, c := range changes {
			if c.Action == reconcile.Conflict {
				conflicts = append(conflicts, c)
			}
		}
		if len(conflicts) > 0 {
			for _, c := range conflicts {
				printConflict(o.Out, c)
			}
			return fmt.Errorf("refused: %d locally modified unit(s); rerun with --force to remove them", len(conflicts))
		}
	}

	// Read before planning: lighthouse.toml goes in this run.
	seeded := seededPaths(root)
	plan, notes, err := uninstallPlan(root, f, changes)
	if err != nil {
		return err
	}
	user, userNotes := planUserOtel(o, root)
	notes = append(notes, userNotes...)
	paths := uninstallOrder(plan)
	showDiffs(o, plan, paths)
	user.show(o)
	in := prompt.NewReader(o.In)
	if !confirm(o, func() bool { return in.Confirm(o.Out, "Remove lighthouse? [y/N] ") }) {
		return errDeclined
	}
	// The user settings first: a failed write leaves created.toml and its records in place.
	if err := user.apply(); err != nil {
		return err
	}
	if err := applyAll(root, plan, paths, uninstallApply); err != nil {
		return err
	}
	if err := cleanAfterApply(o, root, f, plan); err != nil {
		return err
	}
	_, _ = fmt.Fprintf(o.Out, "Changed %d file(s).\n", len(paths)+user.count())
	report(o, root, f, seeded, notes)
	return nil
}

// cleanAfterApply removes what applyAll leaves behind: the directories of units that were
// already gone, the pre-push block and, in local mode, the exclude block (the whole block,
// whatever created.toml recorded; the user's lines stay).
func cleanAfterApply(o Options, root string, f files, plan map[string]*planned) error {
	// A unit that was already gone left its directory behind; it is lighthouse's too.
	for rel, p := range plan {
		if p.delete && !p.existed {
			if err := removeEmptyDirs(root, rel); err != nil {
				return err
			}
		}
	}
	removePrePushBlock(root, o)
	if f.local {
		return removeExclude(root)
	}
	return nil
}

// seededPaths reads the [paths] labels, strategy, tenets, areas and glossary of lighthouse.toml: the
// files init seeds and the project keeps. A missing or unreadable lighthouse.toml, or an
// empty key, gives nothing.
func seededPaths(root string) []string {
	b, err := os.ReadFile(filepath.Join(root, configPath))
	if err != nil {
		return nil
	}
	var cfg struct {
		Paths struct {
			Labels   string `toml:"labels"`
			Strategy string `toml:"strategy"`
			Tenets   string `toml:"tenets"`
			Areas    string `toml:"areas"`
			Glossary string `toml:"glossary"`
		} `toml:"paths"`
	}
	if _, err := toml.Decode(string(b), &cfg); err != nil {
		return nil
	}
	var out []string
	for _, p := range []string{cfg.Paths.Labels, cfg.Paths.Strategy, cfg.Paths.Tenets, cfg.Paths.Areas, cfg.Paths.Glossary} {
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

// report writes the closing lines of an uninstall to o.Err, one per case: seeded files that
// still exist, runtime directories left under .lighthouse, the notes of revertCreated, and
// what uninstall never touches.
func report(o Options, root string, f files, seeded, notes []string) {
	line := func(format string, a ...any) { _, _ = fmt.Fprintf(o.Err, format+"\n", a...) }
	for _, rel := range seeded {
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
			line("kept: %s (project file after seeding)", rel)
		}
	}
	entries, _ := os.ReadDir(filepath.Join(root, ".lighthouse"))
	suffix := ""
	if f.local {
		suffix = "; untracked now visible in git status"
	}
	for _, e := range entries {
		if e.IsDir() {
			line("kept: .lighthouse/%s (runtime state, not installed by init)%s", e.Name(), suffix)
		}
	}
	for _, n := range notes {
		line("%s", n)
	}
	line("not touched: labels on the forge, ~/%s, the lighthouse binary", hostconfig.HomeRel)
	line("note: a running Claude Code session keeps its hooks until it restarts")
}

// uninstallPlan plans the removal of every unit in changes, the undoing of what
// created.toml records, and the manifest and created.toml themselves. The notes are
// for the report after a successful run.
func uninstallPlan(root string, f files, changes []reconcile.Change) (map[string]*planned, []string, error) {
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

	hooksTouched, allowDrop, err := planUnits(f, changes, load)
	if err != nil {
		return nil, nil, err
	}
	if hooksTouched || len(allowDrop) > 0 {
		if err := planSettingsRemoval(root, f, hooksTouched, allowDrop, load); err != nil {
			return nil, nil, err
		}
	}

	c, found, err := created.Read(root)
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	if found {
		notes, err = revertCreated(root, f, c, plan, load)
	} else {
		notes, err = leftBehind(load)
	}
	if err != nil {
		return nil, nil, err
	}

	for _, rel := range []string{manifest.Path, created.Path} {
		p, err := load(rel)
		if err != nil {
			return nil, nil, err
		}
		p.delete = true
	}
	return plan, notes, nil
}

// planUnits plans the removal of the files and blocks in changes, and reports whether a
// hook is among them and which lighthouse permission rules to drop.
// The blocks come out of the instruction file of f.
func planUnits(f files, changes []reconcile.Change, load func(string) (*planned, error)) (hooksTouched bool, allowDrop []string, err error) {
	for _, c := range changes {
		switch c.Key.Kind {
		case packs.KindFile:
			p, err := load(c.Key.Path)
			if err != nil {
				return false, nil, err
			}
			p.delete = true
		case packs.KindBlock:
			p, err := load(f.instructions())
			if err != nil {
				return false, nil, err
			}
			if p.new, err = agentsmd.Remove(p.new, c.Key.ID); err != nil {
				return false, nil, err
			}
		case packs.KindHook:
			hooksTouched = true
		case packs.KindPermission:
			// A rule outside the pattern is the project's, even when the manifest names it.
			if packs.IsLighthouseRule(c.Key.ID) {
				allowDrop = append(allowDrop, c.Key.ID)
			}
		}
	}
	return hooksTouched, allowDrop, nil
}

// planSettingsRemoval removes the hooks and the permission rules allowDrop from the settings
// file of f. Without that file there is nothing to remove from; it is not created.
func planSettingsRemoval(root string, f files, hooksTouched bool, allowDrop []string, load func(string) (*planned, error)) error {
	doc, _, err := readSettings(root, f.settings())
	if err != nil || doc == nil {
		return err
	}
	p, err := load(f.settings())
	if err != nil {
		return err
	}
	if hooksTouched {
		if err := settings.Apply(doc, nil); err != nil {
			return err
		}
	}
	if err := settings.ApplyAllow(doc, nil, allowDrop); err != nil {
		return err
	}
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return err
	}
	if !jsonEqual(p.old, out) {
		p.new = out
	}
	return nil
}

// uninstallOrder is every changed path of plan, sorted, with manifest.Path and then
// created.Path last: a run that fails halfway leaves both, so the next uninstall still
// sees the remainder.
func uninstallOrder(plan map[string]*planned) []string {
	var paths []string
	for p, pl := range plan {
		if p != manifest.Path && p != created.Path && pl.changes() {
			paths = append(paths, p)
		}
	}
	sort.Strings(paths)
	for _, p := range []string{manifest.Path, created.Path} {
		if plan[p].changes() {
			paths = append(paths, p)
		}
	}
	return paths
}

// uninstallApply is apply with removeEmptyDirs instead of removeEmptyParents.
func uninstallApply(root, rel string, p *planned) error {
	if !p.delete {
		return apply(root, rel, p)
	}
	if err := os.Remove(filepath.Join(root, filepath.FromSlash(rel))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return removeEmptyDirs(root, rel)
}

// removeEmptyDirs removes the directories that removing rel left empty, from its parent
// up to root, which stays. It stops at the first directory with an entry in it. A
// directory whose only entry is a __pycache__ directory counts as empty, as in
// removeEmptyParents. Unlike that one it has no install roots: after uninstall they go too.
func removeEmptyDirs(root, rel string) error {
	for dir := path.Dir(filepath.ToSlash(rel)); dir != "." && dir != "/"; dir = path.Dir(dir) {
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

// revertCreated plans the undoing of what created.toml records, on top of the unit plan.
// It returns lines for the report (kept / left).
//
// Recorded things are not under the conflict gate: what changed since init stays and
// gets a note. The exception is lighthouse.toml, which goes even when edited: without
// lighthouse it has no reader.
func revertCreated(root string, f files, c created.Created, plan map[string]*planned, load func(string) (*planned, error)) (notes []string, err error) {
	inFiles := func(rel string) bool { return slices.Contains(c.Files, rel) }

	notes, err = revertConfig(inFiles(configPath), load)
	if err != nil {
		return nil, err
	}

	agents, err := load(agentsMDPath)
	if err != nil {
		return nil, err
	}
	if inFiles(agentsMDPath) && agents.existed {
		if len(bytes.TrimSpace(agents.new)) == 0 {
			agents.delete = true
		} else {
			notes = append(notes, keptOther(agentsMDPath))
		}
	}

	if inFiles(claudeMDPath) {
		note, err := revertClaudeMD(agents, load)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note...)
	}

	if len(c.Gitattributes) > 0 || inFiles(gitattributesPath) {
		note, err := revertRules(gitattributesPath, c.Gitattributes, inFiles(gitattributesPath), load)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note...)
	}

	if len(c.Gitignore) > 0 || inFiles(gitignorePath) {
		note, err := revertRules(gitignorePath, c.Gitignore, inFiles(gitignorePath), load)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note...)
	}

	seedNotes, err := revertSeeds(root, c, load)
	if err != nil {
		return nil, err
	}
	notes = append(notes, seedNotes...)

	// The OTel env goes first: revertSettings decides on the keys that are left whether a file init
	// created goes or is kept.
	otelNotes, err := revertOtelBlocks(f, c, load)
	if err != nil {
		return nil, err
	}
	notes = append(notes, otelNotes...)

	// The settings file of the run: settings.local.json of a local install, never the tracked one.
	settingsNotes, err := revertSettings(c, f.settings(), inFiles(f.settings()) || slices.Contains(c.LocalFiles, f.settings()), load)
	if err != nil {
		return nil, err
	}
	notes = append(notes, settingsNotes...)
	localNotes, err := revertLocalInstructions(f, c, load)
	if err != nil {
		return nil, err
	}
	return append(notes, localNotes...), nil
}

// revertLocalInstructions plans CLAUDE.local.md of a local install after its blocks are out: it
// goes when init created it and nothing is left, otherwise the user's content stays.
func revertLocalInstructions(f files, c created.Created, load func(string) (*planned, error)) ([]string, error) {
	if !f.local || !slices.Contains(c.LocalFiles, f.instructions()) {
		return nil, nil
	}
	p, err := load(f.instructions())
	if err != nil || !p.existed {
		return nil, err
	}
	if len(bytes.TrimSpace(p.new)) == 0 {
		p.delete = true
		return nil, nil
	}
	return []string{keptOther(f.instructions())}, nil
}

// revertSeeds plans the removal of each seeded file that still has the content init wrote
// (line endings aside, as in reconcile.decide). A file that is gone is left alone; a file that
// was changed is the project's now and gets a kept note, unless the closing report already
// names it as a seeded path of lighthouse.toml.
func revertSeeds(root string, c created.Created, load func(string) (*planned, error)) ([]string, error) {
	var notes []string
	reported := seededPaths(root)
	for rel, sum := range c.Seeds {
		untouched, err := seedUntouched(root, rel, sum)
		if err != nil {
			return nil, err
		}
		if !untouched {
			if _, ok, _ := readFile(root, rel); ok && safeRel("seeds", rel) == nil && !slices.Contains(reported, rel) {
				notes = append(notes, fmt.Sprintf("kept: %s (project file after seeding)", rel))
			}
			continue
		}
		p, err := load(rel)
		if err != nil {
			return nil, err
		}
		p.delete = true
	}
	return notes, nil
}

// seedUntouched is whether the seeded file rel is inside the repository, exists and still has
// the content with hash sum, line endings aside. created.toml is data on disk, so a path that
// leaves the repository is skipped.
func seedUntouched(root, rel, sum string) (bool, error) {
	if safeRel("seeds", rel) != nil {
		return false, nil
	}
	b, ok, err := readFile(root, rel)
	if err != nil || !ok {
		return false, err
	}
	return manifest.Sum(bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n"))) == sum, nil
}

// keptOther is the note for a file init created that holds other content now.
func keptOther(rel string) string {
	return fmt.Sprintf("kept: %s (init created it; it holds other content now)", rel)
}

// revertConfig plans lighthouse.toml: it goes when init created it, otherwise a note says
// init may have added keys.
func revertConfig(created bool, load func(string) (*planned, error)) ([]string, error) {
	p, err := load(configPath)
	if err != nil {
		return nil, err
	}
	if created {
		p.delete = p.existed
		return nil, nil
	}
	if p.existed {
		return []string{fmt.Sprintf("left: %s — init may have added keys to it; remove them yourself if so", configPath)}, nil
	}
	return nil, nil
}

// revertClaudeMD plans CLAUDE.md, which init created: it goes only while it is still the
// one import line and AGENTS.md goes too.
func revertClaudeMD(agents *planned, load func(string) (*planned, error)) ([]string, error) {
	p, err := load(claudeMDPath)
	if err != nil {
		return nil, err
	}
	switch {
	case !p.existed:
	case string(p.new) != "@AGENTS.md\n":
		return []string{fmt.Sprintf("kept: %s (changed since init)", claudeMDPath)}, nil
	case agents.existed && !agents.delete:
		return []string{fmt.Sprintf("kept: %s (%s stays)", claudeMDPath, agentsMDPath)}, nil
	default:
		p.delete = true
	}
	return nil, nil
}

// revertRules plans a file of line rules (.gitattributes, .gitignore): the recorded rules
// are removed, and the file goes when init created it and nothing is left.
func revertRules(rel string, rules []string, created bool, load func(string) (*planned, error)) ([]string, error) {
	p, err := load(rel)
	if err != nil {
		return nil, err
	}
	if !p.existed {
		return nil, nil
	}
	out := p.new
	for _, rule := range rules {
		out = removeLastLine(out, rule)
	}
	if created && len(bytes.TrimSpace(out)) == 0 {
		p.delete = true
		return nil, nil
	}
	p.new = out
	if created {
		return []string{keptOther(rel)}, nil
	}
	return nil, nil
}

// revertOtelBlocks plans the removal of the env keys created.toml records in [otel_blocks]. A key
// goes when the fingerprint of its value is still the record; an edited value stays with a note.
// A file that is absent here holds nothing to revert (a record of settings.local.json may be a
// colleague's). Records of a non-JSON file are skipped. Every file is one *planned, so a file that also holds hooks is written once.
func revertOtelBlocks(f files, c created.Created, load func(string) (*planned, error)) (notes []string, err error) {
	for _, rel := range otelRecordFiles(c.OtelBlocks) {
		// The user settings live outside the repo: planUserOtel reverts them.
		if rel == userRecordFile || !strings.HasSuffix(rel, ".json") {
			continue
		}
		made := slices.Contains(c.Files, rel) || slices.Contains(c.LocalFiles, rel)
		note, err := revertOtelEnv(f, rel, made, c.OtelBlocks, load)
		if err != nil {
			return nil, err
		}
		notes = append(notes, note...)
	}
	return notes, nil
}

// otelRecordFiles are the files of the [otel_blocks] keys, sorted and without doubles.
func otelRecordFiles(records map[string]string) []string {
	var files []string
	for k := range records {
		if rel, _, ok := strings.Cut(k, recordSep); ok && !slices.Contains(files, rel) {
			files = append(files, rel)
		}
	}
	sort.Strings(files)
	return files
}

// revertOtelEnv removes the recorded env keys of the JSON file rel; made says init created rel.
func revertOtelEnv(f files, rel string, made bool, records map[string]string, load func(string) (*planned, error)) ([]string, error) {
	p, err := load(rel)
	if err != nil || !p.existed {
		return nil, err
	}
	doc, err := parseSettings(p.new)
	if err != nil {
		return nil, err
	}
	env := envObjectOf(doc)
	if env == nil {
		return nil, nil
	}
	var notes []string
	for _, name := range recordedNames(records, rel) {
		if note := dropOtelKey(env, rel, name, records[rel+recordSep+name]); note != "" {
			notes = append(notes, note)
		}
	}
	if len(env.Keys()) == 0 {
		doc.Delete(envObjectKey)
	}
	rest, err := planOtelRest(f, rel, made, doc, p)
	return append(notes, rest...), err
}

// planOtelRest plans rel after its env keys are out: gone when init created it and nothing is
// left, otherwise rewritten.
func planOtelRest(f files, rel string, made bool, doc *orderedjson.Object, p *planned) ([]string, error) {
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return nil, err
	}
	// p.new holds the emptied document also when the file goes, so revertSettings does not see the env again.
	if !jsonEqual(p.old, out) {
		p.new = out
	}
	if made && len(doc.Keys()) == 0 {
		p.delete = true
		return nil, nil
	}
	if made && rel != f.settings() {
		// revertSettings says this for the settings file of the run.
		return []string{fmt.Sprintf("kept: %s (init created it; it holds other content now)", rel)}, nil
	}
	return nil, nil
}

// envObjectOf is the env object of doc, nil when doc has none or it is no object.
func envObjectOf(doc *orderedjson.Object) *orderedjson.Object {
	v, _ := doc.Get(envObjectKey)
	env, _ := v.(*orderedjson.Object)
	return env
}

// recordedNames are the env key names of the records of rel, sorted.
func recordedNames(records map[string]string, rel string) []string {
	var names []string
	for k := range records {
		if name, ok := strings.CutPrefix(k, rel+recordSep); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// dropOtelKey removes env[name] when its value still has the recorded fingerprint and returns a
// note when it is an edited value, which stays. A key that is gone is nothing.
func dropOtelKey(env *orderedjson.Object, rel, name, record string) string {
	v, ok := env.Get(name)
	if !ok {
		return ""
	}
	if s, isStr := v.(string); isStr && otelenv.Fingerprint(s) == record {
		env.Delete(name)
		return ""
	}
	return fmt.Sprintf("kept: %s %s is veranderd; init schreef hem", rel, name)
}

// userOtel is what uninstall changes in the user settings of Claude Code, outside the repo; nil
// when it changes nothing there.
type userOtel struct {
	path, label string
	p           *planned
}

func (u *userOtel) show(o Options) {
	if u != nil {
		printDiff(o.Out, u.label, u.p)
	}
}

func (u *userOtel) apply() error {
	if u == nil {
		return nil
	}
	return replaceFile(u.path, u.p.new)
}

func (u *userOtel) count() int {
	if u == nil {
		return 0
	}
	return 1
}

// planUserOtel plans the removal of the user settings keys created.toml records: a key goes when
// its value still has the recorded fingerprint and this user opted in (claude_env = true in
// host.toml), an edited one stays with a note, an absent one is nothing. The file itself always stays, and the notes say that the keys applied to every repo.
// Nothing here fails uninstall: an unreadable file is a note.
func planUserOtel(o Options, root string) (*userOtel, []string) {
	c, _, err := created.Read(root)
	if err != nil || len(recordedNames(c.OtelBlocks, userRecordFile)) == 0 {
		return nil, nil
	}
	path, err := userSettingsPath(o)
	if err != nil {
		return nil, []string{fmt.Sprintf("note: de gebruikersinstellingen van Claude Code zijn niet gevonden: %v", err)}
	}
	label := userLabel(path)
	doc, raw, err := readJSONObject(path, label)
	if err != nil {
		return nil, []string{fmt.Sprintf("note: %s is niet bijgewerkt: %v", label, err)}
	}
	if doc == nil {
		return nil, nil
	}
	env := envObjectOf(doc)
	if env == nil {
		return nil, nil
	}
	removed, notes := dropUserKeys(env, label, c.OtelBlocks)
	if len(removed) == 0 {
		return nil, notes
	}
	if !userOptedIn(o) {
		return nil, []string{fmt.Sprintf("note: %s blijft zoals het is: host.toml heeft geen claude_env = true, dus je koos de OTel-omgeving niet via init en de sleutels zijn van jou", label)}
	}
	u := &userOtel{path: path, label: label, p: &planned{old: raw, existed: true}}
	return u.finish(doc, env, removed, notes)
}

// finish drops an emptied env from doc and plans the new content, with the note that the removed
// keys applied to every repo.
func (u *userOtel) finish(doc, env *orderedjson.Object, removed, notes []string) (*userOtel, []string) {
	if len(env.Keys()) == 0 {
		doc.Delete(envObjectKey)
	}
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return nil, append(notes, fmt.Sprintf("note: %s is niet bijgewerkt: %v", u.label, err))
	}
	u.p.new = out
	return u, append(notes, fmt.Sprintf("note: %s verwijderd uit %s; die stonden in je gebruikersinstellingen en golden voor al je repos, niet alleen deze", strings.Join(removed, ", "), u.label))
}

// userOptedIn reports whether this user answered yes to the OTel env of init: claude_env = true in
// host.toml. The values init writes are the same for everyone and created.toml is tracked, so a
// matching fingerprint alone does not prove that init wrote them in this user's settings.
func userOptedIn(o Options) bool {
	path := o.HostTOML
	if path == "" {
		path = hostconfig.Path()
	}
	oc, err := hostconfig.LoadOtelCollector(path)
	return err == nil && oc.ClaudeEnv == hostconfig.On
}

// dropUserKeys removes from env the user settings keys whose value still has the fingerprint of
// their record; it returns the removed names and a note per edited value.
func dropUserKeys(env *orderedjson.Object, label string, records map[string]string) (removed, notes []string) {
	for _, name := range recordedNames(records, userRecordFile) {
		_, had := env.Get(name)
		if note := dropOtelKey(env, label, name, records[userRecordFile+recordSep+name]); note != "" {
			notes = append(notes, note)
		}
		if _, has := env.Get(name); had && !has {
			removed = append(removed, name)
		}
	}
	return removed, notes
}

// revertSettings removes the "language" and the emptied containers that created.toml
// records from the settings file rel (settings.local.json of a local install), and the file
// itself when init created it and nothing is left. A file that does not exist is not touched.
func revertSettings(c created.Created, rel string, inFiles bool, load func(string) (*planned, error)) (notes []string, err error) {
	containers := settingsContainers(c, inFiles)
	if c.SettingsLanguage == "" && !containers["hooks"] && !containers["permissions"] && !containers["permissions.allow"] && !containers["autoMemoryEnabled"] && !containers[pluginSettingsKey] {
		return nil, nil
	}
	p, err := load(rel)
	if err != nil || !p.existed {
		return nil, err
	}
	doc, err := parseSettings(p.new)
	if err != nil {
		return nil, err
	}

	notes = revertLanguage(rel, doc, c.SettingsLanguage)
	dropAutoMemory(doc, containers)
	dropPlugin(doc, containers)
	dropAutoModeSetup(doc, containers)
	dropEmptyPermissions(doc, containers)
	dropEmptyHooks(doc, containers)

	if inFiles && len(doc.Keys()) == 0 {
		p.delete = true
		return notes, nil
	}
	if inFiles {
		notes = append(notes, fmt.Sprintf("kept: %s (init created it; it holds other content now)", rel))
	}
	out, err := orderedjson.Marshal(doc)
	if err != nil {
		return nil, err
	}
	if jsonEqual(p.old, out) {
		p.new = p.old
	} else {
		p.new = out
	}
	return notes, nil
}

// settingsContainers is the set of settings keys created.toml records as init's; with
// inFiles, init created settings.json itself, so every container it writes counts.
func settingsContainers(c created.Created, inFiles bool) map[string]bool {
	containers := map[string]bool{}
	for _, k := range c.SettingsKeys {
		containers[k] = true
	}
	if inFiles {
		containers["hooks"], containers["permissions"], containers["permissions.allow"], containers["autoMemoryEnabled"], containers[pluginSettingsKey], containers[autoModeSetupKey] = true, true, true, true, true, true
	}
	return containers
}

// revertLanguage removes "language" from doc when it is still the value init set, and
// returns a note when the project changed it.
func revertLanguage(rel string, doc *orderedjson.Object, language string) []string {
	if language == "" {
		return nil
	}
	v, ok := doc.Get("language")
	if !ok {
		return nil
	}
	if s, isStr := v.(string); isStr && s == language {
		doc.Delete("language")
		return nil
	}
	got, _ := orderedjson.Canonical(v)
	return []string{fmt.Sprintf("kept: %s \"language\" is %s; init set %q", rel, got, language)}
}

// dropAutoMemory removes "autoMemoryEnabled": false when init recorded it.
func dropAutoMemory(doc *orderedjson.Object, containers map[string]bool) {
	v, ok := doc.Get("autoMemoryEnabled")
	if !ok || !containers["autoMemoryEnabled"] {
		return
	}
	if b, isBool := v.(bool); isBool && !b {
		doc.Delete("autoMemoryEnabled")
	}
}

// pluginSettingsKey is the created.toml settings key of the plugin init enables.
const pluginSettingsKey = "enabledPlugins." + settings.SuperpowersPlugin

// dropPlugin removes the plugin init enabled when init recorded it and it is still true,
// and then an "enabledPlugins" that is empty.
func dropPlugin(doc *orderedjson.Object, containers map[string]bool) {
	pv, ok := doc.Get("enabledPlugins")
	if !ok || !containers[pluginSettingsKey] {
		return
	}
	plugins, isObj := pv.(*orderedjson.Object)
	if !isObj {
		return
	}
	if v, ok := plugins.Get(settings.SuperpowersPlugin); ok {
		if b, isBool := v.(bool); isBool && b {
			plugins.Delete(settings.SuperpowersPlugin)
			if len(plugins.Keys()) == 0 {
				doc.Delete("enabledPlugins")
			}
		}
	}
}

// dropAutoModeSetup removes the "off" override init set for auto-mode-setup when init recorded
// it and it is still "off", and then a "skillOverrides" that is empty.
func dropAutoModeSetup(doc *orderedjson.Object, containers map[string]bool) {
	ov, ok := doc.Get("skillOverrides")
	if !ok || !containers[autoModeSetupKey] {
		return
	}
	overrides, isObj := ov.(*orderedjson.Object)
	if !isObj {
		return
	}
	if v, ok := overrides.Get(settings.AutoModeSetupSkill); ok {
		if s, isStr := v.(string); isStr && s == "off" {
			overrides.Delete(settings.AutoModeSetupSkill)
			if len(overrides.Keys()) == 0 {
				doc.Delete("skillOverrides")
			}
		}
	}
}

// dropEmptyPermissions removes an empty "permissions.allow" and then an empty
// "permissions" when init recorded them.
func dropEmptyPermissions(doc *orderedjson.Object, containers map[string]bool) {
	pv, ok := doc.Get("permissions")
	if !ok {
		return
	}
	perms, isObj := pv.(*orderedjson.Object)
	if !isObj {
		return
	}
	if av, ok := perms.Get("allow"); ok && containers["permissions.allow"] {
		if allow, isArr := av.([]any); isArr && len(allow) == 0 {
			perms.Delete("allow")
		}
	}
	if containers["permissions"] && len(perms.Keys()) == 0 {
		doc.Delete("permissions")
	}
}

// dropEmptyHooks removes an empty "hooks" when init recorded it.
func dropEmptyHooks(doc *orderedjson.Object, containers map[string]bool) {
	hv, ok := doc.Get("hooks")
	if !ok || !containers["hooks"] {
		return
	}
	if hooks, isObj := hv.(*orderedjson.Object); isObj && len(hooks.Keys()) == 0 {
		doc.Delete("hooks")
	}
}

// leftBehind names what init may have written outside the units, for a repo without
// created.toml: uninstall cannot tell init's from the project's, so it touches none.
func leftBehind(load func(string) (*planned, error)) ([]string, error) {
	const tail = " — init may have written it; remove it yourself if so"
	var notes []string
	get := func(rel string) ([]byte, bool, error) {
		p, err := load(rel)
		if err != nil {
			return nil, false, err
		}
		return p.new, p.existed, nil
	}

	if _, ok, err := get(configPath); err != nil {
		return nil, err
	} else if ok {
		notes = append(notes, "left: "+configPath+tail)
	}
	if b, ok, err := get(claudeMDPath); err != nil {
		return nil, err
	} else if ok && hasLine(b, "@AGENTS.md") {
		notes = append(notes, "left: "+claudeMDPath+tail)
	}
	if b, ok, err := get(gitattributesPath); err != nil {
		return nil, err
	} else if ok && (hasLine(b, "*.sh eol=lf") || hasLine(b, ".claude/hooks/lighthouse/** eol=lf")) {
		notes = append(notes, "left: "+gitattributesPath+tail)
	}
	if b, ok, err := get(settingsPath); err != nil {
		return nil, err
	} else if ok {
		doc, err := parseSettings(b)
		if err != nil {
			return nil, err
		}
		if _, has := doc.Get("language"); has {
			notes = append(notes, "left: "+settingsPath+` "language"`+tail)
		}
	}
	return notes, nil
}

// parseSettings parses settings.json content that must be a JSON object.
func parseSettings(b []byte) (*orderedjson.Object, error) {
	v, err := orderedjson.Parse(b)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", settingsPath, err)
	}
	obj, isObj := v.(*orderedjson.Object)
	if !isObj {
		return nil, fmt.Errorf("%s: not a JSON object", settingsPath)
	}
	return obj, nil
}

// removeLastLine removes the last line of b that is exactly rule, with its line ending
// (LF or CRLF). b is returned unchanged when no line matches.
func removeLastLine(b []byte, rule string) []byte {
	lines := strings.SplitAfter(string(b), "\n")
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.TrimSuffix(strings.TrimSuffix(lines[i], "\n"), "\r") == rule {
			return []byte(strings.Join(append(lines[:i:i], lines[i+1:]...), ""))
		}
	}
	return b
}
