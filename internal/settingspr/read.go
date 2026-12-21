package settingspr

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"net/http"
	"os"
	"reflect"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/flock"
	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/pack"
)

// Read is every setting of repo in its three layers, with the value in effect, the value the
// settings branch proposes beside it, and the state of the branch. Without live it reads only
// local refs, host.toml and the status cache: no fetch, no forge call, no init run, no lock and
// no write. With live (the CLI, which has no refresher) it asks the forge for the PR of the
// branch, runs the pack proof when the lock is free and sets CheckedAt to now; it never fetches.
// A repository without a checkout is not Available, with a Reason, and keeps its host rows.
func Read(ctx context.Context, d Deps, repo Repo, live bool) (Settings, error) {
	d = d.withDefaults()
	host, err := readHostRows(d.HostTOML)
	if err != nil {
		return Settings{}, err
	}
	s := fromCache(d.Status, repo.Slug)
	s.Rows = host
	if repo.Root == "" {
		s.Reason = repo.Slug + " has no checkout on this machine"
		return s, nil
	}
	loc, err := locate(repo.Root)
	if err != nil {
		s.Reason = err.Error()
		return s, nil
	}
	r := newRound(ctx, d, loc)
	active, err := r.treeAt("origin/" + loc.defaultBranch)
	if err != nil {
		s.Reason = err.Error()
		return s, nil
	}
	if r.branch, err = r.localBranch(); err != nil {
		s.Reason = err.Error()
		return s, nil
	}
	proposed, err := r.readBranch(&s.Branch)
	if err != nil {
		return Settings{}, err
	}
	if live {
		if err := r.readLive(d, repo, &s, r.liveProof); err != nil {
			return Settings{}, err
		}
	}
	s.Available = true
	rows := append(projectRows(active, proposed, s.Branch.PR), standRows(d, active, proposed, s.Branch.PR)...)
	s.Rows = append(rows, host...)
	return s, nil
}

// fromCache is the Settings of slug as far as the status cache knows them.
func fromCache(cache *StatusCache, slug string) Settings {
	s := Settings{Repo: slug}
	if cache == nil {
		return s
	}
	if c, ok := cache.Get(slug); ok {
		s.CheckedAt, s.Branch.PR = c.CheckedAt, c.PR
		s.Branch.PackOK, s.Branch.PackReason = c.PackOK, c.PackReason
	}
	return s
}

// readBranch fills b from the local round and returns its tree; nil without a round.
func (r *round) readBranch(b *BranchState) (*tree, error) {
	if r.branch == "" {
		return nil, nil
	}
	proposed, err := r.treeAt("refs/heads/" + r.branch)
	if err != nil {
		return nil, err
	}
	b.Exists, b.Name = true, r.branch
	b.Ahead, err = r.ahead()
	return proposed, err
}

// readLive asks the forge for the PR of the round and runs the pack proof with proof, then notes
// both in the status cache.
func (r *round) readLive(d Deps, repo Repo, s *Settings, proof func(Deps, Repo, *BranchState) error) error {
	s.CheckedAt, s.Branch.PR = d.Now(), nil
	if r.branch == "" {
		s.Branch.PackOK, s.Branch.PackReason = false, ""
		d.Status.update(repo.Slug, func(c *Cached) { *c = Cached{CheckedAt: s.CheckedAt} })
		return nil
	}
	prs, err := d.Forge.BranchPRs(r.main.ctx, r.branch)
	if err != nil {
		return errorf(http.StatusBadGateway, "forge: %v", err)
	}
	s.Branch.PR = latestPR(prs)
	if err := proof(d, repo, &s.Branch); err != nil {
		return err
	}
	d.Status.update(repo.Slug, func(c *Cached) { c.PR, c.CheckedAt = s.Branch.PR, s.CheckedAt })
	return nil
}

// latestPR is the pull request of this repository (not a fork's) with the highest number, nil
// without one.
func latestPR(prs []forge.PR) *PRInfo {
	var out *PRInfo
	for _, pr := range prs {
		if !pr.CrossRepo && (out == nil || pr.Number > out.Number) {
			out = &PRInfo{Number: pr.Number, State: pr.State, URL: pr.URL}
		}
	}
	return out
}

// liveProof runs the pack proof under the repo lock and notes its outcome in b; a held lock
// skips it and keeps what b has. A failed proof restores the worktree.
func (r *round) liveProof(d Deps, repo Repo, b *BranchState) error {
	lock, err := flock.TryLock(r.loc.lock)
	if errors.Is(err, flock.ErrHeld) {
		return nil
	}
	if err != nil {
		return err
	}
	defer func() { _ = flock.Release(lock) }()
	return r.proofLocked(d, repo, b)
}

// proofLocked runs the pack proof, with the repo lock already held, and notes its outcome in b. A
// failed proof restores the worktree.
func (r *round) proofLocked(d Deps, repo Repo, b *BranchState) error {
	proofErr := r.proofWhereItLands(d, repo)
	b.PackOK, b.PackReason = proofErr == nil, ""
	if proofErr == nil {
		return nil
	}
	b.PackReason = proofErr.Error()
	return r.restore()
}

// readHostRows are the rows of host.toml at path; a missing file has no values.
func readHostRows(path string) ([]Row, error) {
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	return HostRows(data), nil
}

// tree is what one revision says about the settings: lighthouse.toml, the components init
// installed and the packages of the manifest.
type tree struct {
	doc       map[string]any
	installed levels.Installed
	packages  []string
}

// treeAt reads the tree of rev from the git objects of the main checkout.
func (r *round) treeAt(rev string) (*tree, error) {
	text, err := r.main.do("show", rev+":lighthouse.toml")
	if err != nil {
		return nil, errorf(http.StatusConflict, "lighthouse.toml at %s does not read: %v", rev, err)
	}
	t := &tree{}
	if _, err := toml.Decode(text, &t.doc); err != nil {
		return nil, errorf(http.StatusConflict, "lighthouse.toml at %s does not parse: %v", rev, err)
	}
	if text, code, err := r.main.exec("show", rev+":"+levels.InstalledPath); err == nil && code == 0 {
		var raw struct {
			Level      string                  `toml:"level"`
			Components map[string]levels.Stand `toml:"components"`
		}
		if _, err := toml.Decode(text, &raw); err == nil {
			t.installed = levels.Installed{Level: raw.Level, Components: raw.Components}
		}
	}
	if text, code, err := r.main.exec("show", rev+":.lighthouse/manifest.toml"); err == nil && code == 0 {
		var raw struct {
			Packages []string `toml:"packages"`
		}
		if _, err := toml.Decode(text, &raw); err == nil {
			t.packages = raw.Packages
		}
	}
	return t, nil
}

// derivedKeys come from forge.repo; lighthouse.toml does not carry them.
var derivedKeys = []string{"forge.owner", "forge.name"}

// projectRows is one row per key of lighthouse.toml outside the stand: every key of the schema
// and of [controller], plus every key either file sets. A read-only owned table is one row.
func projectRows(active, proposed *tree, pr *PRInfo) []Row {
	var rows []Row
	for _, key := range projectKeys(active, proposed) {
		kind, editable, reason, cli, choices := classify(LayerProject, key, config.KindOf(key))
		row := Row{Layer: LayerProject, Key: key, Kind: kind, Editable: editable, Reason: reason, CLI: cli, Choices: choices}
		row.Active, row.State = lookup(active.doc, key), "active"
		if proposed != nil {
			row.Proposed, row.State = proposal(row.Active, lookup(proposed.doc, key), pr)
		}
		rows = append(rows, row)
	}
	return rows
}

// projectKeys are the sorted row keys of projectRows.
func projectKeys(active, proposed *tree) []string {
	keys := map[string]bool{}
	add := func(key string) {
		if key == "level" || strings.HasPrefix(key, "components.") || slices.Contains(derivedKeys, key) {
			return
		}
		keys[rowKey(key)] = true
	}
	schema, _ := config.SchemaDump()["schema"].(map[string]string)
	for key := range schema {
		add(key)
	}
	base, _ := config.SchemaDump()["base_keys"].([]string)
	for _, key := range base {
		add(key)
	}
	for name := range repoconfig.ControllerKeys() {
		add("controller." + name)
	}
	for _, t := range []*tree{active, proposed} {
		if t == nil {
			continue
		}
		for _, key := range leaves(t.doc, "") {
			add(key)
		}
	}
	return slices.Sorted(maps.Keys(keys))
}

// rowKey is the key of the row that shows key: a key inside a read-only owned table shows as
// that table.
func rowKey(key string) string {
	table, rest, _ := strings.Cut(key, ".")
	if slices.Contains(readOnlyTables, table) {
		return table
	}
	if table == "controller" {
		if head, _, _ := strings.Cut(rest, "."); head == "triage" || head == "locations" {
			return "controller." + head
		}
	}
	return key
}

// leaves is every dotted key below table that holds a value, not a table.
func leaves(table map[string]any, prefix string) []string {
	var out []string
	for name, v := range table {
		if sub, ok := v.(map[string]any); ok {
			out = append(out, leaves(sub, prefix+name+".")...)
			continue
		}
		out = append(out, prefix+name)
	}
	return out
}

// standRows is the row of `level` and one row per component of the packages of the active
// tree, each with the stand init installed (.lighthouse/components.toml).
func standRows(d Deps, active, proposed *tree, pr *PRInfo) []Row {
	keys := []string{"level"}
	for _, name := range componentNames(d, active, proposed) {
		keys = append(keys, "components."+name)
	}
	rows := make([]Row, 0, len(keys))
	for _, key := range keys {
		kind, editable, reason, cli, choices := classify(LayerStand, key, config.KindOf(key))
		row := Row{Layer: LayerStand, Key: key, Kind: kind, Editable: editable, Reason: reason, CLI: cli, Choices: choices}
		row.Active, row.State = standValue(active, key), "active"
		if proposed != nil {
			row.Proposed, row.State = proposal(row.Active, standValue(proposed, key), pr)
		}
		rows = append(rows, row)
	}
	return rows
}

// componentNames are the sorted components of the packages of active, without the base ones,
// plus every component either tree installed with a stand.
func componentNames(d Deps, active, proposed *tree) []string {
	names := map[string]bool{}
	for _, f := range levelFiles(d, active.packages) {
		addLevelComponents(names, f)
	}
	for _, t := range []*tree{active, proposed} {
		if t == nil {
			continue
		}
		for c := range t.installed.Components {
			names[c] = true
		}
	}
	return slices.Sorted(maps.Keys(names))
}

// addLevelComponents adds the components f names at some level, or on at every level, and
// takes out its base components.
func addLevelComponents(names map[string]bool, f levels.File) {
	for _, c := range f.On {
		names[c] = true
	}
	for _, t := range f.Levels {
		for c := range t.Components {
			names[c] = true
		}
	}
	for _, c := range f.Base {
		delete(names, c)
	}
}

// standValue is the installed value of a stand key in t: the level, or a component's stand.
func standValue(t *tree, key string) any {
	if key != "level" {
		return string(t.installed.Stand(strings.TrimPrefix(key, "components.")))
	}
	if t.installed.Level == "" {
		return nil
	}
	return t.installed.Level
}

// levelFiles are the levels.toml of packages in the packs of this binary; core without any.
func levelFiles(d Deps, packages []string) []levels.File {
	packs := d.Packs
	if packs == nil {
		packs = pack.Files
	}
	if len(packages) == 0 {
		packages = []string{"core"}
	}
	var files []levels.File
	for _, p := range packages {
		data, err := fs.ReadFile(packs, p+"/levels.toml")
		if err != nil {
			continue
		}
		if f, err := levels.Parse(data); err == nil {
			files = append(files, f)
		}
	}
	return files
}

// proposal is the proposed value of a row and its state: no proposal ("active") when the branch
// has the active value, else "local" without a PR and "pr-open", "merged" or "closed" by the
// state of the PR. A proposal to unset a key has a nil value.
func proposal(active, branch any, pr *PRInfo) (any, string) {
	if reflect.DeepEqual(active, branch) {
		return nil, "active"
	}
	if pr == nil {
		return branch, "local"
	}
	switch pr.State {
	case "OPEN":
		return branch, "pr-open"
	case "MERGED":
		return branch, "merged"
	case "CLOSED":
		return branch, "closed"
	}
	return branch, "local"
}
