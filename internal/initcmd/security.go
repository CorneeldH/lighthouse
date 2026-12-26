package initcmd

import (
	"context"
	"errors"
	"fmt"
	"io"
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

// securityValueError is an unknown value in security.github: an error of init, unlike a
// lighthouse.toml that cannot be read.
type securityValueError struct{ value string }

func (e *securityValueError) Error() string {
	return fmt.Sprintf("security.github: unknown value %q; valid values are %s", e.value, strings.Join(securityValues, ", "))
}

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
			return nil, &securityValueError{value: c}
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
	unitKeep                     // an installed unit stays, with the pack content; none is added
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

// applySecurityUnit adds, keeps or drops dependencyReviewPath in desired. Under unitKeep the unit
// stays only when old(rel) finds it installed, and then with the pack content, so the drift of the
// pack still shows; it is never added and never removed.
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
			if _, ok := old(u.Path); ok {
				out = append(out, u)
			}
		}
	}
	return out
}

// securityRun is what readSecurity found: the decision, and the forge to set its settings with
// (nil when there is none).
type securityRun struct {
	decision securityDecision
	forge    forge.Forge
}

// securityFor is readSecurity of the run. A local install reads and proposes nothing: the forge
// is not its own, so no state is read, no setting is set and the dependency review unit is
// not added.
func securityFor(o Options, root, kind, repo string, names []string, lookup packs.Lookup) (securityRun, error) {
	if o.files.local {
		return securityRun{}, nil
	}
	return readSecurity(o, root, kind, repo, names, lookup)
}

// readSecurity validates security.github, reads the security state through o.SecurityForge
// when the forge is GitHub and something is chosen, decides, and writes the notes to o.Err.
// Only an unknown value in security.github is an error; a lookup that fails is a passing problem,
// as for fillWorkflows: nothing is read or proposed, and an installed unit stays.
func readSecurity(o Options, root, kind, repo string, names []string, lookup packs.Lookup) (securityRun, error) {
	var run securityRun
	choices, err := securityChoices(lookup)
	var valueErr *securityValueError
	if errors.As(err, &valueErr) {
		return run, err
	}
	if err != nil {
		run.decision = securityDecision{Unit: unitKeep, Notes: []string{fmt.Sprintf("security: security.github not readable (%v); nothing proposed", err)}}
		_, _ = fmt.Fprintln(o.Err, run.decision.Notes[0])
		return run, nil
	}
	var st *forge.SecurityState
	var readErr error
	if kind == "github" && len(choices) > 0 && repo != "" && o.SecurityForge != nil {
		run.forge = o.SecurityForge(root, repo)
	}
	if run.forge != nil {
		s, err := run.forge.Security(context.Background())
		if err != nil {
			readErr = err
		} else {
			st = &s
		}
	}
	run.decision = decideSecurity(kind, choices, names, repo, st, readErr, readWorkflows(root))
	for _, n := range run.decision.Notes {
		_, _ = fmt.Fprintln(o.Err, n)
	}
	return run, nil
}

// printSecurityBlock shows the settings init sets after approval; nothing when there are none.
func printSecurityBlock(w io.Writer, settings []securitySetting) {
	if len(settings) == 0 {
		return
	}
	_, _ = fmt.Fprintln(w, "GitHub security settings (set after approval):")
	for _, s := range settings {
		_, _ = fmt.Fprintf(w, "+ %s\n", s.Line)
	}
}

// applySecurity sets settings through f, in order, and returns how many it set. Under --yes it
// sets none: only a y a person types sets them. A failed write is a warning with the command
// that sets it by hand, never fatal; after a failed alerts write, security updates is skipped,
// since it needs alerts.
func applySecurity(o Options, f forge.Forge, settings []securitySetting) int {
	if len(settings) == 0 {
		return 0
	}
	if o.Yes {
		_, _ = fmt.Fprintln(o.Err, "security: settings not set under --yes; run lighthouse init interactively")
		return 0
	}
	set := 0
	alertsFailed := false
	for _, s := range settings {
		label, _, _ := strings.Cut(s.Line, ":")
		reason := ""
		switch {
		case f == nil:
			reason = "no forge"
		case s.Request.Feature == forge.FeatureSecurityUpdates && alertsFailed:
			reason = "needs Dependabot alerts"
		default:
			if err := f.EnableSecurity(context.Background(), s.Request); err != nil {
				reason = err.Error()
			}
		}
		if reason != "" {
			if s.Request.Feature == forge.FeatureAlerts {
				alertsFailed = true
			}
			_, _ = fmt.Fprintf(o.Err, "warning: security: %s not set (%s); run: %s\n", label, reason, s.Command)
			continue
		}
		set++
	}
	return set
}
