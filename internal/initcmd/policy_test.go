package initcmd

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/policy"
)

// policyGit runs git in dir with a fixed identity and returns the trimmed output.
func policyGit(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// policySource builds a local policy repository with policy.toml at its root, points the
// policy cache at a fresh state directory and returns the repository with its head sha.
func policySource(t *testing.T) (repo, sha string) {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	repo = t.TempDir()
	policyGit(t, repo, "init", "--quiet")
	write(t, repo, "policy.toml", "format = 1\n")
	policyGit(t, repo, "add", ".")
	policyGit(t, repo, "commit", "--quiet", "-m", "policy")
	return repo, policyGit(t, repo, "rev-parse", "HEAD")
}

// advance adds a commit to the policy repository and returns its sha.
func advance(t *testing.T, repo string) string {
	t.Helper()
	write(t, repo, "rules.md", "new\n")
	policyGit(t, repo, "add", ".")
	policyGit(t, repo, "commit", "--quiet", "-m", "next")
	return policyGit(t, repo, "rev-parse", "HEAD")
}

// noFetch makes every git call of the policy layer fail the test.
func noFetch(t *testing.T) {
	t.Helper()
	saved := policyFetcher
	t.Cleanup(func() { policyFetcher = saved })
	policyFetcher.latest = func(policy.Source) (string, error) {
		t.Error("policy Latest called")
		return "", os.ErrInvalid
	}
	policyFetcher.ensure = func(string, policy.Source, string) (string, error) {
		t.Error("policy Ensure called")
		return "", os.ErrInvalid
	}
}

func upgradeYes(o *Options) { o.Upgrade, o.Yes = true, true }

// Fails when a repo without [policy] makes a git call, or when that call changes the upgrade.
func TestUpgradeWithoutPolicyMakesNoFetch(t *testing.T) {
	noFetch(t)
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	r := run(t, root, "", upgradeYes)
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("upgrade: exit %d, out %q, err %q; want No changes.", r.code, r.out, r.err)
	}
}

// Fails when --policy does not write both keys, pins something other than the head sha, or
// does not report the fetched policy.
func TestInitPolicyFlagWritesSourceAndRef(t *testing.T) {
	src, sha := policySource(t)
	root := newRepo(t)
	r := run(t, root, "", func(o *Options) { o.Yes = true; o.Policy = src })
	if r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	if !strings.Contains(r.out, "+source = "+strconv.Quote(src)) || !strings.Contains(r.out, "+ref = \""+sha+"\"") {
		t.Errorf("diff lacks source and ref %s:\n%s", sha, r.out)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, "ref = \""+sha+"\"") {
		t.Errorf("lighthouse.toml lacks ref %s:\n%s", sha, got)
	}
	if want := "policy: " + src + "@" + sha[:12] + "\n"; !strings.Contains(r.err, want) {
		t.Errorf("stderr %q lacks %q", r.err, want)
	}
}

// Fails when a first init ignores [policy] source of host.toml, or --upgrade adds it.
func TestInitProposesHostPolicySource(t *testing.T) {
	src, sha := policySource(t)
	write(t, filepath.Dir(hostTOMLFor(t)), "host.toml", "[policy]\nsource = "+strconv.Quote(src)+"\n")
	root := newRepo(t)
	r := run(t, root, "", yes)
	if r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	if !strings.Contains(r.out, "+source = "+strconv.Quote(src)) || !strings.Contains(r.out, "+ref = \""+sha+"\"") {
		t.Errorf("first init does not propose the host policy:\n%s", r.out)
	}

	bare := newRepo(t)
	if err := os.Remove(hostTOMLFor(t)); err != nil {
		t.Fatal(err)
	}
	if r := run(t, bare, "", yes); r.code != 0 {
		t.Fatalf("init without host policy: %d %s", r.code, r.err)
	}
	write(t, filepath.Dir(hostTOMLFor(t)), "host.toml", "[policy]\nsource = "+strconv.Quote(src)+"\n")
	r = run(t, bare, "", upgradeYes)
	if r.code != 0 || !strings.Contains(r.out, "No changes.") {
		t.Errorf("upgrade proposed the host policy: exit %d\n%s", r.code, r.out)
	}
}

// initPolicy runs a first init pinned to src and fails the test when it does not succeed.
func initPolicy(t *testing.T, src string) string {
	t.Helper()
	root := newRepo(t)
	if r := run(t, root, "", func(o *Options) { o.Yes = true; o.Policy = src }); r.code != 0 {
		t.Fatalf("init --policy: %d %s", r.code, r.err)
	}
	return root
}

// Fails when --yes moves ref without --policy-update.
func TestUpgradeYesKeepsRef(t *testing.T) {
	src, a := policySource(t)
	root := initPolicy(t, src)
	b := advance(t, src)
	if r := run(t, root, "", upgradeYes); r.code != 0 {
		t.Fatalf("upgrade: %d %s", r.code, r.err)
	}
	got := read(t, root, "lighthouse.toml")
	if !strings.Contains(got, a) || strings.Contains(got, b) {
		t.Errorf("want ref %s kept, not %s:\n%s", a, b, got)
	}
}

// Fails when an interactive upgrade does not propose the newest commit in the diff.
func TestUpgradeInteractiveBumpsRef(t *testing.T) {
	src, _ := policySource(t)
	root := initPolicy(t, src)
	b := advance(t, src)
	r := run(t, root, "y\ny\ny\ny\n", upgrade)
	if r.code != 0 {
		t.Fatalf("upgrade: %d %s", r.code, r.err)
	}
	if !strings.Contains(r.out, "+ref = \""+b+"\"") {
		t.Errorf("diff lacks ref %s:\n%s", b, r.out)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, b) {
		t.Errorf("lighthouse.toml lacks ref %s:\n%s", b, got)
	}
}

// Fails when --yes --policy-update does not move ref to the newest commit.
func TestUpgradePolicyUpdateBumpsRefWithYes(t *testing.T) {
	src, _ := policySource(t)
	root := initPolicy(t, src)
	b := advance(t, src)
	r := run(t, root, "", func(o *Options) { upgradeYes(o); o.PolicyUpdate = true })
	if r.code != 0 {
		t.Fatalf("upgrade: %d %s", r.code, r.err)
	}
	if !strings.Contains(r.out, "+ref = \""+b+"\"") {
		t.Errorf("diff lacks ref %s:\n%s", b, r.out)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, b) {
		t.Errorf("lighthouse.toml lacks ref %s:\n%s", b, got)
	}
}

// Fails when an explicit --policy keeps an existing source or ref, also with --yes.
func TestInitPolicyFlagOverridesExistingPolicy(t *testing.T) {
	src, sha := policySource(t)
	root := newRepo(t)
	if r := run(t, root, "", yes); r.code != 0 {
		t.Fatalf("init: %d %s", r.code, r.err)
	}
	old := strings.Repeat("a", 40)
	cfg := read(t, root, "lighthouse.toml") + "\n[policy]\nsource = \"github:o/old\"\nref = \"" + old + "\"\n"
	write(t, root, "lighthouse.toml", cfg)
	r := run(t, root, "", func(o *Options) { upgradeYes(o); o.Policy = src })
	if r.code != 0 {
		t.Fatalf("upgrade --policy: %d %s", r.code, r.err)
	}
	got := read(t, root, "lighthouse.toml")
	if !strings.Contains(got, "source = "+strconv.Quote(src)) || !strings.Contains(got, "ref = \""+sha+"\"") {
		t.Errorf("want source %s and ref %s:\n%s", src, sha, got)
	}
	if strings.Contains(got, "github:o/old") || strings.Contains(got, old) {
		t.Errorf("the old policy stayed:\n%s", got)
	}
}

// Fails when an upgrade goes on with a pinned sha that is neither cached nor fetchable.
func TestUpgradeOfflineUnknownShaFails(t *testing.T) {
	src, _ := policySource(t)
	root := initPolicy(t, src)
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "", upgradeYes)
	if r.code == 0 || !strings.Contains(r.err, "not in cache and fetch failed") {
		t.Errorf("exit %d, stderr %q; want the fetch failure", r.code, r.err)
	}
}

// Fails when an interactive upgrade that cannot reach the source drops or changes ref, or
// stays silent about it.
func TestUpgradeOfflineKeepsRef(t *testing.T) {
	src, a := policySource(t)
	root := initPolicy(t, src)
	if err := os.RemoveAll(src); err != nil {
		t.Fatal(err)
	}
	r := run(t, root, "y\ny\ny\ny\n", upgrade)
	if r.code != 0 {
		t.Fatalf("upgrade: %d %s", r.code, r.err)
	}
	if !strings.Contains(r.err, "ref stays") {
		t.Errorf("stderr %q lacks the notice that ref stays", r.err)
	}
	if got := read(t, root, "lighthouse.toml"); !strings.Contains(got, a) {
		t.Errorf("lighthouse.toml lost ref %s:\n%s", a, got)
	}
}

// Fails when a [policy] with source but without ref counts as a policy: it must make no git
// call and change nothing, in every mode.
func TestSourceWithoutRefIsNoPolicy(t *testing.T) {
	modes := []struct {
		name  string
		input string
		opt   func(*Options)
	}{
		{"yes", "", upgradeYes},
		{"policy-update", "", func(o *Options) { upgradeYes(o); o.PolicyUpdate = true }},
		{"interactive", "y\ny\ny\ny\n", upgrade},
	}
	for _, m := range modes {
		t.Run(m.name, func(t *testing.T) {
			root := newRepo(t)
			if r := run(t, root, "", yes); r.code != 0 {
				t.Fatalf("init: %d %s", r.code, r.err)
			}
			cfg := read(t, root, "lighthouse.toml") + "\n[policy]\nsource = \"github:o/only\"\n"
			write(t, root, "lighthouse.toml", cfg)
			noFetch(t)
			if r := run(t, root, m.input, m.opt); r.code != 0 {
				t.Fatalf("%s: %d %s", m.name, r.code, r.err)
			}
			if got := read(t, root, "lighthouse.toml"); got != cfg {
				t.Errorf("lighthouse.toml changed:\n%s", got)
			}
		})
	}
}
