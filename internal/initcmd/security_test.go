package initcmd

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/forge"
	"github.com/CorneeldH/lighthouse/internal/packs"
)

var allChoices = []string{"dependabot", "dependency-review", "codeql"}

func publicState(alerts, updates, codeql forge.FeatureStatus) *forge.SecurityState {
	st := &forge.SecurityState{
		Visibility:      "public",
		Admin:           true,
		Alerts:          forge.FeatureState{Status: alerts},
		SecurityUpdates: forge.FeatureState{Status: updates},
		CodeQL:          forge.FeatureState{Status: codeql},
		CodeQLState:     "not-configured",
	}
	if codeql == forge.StatusOn {
		st.CodeQLState = "configured"
	}
	return st
}

const privateNote = "security: private repository; GitHub's dependency review and code scanning need Advanced Security here — use the scanner of each language pack"

func TestDecideSecurity(t *testing.T) {
	off, on := forge.StatusOff, forge.StatusOn
	nonAdmin := &forge.SecurityState{Visibility: "public"}
	unknown := forge.FeatureState{Status: forge.StatusUnknown, Reason: "no admin right on the repository"}
	nonAdmin.Alerts, nonAdmin.SecurityUpdates, nonAdmin.CodeQL = unknown, unknown, unknown
	// CodeQLState alone decides: a configured default setup is the repo's own, whatever its
	// languages and whatever status the forge derived.
	configuredOther := publicState(off, off, off)
	configuredOther.CodeQLState = "configured"
	private := &forge.SecurityState{Visibility: "private", Admin: true}
	internal := &forge.SecurityState{Visibility: "internal", Admin: true}
	codeqlWorkflow := map[string]string{
		"ci.yml": "jobs:\n  a:\n    steps:\n      - uses: github/codeql-action/analyze@abc # v3\n",
	}
	ownReview := map[string]string{
		"review.yml": "steps:\n  - uses: actions/dependency-review-action@abc # v4\n",
	}
	installedReview := map[string]string{
		"lighthouse-dependency-review.yml": "steps:\n  - uses: actions/dependency-review-action@abc # v4\n",
	}
	commentedCodeQL := map[string]string{
		"ci.yml": "# - uses: github/codeql-action/analyze@abc\n",
	}

	tests := []struct {
		name      string
		kind      string
		choices   []string
		st        *forge.SecurityState
		readErr   error
		workflows map[string]string
		lines     []string
		requests  []forge.SecurityRequest
		unit      unitPolicy
		notes     []string
	}{
		{
			name: "public, all off", kind: "github", choices: allChoices, st: publicState(off, off, off),
			lines: []string{"Dependabot alerts: on", "Dependabot security updates: on",
				"CodeQL default setup: on (actions, go, javascript-typescript)"},
			requests: []forge.SecurityRequest{{Feature: forge.FeatureAlerts}, {Feature: forge.FeatureSecurityUpdates},
				{Feature: forge.FeatureCodeQL, Languages: []string{"actions", "go", "javascript-typescript"}}},
			unit: unitAdd,
		},
		{
			name: "public, all on", kind: "github", choices: allChoices, st: publicState(on, on, on),
			unit: unitAdd,
		},
		{
			name: "public, only alerts off", kind: "github", choices: allChoices, st: publicState(off, on, on),
			lines:    []string{"Dependabot alerts: on"},
			requests: []forge.SecurityRequest{{Feature: forge.FeatureAlerts}},
			unit:     unitAdd,
		},
		{
			name: "only codeql chosen", kind: "github", choices: []string{"codeql"}, st: publicState(off, off, off),
			lines: []string{"CodeQL default setup: on (actions, go, javascript-typescript)"},
			requests: []forge.SecurityRequest{
				{Feature: forge.FeatureCodeQL, Languages: []string{"actions", "go", "javascript-typescript"}}},
			unit: unitRemove,
		},
		{
			name: "only dependency-review chosen", kind: "github", choices: []string{"dependency-review"},
			st: publicState(off, off, off), unit: unitAdd,
		},
		{
			name: "no admin: every state unknown", kind: "github", choices: allChoices, st: nonAdmin,
			unit: unitAdd,
			notes: []string{
				"security: Dependabot alerts state not readable (no admin right on the repository); run: gh api repos/o/r/vulnerability-alerts",
				"security: Dependabot security updates state not readable (no admin right on the repository); run: gh api repos/o/r/automated-security-fixes",
				"security: CodeQL default setup state not readable (no admin right on the repository); run: gh api repos/o/r/code-scanning/default-setup",
			},
		},
		{
			name: "default setup configured with other languages", kind: "github", choices: allChoices,
			st:    configuredOther,
			lines: []string{"Dependabot alerts: on", "Dependabot security updates: on"},
			requests: []forge.SecurityRequest{{Feature: forge.FeatureAlerts},
				{Feature: forge.FeatureSecurityUpdates}},
			unit: unitAdd,
		},
		{
			name: "own CodeQL workflow", kind: "github", choices: []string{"codeql"}, st: publicState(off, off, off),
			workflows: codeqlWorkflow, unit: unitRemove,
			notes: []string{"security: CodeQL workflow ci.yml found; default setup not proposed"},
		},
		{
			name: "lighthouse CodeQL workflow counts too", kind: "github", choices: []string{"codeql"},
			st: publicState(off, off, off), unit: unitRemove,
			workflows: map[string]string{"lighthouse-codeql.yml": "      - uses: github/codeql-action/analyze@abc\n"},
			notes:     []string{"security: CodeQL workflow lighthouse-codeql.yml found; default setup not proposed"},
		},
		{
			name: "CodeQL in a comment only", kind: "github", choices: []string{"codeql"}, st: publicState(off, off, off),
			workflows: commentedCodeQL, unit: unitRemove,
			lines: []string{"CodeQL default setup: on (actions, go, javascript-typescript)"},
			requests: []forge.SecurityRequest{
				{Feature: forge.FeatureCodeQL, Languages: []string{"actions", "go", "javascript-typescript"}}},
		},
		{
			name: "own dependency review workflow", kind: "github", choices: []string{"dependency-review"},
			st: publicState(off, off, off), workflows: ownReview, unit: unitRemove,
			notes: []string{"security: dependency review workflow review.yml found; unit not installed"},
		},
		{
			name: "installed lighthouse unit is not an own workflow", kind: "github", choices: []string{"dependency-review"},
			st: publicState(off, off, off), workflows: installedReview, unit: unitAdd,
		},
		{
			name: "private", kind: "github", choices: allChoices, st: private, unit: unitRemove,
			notes: []string{privateNote},
		},
		{
			name: "internal", kind: "github", choices: allChoices, st: internal, unit: unitRemove,
			notes: []string{privateNote},
		},
		{
			name: "unexpected visibility", kind: "github", choices: allChoices,
			st: &forge.SecurityState{Visibility: "weird", Admin: true}, unit: unitKeep,
			notes: []string{`security: visibility not readable (unexpected visibility "weird"); nothing proposed`},
		},
		{
			name: "read failed", kind: "github", choices: allChoices, readErr: errors.New("HTTP 502"),
			unit:  unitKeep,
			notes: []string{"security: visibility not readable (HTTP 502); nothing proposed"},
		},
		{
			name: "no forge", kind: "github", choices: allChoices, unit: unitKeep,
			notes: []string{"security: visibility not readable (no forge or token); nothing proposed"},
		},
		{
			name: "forge kind not set", kind: "", choices: allChoices, unit: unitKeep,
			notes: []string{"security: visibility not readable (no forge or token); nothing proposed"},
		},
		{
			name: "gitlab", kind: "gitlab", choices: allChoices, readErr: forge.ErrNotSupported, unit: unitRemove,
			notes: []string{"security: GitHub only; nothing proposed on GitLab"},
		},
		{
			name: "nothing chosen", kind: "github", choices: nil, st: publicState(off, off, off), unit: unitRemove,
		},
		{
			name: "nothing chosen on gitlab", kind: "gitlab", choices: nil, unit: unitRemove,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			d := decideSecurity(tc.kind, tc.choices, []string{"core", "go", "node"}, "o/r", tc.st, tc.readErr, tc.workflows)
			var lines []string
			var requests []forge.SecurityRequest
			for _, s := range d.Settings {
				lines = append(lines, s.Line)
				requests = append(requests, s.Request)
			}
			if !reflect.DeepEqual(lines, tc.lines) {
				t.Errorf("lines = %q, want %q", lines, tc.lines)
			}
			if !reflect.DeepEqual(requests, tc.requests) {
				t.Errorf("requests = %v, want %v", requests, tc.requests)
			}
			if d.Unit != tc.unit {
				t.Errorf("unit = %v, want %v", d.Unit, tc.unit)
			}
			if !reflect.DeepEqual(d.Notes, tc.notes) {
				t.Errorf("notes = %q, want %q", d.Notes, tc.notes)
			}
		})
	}
}

func TestDecideSecurityCommands(t *testing.T) {
	off := forge.StatusOff
	d := decideSecurity("github", allChoices, []string{"core", "go"}, "o/r", publicState(off, off, off), nil, nil)
	got := make([]string, 0, len(d.Settings))
	for _, s := range d.Settings {
		got = append(got, s.Command)
	}
	want := []string{
		"gh api -X PUT repos/o/r/vulnerability-alerts",
		"gh api -X PUT repos/o/r/automated-security-fixes",
		"gh api -X PATCH repos/o/r/code-scanning/default-setup -f state=configured -f 'languages[]=actions' -f 'languages[]=go'",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("commands = %q, want %q", got, want)
	}
}

func TestCodeqlLanguages(t *testing.T) {
	tests := []struct {
		names []string
		want  []string
	}{
		{[]string{"core", "go", "node", "expo", "python", "shell", "powershell"},
			[]string{"actions", "go", "javascript-typescript", "python"}},
		{[]string{"core"}, []string{"actions"}},
		{nil, []string{"actions"}},
		{[]string{"python", "expo"}, []string{"actions", "javascript-typescript", "python"}},
	}
	for _, tc := range tests {
		if got := codeqlLanguages(tc.names); !reflect.DeepEqual(got, tc.want) {
			t.Errorf("codeqlLanguages(%q) = %q, want %q", tc.names, got, tc.want)
		}
	}
}

func mapLookup(values map[string]string) packs.Lookup {
	return func(key string) (string, bool, error) {
		v, ok := values[key]
		return v, ok, nil
	}
}

func TestSecurityChoices(t *testing.T) {
	tests := []struct {
		name   string
		lookup packs.Lookup
		want   []string
	}{
		{"default list", mapLookup(map[string]string{"security.github": "dependabot\ndependency-review\ncodeql"}), allChoices},
		{"one value", mapLookup(map[string]string{"security.github": "codeql"}), []string{"codeql"}},
		{"empty list", mapLookup(map[string]string{"security.github": ""}), nil},
		{"not set", mapLookup(map[string]string{}), nil},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := securityChoices(tc.lookup)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %q, want %q", got, tc.want)
			}
		})
	}
}

func TestSecurityChoicesRejectsUnknownValue(t *testing.T) {
	_, err := securityChoices(mapLookup(map[string]string{"security.github": "dependabot\nsnyk"}))
	if err == nil {
		t.Fatal("want an error for an unknown value")
	}
	for _, s := range []string{"snyk", "dependabot, dependency-review, codeql"} {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("error %q lacks %q", err, s)
		}
	}
}

func TestSecurityChoicesPassesLookupError(t *testing.T) {
	boom := errors.New("broken toml")
	_, err := securityChoices(func(string) (string, bool, error) { return "", false, boom })
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
}

func reviewUnits() []packs.Unit {
	return []packs.Unit{
		{Kind: packs.KindFile, Package: "core", Path: ".github/workflows/lighthouse-ci.yml", Content: []byte("ci\n")},
		{Kind: packs.KindFile, Package: "core", Path: dependencyReviewPath, Content: []byte("new\n")},
	}
}

func unitContent(units []packs.Unit, rel string) (string, bool) {
	for _, u := range units {
		if u.Path == rel {
			return string(u.Content), true
		}
	}
	return "", false
}

func TestApplySecurityUnit(t *testing.T) {
	installed := func(rel string) ([]byte, bool) {
		if rel == dependencyReviewPath {
			return []byte("old\n"), true
		}
		return nil, false
	}
	none := func(string) ([]byte, bool) { return nil, false }
	tests := []struct {
		name    string
		policy  unitPolicy
		old     func(string) ([]byte, bool)
		want    string
		present bool
	}{
		{"add takes the pack content", unitAdd, installed, "new\n", true},
		{"remove drops it", unitRemove, installed, "", false},
		{"keep without an installed unit drops it", unitKeep, none, "", false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := applySecurityUnit(reviewUnits(), tc.policy, tc.old)
			content, present := unitContent(got, dependencyReviewPath)
			if present != tc.present || content != tc.want {
				t.Fatalf("unit = %q (present %v), want %q (present %v)", content, present, tc.want, tc.present)
			}
			if _, ok := unitContent(got, ".github/workflows/lighthouse-ci.yml"); !ok {
				t.Fatal("another unit was dropped")
			}
		})
	}
}

// An installed unit stays under unitKeep with the pack content, not the installed one, so a
// run without a readable visibility still shows the drift of the pack.
func TestApplySecurityUnitKeepFollowsPackContent(t *testing.T) {
	got := applySecurityUnit(reviewUnits(), unitKeep, func(rel string) ([]byte, bool) {
		if rel == dependencyReviewPath {
			return []byte("old\n"), true
		}
		return nil, false
	})
	content, ok := unitContent(got, dependencyReviewPath)
	if !ok || content != "new\n" {
		t.Fatalf("unit = %q (present %v), want the pack content", content, ok)
	}
	if len(got) != 2 {
		t.Fatalf("got %d units, want 2", len(got))
	}
}

func TestReadWorkflows(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, ".github", "workflows")
	if err := os.MkdirAll(filepath.Join(dir, "dir.yml"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		"ci.yml":                           "ci",
		"release.yaml":                     "release",
		"lighthouse-dependency-review.yml": "review",
		"notes.md":                         "not a workflow",
		"dir.yml/deep.yml":                 "not directly in the workflows directory",
	} {
		if err := os.WriteFile(filepath.Join(dir, filepath.FromSlash(name)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	got := readWorkflows(root)
	want := map[string]string{"ci.yml": "ci", "release.yaml": "release", "lighthouse-dependency-review.yml": "review"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if got := readWorkflows(t.TempDir()); len(got) != 0 {
		t.Fatalf("without a workflows directory: got %v, want none", got)
	}
}
