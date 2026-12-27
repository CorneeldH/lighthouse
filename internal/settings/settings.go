// Package settings merges the hook registrations of the lighthouse packages into
// .claude/settings.json (spec, init punt 5), and the "language" that follows from
// the language of the project.
//
// A registration whose command points into .claude/hooks/lighthouse/ belongs to
// lighthouse; every other registration belongs to the project and keeps its place.
// A file whose shape this package does not understand is an error, never rewritten.
package settings

import (
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/packs"
)

type group struct {
	event   string
	index   int
	matcher string
	obj     *orderedjson.Object
	entries []any
}

// walk validates the hooks section of doc and returns its groups in file order.
// events is nil when doc has no "hooks" key.
func walk(doc *orderedjson.Object) (*orderedjson.Object, []*group, error) {
	hv, ok := doc.Get("hooks")
	if !ok {
		return nil, nil, nil
	}
	events, ok := hv.(*orderedjson.Object)
	if !ok {
		return nil, nil, fmt.Errorf(`.claude/settings.json: "hooks" is not an object`)
	}
	var groups []*group
	for _, event := range events.Keys() {
		gv, _ := events.Get(event)
		eventGroups, err := walkEvent(event, gv)
		if err != nil {
			return nil, nil, err
		}
		groups = append(groups, eventGroups...)
	}
	return events, groups, nil
}

// walkEvent validates the array of groups of one event.
func walkEvent(event string, gv any) ([]*group, error) {
	arr, ok := gv.([]any)
	if !ok {
		return nil, fmt.Errorf(".claude/settings.json: hooks.%s is not an array", event)
	}
	groups := make([]*group, 0, len(arr))
	for i, g := range arr {
		grp, err := walkGroup(event, i, g)
		if err != nil {
			return nil, err
		}
		groups = append(groups, grp)
	}
	return groups, nil
}

// walkGroup validates the group at index i of event: its matcher, and its hook entries.
func walkGroup(event string, i int, g any) (*group, error) {
	obj, ok := g.(*orderedjson.Object)
	if !ok {
		return nil, fmt.Errorf(".claude/settings.json: hooks.%s[%d] is not an object", event, i)
	}
	matcher, err := groupMatcher(event, i, obj)
	if err != nil {
		return nil, err
	}
	ev, _ := obj.Get("hooks")
	entries, ok := ev.([]any)
	if !ok {
		return nil, fmt.Errorf(".claude/settings.json: hooks.%s[%d].hooks is not an array", event, i)
	}
	for j, e := range entries {
		if err := checkEntry(fmt.Sprintf("hooks.%s[%d].hooks[%d]", event, i, j), e); err != nil {
			return nil, err
		}
	}
	return &group{event: event, index: i, matcher: matcher, obj: obj, entries: entries}, nil
}

// groupMatcher returns the matcher of a group, "" when it has none.
func groupMatcher(event string, i int, obj *orderedjson.Object) (string, error) {
	mv, ok := obj.Get("matcher")
	if !ok {
		return "", nil
	}
	matcher, ok := mv.(string)
	if !ok {
		return "", fmt.Errorf(".claude/settings.json: hooks.%s[%d].matcher is not a string", event, i)
	}
	return matcher, nil
}

// checkEntry validates one hook entry; where names it in the error.
func checkEntry(where string, e any) error {
	entry, ok := e.(*orderedjson.Object)
	if !ok {
		return fmt.Errorf(".claude/settings.json: %s is not an object", where)
	}
	cv, hasCmd := entry.Get("command")
	if _, isStr := cv.(string); hasCmd && !isStr {
		return fmt.Errorf(".claude/settings.json: %s.command is not a string", where)
	}
	if tv, _ := entry.Get("type"); tv == "command" && !hasCmd {
		return fmt.Errorf(".claude/settings.json: %s has type command but no command", where)
	}
	return nil
}

func command(entry any) string {
	obj, _ := entry.(*orderedjson.Object)
	if obj == nil {
		return ""
	}
	c, _ := obj.Get("command")
	s, _ := c.(string)
	return s
}

// Registrations returns every registration in doc, in file order.
func Registrations(doc *orderedjson.Object) ([]packs.Registration, error) {
	_, groups, err := walk(doc)
	if err != nil {
		return nil, err
	}
	var regs []packs.Registration
	for _, g := range groups {
		for _, e := range g.entries {
			regs = append(regs, packs.Registration{Event: g.event, Matcher: g.matcher, Entry: e.(*orderedjson.Object)})
		}
	}
	return regs, nil
}

// Commands returns the command of every command hook in doc, in file order.
func Commands(doc *orderedjson.Object) ([]string, error) {
	regs, err := Registrations(doc)
	if err != nil {
		return nil, err
	}
	var cmds []string
	for _, r := range regs {
		if c := command(r.Entry); c != "" {
			cmds = append(cmds, c)
		}
	}
	return cmds, nil
}

// Apply makes the lighthouse registrations in doc exactly want. An existing one keeps
// its place; a new one goes last in the group of its event and matcher, or in a new
// group last in its event. A lighthouse registration not in want is removed, and so is
// a group or event that becomes empty by that. Project registrations stay as they are.
func Apply(doc *orderedjson.Object, want []packs.Registration) error {
	events, groups, err := walk(doc)
	if err != nil {
		return err
	}
	pruned := pruneGroups(groups, wantedByID(want))
	dropEmptied(events, groups, pruned.emptied)
	addMissing(doc, events, want, pruned.placed)
	return nil
}

// wantedByID indexes the wanted registrations by their hook id.
func wantedByID(want []packs.Registration) map[string]packs.Registration {
	wanted := map[string]packs.Registration{}
	for _, r := range want {
		wanted[packs.HookID(r.Event, r.Matcher, command(r.Entry))] = r
	}
	return wanted
}

// pruned is what pruneGroups did: the ids of the wanted registrations that are in place, and
// the groups it left without any entry.
type pruned struct {
	placed  map[string]bool
	emptied map[*group]bool
}

// pruneGroups walks every group and keeps its project entries and its wanted lighthouse
// entries; a wanted entry is replaced by the wanted version, once. Every other lighthouse entry
// goes. The hooks array of each group is rewritten.
func pruneGroups(groups []*group, wanted map[string]packs.Registration) pruned {
	res := pruned{placed: map[string]bool{}, emptied: map[*group]bool{}}
	for _, g := range groups {
		kept, removed := pruneEntries(g, wanted, res.placed)
		g.entries = kept
		g.obj.Set("hooks", kept)
		if removed && len(kept) == 0 {
			res.emptied[g] = true
		}
	}
	return res
}

// pruneEntries returns the entries of g that stay, never nil, and whether any went.
func pruneEntries(g *group, wanted map[string]packs.Registration, placed map[string]bool) ([]any, bool) {
	kept := []any{}
	removed := false
	for _, e := range g.entries {
		c := command(e)
		if !packs.IsLighthouseCommand(c) {
			kept = append(kept, e)
			continue
		}
		id := packs.HookID(g.event, g.matcher, c)
		if r, ok := wanted[id]; ok && !placed[id] {
			kept = append(kept, r.Entry)
			placed[id] = true
			continue
		}
		removed = true
	}
	return kept, removed
}

// dropEmptied removes the emptied groups from their events, and an event that has no group left.
func dropEmptied(events *orderedjson.Object, groups []*group, emptied map[*group]bool) {
	if len(emptied) == 0 {
		return
	}
	for _, event := range events.Keys() {
		gv, _ := events.Get(event)
		arr := gv.([]any)
		var keep []any
		lost := false
		for _, g := range groups {
			if g.event != event {
				continue
			}
			if emptied[g] {
				lost = true
				continue
			}
			keep = append(keep, arr[g.index])
		}
		switch {
		case lost && len(keep) == 0:
			events.Delete(event)
		case lost:
			events.Set(event, keep)
		}
	}
}

// addMissing appends every wanted registration that is not placed yet, once, creating the
// "hooks" object of doc when it has none.
func addMissing(doc, events *orderedjson.Object, want []packs.Registration, placed map[string]bool) {
	for _, r := range want {
		id := packs.HookID(r.Event, r.Matcher, command(r.Entry))
		if placed[id] {
			continue
		}
		placed[id] = true
		if events == nil {
			events = orderedjson.NewObject()
			doc.Set("hooks", events)
		}
		appendRegistration(events, r)
	}
}

func appendRegistration(events *orderedjson.Object, r packs.Registration) {
	gv, _ := events.Get(r.Event)
	arr, _ := gv.([]any)
	for _, g := range arr {
		obj := g.(*orderedjson.Object)
		mv, _ := obj.Get("matcher")
		m, _ := mv.(string)
		if m != r.Matcher {
			continue
		}
		ev, _ := obj.Get("hooks")
		obj.Set("hooks", append(ev.([]any), r.Entry))
		return
	}
	g := orderedjson.NewObject()
	if r.Matcher != "" {
		g.Set("matcher", r.Matcher)
	}
	g.Set("hooks", []any{r.Entry})
	events.Set(r.Event, append(arr, g))
}

// allowList returns the permissions object and its allow array, validated; either is
// nil when absent.
func allowList(doc *orderedjson.Object) (*orderedjson.Object, []any, error) {
	pv, ok := doc.Get("permissions")
	if !ok {
		return nil, nil, nil
	}
	perms, ok := pv.(*orderedjson.Object)
	if !ok {
		return nil, nil, fmt.Errorf(`.claude/settings.json: "permissions" is not an object`)
	}
	av, ok := perms.Get("allow")
	if !ok {
		return perms, nil, nil
	}
	allow, ok := av.([]any)
	if !ok {
		return nil, nil, fmt.Errorf(".claude/settings.json: permissions.allow is not an array")
	}
	for i, r := range allow {
		if _, ok := r.(string); !ok {
			return nil, nil, fmt.Errorf(".claude/settings.json: permissions.allow[%d] is not a string", i)
		}
	}
	return perms, allow, nil
}

// Allow returns the rules in permissions.allow, in file order.
func Allow(doc *orderedjson.Object) ([]string, error) {
	_, allow, err := allowList(doc)
	if err != nil {
		return nil, err
	}
	rules := make([]string, 0, len(allow))
	for _, r := range allow {
		rules = append(rules, r.(string))
	}
	return rules, nil
}

// ApplyAllow adds every rule of want that permissions.allow lacks, last, and removes
// every rule of drop. Other rules keep their place. Missing "permissions" or "allow"
// are created, last in their object, only when a rule is added.
func ApplyAllow(doc *orderedjson.Object, want, drop []string) error {
	perms, allow, err := allowList(doc)
	if err != nil {
		return err
	}
	dropSet := map[string]bool{}
	for _, r := range drop {
		dropSet[r] = true
	}
	have := map[string]bool{}
	out := make([]any, 0, len(allow)+len(want))
	for _, r := range allow {
		if dropSet[r.(string)] {
			continue
		}
		have[r.(string)] = true
		out = append(out, r)
	}
	for _, r := range want {
		if !have[r] {
			have[r] = true
			out = append(out, r)
		}
	}
	if len(out) == len(allow) && len(drop) == 0 {
		return nil
	}
	if allow == nil && len(out) == 0 {
		return nil
	}
	if perms == nil {
		perms = orderedjson.NewObject()
		doc.Set("permissions", perms)
	}
	perms.Set("allow", out)
	return nil
}

// ResponseLanguage is the value of Claude Code's "language" setting for a
// project language code: "" for English or no code, where Claude keeps following
// the language of the user's message; "dutch" for "nl"; the code itself otherwise.
func ResponseLanguage(code string) string {
	switch code = strings.ToLower(strings.TrimSpace(code)); code {
	case "", "en":
		return ""
	case "nl":
		return "dutch"
	}
	return code
}

// ApplyLanguage sets the top-level "language" to want, last in doc, when doc has no
// "language" yet. A "language" that is there belongs to the project: it is never
// changed, and when it differs from want, ApplyLanguage returns it so the caller can
// warn. An empty want changes nothing.
func ApplyLanguage(doc *orderedjson.Object, want string) (kept string) {
	if want == "" {
		return ""
	}
	v, ok := doc.Get("language")
	if !ok {
		doc.Set("language", want)
		return ""
	}
	if s, isStr := v.(string); isStr && s == want {
		return ""
	}
	return fmt.Sprint(v)
}

// ApplyAutoMemory makes "autoMemoryEnabled" false in doc, last in doc when the key is
// absent. A value that is not false is the project's own choice, and the stand of
// memory-gate decides: on sets it to false (changed, kept is the old value); log leaves
// it (kept is the value, so the caller can warn); off leaves it silently (kept is nil).
func ApplyAutoMemory(doc *orderedjson.Object, stand string) (changed bool, kept any) {
	v, ok := doc.Get("autoMemoryEnabled")
	if !ok {
		doc.Set("autoMemoryEnabled", false)
		return true, nil
	}
	if b, isBool := v.(bool); isBool && !b {
		return false, nil
	}
	switch stand {
	case "on":
		doc.Set("autoMemoryEnabled", false)
		return true, v
	case "log":
		return false, v
	}
	return false, nil
}

// SuperpowersPlugin is the key of the superpowers plugin in "enabledPlugins".
const SuperpowersPlugin = "superpowers@superpowers-dev"

// ApplyPlugin turns plugin name on in the "enabledPlugins" object of doc, only when name
// is absent: an existing value (also false) is the project's own choice. The object is
// created when missing or null (last in doc when the key is new). An "enabledPlugins"
// of another type is left alone. changed reports whether doc was modified.
func ApplyPlugin(doc *orderedjson.Object, name string) (changed bool) {
	v, ok := doc.Get("enabledPlugins")
	if !ok || v == nil {
		plugins := orderedjson.NewObject()
		plugins.Set(name, true)
		doc.Set("enabledPlugins", plugins)
		return true
	}
	plugins, isObj := v.(*orderedjson.Object)
	if !isObj {
		return false
	}
	if _, has := plugins.Get(name); has {
		return false
	}
	plugins.Set(name, true)
	return true
}

// AutoModeSetupSkill is the key of Claude Code's auto-mode-setup skill in "skillOverrides".
const AutoModeSetupSkill = "auto-mode-setup"

// ApplyAutoModeSetupOff sets "skillOverrides"."auto-mode-setup" to "off", only when that key
// is absent: Claude Code then never opens the "Teach auto mode about your environment?"
// dialog, which blocks a headless run for as long as it is open. An existing value is the
// project's own choice and stays, and so does every other key under "skillOverrides". The
// object is created when missing or null (last in doc when the key is new); a
// "skillOverrides" of another type is left alone. changed reports whether doc was modified.
func ApplyAutoModeSetupOff(doc *orderedjson.Object) (changed bool) {
	v, ok := doc.Get("skillOverrides")
	if !ok || v == nil {
		overrides := orderedjson.NewObject()
		overrides.Set(AutoModeSetupSkill, "off")
		doc.Set("skillOverrides", overrides)
		return true
	}
	overrides, isObj := v.(*orderedjson.Object)
	if !isObj {
		return false
	}
	if _, has := overrides.Get(AutoModeSetupSkill); has {
		return false
	}
	overrides.Set(AutoModeSetupSkill, "off")
	return true
}
