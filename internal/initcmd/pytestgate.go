package initcmd

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

// uvRunPytest matches `uv run pytest` as a command of its own inside [test_gate] command. A
// command that brings pytest itself (`uv run --with pytest pytest`, `uv run --group test pytest`)
// does not match: its author chose how pytest gets there.
var uvRunPytest = regexp.MustCompile(`(?:^|[\s;&|(])uv\s+run\s+pytest(?:\s|$)`)

// pyprojectDeps is the part of pyproject.toml that says what `uv run` installs.
type pyprojectDeps struct {
	Project struct {
		Name                 string              `toml:"name"`
		Dependencies         []string            `toml:"dependencies"`
		OptionalDependencies map[string][]string `toml:"optional-dependencies"`
	} `toml:"project"`
	DependencyGroups map[string][]any `toml:"dependency-groups"`
	Tool             struct {
		UV struct {
			DevDependencies []string `toml:"dev-dependencies"`
			DefaultGroups   any      `toml:"default-groups"`
			Workspace       any      `toml:"workspace"`
		} `toml:"uv"`
	} `toml:"tool"`
}

// warnPytestGate warns, never blocks, when command runs `uv run pytest` but pyproject.toml in root
// does not give `uv run` a pytest to start: the gate then fails at every commit, whatever the code
// does. It says nothing without a pyproject.toml, and nothing for a uv workspace root, whose members
// may carry pytest in ways this check does not follow.
func warnPytestGate(w io.Writer, root, command string) {
	if !uvRunPytest.MatchString(command) {
		return
	}
	data, err := os.ReadFile(filepath.Join(root, "pyproject.toml"))
	if errors.Is(err, fs.ErrNotExist) {
		return
	}
	var p pyprojectDeps
	if err == nil {
		_, err = toml.Decode(string(data), &p)
	}
	if err != nil {
		_, _ = fmt.Fprintf(w, "warning: lighthouse.toml: [test_gate] command runs `uv run pytest`: COULD NOT CHECK whether pyproject.toml declares pytest: %v\n", err)
		return
	}
	if p.Tool.UV.Workspace != nil {
		return
	}
	const head = "warning: lighthouse.toml: [test_gate] command runs `uv run pytest`, but pyproject.toml "
	groups := p.groups()
	defaults := p.defaultGroups(groups)
	if p.brings(p.Project.Dependencies) {
		return
	}
	for _, g := range defaults {
		if p.brings(groups[g]) {
			return
		}
	}
	if g := p.firstBringing(groups); g != "" {
		_, _ = fmt.Fprintf(w, "%shas pytest only in dependency group %s, which `uv run` does not install by default, so the test gate fails at every commit. Set a command such as `uv run --group %s pytest -q`, or add %s to [tool.uv] default-groups\n", head, g, g, g)
		return
	}
	if e := p.firstBringing(p.Project.OptionalDependencies); e != "" {
		_, _ = fmt.Fprintf(w, "%shas pytest only in extra %s, which `uv run` does not install by default, so the test gate fails at every commit. Set a command such as `uv run --extra %s pytest -q`\n", head, e, e)
		return
	}
	runner := ""
	for _, r := range []struct{ file, tool string }{{"noxfile.py", "nox"}, {"tox.ini", "tox"}} {
		if _, err := os.Stat(filepath.Join(root, r.file)); err == nil {
			runner = fmt.Sprintf(" (%s suggests the tests run through %s, which installs pytest itself)", r.file, r.tool)
			break
		}
	}
	_, _ = fmt.Fprintf(w, "%sdoes not declare pytest%s, so the test gate fails at every commit. Add it with `uv add --dev pytest`, or set a command that brings it, such as `uv run --with pytest pytest -q`\n", head, runner)
}

// groups returns every dependency group with its requirement strings, includes resolved: an
// {include-group = "x"} entry adds the requirements of group x. [tool.uv] dev-dependencies belong
// to the dev group, as uv reads them.
func (p pyprojectDeps) groups() map[string][]string {
	out := map[string][]string{}
	var resolve func(name string, seen map[string]bool) []string
	resolve = func(name string, seen map[string]bool) []string {
		if seen[name] {
			return nil
		}
		seen[name] = true
		var reqs []string
		for _, e := range p.DependencyGroups[name] {
			switch v := e.(type) {
			case string:
				reqs = append(reqs, v)
			case map[string]any:
				if inc, ok := v["include-group"].(string); ok {
					reqs = append(reqs, resolve(inc, seen)...)
				}
			}
		}
		return reqs
	}
	for name := range p.DependencyGroups {
		out[name] = resolve(name, map[string]bool{})
	}
	if len(p.Tool.UV.DevDependencies) > 0 {
		out["dev"] = append(out["dev"], p.Tool.UV.DevDependencies...)
	}
	return out
}

// defaultGroups returns the groups `uv run` installs without a flag: [tool.uv] default-groups, a
// list or "all", and ["dev"] when it is not set.
func (p pyprojectDeps) defaultGroups(groups map[string][]string) []string {
	switch v := p.Tool.UV.DefaultGroups.(type) {
	case nil:
		return []string{"dev"}
	case string:
		if v == "all" {
			names := make([]string, 0, len(groups))
			for g := range groups {
				names = append(names, g)
			}
			return names
		}
		return nil
	case []any:
		var names []string
		for _, e := range v {
			if s, ok := e.(string); ok {
				names = append(names, s)
			}
		}
		return names
	}
	return nil
}

// firstBringing returns, in name order, the first key whose requirements bring pytest; "" when
// none does.
func (p pyprojectDeps) firstBringing(m map[string][]string) string {
	names := make([]string, 0, len(m))
	for k := range m {
		names = append(names, k)
	}
	sort.Strings(names)
	for _, k := range names {
		if p.brings(m[k]) {
			return k
		}
	}
	return ""
}

var (
	reqHead  = regexp.MustCompile(`^\s*([A-Za-z0-9][A-Za-z0-9._-]*)\s*(?:\[([^\]]*)\])?`)
	nameSeps = regexp.MustCompile(`[-_.]+`)
)

// normName is the PEP 503 normalised form of a package or extra name.
func normName(s string) string {
	return nameSeps.ReplaceAllString(strings.ToLower(strings.TrimSpace(s)), "-")
}

// brings says whether installing reqs puts pytest in the environment: a requirement on pytest
// itself (`PyTest[toml]>=8 ; marker`), on a pytest plugin (`pytest-cov`), which depends on pytest,
// or on the project itself with an extra that brings it (`myproj[test]`).
func (p pyprojectDeps) brings(reqs []string) bool {
	return p.bringsSeen(reqs, map[string]bool{})
}

func (p pyprojectDeps) bringsSeen(reqs []string, seen map[string]bool) bool {
	self := normName(p.Project.Name)
	for _, r := range reqs {
		m := reqHead.FindStringSubmatch(r)
		if m == nil {
			continue
		}
		name := normName(m[1])
		if name == "pytest" || strings.HasPrefix(name, "pytest-") {
			return true
		}
		if self == "" || name != self || m[2] == "" {
			continue
		}
		for _, extra := range strings.Split(m[2], ",") {
			e := normName(extra)
			if seen[e] {
				continue
			}
			seen[e] = true
			for k, deps := range p.Project.OptionalDependencies {
				if normName(k) == e && p.bringsSeen(deps, seen) {
					return true
				}
			}
		}
	}
	return false
}
