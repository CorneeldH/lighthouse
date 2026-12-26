package initcmd

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/CorneeldH/lighthouse/internal/agentsmd"
	"github.com/CorneeldH/lighthouse/internal/manifest"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/packs"
	"github.com/CorneeldH/lighthouse/internal/reconcile"
	"github.com/CorneeldH/lighthouse/internal/settings"
)

// readFile returns the content of rel under root, and whether it exists.
func readFile(root, rel string) ([]byte, bool, error) {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// readSettings parses the settings file rel (.claude/settings.json, or settings.local.json in a
// local install); nil when it does not exist.
func readSettings(root, rel string) (*orderedjson.Object, []byte, error) {
	b, ok, err := readFile(root, rel)
	if err != nil || !ok {
		return nil, nil, err
	}
	v, err := orderedjson.Parse(b)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", rel, err)
	}
	obj, isObj := v.(*orderedjson.Object)
	if !isObj {
		return nil, nil, fmt.Errorf("%s: not a JSON object", rel)
	}
	if _, err := settings.Registrations(obj); err != nil {
		return nil, nil, err
	}
	return obj, b, nil
}

// current reads the content of every unit in desired or in the manifest, the blocks and the
// settings from the files of f.
func current(root string, f files, desired []packs.Unit, m manifest.Manifest) (map[packs.Key]reconcile.Current, error) {
	keys := map[packs.Key]bool{}
	for _, u := range desired {
		keys[u.Key()] = true
	}
	for _, e := range m.Units {
		keys[e.Key()] = true
	}
	agents, _, err := readFile(root, f.instructions())
	if err != nil {
		return nil, err
	}
	doc, _, err := readSettings(root, f.settings())
	if err != nil {
		return nil, err
	}
	allowed, hooks, err := readSettingsState(doc)
	if err != nil {
		return nil, err
	}
	out := map[packs.Key]reconcile.Current{}
	for k := range keys {
		c, err := currentUnit(root, k, agents, allowed, hooks)
		if err != nil {
			return nil, err
		}
		out[k] = c
	}
	return out, nil
}

// readSettingsState reads the lighthouse permission rules and the hook registrations of
// doc (nil: no settings.json), the hooks by id with their canonical entry.
func readSettingsState(doc *orderedjson.Object) (allowed map[string]bool, hooks map[string][]byte, err error) {
	hooks = map[string][]byte{}
	allowed = map[string]bool{}
	if doc == nil {
		return allowed, hooks, nil
	}
	rules, err := settings.Allow(doc)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range rules {
		// Only a rule in the lighthouse pattern is lighthouse's (decision 22).
		if packs.IsLighthouseRule(r) {
			allowed[r] = true
		}
	}
	regs, err := settings.Registrations(doc)
	if err != nil {
		return nil, nil, err
	}
	for _, r := range regs {
		cv, _ := r.Entry.Get("command")
		cmd, _ := cv.(string)
		if !packs.IsLighthouseCommand(cmd) {
			continue
		}
		id := packs.HookID(r.Event, r.Matcher, cmd)
		if _, seen := hooks[id]; seen {
			continue
		}
		c, err := orderedjson.Canonical(r.Entry)
		if err != nil {
			return nil, nil, err
		}
		hooks[id] = c
	}
	return allowed, hooks, nil
}

// currentUnit reads the current content of the unit k.
func currentUnit(root string, k packs.Key, agents []byte, allowed map[string]bool, hooks map[string][]byte) (reconcile.Current, error) {
	switch k.Kind {
	case packs.KindFile:
		b, ok, err := readFile(root, k.Path)
		if err != nil {
			return reconcile.Current{}, err
		}
		return reconcile.Current{Content: b, Present: ok}, nil
	case packs.KindBlock:
		body, found, err := agentsmd.Find(agents, k.ID)
		if err != nil {
			return reconcile.Current{}, err
		}
		return reconcile.Current{Content: body, Present: found}, nil
	case packs.KindHook:
		c, ok := hooks[k.ID]
		return reconcile.Current{Content: c, Present: ok}, nil
	case packs.KindPermission:
		if allowed[k.ID] {
			return reconcile.Current{Content: []byte(k.ID), Present: true}, nil
		}
	}
	return reconcile.Current{}, nil
}
