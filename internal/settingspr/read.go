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
	s := Settings{Repo: repo.Slug, Rows: host}
	if d.Status != nil {
		if c, ok := d.Status.Get(repo.Slug); ok {
			s.CheckedAt, s.Branch.PR = c.CheckedAt, c.PR
			s.Branch.PackOK, s.Branch.PackReason = c.PackOK, c.PackReason
		}
	}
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
	var proposed *tree
	if r.branch, err = r.localBranch(); err != nil {
		s.Reason = err.Error()
		return s, nil
	}
	if r.branch != "" {
		if proposed, err = r.treeAt("refs/heads/" + r.branch); err != nil {
			return Settings{}, err
		}
		s.Branch.Exists, s.Branch.Name = true, r.branch
		if s.Branch.Ahead, err = r.ahead(); err != nil {
			return Settings{}, err
		}
	}
	if live {
		if err := r.readLive(d, repo, &s); err != nil {
			return Settings{}, err
		}
	}
	s.Available = true
	rows := append(projectRows(active, proposed, s.Branch.PR), standRows(d, active, proposed, s.Branch.PR)...)
	s.Rows = append(rows, host...)
	return s, nil
}

// readLive asks the forge for the PR of the round and runs the pack proof unless the lock is
// held, then notes both in the status cache.
func (r *round) readLive(d Deps, repo Repo, s *Settings) error {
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
	for _, pr := range prs {
		if s.Branch.PR == nil || pr.Number > s.Branch.PR.Number {
			s.Branch.PR = &PRInfo{Number: pr.Number, State: pr.State, URL: pr.URL}
		}
	}
	lock, err := flock.TryLock(r.loc.lock)
	switch {
	case errors.Is(err, flock.ErrHeld):
	case err != nil:
		return err
	default:
		proofErr := packProof(d, repo, r)
		if proofErr != nil {
			err = r.restore()
		}
		_ = flock.Release(lock)
		if err != nil {
			return err
		}
		s.Branch.PackOK, s.Branch.PackReason = proofErr == nil, ""
		if proofErr != nil {
			s.Branch.PackReason = proofErr.Error()
		}
	}
	d.Status.update(repo.Slug, func(c *Cached) { c.PR, c.CheckedAt = s.Branch.PR, s.CheckedAt })
	return nil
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
	for _, key := range leaves(active.doc, "") {
		add(key)
	}
	if proposed != nil {
		for _, key := range leaves(proposed.doc, "") {
			add(key)
		}
	}
	var rows []Row
	for _, key := range slices.Sorted(maps.Keys(keys)) {
		kind, editable, reason, cli, choices := classify(LayerProject, key, config.KindOf(key))
		row := Row{Layer: LayerProject, Key: key, Kind: kind, Editable: editable, Reason: reason, CLI: cli, Choices: choices}
		row.Active = lookup(active.doc, key)
		if proposed != nil {
			row.Proposed, row.State = proposal(row.Active, lookup(proposed.doc, key), pr)
		} else {
			row.State = "active"
		}
		rows = append(rows, row)
	}
	return rows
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
	names := map[string]bool{}
	for _, f := range levelFiles(d, active.packages) {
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
	for _, t := range []*tree{active, proposed} {
		if t != nil {
			for c := range t.installed.Components {
				names[c] = true
			}
		}
	}
	value := func(t *tree, key string) any {
		if key == "level" {
			if t.installed.Level == "" {
				return nil
			}
			return t.installed.Level
		}
		return string(t.installed.Stand(strings.TrimPrefix(key, "components.")))
	}
	keys := []string{"level"}
	for _, name := range slices.Sorted(maps.Keys(names)) {
		keys = append(keys, "components."+name)
	}
	rows := make([]Row, 0, len(keys))
	for _, key := range keys {
		kind, editable, reason, cli, choices := classify(LayerStand, key, config.KindOf(key))
		row := Row{Layer: LayerStand, Key: key, Kind: kind, Editable: editable, Reason: reason, CLI: cli, Choices: choices}
		row.Active, row.State = value(active, key), "active"
		if proposed != nil {
			row.Proposed, row.State = proposal(row.Active, value(proposed, key), pr)
		}
		rows = append(rows, row)
	}
	return rows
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
