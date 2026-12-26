package lintcheck

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

// NodeChecker checks the linter of a Node root (Expo included): eslint or Biome. For each linter
// that is present: an exact version in devDependencies, a config file in the root (eslint: one
// that makes a choice) and a CI step that runs it in the root after an install from the lockfile.
// A root with neither gets the eslint findings plus a proposal for Biome. Node has no floor.
type NodeChecker struct{}

const (
	nodeRootDir  = "."
	eslintLinter = "eslint"
	biomeLinter  = "biome"
	biomePackage = "@biomejs/biome"
)

// eslintConfigFiles are the config files the check accepts in a Node root, flat config first.
var eslintConfigFiles = []string{
	"eslint.config.js", "eslint.config.mjs", "eslint.config.cjs", "eslint.config.ts",
	"eslint.config.mts", "eslint.config.cts",
	".eslintrc.js", ".eslintrc.cjs", ".eslintrc.yaml", ".eslintrc.yml", ".eslintrc.json", ".eslintrc",
}

// biomeConfigFiles are the config files the check accepts for Biome in a Node root.
var biomeConfigFiles = []string{"biome.json", "biome.jsonc"}

// Check implements Checker. dir is the Node root, relative to the repo root.
func (NodeChecker) Check(dir string, env Env) ([]Finding, []string, error) {
	dir = path.Clean(filepath.ToSlash(dir))
	pkg, err := readPackageJSON(env.Root, dir)
	if err != nil {
		return nil, nil, err
	}
	steps, err := Steps(env.Root, env.ForgeKind)
	if err != nil {
		return nil, nil, err
	}
	eslintCfg, err := findConfig(env.Root, dir, eslintConfigFiles)
	if err != nil {
		return nil, nil, err
	}
	biomeCfg, err := findConfig(env.Root, dir, biomeConfigFiles)
	if err != nil {
		return nil, nil, err
	}
	_, eslintPin := pkg.DevDependencies[eslintLinter]
	_, biomePin := pkg.DevDependencies[biomePackage]
	hasEslint := eslintPin || eslintCfg != ""
	hasBiome := biomePin || biomeCfg != ""

	var findings []Finding
	var wired []string
	if hasEslint || !hasBiome {
		f, err := checkESLint(dir, env, pkg, steps, eslintCfg)
		if err != nil {
			return nil, nil, err
		}
		findings = append(findings, f...)
		if len(f) == 0 {
			wired = append(wired, eslintLinter)
		}
	}
	if hasBiome {
		f, err := checkBiome(dir, env, pkg, steps, biomeCfg)
		if err != nil {
			return nil, nil, err
		}
		findings = append(findings, f...)
		if len(f) == 0 {
			wired = append(wired, biomeLinter)
		}
	} else if !hasEslint {
		findings = append(findings, Finding{
			File: path.Join(dir, "package.json"), Linter: biomeLinter,
			Msg: "no linter found; lighthouse proposes Biome (" + biomePackage + ", " + biomeConfigFiles[0] + ", a CI step)",
		})
	}
	return findings, wired, nil
}

// nodeScripts gives the scripts of the package.json in a directory, for `npm run <script>`.
func nodeScripts(root string) func(d string) map[string]string {
	return func(d string) map[string]string {
		p, err := readPackageJSON(root, d)
		if err != nil {
			return nil
		}
		return p.Scripts
	}
}

// rootCalls returns the calls of linter in dir; only a call in this root lints it, and the
// lockfile install is part of the verdict (Unpinned).
func rootCalls(dir, linter string, env Env, steps []Step, cfgNarrows func(d, cfgPath string) bool) []Call {
	var calls []Call
	for _, c := range Calls(steps, linter, nodeScripts(env.Root), nil, cfgNarrows) {
		if c.Dir == dir {
			calls = append(calls, c)
		}
	}
	return calls
}

// ciFinding is the finding for a root without a valid call of linter, if there is none.
func ciFinding(dir, linter string, env Env, calls []Call) []Finding {
	c, ok := wiredCall(calls, linter)
	if ok {
		return nil
	}
	if c.Verdict == NotFound && dir != "." {
		c.Reason += " in " + dir // several Node roots: name the one without a step
	}
	return []Finding{callFinding(c, env.ForgeKind)}
}

// checkESLint checks the eslint pin, config (cfgFile, "" when missing) and CI step of a root.
func checkESLint(dir string, env Env, pkg packageJSON, steps []Step, cfgFile string) ([]Finding, error) {
	var findings []Finding
	add := func(file, msg string) {
		findings = append(findings, Finding{File: file, Linter: eslintLinter, Msg: msg})
	}

	pkgFile := path.Join(dir, "package.json")
	if v, ok := pkg.DevDependencies[eslintLinter]; !ok {
		add(pkgFile, "pin missing in devDependencies")
	} else if !ExactVersion(v) {
		add(pkgFile, "devDependencies eslint "+v+" is not an exact version")
	}

	if cfgFile == "" {
		add(path.Join(dir, eslintConfigFiles[0]), "config missing")
	} else if choice, err := eslintConfigChoice(env.Root, cfgFile); err != nil {
		return nil, err
	} else if !choice {
		add(cfgFile, "config makes no choice (no rules, extends or preset)")
	}

	cfgNarrows := func(d, cfgPath string) bool {
		choice, err := eslintConfigChoice(env.Root, path.Join(d, cfgPath))
		return err != nil || !choice
	}
	return append(findings, ciFinding(dir, eslintLinter, env, rootCalls(dir, eslintLinter, env, steps, cfgNarrows))...), nil
}

// checkBiome checks the Biome pin, config (cfgFile, "" when missing) and CI step of a root. The
// config needs no choice: Biome's recommended rules apply without one.
func checkBiome(dir string, env Env, pkg packageJSON, steps []Step, cfgFile string) ([]Finding, error) {
	var findings []Finding
	add := func(file, msg string) {
		findings = append(findings, Finding{File: file, Linter: biomeLinter, Msg: msg})
	}

	pkgFile := path.Join(dir, "package.json")
	if v, ok := pkg.DevDependencies[biomePackage]; !ok {
		add(pkgFile, "pin missing in devDependencies")
	} else if !ExactVersion(v) {
		add(pkgFile, "devDependencies "+biomePackage+" "+v+" is not an exact version")
	}
	if cfgFile == "" {
		add(path.Join(dir, biomeConfigFiles[0]), "config missing")
	}

	// --config-path names a directory or file: only the root's own config keeps the check valid
	cfgNarrows := func(d, cfgPath string) bool {
		p := path.Clean(cfgPath)
		if p == nodeRootDir {
			return false
		}
		return path.Dir(p) != nodeRootDir || !contains(biomeConfigFiles, p)
	}
	return append(findings, ciFinding(dir, biomeLinter, env, rootCalls(dir, biomeLinter, env, steps, cfgNarrows))...), nil
}

// packageJSON is the part of a package.json the check reads.
type packageJSON struct {
	Scripts         map[string]string `json:"scripts"`
	DevDependencies map[string]string `json:"devDependencies"`
}

// readPackageJSON reads the package.json in dir; a missing or invalid file is an UncheckedError.
func readPackageJSON(root, dir string) (packageJSON, error) {
	rel := path.Join(dir, "package.json")
	var p packageJSON
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return p, UncheckedError(fmt.Sprintf("cannot read %s: %v", rel, err))
	}
	if err := json.Unmarshal(data, &p); err != nil {
		return p, UncheckedError(fmt.Sprintf("cannot read %s: %v", rel, err))
	}
	return p, nil
}

// exactVersionPattern is a full version without a range: 10.13.0, 1.0.0-rc.1, 1.2.3+build.5.
var exactVersionPattern = regexp.MustCompile(`^\d+\.\d+\.\d+(?:-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$`)

// ExactVersion reports whether a dependency version names one version: no ^, ~, range, tag,
// alias or path.
func ExactVersion(v string) bool { return exactVersionPattern.MatchString(v) }

// findConfig returns the first of names that exists in dir (repo-relative), "" when there is none.
func findConfig(root, dir string, names []string) (string, error) {
	for _, name := range names {
		rel := path.Join(dir, name)
		if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel))); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return "", UncheckedError(fmt.Sprintf("cannot read %s: %v", rel, err))
		}
		return rel, nil
	}
	return "", nil
}

var (
	hashComment = regexp.MustCompile(`(?m)(^|\s)#.*$`)
	// eslintChoice are the textual signs of a choice: a rules key, extends, a shared config
	// (configs.) or a preset package (eslint-config-…, eslint-config-expo included).
	eslintChoice = []*regexp.Regexp{
		regexp.MustCompile(`(?:^|[^\w$.-])["']?rules["']?\s*:`),
		regexp.MustCompile(`\bextends\b`),
		regexp.MustCompile(`\bconfigs\.`),
		regexp.MustCompile(`eslint-config-`),
	}
)

// eslintConfigChoice reports whether the config file rel (repo-relative) shows a sign of a choice
// outside comments. It does not parse JavaScript: a flat config chooses a preset in too many ways.
// A file that cannot be read is an UncheckedError.
func eslintConfigChoice(root, rel string) (bool, error) {
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return false, UncheckedError(fmt.Sprintf("cannot read %s: %v", rel, err))
	}
	text := stripJSComments(string(data))
	switch path.Ext(rel) {
	case ".yaml", ".yml", "":
		text = hashComment.ReplaceAllString(text, "$1")
	}
	for _, re := range eslintChoice {
		if re.MatchString(text) {
			return true, nil
		}
	}
	return false, nil
}

// stripJSComments drops /* */ and // comments outside quoted strings ('…', "…") and template
// literals (`…`), so a glob such as '**/*.js' or a URL in a string is no comment. A comment
// keeps its newlines, an unterminated one runs to the end.
func stripJSComments(src string) string {
	var b strings.Builder
	for i := 0; i < len(src); {
		c := src[i]
		switch {
		case c == '\'' || c == '"' || c == '`':
			j := i + 1
			for j < len(src) && src[j] != c {
				if src[j] == '\\' {
					j++
				}
				j++
			}
			if j < len(src) {
				j++ // the closing quote
			}
			if j > len(src) {
				j = len(src)
			}
			b.WriteString(src[i:j])
			i = j
		case strings.HasPrefix(src[i:], "/*"):
			end := strings.Index(src[i+2:], "*/")
			if end < 0 {
				return b.String()
			}
			b.WriteString(strings.Repeat("\n", strings.Count(src[i:i+2+end], "\n")))
			i += 2 + end + 2
		case strings.HasPrefix(src[i:], "//"):
			end := strings.IndexByte(src[i:], '\n')
			if end < 0 {
				return b.String()
			}
			i += end
		default:
			b.WriteByte(c)
			i++
		}
	}
	return b.String()
}
