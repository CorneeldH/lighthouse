package initcmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/packs"
)

const dependencyReviewPath = ".github/workflows/lighthouse-dependency-review.yml"

// securityValues are the valid values of security.github, in the order of the default.
var securityValues = []string{"dependabot", "dependency-review", "codeql"}

// securityChoices reads security.github through lookup and validates it.
func securityChoices(lookup packs.Lookup) ([]string, error) {
	v, ok, err := lookup("security.github")
	if err != nil {
		return nil, err
	}
	if !ok || v == "" {
		return nil, nil
	}
	choices := strings.Split(v, "\n")
	for _, c := range choices {
		valid := false
		for _, s := range securityValues {
			valid = valid || c == s
		}
		if !valid {
			return nil, fmt.Errorf("security.github: unknown value %q; valid values are %s", c, strings.Join(securityValues, ", "))
		}
	}
	return choices, nil
}

// codeqlPackLanguages maps a pack name to its CodeQL language. A pack not listed has none.
var codeqlPackLanguages = map[string]string{
	"go":     "go",
	"node":   "javascript-typescript",
	"expo":   "javascript-typescript",
	"python": "python",
}

// codeqlLanguages maps the chosen package names to the CodeQL languages, always with "actions", sorted.
func codeqlLanguages(names []string) []string {
	set := map[string]bool{"actions": true}
	for _, n := range names {
		if l, ok := codeqlPackLanguages[n]; ok {
			set[l] = true
		}
	}
	out := make([]string, 0, len(set))
	for l := range set {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// unitPolicy is what init does with the dependency review unit.
type unitPolicy int

const (
	unitAdd    unitPolicy = iota // the pack unit is desired
	unitKeep                     // an installed unit stays as it is; none is added
	unitRemove                   // the unit is not desired; an installed one is removed
)

func (p unitPolicy) String() string {
	switch p {
	case unitAdd:
		return "unitAdd"
	case unitKeep:
		return "unitKeep"
	case unitRemove:
		return "unitRemove"
	}
	return fmt.Sprintf("unitPolicy(%d)", int(p))
}

type securitySetting struct {
	Request forge.SecurityRequest
	Line    string // "Dependabot alerts: on", shown after "+ "
	Command string // the gh api command that does it by hand
}

type securityDecision struct {
	Settings []securitySetting // in apply order: alerts, security updates, codeql
	Unit     unitPolicy        // unitAdd, unitKeep or unitRemove for dependencyReviewPath
	Notes    []string          // stderr lines, prefix "security: "
}

const privateRepoNote = "security: private repository; GitHub's dependency review and code scanning need Advanced Security here — use the scanner of each language pack"

// decideSecurity is pure: no I/O. workflows holds the workflow files under .github/workflows by
// file name with their content (readWorkflows). kind is the forge kind; st and readErr are the
// result of the forge read, both nil when there is no forge.
func decideSecurity(kind string, choices, names []string, repo string, st *forge.SecurityState, readErr error, workflows map[string]string) securityDecision {
	if len(choices) == 0 {
		return securityDecision{Unit: unitRemove}
	}
	if kind == "gitlab" {
		return securityDecision{Unit: unitRemove, Notes: []string{"security: GitHub only; nothing proposed on GitLab"}}
	}
	if kind != "github" || st == nil || readErr != nil {
		reason := "no forge or token"
		if readErr != nil {
			reason = readErr.Error()
		}
		return securityDecision{Unit: unitKeep, Notes: []string{fmt.Sprintf("security: visibility not readable (%s); nothing proposed", reason)}}
	}
	switch st.Visibility {
	case "public":
	case "private", "internal":
		return securityDecision{Unit: unitRemove, Notes: []string{privateRepoNote}}
	default:
		return securityDecision{Unit: unitKeep, Notes: []string{fmt.Sprintf("security: visibility not readable (unexpected visibility %q); nothing proposed", st.Visibility)}}
	}

	chosen := map[string]bool{}
	for _, c := range choices {
		chosen[c] = true
	}
	var d securityDecision
	d.Unit = unitRemove
	if chosen["dependency-review"] {
		d.Unit = unitAdd
		if f := workflowUsing(workflows, "actions/dependency-review-action", false); f != "" {
			d.Unit = unitRemove
			d.Notes = append(d.Notes, fmt.Sprintf("security: dependency review workflow %s found; unit not installed", f))
		}
	}
	consider := func(fs forge.FeatureState, label, endpoint string, setting securitySetting) {
		switch fs.Status {
		case forge.StatusOff:
			d.Settings = append(d.Settings, setting)
		case forge.StatusUnknown:
			d.Notes = append(d.Notes, fmt.Sprintf("security: %s state not readable (%s); run: gh api repos/%s/%s", label, fs.Reason, repo, endpoint))
		}
	}
	if chosen["dependabot"] {
		consider(st.Alerts, "Dependabot alerts", "vulnerability-alerts", securitySetting{
			Request: forge.SecurityRequest{Feature: forge.FeatureAlerts},
			Line:    "Dependabot alerts: on",
			Command: fmt.Sprintf("gh api -X PUT repos/%s/vulnerability-alerts", repo),
		})
		consider(st.SecurityUpdates, "Dependabot security updates", "automated-security-fixes", securitySetting{
			Request: forge.SecurityRequest{Feature: forge.FeatureSecurityUpdates},
			Line:    "Dependabot security updates: on",
			Command: fmt.Sprintf("gh api -X PUT repos/%s/automated-security-fixes", repo),
		})
	}
	if chosen["codeql"] && st.CodeQLState != "configured" {
		if f := workflowUsing(workflows, "github/codeql-action/analyze", true); f != "" {
			d.Notes = append(d.Notes, fmt.Sprintf("security: CodeQL workflow %s found; default setup not proposed", f))
		} else {
			languages := codeqlLanguages(names)
			cmd := fmt.Sprintf("gh api -X PATCH repos/%s/code-scanning/default-setup -f state=configured", repo)
			for _, l := range languages {
				cmd += fmt.Sprintf(" -f 'languages[]=%s'", l)
			}
			consider(st.CodeQL, "CodeQL default setup", "code-scanning/default-setup", securitySetting{
				Request: forge.SecurityRequest{Feature: forge.FeatureCodeQL, Languages: languages},
				Line:    fmt.Sprintf("CodeQL default setup: on (%s)", strings.Join(languages, ", ")),
				Command: cmd,
			})
		}
	}
	return d
}

// workflowUsing returns the first workflow file, by name, whose non-comment text names action;
// "" when none does. The installed lighthouse-* workflows count only with withLighthouse.
func workflowUsing(workflows map[string]string, action string, withLighthouse bool) string {
	files := make([]string, 0, len(workflows))
	for f := range workflows {
		files = append(files, f)
	}
	sort.Strings(files)
	for _, f := range files {
		if !withLighthouse && strings.HasPrefix(f, "lighthouse-") {
			continue
		}
		for _, line := range strings.Split(workflows[f], "\n") {
			if i := strings.Index(line, "#"); i >= 0 && (i == 0 || line[i-1] == ' ' || line[i-1] == '\t') {
				line = line[:i]
			}
			if strings.Contains(line, action) {
				return f
			}
		}
	}
	return ""
}

// readWorkflows reads every *.yml and *.yaml file directly under .github/workflows of root, by
// file name. A missing directory or an unreadable entry (a directory) is left out: the result only steers what
// init proposes.
func readWorkflows(root string) map[string]string {
	dir := filepath.Join(root, ".github", "workflows")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return map[string]string{}
	}
	out := map[string]string{}
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".yml") && !strings.HasSuffix(name, ".yaml") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			continue
		}
		out[name] = string(data)
	}
	return out
}

// applySecurityUnit adds, keeps (with the installed content: old(rel)) or drops dependencyReviewPath in desired.
func applySecurityUnit(desired []packs.Unit, p unitPolicy, old func(rel string) ([]byte, bool)) []packs.Unit {
	if p == unitAdd {
		return desired
	}
	out := desired[:0:0]
	for _, u := range desired {
		if u.Kind != packs.KindFile || u.Path != dependencyReviewPath {
			out = append(out, u)
			continue
		}
		if p == unitKeep {
			if b, ok := old(u.Path); ok {
				u.Content = b
				out = append(out, u)
			}
		}
	}
	return out
}
