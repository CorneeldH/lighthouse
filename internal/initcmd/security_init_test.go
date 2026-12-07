package initcmd

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// fakeSecurityForge reports state (or readErr) and records each EnableSecurity call; failOn
// makes the write of that feature fail. A method it does not define panics on the nil
// embedded interface.
type fakeSecurityForge struct {
	forge.Forge
	state   forge.SecurityState
	readErr error
	failOn  map[forge.SecurityFeature]error
	reads   int
	enabled []forge.SecurityRequest
}

func (f *fakeSecurityForge) Security(context.Context) (forge.SecurityState, error) {
	f.reads++
	return f.state, f.readErr
}

func (f *fakeSecurityForge) EnableSecurity(_ context.Context, r forge.SecurityRequest) error {
	f.enabled = append(f.enabled, r)
	return f.failOn[r.Feature]
}

func (f *fakeSecurityForge) features() []forge.SecurityFeature {
	var out []forge.SecurityFeature
	for _, r := range f.enabled {
		out = append(out, r.Feature)
	}
	return out
}

func securityState(visibility string, alerts, updates, codeql forge.FeatureStatus) forge.SecurityState {
	st := forge.SecurityState{
		Visibility:      visibility,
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

// opener records the repos SecurityForge was opened with.
type opener struct{ repos []string }

// withSecurityForge makes init open f (nil means no forge or token) and records the repo.
func withSecurityForge(f *fakeSecurityForge, op *opener) func(*Options) {
	return func(o *Options) {
		o.SecurityForge = func(_, repo string) forge.Forge {
			if op != nil {
				op.repos = append(op.repos, repo)
			}
			if f == nil {
				return nil
			}
			return f
		}
	}
}

// reviewPacks are the test packs with the dependency review unit.
func reviewPacks(o *Options) {
	m := testPacks()
	m["core/workflows/dependency-review.yml"] = &fstest.MapFile{Data: []byte("name: Dependency review\n")}
	o.Packs = m
}

// securityRepo is a fresh repository whose origin is the GitHub repo o/r.
func securityRepo(t *testing.T) string {
	t.Helper()
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://github.com/o/r.git")
	return root
}

const (
	blockHead   = "GitHub security settings (set after approval):\n"
	threeLines  = "+ Dependabot alerts: on\n+ Dependabot security updates: on\n+ CodeQL default setup: on (actions)\n"
	question    = "Apply these changes? [y/N]"
	underYes    = "security: settings not set under --yes; run lighthouse init interactively"
	visibleNote = "security: visibility not readable"
)

var (
	off, on = forge.StatusOff, forge.StatusOn
	unknown = forge.StatusUnknown
)

func TestSecurityInitProposalOnStdoutAndSetAfterYes(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	op := &opener{}
	r := run(t, root, "y\n", all(reviewPacks, withSecurityForge(f, op)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	block := strings.Index(r.out, blockHead+threeLines)
	ask := strings.Index(r.out, question)
	if block < 0 || ask < block {
		t.Fatalf("block missing or not before the question:\n%s", r.out)
	}
	for _, want := range []string{"Wrote ", "Set 3 setting(s).\n"} {
		if !strings.Contains(r.out[ask:], want) {
			t.Errorf("stdout lacks %q after the question:\n%s", want, r.out)
		}
	}
	want := []forge.SecurityFeature{forge.FeatureAlerts, forge.FeatureSecurityUpdates, forge.FeatureCodeQL}
	if got := f.features(); !slices.Equal(got, want) {
		t.Fatalf("EnableSecurity calls %v, want %v", got, want)
	}
	// An empty language list would send languages:null; init always passes them.
	if got := f.enabled[2].Languages; !slices.Equal(got, []string{"actions"}) {
		t.Errorf("codeql languages %v", got)
	}
	if !slices.Equal(op.repos, []string{"o/r"}) {
		t.Errorf("forge opened for %v, want [o/r]", op.repos)
	}
	if !exists(root, dependencyReviewPath) {
		t.Error("dependency review unit not written")
	}
}

func TestSecurityInitAnswerNoSetsNothing(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	before := snapshot(t, root)
	r := run(t, root, "N\n", all(reviewPacks, withSecurityForge(f, nil)))
	if r.code != 1 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if len(f.enabled) != 0 {
		t.Errorf("EnableSecurity called: %v", f.features())
	}
	if !strings.Contains(r.out, blockHead) {
		t.Errorf("no block:\n%s", r.out)
	}
	if !sameSnapshot(before, snapshot(t, root)) {
		t.Error("a declined run wrote files")
	}
}

// initAllOn installs the files with a forge whose settings are all on: nothing to set.
func initAllOn(t *testing.T, root string) {
	t.Helper()
	f := &fakeSecurityForge{state: securityState("public", on, on, on)}
	mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, nil)))
	if len(f.enabled) != 0 {
		t.Fatalf("EnableSecurity called with everything on: %v", f.features())
	}
}

func TestSecurityInitOnlySettingsStillAsksOnce(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	f := &fakeSecurityForge{state: securityState("public", on, off, on)}
	r := run(t, root, "y\n", all(reviewPacks, upgrade, withSecurityForge(f, nil)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	want := blockHead + "+ Dependabot security updates: on\n" + question + " Set 1 setting(s).\n"
	if r.out != want {
		t.Fatalf("stdout = %q, want %q", r.out, want)
	}
	if got := f.features(); !slices.Equal(got, []forge.SecurityFeature{forge.FeatureSecurityUpdates}) {
		t.Fatalf("EnableSecurity calls %v", got)
	}
}

func TestSecurityInitNothingToDoIsNoChanges(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	f := &fakeSecurityForge{state: securityState("public", on, on, on)}
	r := mustRun(t, root, all(reviewPacks, upgrade, withSecurityForge(f, nil)))
	if r.out != "No changes.\n" {
		t.Fatalf("stdout = %q", r.out)
	}
	if strings.Contains(r.err, "security:") {
		t.Errorf("stderr has a security line: %q", r.err)
	}
}

func TestSecurityInitYesWritesFilesButSetsNoSetting(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	r := mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, nil)))
	if len(f.enabled) != 0 {
		t.Fatalf("EnableSecurity called under --yes: %v", f.features())
	}
	if !strings.Contains(r.out, blockHead+threeLines) || strings.Contains(r.out, "Set ") {
		t.Errorf("stdout:\n%s", r.out)
	}
	if !strings.Contains(r.err, underYes) {
		t.Errorf("stderr lacks the --yes line: %q", r.err)
	}
	if !exists(root, dependencyReviewPath) {
		t.Error("files not written under --yes")
	}
}

func TestSecurityInitYesWithNothingToSetSaysNothing(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	f := &fakeSecurityForge{state: securityState("public", on, on, on)}
	r := mustRun(t, root, all(reviewPacks, upgrade, yes, withSecurityForge(f, nil)))
	if strings.Contains(r.err, underYes) {
		t.Errorf("--yes line without a setting: %q", r.err)
	}
}

func TestSecurityInitAlertsFailureSkipsSecurityUpdates(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{
		state:  securityState("public", off, off, off),
		failOn: map[forge.SecurityFeature]error{forge.FeatureAlerts: errors.New("HTTP 403")},
	}
	r := run(t, root, "y\n", all(reviewPacks, withSecurityForge(f, nil)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	want := []forge.SecurityFeature{forge.FeatureAlerts, forge.FeatureCodeQL}
	if got := f.features(); !slices.Equal(got, want) {
		t.Fatalf("EnableSecurity calls %v, want %v", got, want)
	}
	if !strings.Contains(r.err, "warning: security: Dependabot alerts not set (HTTP 403); run: gh api -X PUT repos/o/r/vulnerability-alerts\n") {
		t.Errorf("stderr: %q", r.err)
	}
	if !strings.Contains(r.err, "warning: security: Dependabot security updates not set (needs Dependabot alerts); run: gh api -X PUT repos/o/r/automated-security-fixes\n") {
		t.Errorf("stderr lacks the skipped line: %q", r.err)
	}
	if !strings.Contains(r.out, "Set 1 setting(s).\n") {
		t.Errorf("stdout: %q", r.out)
	}
}

// A failing write of security updates or CodeQL does not stop the next one.
func TestSecurityInitOtherFailureGoesOn(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{
		state:  securityState("public", off, off, off),
		failOn: map[forge.SecurityFeature]error{forge.FeatureSecurityUpdates: errors.New("HTTP 422")},
	}
	r := run(t, root, "y\n", all(reviewPacks, withSecurityForge(f, nil)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	want := []forge.SecurityFeature{forge.FeatureAlerts, forge.FeatureSecurityUpdates, forge.FeatureCodeQL}
	if got := f.features(); !slices.Equal(got, want) {
		t.Fatalf("EnableSecurity calls %v, want %v", got, want)
	}
	if !strings.Contains(r.out, "Set 2 setting(s).\n") {
		t.Errorf("stdout: %q", r.out)
	}
}

func TestSecurityInitNoAdminProposesNothing(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	st := forge.SecurityState{Visibility: "public"}
	u := forge.FeatureState{Status: unknown, Reason: "no admin right on the repository"}
	st.Alerts, st.SecurityUpdates, st.CodeQL = u, u, u
	f := &fakeSecurityForge{state: st}
	r := mustRun(t, root, all(reviewPacks, upgrade, withSecurityForge(f, nil)))
	if r.out != "No changes.\n" {
		t.Fatalf("stdout = %q", r.out)
	}
	for _, endpoint := range []string{"vulnerability-alerts", "automated-security-fixes", "code-scanning/default-setup"} {
		if !strings.Contains(r.err, "state not readable (no admin right on the repository); run: gh api repos/o/r/"+endpoint+"\n") {
			t.Errorf("stderr lacks the %s line: %q", endpoint, r.err)
		}
	}
	if !exists(root, dependencyReviewPath) {
		t.Error("unit removed")
	}
}

func TestSecurityInitPrivateRemovesInstalledUnit(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	f := &fakeSecurityForge{state: securityState("private", off, off, off)}
	r := mustRun(t, root, all(reviewPacks, upgrade, yes, withSecurityForge(f, nil)))
	if exists(root, dependencyReviewPath) {
		t.Error("unit stays in a private repository")
	}
	if len(f.enabled) != 0 || strings.Contains(r.out, blockHead) {
		t.Errorf("settings proposed in a private repository:\n%s", r.out)
	}
	if !strings.Contains(r.err, privateNote+"\n") {
		t.Errorf("stderr: %q", r.err)
	}
}

func TestSecurityInitReadFailureKeepsInstalledUnit(t *testing.T) {
	cases := []struct {
		name string
		f    *fakeSecurityForge
		why  string
	}{
		{"read fails", &fakeSecurityForge{readErr: errors.New("HTTP 502")}, "HTTP 502"},
		{"no forge or token", nil, "no forge or token"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := securityRepo(t)
			initAllOn(t, root)
			r := mustRun(t, root, all(reviewPacks, upgrade, withSecurityForge(c.f, nil)))
			if r.out != "No changes.\n" || !exists(root, dependencyReviewPath) {
				t.Fatalf("unit not kept: stdout %q", r.out)
			}
			if !strings.Contains(r.err, visibleNote+" ("+c.why+"); nothing proposed\n") {
				t.Errorf("stderr: %q", r.err)
			}
		})
	}
}

// Without a readable visibility a new unit is not added.
func TestSecurityInitReadFailureAddsNoUnit(t *testing.T) {
	root := securityRepo(t)
	f := &fakeSecurityForge{readErr: errors.New("HTTP 502")}
	mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, nil)))
	if exists(root, dependencyReviewPath) {
		t.Error("unit added with an unreadable visibility")
	}
}

func TestSecurityInitOptOutNeverReadsForge(t *testing.T) {
	root := securityRepo(t)
	write(t, root, "lighthouse.toml", "[security]\ngithub = []\n")
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	op := &opener{}
	r := mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, op)))
	if f.reads != 0 || len(op.repos) != 0 {
		t.Errorf("forge read with security.github = []: reads %d, opened %v", f.reads, op.repos)
	}
	if strings.Contains(r.err, "security:") || strings.Contains(r.out, blockHead) {
		t.Errorf("security output with security.github = []:\n%s\n%s", r.out, r.err)
	}
	if exists(root, dependencyReviewPath) {
		t.Error("unit written with security.github = []")
	}
}

func TestSecurityInitOnlyCodeQLChosen(t *testing.T) {
	root := securityRepo(t)
	write(t, root, "lighthouse.toml", "[security]\ngithub = [\"codeql\"]\n")
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	r := run(t, root, "y\n", all(reviewPacks, withSecurityForge(f, nil)))
	if r.code != 0 {
		t.Fatalf("rc %d\n%s\n%s", r.code, r.out, r.err)
	}
	if !strings.Contains(r.out, blockHead+"+ CodeQL default setup: on (actions)\n"+question) {
		t.Errorf("stdout:\n%s", r.out)
	}
	if got := f.features(); !slices.Equal(got, []forge.SecurityFeature{forge.FeatureCodeQL}) {
		t.Errorf("EnableSecurity calls %v", got)
	}
	if exists(root, dependencyReviewPath) {
		t.Error("unit written without dependency-review")
	}
}

func TestSecurityInitUnknownChoiceFails(t *testing.T) {
	root := securityRepo(t)
	write(t, root, "lighthouse.toml", "[security]\ngithub = [\"sast\"]\n")
	r := run(t, root, "", all(reviewPacks, yes, withSecurityForge(nil, nil)))
	if r.code != 1 || !strings.Contains(r.err, "dependabot, dependency-review, codeql") {
		t.Fatalf("rc %d\n%s", r.code, r.err)
	}
}

func TestSecurityInitGitLabNoRead(t *testing.T) {
	root := newRepo(t)
	gitIn(t, root, "remote", "add", "origin", "https://gitlab.com/o/r.git")
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	op := &opener{}
	r := mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, op)))
	if f.reads != 0 || len(op.repos) != 0 {
		t.Errorf("forge read on GitLab: reads %d, opened %v", f.reads, op.repos)
	}
	if n := strings.Count(r.err, "security:"); n != 1 || !strings.Contains(r.err, "security: GitHub only; nothing proposed on GitLab\n") {
		t.Errorf("stderr has %d security lines: %q", n, r.err)
	}
}

// Without a known forge kind there is no read, and the no-forge line.
func TestSecurityInitNoRemoteNoRead(t *testing.T) {
	root := newRepo(t)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	op := &opener{}
	r := mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, op)))
	if f.reads != 0 || len(op.repos) != 0 {
		t.Errorf("forge read without a forge kind: reads %d, opened %v", f.reads, op.repos)
	}
	if !strings.Contains(r.err, visibleNote+" (no forge or token); nothing proposed\n") {
		t.Errorf("stderr: %q", r.err)
	}
}

// The configured forge.repo wins over the remote's.
func TestSecurityInitUsesConfiguredRepo(t *testing.T) {
	root := securityRepo(t)
	write(t, root, "lighthouse.toml", "[forge]\nkind = \"github\"\nrepo = \"a/b\"\n")
	f := &fakeSecurityForge{state: securityState("public", on, on, on)}
	op := &opener{}
	mustRun(t, root, all(reviewPacks, yes, withSecurityForge(f, op)))
	if !slices.Equal(op.repos, []string{"a/b"}) || f.reads != 1 {
		t.Errorf("opened %v, reads %d", op.repos, f.reads)
	}
}

// A lighthouse.toml that cannot be read is a passing problem, as for the workflows: the
// installed unit stays, nothing is read or proposed, and init goes on.
func TestSecurityInitLookupErrorKeepsUnit(t *testing.T) {
	root := securityRepo(t)
	initAllOn(t, root)
	f := &fakeSecurityForge{state: securityState("public", off, off, off)}
	r := mustRun(t, root, all(reviewPacks, upgrade, withSecurityForge(f, nil), func(o *Options) {
		o.Lookup = func(string) (string, bool, error) { return "", false, errors.New("lighthouse.toml: broken") }
	}))
	if r.out != "No changes.\n" || !exists(root, dependencyReviewPath) || f.reads != 0 {
		t.Fatalf("stdout %q, unit kept %v, reads %d", r.out, exists(root, dependencyReviewPath), f.reads)
	}
	if !strings.Contains(r.err, "security: security.github not readable (lighthouse.toml: broken); nothing proposed\n") {
		t.Errorf("stderr: %q", r.err)
	}
}

// A GitHub kind without a repo opens no forge.
func TestSecurityInitNoRepoNoRead(t *testing.T) {
	root := newRepo(t)
	write(t, root, "lighthouse.toml", "[forge]\nkind = \"github\"\n")
	op := &opener{}
	r := mustRun(t, root, all(reviewPacks, yes, withSecurityForge(nil, op)))
	if len(op.repos) != 0 {
		t.Errorf("forge opened for %v", op.repos)
	}
	if !strings.Contains(r.err, visibleNote+" (no forge or token); nothing proposed\n") {
		t.Errorf("stderr: %q", r.err)
	}
}

// Without a readable visibility an installed unit stays and follows the pack: a changed pack
// content shows up as an update, so a tokenless run still sees drift.
func TestSecurityInitReadFailureUpdatesInstalledUnit(t *testing.T) {
	cases := []struct {
		name string
		f    *fakeSecurityForge
	}{
		{"read fails", &fakeSecurityForge{readErr: errors.New("HTTP 502")}},
		{"no forge or token", nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			root := securityRepo(t)
			initAllOn(t, root)
			changed := func(o *Options) {
				reviewPacks(o)
				o.Packs.(fstest.MapFS)["core/workflows/dependency-review.yml"] = &fstest.MapFile{Data: []byte("name: Dependency review v2\n")}
			}
			r := mustRun(t, root, all(changed, upgrade, yes, withSecurityForge(c.f, nil)))
			if !strings.Contains(r.out, dependencyReviewPath) {
				t.Errorf("update not shown: stdout %q", r.out)
			}
			if got := read(t, root, dependencyReviewPath); !strings.HasSuffix(got, "\nname: Dependency review v2\n") {
				t.Errorf("unit content %q, want the pack content", got)
			}
		})
	}
}
