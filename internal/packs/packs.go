// Package packs turns a package directory into units: the files, the managed block in
// AGENTS.md and the hook registrations that `lighthouse init` installs.
//
// The package layout follows a Claude Code plugin (spec, decision 5):
//
//	hooks/hooks.json        hook registrations (plugin format); not copied
//	hooks/<rel>             .claude/hooks/lighthouse/<rel>
//	scripts/<rel>           .lighthouse/scripts/<rel>
//	agents/<name>.md        .claude/agents/lighthouse-<name>.md
//	skills/<name>/<rel>     .claude/skills/lighthouse-<name>/<rel> and
//	                        .agents/skills/lighthouse-<name>/<rel>
//	skills/<name>/claude/SKILL.md, skills/<name>/agents/SKILL.md
//	                        the SKILL.md of one harness only, when the two differ
//	instructions/AGENTS.md  the package's managed block in AGENTS.md
//	headings.toml           .lighthouse/headings.toml (spec, decision 8)
//	templates/pull_request_template.md
//	                        .github/pull_request_template.md
//	workflows/<name>.yml    .github/workflows/lighthouse-<name>.yml; init fills its
//	                        @@<key>@@ placeholders from the config (see Fill)
//	requires.toml           tool -> the units that need it
//	permissions.json        {"allow": [...]}: one permission unit per rule, merged into
//	                        permissions.allow of .claude/settings.json
//	detect.toml             when init proposes the package (see Detect); not copied
//	guards.toml             what each lighthouse hook guards (see Guard); not copied
//	vuln-scan.toml          what vuln-scan scans and what triggers it (see VulnScanDecl); not copied
//	levels.toml             the level of each component (see levels.File); not copied
//	lighthouse.toml.fragment
//	                        keys init adds to lighthouse.toml (see
//	                        projectconfig.ParseFragment); not copied
package packs

import (
	"bytes"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/levels"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/projectconfig"
)

// Kind is the kind of a unit.
type Kind string

// The kinds of unit (spec, Versiemarker en manifest). A permission is one rule in // lighthouse: allow-language — title of a Dutch spec section
// permissions.allow of .claude/settings.json; its ID and content are the rule.
const (
	KindFile       Kind = "file"
	KindBlock      Kind = "block"
	KindHook       Kind = "hook"
	KindPermission Kind = "permission"
)

// Key identifies a unit in a repository.
type Key struct {
	Kind Kind
	Path string
	ID   string
}

// Registration is one hook entry under an event and a matcher in .claude/settings.json.
// Matcher "" means a group without a matcher field.
type Registration struct {
	Event   string
	Matcher string
	Entry   *orderedjson.Object
}

// Unit is one thing `lighthouse init` installs, with its desired content.
type Unit struct {
	Kind    Kind
	Package string
	Path    string      // target path, slash-separated, relative to the repo root
	ID      string      // block: package name; hook: HookID(...); file: ""
	Content []byte      // file: content with marker; block: block body; hook: orderedjson.Canonical(Entry)
	Mode    fs.FileMode // file: 0o755 if Content starts with "#!", else 0o644
	Hook    *Registration
}

// Key returns the key of u.
func (u Unit) Key() Key { return Key{Kind: u.Kind, Path: u.Path, ID: u.ID} }

// Requirement is a tool and the units of a package that need it. An empty Forge
// holds for every forge; otherwise the tool is needed on that forge kind only.
type Requirement struct {
	Tool     string
	NeededBy []string
	Forge    string
}

// Contains matches when a file that one of Files names holds Text.
type Contains struct {
	Files []string `toml:"files"`
	Text  string   `toml:"text"`
}

// Detect is the rule of detect.toml: a package fits a repository when one of Files
// names a file git tracks or would track, or when a Contains rule matches. Each entry
// is a git pathspec read with glob semantics (plan M0 (c), design choice 3).
type Detect struct {
	Files    []string   `toml:"files"`
	Contains []Contains `toml:"contains"`
}

// VulnScanDecl is the rule of vuln-scan.toml (spec #615, 5.2). Lockfiles are the base-name
// patterns osv-scanner scans, Triggers the extra ones that make a push worth a scan; every
// lockfile is a trigger as well.
type VulnScanDecl struct {
	Lockfiles []string `toml:"lockfiles"`
	Triggers  []string `toml:"triggers"`
}

// Pack is a loaded package. Detect is nil without detect.toml, Config nil without
// lighthouse.toml.fragment. LabelsTemplate is templates/labels.md, nil without it; it is
// never a unit, `init --labels` seeds it on request. DirectionTemplates holds the templates of
// the direction documents by file name (DirectionTemplateNames); never units either, `init`
// seeds them only where a file is missing.
type Pack struct {
	Name               string
	Units              []Unit
	Requires           []Requirement
	Detect             *Detect
	Guards             []Guard
	Config             []projectconfig.Table
	LabelsTemplate     []byte
	GlossaryTemplate   []byte
	DirectionTemplates map[string][]byte
	Levels             levels.File   // zero (nil Levels) without levels.toml
	VulnScan           *VulnScanDecl // nil without vuln-scan.toml
}

// DirectionTemplateNames are the file names under templates/ that DirectionTemplates holds:
// the strategy, the tenets and one area.
var DirectionTemplateNames = []string{"strategy.md", "tenets.md", "area.md"}

// HookDir is where the hook scripts of every package land. A registration whose command
// points here belongs to lighthouse; any other registration belongs to the project.
const HookDir = ".claude/hooks/lighthouse/"

// Fixed install paths outside the lighthouse directories.
const (
	HeadingsPath   = ".lighthouse/headings.toml"
	PRTemplatePath = ".github/pull_request_template.md"
	// GitLabMRTemplatePath is where GitLab reads its default merge request template; init
	// places the PR template there instead of at PRTemplatePath when the forge is GitLab.
	GitLabMRTemplatePath = ".gitlab/merge_request_templates/Default.md"
	WorkflowPrefix       = ".github/workflows/lighthouse-"
)

const (
	settingsPath  = ".claude/settings.json"
	agentsMDPath  = "AGENTS.md"
	pluginHooks   = "${CLAUDE_PLUGIN_ROOT}/hooks/"
	projectHooks  = `"$CLAUDE_PROJECT_DIR"/` + HookDir
	hooksJSONPath = "hooks/hooks.json"
)

// HookID identifies a hook registration by event, matcher and command.
func HookID(event, matcher, command string) string {
	return event + "|" + matcher + "|" + command
}

// IsLighthouseCommand reports whether a hook command points into HookDir.
func IsLighthouseCommand(command string) bool {
	return strings.Contains(command, HookDir)
}

// IsLighthouseRule reports whether a permissions.allow rule is lighthouse's: it points
// into .claude/skills/lighthouse-* or HookDir (spec, decision 22). Every other rule is
// the project's, whatever the manifest says.
func IsLighthouseRule(rule string) bool {
	return strings.Contains(rule, skillDirs[0]) || strings.Contains(rule, HookDir) || binaryRule.MatchString(rule)
}

// binaryRule is a permission for the lighthouse binary itself: one subcommand, or a
// subcommand and its own subcommand (`direction refs`), never the bare binary or another
// program whose name starts with "lighthouse".
var binaryRule = regexp.MustCompile(`^Bash\(lighthouse [a-z-]+( [a-z-]+)?(:\*)?\)$`)

// installDirs are the directories a file unit may live in; agents are files named
// .claude/agents/lighthouse-<name>.md directly. No package installs into
// .lighthouse/lib/lighthouse_lib/ any more: it stays only so an older manifest that names
// a file there still reads, and init --upgrade can remove that file.
var installDirs = []string{HookDir, ".lighthouse/lib/lighthouse_lib/", ".lighthouse/scripts/"}

// skillDirs are the two harness directories a skill lands in (spec, Indeling). // lighthouse: allow-language — title of a Dutch spec section
var skillDirs = []string{".claude/skills/lighthouse-", ".agents/skills/lighthouse-"}

// InstalledGlobs are git glob pathspecs for every place lighthouse installs files into.
// A file there came from a package, so it says nothing about the project.
func InstalledGlobs() []string {
	var globs []string
	for _, dir := range installDirs {
		globs = append(globs, dir+"**")
	}
	for _, dir := range skillDirs {
		globs = append(globs, dir+"*/**")
	}
	return globs
}

// IsInstallPath reports whether p is a path lighthouse may own for a unit of kind:
// a clean relative path under a lighthouse directory, AGENTS.md for a block, and
// .claude/settings.json for a hook. A manifest is committed and may be edited in a
// PR, so every path read from it passes this check before anything is written or
// removed.
func IsInstallPath(kind Kind, p string) bool {
	if !cleanRelative(p) {
		return false
	}
	switch kind {
	case KindBlock:
		return p == agentsMDPath
	case KindHook, KindPermission:
		return p == settingsPath
	case KindFile:
		return isFileInstallPath(p)
	}
	return false
}

// cleanRelative reports whether p is a non-empty, clean, relative, slash-separated path
// without a ".." part.
func cleanRelative(p string) bool {
	if p == "" || path.IsAbs(p) || path.Clean(p) != p || strings.Contains(p, "\\") {
		return false
	}
	return !slices.Contains(strings.Split(p, "/"), "..")
}

// isFileInstallPath reports whether p is a path a file unit may live at.
func isFileInstallPath(p string) bool {
	for _, dir := range installDirs {
		if strings.HasPrefix(p, dir) && len(p) > len(dir) {
			return true
		}
	}
	if p == HeadingsPath || p == PRTemplatePath || p == GitLabMRTemplatePath || p == levels.InstalledPath {
		return true
	}
	if rest := strings.TrimPrefix(p, WorkflowPrefix); rest != p {
		return isWorkflowFile(rest)
	}
	for _, dir := range skillDirs {
		if rest := strings.TrimPrefix(p, dir); rest != p {
			name, file, ok := strings.Cut(rest, "/")
			return ok && name != "" && file != ""
		}
	}
	const agents = ".claude/agents/lighthouse-"
	return strings.HasPrefix(p, agents) && !strings.Contains(p[len(agents):], "/") && path.Ext(p) == ".md"
}

// isWorkflowFile reports whether rest, the part after WorkflowPrefix, is <name>.yml or <name>.yaml.
func isWorkflowFile(rest string) bool {
	ext := path.Ext(rest)
	return !strings.Contains(rest, "/") && len(rest) > len(ext) && (ext == ".yml" || ext == ".yaml")
}

// junk is never installed: caches the test lanes leave in the package tree.
func junk(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "__pycache__" || part == ".pytest_cache" || part == ".DS_Store" {
			return true
		}
	}
	return strings.HasSuffix(p, ".pyc")
}

// Load reads the package rooted at fsys.
func Load(fsys fs.FS, name, version string) (Pack, error) {
	l := &loader{
		fsys:    fsys,
		name:    name,
		version: version,
		p:       Pack{Name: name},
		scripts: map[string]bool{},
		skills:  map[string]*skill{},
	}
	if err := fs.WalkDir(fsys, ".", l.visit); err != nil {
		return Pack{}, err
	}
	units, err := skillUnits(l.skills, name, version)
	if err != nil {
		return Pack{}, err
	}
	l.p.Units = append(l.p.Units, units...)
	if l.hooksJSON != nil {
		hooks, err := parseHooks(name, l.hooksJSON, l.scripts)
		if err != nil {
			return Pack{}, err
		}
		l.p.Units = append(l.p.Units, hooks...)
	}
	return l.p, nil
}

// loader holds what Load collects while it walks the package.
type loader struct {
	fsys      fs.FS
	name      string
	version   string
	p         Pack
	scripts   map[string]bool
	skills    map[string]*skill
	hooksJSON []byte
}

// visit is the WalkDir callback of Load.
func (l *loader) visit(rel string, d fs.DirEntry, err error) error {
	if err != nil {
		return err
	}
	if rel == "." || junk(rel) {
		if d.IsDir() && rel != "." {
			return fs.SkipDir
		}
		return nil
	}
	top, rest, nested := strings.Cut(rel, "/")
	if d.IsDir() {
		return checkDir(l.name, top, rel)
	}
	data, err := fs.ReadFile(l.fsys, rel)
	if err != nil {
		return err
	}
	if !nested {
		return l.topFile(rel, data)
	}
	return l.nestedFile(top, rest, rel, data)
}

// checkDir accepts a directory whose first part is one a package may hold.
func checkDir(name, top, rel string) error {
	switch top {
	case "hooks", "scripts", "agents", "instructions", "skills", "templates", "workflows":
		return nil
	}
	return fmt.Errorf("package %s: unknown directory %s/", name, rel)
}

// topFile reads a file at the package root.
func (l *loader) topFile(rel string, data []byte) error {
	switch rel {
	case "requires.toml":
		reqs, err := parseRequires(data)
		if err != nil {
			return fmt.Errorf("package %s: requires.toml: %w", l.name, err)
		}
		l.p.Requires = reqs
	case "permissions.json":
		units, err := parsePermissions(l.name, data)
		if err != nil {
			return err
		}
		l.p.Units = append(l.p.Units, units...)
	case "detect.toml":
		d, err := parseDetect(data)
		if err != nil {
			return fmt.Errorf("package %s: detect.toml: %w", l.name, err)
		}
		l.p.Detect = d
	case "vuln-scan.toml":
		return l.vulnScan(data)
	case "guards.toml":
		guards, err := parseGuards(l.name, data)
		if err != nil {
			return err
		}
		l.p.Guards = guards
	case "levels.toml":
		lv, err := levels.Parse(data)
		if err != nil {
			return fmt.Errorf("package %s: %w", l.name, err)
		}
		l.p.Levels = lv
	case "lighthouse.toml.fragment":
		tables, err := projectconfig.ParseFragment(data)
		if err != nil {
			return fmt.Errorf("package %s: lighthouse.toml.fragment: %w", l.name, err)
		}
		l.p.Config = tables
	case "headings.toml":
		u, err := fileUnit(l.name, l.version, HeadingsPath, data)
		if err != nil {
			return err
		}
		l.p.Units = append(l.p.Units, u)
	default:
		return fmt.Errorf("package %s: unknown file %s", l.name, rel)
	}
	return nil
}

// nestedFile reads a file below one of the package directories: it is either collected
// whole (a skill file, hooks.json, a template, the instructions) or installed as a file unit.
func (l *loader) nestedFile(top, rest, rel string, data []byte) error {
	target, err := l.target(top, rest, rel, data)
	if err != nil || target == "" {
		return err
	}
	u, err := fileUnit(l.name, l.version, target, data)
	if err != nil {
		return err
	}
	l.p.Units = append(l.p.Units, u)
	return nil
}

// target gives the install path of a file in directory top, or "" when the file was
// collected instead.
func (l *loader) target(top, rest, rel string, data []byte) (string, error) {
	switch top {
	case "skills":
		return "", collectSkill(l.skills, l.name, rel, rest, data)
	case "hooks":
		if rel == hooksJSONPath {
			l.hooksJSON = data
			return "", nil
		}
		l.scripts[rest] = true
		return HookDir + rest, nil
	case "templates":
		return l.templateTarget(rest, rel, data)
	case "workflows":
		target := WorkflowPrefix + rest
		if !IsInstallPath(KindFile, target) {
			return "", fmt.Errorf("package %s: a workflow is workflows/<name>.yml, not %s", l.name, rel)
		}
		return target, nil
	case "scripts":
		return ".lighthouse/scripts/" + rest, nil
	case "agents":
		if strings.Contains(rest, "/") || path.Ext(rest) != ".md" {
			return "", fmt.Errorf("package %s: an agent is agents/<name>.md, not %s", l.name, rel)
		}
		return ".claude/agents/lighthouse-" + rest, nil
	case "instructions":
		return "", l.addInstructions(rest, rel, data)
	}
	return "", fmt.Errorf("package %s: unknown file %s", l.name, rel)
}

// templateTarget collects labels.md, glossary.md and a direction template, and gives the install path
// of the pull request template.
func (l *loader) templateTarget(rest, rel string, data []byte) (string, error) {
	if rest == "labels.md" {
		l.p.LabelsTemplate = data
		return "", nil
	}
	if rest == "glossary.md" {
		l.p.GlossaryTemplate = data
		return "", nil
	}
	if slices.Contains(DirectionTemplateNames, rest) {
		if l.p.DirectionTemplates == nil {
			l.p.DirectionTemplates = map[string][]byte{}
		}
		l.p.DirectionTemplates[rest] = data
		return "", nil
	}
	if rest != "pull_request_template.md" {
		return "", fmt.Errorf("package %s: templates/ holds only pull_request_template.md, labels.md, glossary.md, %s, not %s", l.name, strings.Join(DirectionTemplateNames, ", "), rel)
	}
	return PRTemplatePath, nil
}

// addInstructions adds instructions/AGENTS.md as the block of the package.
func (l *loader) addInstructions(rest, rel string, data []byte) error {
	if rest != "AGENTS.md" {
		return fmt.Errorf("package %s: instructions/ holds only AGENTS.md, not %s", l.name, rel)
	}
	body := data
	if !bytes.HasSuffix(body, []byte("\n")) {
		body = append(append([]byte{}, body...), '\n')
	}
	l.p.Units = append(l.p.Units, Unit{Kind: KindBlock, Package: l.name, Path: agentsMDPath, ID: l.name, Content: body})
	return nil
}

// fileUnit marks data for target and gives it its mode.
func fileUnit(pkg, version, target string, data []byte) (Unit, error) {
	content, err := Mark(target, data, pkg, version)
	if err != nil {
		return Unit{}, fmt.Errorf("package %s: %w", pkg, err)
	}
	mode := fs.FileMode(0o644)
	if bytes.HasPrefix(content, []byte("#!")) {
		mode = 0o755
	}
	return Unit{Kind: KindFile, Package: pkg, Path: target, Content: content, Mode: mode}, nil
}

// skill holds the files of one skills/<name>/ directory while the package is walked.
type skill struct {
	shared map[string][]byte // rel within the skill -> content, for both harnesses
	claude []byte            // claude/SKILL.md
	agents []byte            // agents/SKILL.md
}

func collectSkill(skills map[string]*skill, pkg, rel, rest string, data []byte) error {
	dir, file, ok := strings.Cut(rest, "/")
	if !ok {
		return fmt.Errorf("package %s: a skill is skills/<name>/..., not %s", pkg, rel)
	}
	s := skills[dir]
	if s == nil {
		s = &skill{shared: map[string][]byte{}}
		skills[dir] = s
	}
	switch {
	case file == "claude/SKILL.md":
		s.claude = data
	case file == "agents/SKILL.md":
		s.agents = data
	case strings.HasPrefix(file, "claude/") || strings.HasPrefix(file, "agents/"):
		return fmt.Errorf("package %s: %s: claude/ and agents/ hold only SKILL.md", pkg, rel)
	default:
		s.shared[file] = data
	}
	return nil
}

// frontmatterName returns the value of `name:` in the frontmatter of a SKILL.md.
func frontmatterName(data []byte) string {
	lines := strings.Split(string(data), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return ""
	}
	for _, line := range lines[1:] {
		line = strings.TrimRight(line, "\r")
		if line == "---" {
			break
		}
		if v, ok := strings.CutPrefix(line, "name:"); ok {
			return strings.Trim(strings.TrimSpace(v), `"'`)
		}
	}
	return ""
}

// sortedKeys returns the keys of m in order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// skillUnits checks each collected skill and maps it into both harness directories.
func skillUnits(skills map[string]*skill, pkg, version string) ([]Unit, error) {
	var units []Unit
	for _, n := range sortedKeys(skills) {
		s := skills[n]
		variants, err := skillVariants(pkg, n, s)
		if err != nil {
			return nil, err
		}
		for i, dir := range skillDirs {
			us, err := skillDirUnits(pkg, version, dir+n+"/", s, variants[i])
			if err != nil {
				return nil, err
			}
			units = append(units, us...)
		}
	}
	return units, nil
}

// skillVariants checks one skill and returns its SKILL.md for each harness, in skillDirs order.
func skillVariants(pkg, n string, s *skill) ([][]byte, error) {
	where := "skills/" + n + "/"
	shared, hasShared := s.shared["SKILL.md"]
	switch {
	case hasShared && (s.claude != nil || s.agents != nil):
		return nil, fmt.Errorf("package %s: %s: SKILL.md next to claude/ or agents/SKILL.md", pkg, where)
	case !hasShared && (s.claude == nil || s.agents == nil):
		return nil, fmt.Errorf("package %s: %s: needs SKILL.md, or both claude/SKILL.md and agents/SKILL.md", pkg, where)
	}
	variants := [][]byte{s.claude, s.agents}
	if hasShared {
		variants = [][]byte{shared, shared}
	}
	for _, v := range variants {
		if got := frontmatterName(v); got != "lighthouse-"+n {
			return nil, fmt.Errorf("package %s: %s: frontmatter name is %q, want %q", pkg, where, got, "lighthouse-"+n)
		}
	}
	return variants, nil
}

// skillDirUnits maps one skill into one harness directory base: its shared files in order,
// with skillMD for SKILL.md, and skillMD last when the skill has no shared SKILL.md.
func skillDirUnits(pkg, version, base string, s *skill, skillMD []byte) ([]Unit, error) {
	var units []Unit
	for _, rel := range sortedKeys(s.shared) {
		data := s.shared[rel]
		if rel == "SKILL.md" {
			data = skillMD
		}
		u, err := fileUnit(pkg, version, base+rel, data)
		if err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	if _, hasShared := s.shared["SKILL.md"]; !hasShared {
		u, err := fileUnit(pkg, version, base+"SKILL.md", skillMD)
		if err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, nil
}

// parsePermissions reads permissions.json: an object with only "allow", a list of
// distinct, non-empty rules.
func parsePermissions(name string, data []byte) ([]Unit, error) {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("package %s: permissions.json: %s", name, fmt.Sprintf(format, a...))
	}
	v, err := orderedjson.Parse(data)
	if err != nil {
		return nil, fail("%v", err)
	}
	obj, ok := v.(*orderedjson.Object)
	if !ok || len(obj.Keys()) != 1 || obj.Keys()[0] != "allow" {
		return nil, fail(`must be an object with only "allow"`)
	}
	av, _ := obj.Get("allow")
	rules, ok := av.([]any)
	if !ok {
		return nil, fail(`"allow" is not an array`)
	}
	seen := map[string]bool{}
	units := make([]Unit, 0, len(rules))
	for i, r := range rules {
		rule, ok := r.(string)
		if !ok || rule == "" {
			return nil, fail("allow[%d] is not a non-empty string", i)
		}
		if seen[rule] {
			return nil, fail("allow[%d] %q appears twice", i, rule)
		}
		if !IsLighthouseRule(rule) {
			return nil, fail("allow[%d] %q is not a lighthouse rule: it must point into %s* or %s, or be Bash(lighthouse <subcommand>)", i, rule, skillDirs[0], HookDir)
		}
		seen[rule] = true
		units = append(units, Unit{Kind: KindPermission, Package: name, Path: settingsPath, ID: rule, Content: []byte(rule)})
	}
	return units, nil
}

// parseDetect reads detect.toml: at least one rule, and every pathspec relative to the
// repository root, without a magic prefix of its own (init adds :(glob)).
func parseDetect(data []byte) (*Detect, error) {
	var d Detect
	md, err := toml.Decode(string(data), &d)
	if err != nil {
		return nil, err
	}
	if extra := md.Undecoded(); len(extra) > 0 {
		return nil, fmt.Errorf("unknown key %s", extra[0])
	}
	if len(d.Files) == 0 && len(d.Contains) == 0 {
		return nil, fmt.Errorf("no rule: give files or [[contains]]")
	}
	check := func(where string, specs []string) error {
		for i, s := range specs {
			bad := s == "" || strings.HasPrefix(s, "/") || strings.HasPrefix(s, ":")
			for _, part := range strings.Split(s, "/") {
				bad = bad || part == ".."
			}
			if bad {
				return fmt.Errorf("%s[%d] %q must be a pathspec relative to the repository root", where, i, s)
			}
		}
		return nil
	}
	if err := check("files", d.Files); err != nil {
		return nil, err
	}
	for i, c := range d.Contains {
		where := fmt.Sprintf("contains[%d]", i)
		if len(c.Files) == 0 || c.Text == "" {
			return nil, fmt.Errorf("%s needs files and a non-empty text", where)
		}
		if err := check(where+".files", c.Files); err != nil {
			return nil, err
		}
	}
	return &d, nil
}

// vulnScan reads vuln-scan.toml into the pack.
func (l *loader) vulnScan(data []byte) error {
	v, err := parseVulnScan(data)
	if err != nil {
		return fmt.Errorf("package %s: vuln-scan.toml: %w", l.name, err)
	}
	l.p.VulnScan = v
	return nil
}

// parseVulnScan reads vuln-scan.toml strictly: no unknown key, at least one lockfile.
func parseVulnScan(data []byte) (*VulnScanDecl, error) {
	var v VulnScanDecl
	md, err := toml.Decode(string(data), &v)
	if err != nil {
		return nil, err
	}
	if extra := md.Undecoded(); len(extra) > 0 {
		return nil, fmt.Errorf("unknown key %s", extra[0])
	}
	if len(v.Lockfiles) == 0 {
		return nil, fmt.Errorf("lockfiles is empty")
	}
	return &v, nil
}

func parseRequires(data []byte) ([]Requirement, error) {
	var raw map[string]any
	if _, err := toml.Decode(string(data), &raw); err != nil {
		return nil, err
	}
	var reqs []Requirement
	for key, v := range raw {
		if key != "forge" {
			by, err := toStrings(v)
			if err != nil {
				return nil, fmt.Errorf("requires.toml: %s: %w", key, err)
			}
			reqs = append(reqs, Requirement{Tool: key, NeededBy: by})
			continue
		}
		forged, err := forgeRequirements(v)
		if err != nil {
			return nil, err
		}
		reqs = append(reqs, forged...)
	}
	sort.Slice(reqs, func(i, j int) bool {
		if reqs[i].Tool != reqs[j].Tool {
			return reqs[i].Tool < reqs[j].Tool
		}
		return reqs[i].Forge < reqs[j].Forge
	})
	return reqs, nil
}

// forgeRequirements reads the [forge] table of requires.toml: one table per forge kind.
func forgeRequirements(v any) ([]Requirement, error) {
	kinds, ok := v.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("requires.toml: forge must be a table")
	}
	var reqs []Requirement
	for kind, tv := range kinds {
		if kind != "github" && kind != "gitlab" {
			return nil, fmt.Errorf("requires.toml: unknown forge %q", kind)
		}
		tools, ok := tv.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("requires.toml: forge.%s must be a table", kind)
		}
		for tool, tbv := range tools {
			by, err := toStrings(tbv)
			if err != nil {
				return nil, fmt.Errorf("requires.toml: forge.%s.%s: %w", kind, tool, err)
			}
			reqs = append(reqs, Requirement{Tool: tool, NeededBy: by, Forge: kind})
		}
	}
	return reqs, nil
}

func toStrings(v any) ([]string, error) {
	list, ok := v.([]any)
	if !ok {
		return nil, fmt.Errorf("want a list of strings")
	}
	out := make([]string, 0, len(list))
	for _, e := range list {
		str, ok := e.(string)
		if !ok {
			return nil, fmt.Errorf("want a list of strings")
		}
		out = append(out, str)
	}
	return out, nil
}

// parseHooks reads hooks/hooks.json in plugin format and rewrites each command from
// ${CLAUDE_PLUGIN_ROOT}/hooks/<script> to "$CLAUDE_PROJECT_DIR"/.claude/hooks/lighthouse/<script>.
func parseHooks(name string, data []byte, scripts map[string]bool) ([]Unit, error) {
	fail := func(format string, a ...any) error {
		return fmt.Errorf("package %s: %s: %s", name, hooksJSONPath, fmt.Sprintf(format, a...))
	}
	v, err := orderedjson.Parse(data)
	if err != nil {
		return nil, fail("%v", err)
	}
	root, ok := v.(*orderedjson.Object)
	if !ok {
		return nil, fail("not an object")
	}
	hooksV, _ := root.Get("hooks")
	events, ok := hooksV.(*orderedjson.Object)
	if !ok {
		return nil, fail(`"hooks" is not an object`)
	}
	var units []Unit
	for _, event := range events.Keys() {
		groupsV, _ := events.Get(event)
		groups, ok := groupsV.([]any)
		if !ok {
			return nil, fail("hooks.%s is not an array", event)
		}
		for gi, gv := range groups {
			us, err := hookGroupUnits(name, event, gi, gv, scripts, fail)
			if err != nil {
				return nil, err
			}
			units = append(units, us...)
		}
	}
	return units, nil
}

// hookGroupUnits reads one group of an event in hooks.json: an optional matcher and its entries.
func hookGroupUnits(name, event string, gi int, gv any, scripts map[string]bool, fail func(string, ...any) error) ([]Unit, error) {
	group, ok := gv.(*orderedjson.Object)
	if !ok {
		return nil, fail("hooks.%s[%d] is not an object", event, gi)
	}
	matcher := ""
	if mv, ok := group.Get("matcher"); ok {
		if matcher, ok = mv.(string); !ok {
			return nil, fail("hooks.%s[%d].matcher is not a string", event, gi)
		}
	}
	entriesV, _ := group.Get("hooks")
	entries, ok := entriesV.([]any)
	if !ok {
		return nil, fail("hooks.%s[%d].hooks is not an array", event, gi)
	}
	var units []Unit
	for hi, ev := range entries {
		u, err := hookEntryUnit(name, event, matcher, fmt.Sprintf("hooks.%s[%d].hooks[%d]", event, gi, hi), ev, scripts, fail)
		if err != nil {
			return nil, err
		}
		units = append(units, u)
	}
	return units, nil
}

// hookEntryUnit reads one entry of a group and rewrites its command; at names it in errors.
func hookEntryUnit(name, event, matcher, at string, ev any, scripts map[string]bool, fail func(string, ...any) error) (Unit, error) {
	entry, ok := ev.(*orderedjson.Object)
	if !ok {
		return Unit{}, fail("%s is not an object", at)
	}
	cv, _ := entry.Get("command")
	command, ok := cv.(string)
	if !ok || !strings.HasPrefix(command, pluginHooks) {
		return Unit{}, fail("%s.command must start with %s", at, pluginHooks)
	}
	script := strings.TrimPrefix(command, pluginHooks)
	if word, _, _ := strings.Cut(script, " "); !scripts[word] {
		return Unit{}, fail("%s runs hooks/%s, which is not in the package", at, word)
	}
	installed := projectHooks + script
	entry.Set("command", installed)
	canonical, err := orderedjson.Canonical(entry)
	if err != nil {
		return Unit{}, fail("%v", err)
	}
	return Unit{
		Kind:    KindHook,
		Package: name,
		Path:    settingsPath,
		ID:      HookID(event, matcher, installed),
		Content: canonical,
		Hook:    &Registration{Event: event, Matcher: matcher, Entry: entry},
	}, nil
}
