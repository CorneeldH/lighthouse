// Package architecture generates and checks the architecture docs: one system doc and one doc
// per area, whose code-derived parts come from the code itself.
package architecture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"go/doc"
	"go/parser"
	"go/token"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
	"gopkg.in/yaml.v3"
)

// Config is the part of lighthouse.toml this package reads.
type Config struct {
	Dir      string   // [paths] architecture, slash-separated, relative to root; "" means off
	AreasDir string   // [paths] areas
	Repo     string   // [forge] repo, "owner/name"; "" when unset
	Retired  []string // [paths] retired: directories where no tracked file may exist, relative to root
}

// Package is one Go package of the module.
type Package struct {
	Dir       string   // relative to root, slash-separated: "internal/dispatch"
	Doc       string   // synopsis of the package comment; "" when there is none
	Imports   []string // Dirs of non-test imports inside the module, sorted, deduplicated
	FirstFile string   // first Go file (GoFiles, else TestGoFiles, else XTestGoFiles), relative
}

// Skill is one skill directory of a pack.
type Skill struct {
	Dir    string // "pack/core/skills/start-issue"
	Source string // SKILL.md that carries the description; "" when neither form exists
	Doc    string // synopsis of the description; "" when missing
}

// Repo is what the docs are derived from and checked against.
type Repo struct {
	Root     string
	Config   Config
	Areas    []string  // names of the *.md in AreasDir, sorted
	Packages []Package // sorted by Dir
	Skills   []Skill   // sorted by Dir
	Tracked  []string  // git ls-files, sorted
}

// ReadConfig reads [paths] architecture, areas and retired and [forge] repo; a missing lighthouse.toml is an empty
// config, an unparsable one an error.
func ReadConfig(root string) (Config, error) {
	var raw struct {
		Paths struct {
			Architecture string   `toml:"architecture"`
			Areas        string   `toml:"areas"`
			Retired      []string `toml:"retired"`
		} `toml:"paths"`
		Forge struct {
			Repo string `toml:"repo"`
		} `toml:"forge"`
	}
	if _, err := toml.DecodeFile(filepath.Join(root, "lighthouse.toml"), &raw); err != nil && !errors.Is(err, os.ErrNotExist) {
		return Config{}, err
	}
	cfg := Config{Dir: raw.Paths.Architecture, AreasDir: raw.Paths.Areas, Repo: raw.Forge.Repo, Retired: raw.Paths.Retired}
	if err := cfg.validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// validate rejects a configured directory that is absolute or does not stay inside the repo.
func (c Config) validate() error {
	paths := []struct{ key, p string }{{"architecture", c.Dir}, {"areas", c.AreasDir}}
	for _, p := range c.Retired {
		paths = append(paths, struct{ key, p string }{"retired", p})
	}
	for _, kp := range paths {
		key, p := kp.key, kp.p
		if p == "" {
			continue
		}
		q := normRetired(p)
		if path.IsAbs(q) || filepath.IsAbs(p) || q == "." || q == ".." || strings.HasPrefix(q, "../") {
			return fmt.Errorf("[paths] %s = %q must be a relative path inside the repository", key, p)
		}
	}
	return nil
}

// Load fills Repo; every error means COULD NOT CHECK. Call only with Config.Dir set.
func Load(root string, cfg Config) (*Repo, error) {
	r := &Repo{Root: root, Config: cfg}
	if err := cfg.validate(); err != nil {
		return nil, err
	}
	var err error
	if r.Areas, err = readAreas(root, cfg); err != nil {
		return nil, err
	}
	if r.Tracked, err = gitTracked(root); err != nil {
		return nil, err
	}
	if r.Packages, err = listPackages(root, r.Tracked); err != nil {
		return nil, err
	}
	if r.Skills, err = listSkills(root, r.Tracked); err != nil {
		return nil, err
	}
	return r, nil
}

// HasPath is whether git tracks p as a file, or tracks a file under p ("p/" allowed).
func (r *Repo) HasPath(p string) bool {
	p = strings.TrimSuffix(p, "/")
	if p == "" {
		return false
	}
	i := sort.SearchStrings(r.Tracked, p)
	if i < len(r.Tracked) && r.Tracked[i] == p {
		return true
	}
	prefix := p + "/"
	for _, t := range r.Tracked {
		if strings.HasPrefix(t, prefix) {
			return true
		}
	}
	return false
}

// readAreas lists the area names: the .md files of cfg.AreasDir, or without it those of cfg.Dir
// minus README.md and factory.md. A missing cfg.Dir is an empty list, as in ReadDocs.
func readAreas(root string, cfg Config) ([]string, error) {
	dir, fallback := cfg.AreasDir, false
	if dir == "" {
		dir, fallback = cfg.Dir, true
	}
	entries, err := os.ReadDir(filepath.Join(root, filepath.FromSlash(dir)))
	if err != nil {
		if fallback && errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("read areas dir: %w", err)
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		if fallback && notAreaDoc(root, dir, e.Name()) {
			continue
		}
		out = append(out, strings.TrimSuffix(e.Name(), ".md"))
	}
	sort.Strings(out)
	return out, nil
}

func gitTracked(root string) ([]string, error) {
	cmd := exec.Command("git", "-C", root, "ls-files", "-z")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("git ls-files: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var out []string
	for _, f := range strings.Split(stdout.String(), "\x00") {
		if f != "" {
			out = append(out, f)
		}
	}
	sort.Strings(out)
	return out, nil
}

type goPackage struct {
	ImportPath   string
	Doc          string
	Dir          string
	GoFiles      []string
	TestGoFiles  []string
	XTestGoFiles []string
	Imports      []string
	Module       *struct{ Path string }
}

const goModFile = "go.mod"

// listPackages lists the Go packages of the module at root; a repo whose git tracks no go.mod
// has none, and go is not run.
func listPackages(root string, tracked []string) ([]Package, error) {
	if i := sort.SearchStrings(tracked, goModFile); i >= len(tracked) || tracked[i] != goModFile {
		return nil, nil
	}
	raw, err := runGoList(root)
	if err != nil || len(raw) == 0 {
		return nil, err
	}
	if raw[0].Module == nil {
		return nil, errors.New("go list: package without module")
	}
	mod := raw[0].Module.Path
	rel := func(importPath string) (string, bool) {
		if importPath == mod {
			return ".", true
		}
		return strings.CutPrefix(importPath, mod+"/")
	}
	var out []Package
	for _, p := range raw {
		if dir, ok := rel(p.ImportPath); ok {
			out = append(out, toPackage(p, dir, rel))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

// runGoList runs go list over the module at root and decodes its JSON stream.
func runGoList(root string) ([]goPackage, error) {
	cmd := exec.Command("go", "list", "-tags", "e2e", "-json", "./...")
	cmd.Dir = root
	cmd.Env = append(os.Environ(), "GOOS=linux")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		return nil, fmt.Errorf("go list: %w: %s", err, strings.TrimSpace(stderr.String()))
	}
	var raw []goPackage
	dec := json.NewDecoder(&stdout)
	for {
		var p goPackage
		if err := dec.Decode(&p); err != nil {
			if errors.Is(err, io.EOF) {
				return raw, nil
			}
			return nil, fmt.Errorf("go list gave output that is not JSON: %w", err)
		}
		raw = append(raw, p)
	}
}

// toPackage turns one go list entry into a Package; rel maps an import path to a repo dir.
func toPackage(p goPackage, dir string, rel func(string) (string, bool)) Package {
	pkg := Package{Dir: dir, Doc: p.Doc}
	seen := map[string]bool{}
	for _, imp := range p.Imports {
		if d, ok := rel(imp); ok && !seen[d] {
			seen[d] = true
			pkg.Imports = append(pkg.Imports, d)
		}
	}
	sort.Strings(pkg.Imports)
	switch {
	case len(p.GoFiles) > 0:
		pkg.FirstFile = path.Join(dir, p.GoFiles[0])
	case len(p.TestGoFiles) > 0:
		pkg.FirstFile = path.Join(dir, p.TestGoFiles[0])
	case len(p.XTestGoFiles) > 0:
		pkg.FirstFile = path.Join(dir, p.XTestGoFiles[0])
	}
	if pkg.Doc == "" && len(p.GoFiles) == 0 {
		pkg.Doc = testFileDoc(p)
	}
	return pkg
}

// testFileDoc is the synopsis of the first package comment in the test files of a test-only
// package; go list leaves .Doc empty for it.
func testFileDoc(p goPackage) string {
	files := append(append([]string{}, p.TestGoFiles...), p.XTestGoFiles...)
	for _, name := range files {
		f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(p.Dir, name), nil, parser.PackageClauseOnly|parser.ParseComments)
		if err == nil && f.Doc != nil {
			return new(doc.Package).Synopsis(f.Doc.Text())
		}
	}
	return ""
}

func listSkills(root string, tracked []string) ([]Skill, error) {
	set := map[string]bool{}
	for _, t := range tracked {
		set[t] = true
	}
	dirs := map[string]bool{}
	for _, t := range tracked {
		parts := strings.Split(t, "/")
		if len(parts) >= 5 && parts[0] == "pack" && parts[2] == "skills" {
			dirs[strings.Join(parts[:4], "/")] = true
		}
	}
	var out []Skill
	for dir := range dirs {
		s := Skill{Dir: dir}
		switch {
		case set[dir+"/SKILL.md"]:
			s.Source = dir + "/SKILL.md"
		case set[dir+"/claude/SKILL.md"] && set[dir+"/agents/SKILL.md"]:
			s.Source = dir + "/claude/SKILL.md"
		}
		if s.Source != "" {
			desc, err := skillDescription(filepath.Join(root, filepath.FromSlash(s.Source)))
			if err != nil {
				return nil, fmt.Errorf("%s: %w", s.Source, err)
			}
			s.Doc = new(doc.Package).Synopsis(desc)
		}
		out = append(out, s)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Dir < out[j].Dir })
	return out, nil
}

func skillDescription(file string) (string, error) {
	data, err := os.ReadFile(file)
	if err != nil {
		return "", err
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	rest, ok := strings.CutPrefix(text, "---\n")
	if !ok {
		return "", nil
	}
	front, _, ok := strings.Cut(rest, "\n---")
	if !ok {
		return "", errors.New("front matter is not closed")
	}
	var fm struct {
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &fm); err != nil {
		return "", fmt.Errorf("front matter: %w", err)
	}
	return strings.TrimSpace(fm.Description), nil
}

// normRetired is the one normalisation of a [paths] entry, shared by validate and the retired-directory check.
func normRetired(p string) string {
	return path.Clean(filepath.ToSlash(p))
}

// notAreaDoc is whether the doc <root>/<dir>/<name> is README.md, factory.md or a part doc.
func notAreaDoc(root, dir, name string) bool {
	return name == "README.md" || name == factoryFile || isPartFile(root, dir, name)
}

// isPartFile is whether the doc <root>/<dir>/<name> is a part doc; a doc that cannot be read or parsed is
// not (ReadDocs reports it).
func isPartFile(root, dir, name string) bool {
	b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(dir), name))
	if err != nil {
		return false
	}
	d, err := ParseDoc(name, b)
	return err == nil && d.IsPart()
}
