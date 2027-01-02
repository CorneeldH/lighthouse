package cli

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
	"github.com/CorneeldH/lighthouse/internal/vulnscan"
)

// vsStub is an osv-scanner of the pinned version that reports one finding per line
// "//vuln <package> <version> <id> [called|notcalled]" of the lockfile it scans.
const vsStub = `case "$1" in --version) echo "osv-scanner version: ` + vulnscan.OSVScannerVersion + `"; exit 0;; esac
L=
for a; do case $a in --lockfile=*) L=${a#--lockfile=};; esac; done
out=
while read -r tag pkg ver id call; do
  [ "$tag" = "//vuln" ] || continue
  an=
  case $call in
    called) an=",\"experimental_analysis\":{\"$id\":{\"called\":true}}";;
    notcalled) an=",\"experimental_analysis\":{\"$id\":{\"called\":false}}";;
  esac
  [ -n "$out" ] && out="$out,"
  out="$out{\"package\":{\"name\":\"$pkg\",\"version\":\"$ver\",\"ecosystem\":\"Go\"},\"groups\":[{\"ids\":[\"$id\"]$an}]}"
done < "$L"
[ -n "$out" ] || { printf '{"results":[]}'; exit 0; }
printf '{"results":[{"source":{"path":"%s"},"packages":[%s]}]}' "$L" "$out"
exit 1
`

// vsScanner is the osv-scanner stub, found by LookPath.
func vsScanner(t *testing.T) vulnscan.Deps {
	t.Helper()
	bin := stubbin.MakeScript(t, t.TempDir(), "osv-scanner", vsStub)
	deps := vulnscan.DefaultDeps()
	deps.LookPath = func(string) (string, error) { return bin, nil }
	return deps
}

// vsNoScanner is a PATH without osv-scanner; looked counts the lookups.
func vsNoScanner(looked *int) vulnscan.Deps {
	deps := vulnscan.DefaultDeps()
	deps.LookPath = func(string) (string, error) {
		*looked++
		return "", errors.New("executable file not found in $PATH")
	}
	return deps
}

// vsRepo is a repository in the cwd with a bare remote origin, a manifest with the go pack and a
// first commit on main that is not pushed yet.
func vsRepo(t *testing.T) string {
	t.Helper()
	for k, v := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_SYSTEM": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "t", "GIT_AUTHOR_EMAIL": "t@example.com",
		"GIT_COMMITTER_NAME": "t", "GIT_COMMITTER_EMAIL": "t@example.com",
		"LIGHTHOUSE_HOST_TOML": filepath.Join(t.TempDir(), "absent.toml"), "LIGHTHOUSE_TOML": "",
	} {
		t.Setenv(k, v)
	}
	root := t.TempDir()
	repo, bare := filepath.Join(root, "repo"), filepath.Join(root, "origin.git")
	ckGit(t, root, "init", "-q", "-b", "main", repo)
	ckGit(t, root, "init", "-q", "--bare", bare)
	ckGit(t, repo, "remote", "add", "origin", bare)
	t.Chdir(repo)
	vsCommit(t, repo, map[string]string{
		".lighthouse/manifest.toml": "version = \"dev\"\npackages = [\"core\", \"go\"]\n",
		"lighthouse.toml":           "",
		vsGoModPath:                 "module a\n",
	})
	return repo
}

// vsCommit writes files (path -> content) in repo, commits them and returns the commit.
func vsCommit(t *testing.T, repo string, files map[string]string) string {
	t.Helper()
	for p, c := range files {
		full := filepath.Join(repo, filepath.FromSlash(p))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ckGit(t, repo, "add", "-A")
	ckGit(t, repo, "commit", "-q", "--allow-empty", "-m", "work")
	return ckGit(t, repo, "rev-parse", "HEAD")
}

func vsVuln(lines ...string) string {
	var b strings.Builder
	b.WriteString("module a\n")
	for _, l := range lines {
		b.WriteString("//vuln " + l + "\n")
	}
	return b.String()
}

func vsAccept(id string) string {
	return fmt.Sprintf("[[vuln_scan.accept]]\nid = %q\nreason = \"no fix yet\"\nuntil = \"2999-01-01\"\n", id)
}

// runVuln runs `lighthouse vuln-scan <args>` in-process with deps and stdin.
func runVuln(t *testing.T, deps vulnscan.Deps, stdin string, args ...string) (int, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newVulnScanCommandWith(deps))
	root.SetArgs(append([]string{"vuln-scan"}, args...))
	code := execute(root, &errOut)
	return code, errOut.String()
}

// pushLine is the pre-push stdin of one branch: a new one when remoteSHA is empty.
func pushLine(branch, sha, remoteSHA string) string {
	if remoteSHA == "" {
		remoteSHA = zeroSHA
	}
	return "refs/heads/" + branch + " " + sha + " refs/heads/" + branch + " " + remoteSHA + "\n"
}

func prePushVuln(t *testing.T, deps vulnscan.Deps, stdin string) (int, string) {
	t.Helper()
	return runVuln(t, deps, stdin, "pre-push", "origin", "https://github.com/acme/widgets.git")
}

// vsBranch pushes main and starts branch feat from it.
func vsBranch(t *testing.T, repo string) {
	t.Helper()
	ckGit(t, repo, "push", "-q", "origin", "main")
	ckGit(t, repo, "checkout", "-qb", "feat")
}

func TestPrePushBlocksNewAdvisory(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("example.com/p v1.2.3 GO-2026-0001 called")})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	want := "pre-push: BLOCKED — go.mod: example.com/p v1.2.3: GO-2026-0001 (called) [vuln-scan/new-advisory]\n" +
		"          choose a version without this advisory, or accept it in [vuln_scan] of lighthouse.toml through a merged PR\n"
	if code != 10 || !strings.Contains(errOut, want) {
		t.Errorf("exit %d, stderr:\n%s\nwant 10 and:\n%s", code, errOut, want)
	}
}

func TestPrePushPassesExistingAdvisory(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1 called")})
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1 called") + "require q v2\n"})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 0 || !strings.Contains(errOut, "vuln-scan: 1 existing advisory(ies) not blocking; 0 accepted") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and the measurement with 1 existing", code, errOut)
	}
}

func TestPrePushWithoutTriggerNeedsNoScanner(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"README.md": "hi\n"})
	looked := 0

	code, errOut := prePushVuln(t, vsNoScanner(&looked), pushLine("feat", tip, ""))

	if code != 0 || errOut != "" || looked != 0 {
		t.Errorf("exit %d, stderr %q, %d lookups; want 0, nothing and no lookup", code, errOut, looked)
	}
}

func TestPrePushMissingScannerWithTriggerBlocks(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})
	looked := 0

	code, errOut := prePushVuln(t, vsNoScanner(&looked), pushLine("feat", tip, ""))

	if code != 10 || !strings.HasPrefix(errOut, "pre-push: COULD NOT CHECK — ") ||
		!strings.Contains(errOut, "; that is not a green light [vuln-scan/no-scanner]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10 and COULD NOT CHECK with [vuln-scan/no-scanner]", code, errOut)
	}
}

const vsOff = "level = \"light\"\n[components]\nvuln-scan = \"off\"\n"

// The component is off on the default branch and in the push: exit 0 without a lookup.
func TestPrePushComponentOffIsSilent(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{vsComponentsPath: vsOff})
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})
	looked := 0

	code, errOut := prePushVuln(t, vsNoScanner(&looked), pushLine("feat", tip, ""))

	if code != 0 || errOut != "" || looked != 0 {
		t.Errorf("exit %d, stderr %q, %d lookups; want 0, nothing and no lookup", code, errOut, looked)
	}
}

// main had GO-A when feat split off and dropped it afterwards: against the merge-base GO-A is
// old, against the tip of origin/main it would be new.
func TestPrePushNewBranchUsesMergeBaseWithDefault(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A")})
	ckGit(t, repo, "checkout", "-qb", "feat")
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A", "b v1 GO-B")})
	ckGit(t, repo, "checkout", "-q", "main")
	vsCommit(t, repo, map[string]string{"go.mod": "module a\n"})
	ckGit(t, repo, "push", "-q", "origin", "main")

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 10 || !strings.Contains(errOut, "GO-B (call unknown) [vuln-scan/new-advisory]") ||
		strings.Contains(errOut, "GO-A (call unknown) [vuln-scan/new-advisory]") || !strings.Contains(errOut, "1 existing") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10, GO-B new and GO-A existing", code, errOut)
	}
}

// vsMergedMain pushes feat with a commit without a lockfile change, then lets main add GO-M and
// merges main into feat. It returns the old remote tip of feat and the merge.
func vsMergedMain(t *testing.T, repo string) (remote, merge string) {
	t.Helper()
	vsBranch(t, repo)
	remote = vsCommit(t, repo, map[string]string{"README.md": "feat\n"})
	ckGit(t, repo, "push", "-q", "origin", "feat")
	ckGit(t, repo, "checkout", "-q", "main")
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("m v1 GO-M")})
	ckGit(t, repo, "push", "-q", "origin", "main")
	ckGit(t, repo, "checkout", "-q", "feat")
	ckGit(t, repo, "merge", "-q", "--no-edit", "main")
	return remote, ckGit(t, repo, "rev-parse", "HEAD")
}

// GO-M came in through a merge of main into a branch that is already on origin: it is on main
// already, so it is not new, although the merge-base with the remote tip of feat lacks it.
func TestPrePushMergeOfMainWithExistingAdvisoryPasses(t *testing.T) {
	repo := vsRepo(t)
	remote, merge := vsMergedMain(t, repo)

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", merge, remote))

	if code != 0 || strings.Contains(errOut, "BLOCKED") || !strings.Contains(errOut, "1 existing") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and GO-M existing", code, errOut)
	}
}

// The CI run of that push: the base is github.event.before, the old tip of feat.
func TestRangeMergeOfMainWithExistingAdvisoryPasses(t *testing.T) {
	repo := vsRepo(t)
	remote, merge := vsMergedMain(t, repo)

	code, errOut := runVuln(t, vsScanner(t), "", "range", remote, merge, "--accept-ref", "main")

	if code != 0 || strings.Contains(errOut, "BLOCKED") || !strings.Contains(errOut, "1 existing") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and GO-M existing", code, errOut)
	}
}

// The CI run of a push to main itself: the accept ref is the pushed tip, so the merge-base with it
// is the head and would hide every finding; only the before counts.
func TestRangePushToDefaultBranchStillBlocks(t *testing.T) {
	repo := vsRepo(t)
	before := ckGit(t, repo, "rev-parse", "HEAD")
	head := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})

	code, errOut := runVuln(t, vsScanner(t), "", "range", before, head, "--accept-ref", "main")

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10 and GO-1 new", code, errOut)
	}
}

// `git push <url> feat` gives the hook the URL as <remote>; the named remote with that URL supplies
// the default branch: its accept list counts, and the new branch has a base.
func TestPrePushToURLUsesTheRemoteWithThatURL(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"lighthouse.toml": vsAccept("GO-1")})
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1", "q v1 GO-2")})
	url := ckGit(t, repo, "remote", "get-url", "origin")

	code, errOut := runVuln(t, vsScanner(t), pushLine("feat", tip, ""), "pre-push", url, url)

	if code != 10 || !strings.Contains(errOut, "GO-2 (call unknown) [vuln-scan/new-advisory]") ||
		strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") || !strings.Contains(errOut, "1 accepted (GO-1") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10, GO-2 new and GO-1 accepted", code, errOut)
	}
}

// A named remote that was never fetched has no <remote>/<default>: the local default branch is
// the last base, so a new branch still blocks on what it adds.
func TestPrePushWithoutRemoteDefaultFallsBackToLocalDefault(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A")})
	other := filepath.Join(t.TempDir(), "other.git")
	ckGit(t, repo, "init", "-q", "--bare", other)
	ckGit(t, repo, "remote", "add", "other", other)
	ckGit(t, repo, "checkout", "-qb", "feat")
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A", "b v1 GO-B")})

	code, errOut := runVuln(t, vsScanner(t), pushLine("feat", tip, ""), "pre-push", "other", other)

	if code != 10 || !strings.Contains(errOut, "GO-B (call unknown) [vuln-scan/new-advisory]") || !strings.Contains(errOut, "1 existing") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10, GO-B new and GO-A existing", code, errOut)
	}
}

func TestPrePushFirstPushOnlyMeasures(t *testing.T) {
	repo := vsRepo(t)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("main", tip, ""))

	if code != 0 || !strings.Contains(errOut, "vuln-scan: 1 existing advisory(ies) not blocking") || strings.Contains(errOut, "BLOCKED") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and only the measurement", code, errOut)
	}
}

func TestAcceptOnlyFromDefaultBranch(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1"), "lighthouse.toml": vsAccept("GO-1")})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: an accept rule in the push itself does not count", code, errOut)
	}
}

func TestAcceptFromDefaultBranchPasses(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"lighthouse.toml": vsAccept("GO-1")})
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 0 || !strings.Contains(errOut, "0 existing advisory(ies) not blocking; 1 accepted (GO-1 until 2999-01-01)") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and GO-1 in the measurement", code, errOut)
	}
}

func TestExcludeOnlyFromDefaultBranch(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{
		"go.mod": vsVuln("p v1 GO-1"), "lighthouse.toml": "[vuln_scan]\nexclude = [\"go.mod\"]\n",
	})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: an exclude in the push itself does not count", code, errOut)
	}
}

// After e2e/prepushscan_test.go: origin has a branch but no main, and the push sends a branch
// without a lockfile change.
func TestPushWithoutDefaultRefNeedsNoScanner(t *testing.T) {
	repo := vsRepo(t)
	ckGit(t, repo, "rm", "-q", "go.mod")
	ckGit(t, repo, "commit", "-q", "-m", "no lockfile")
	ckGit(t, repo, "checkout", "-qb", "leak")
	vsCommit(t, repo, map[string]string{"env.txt": "x\n"})
	ckGit(t, repo, "push", "-q", "origin", "leak")
	tip := vsCommit(t, repo, map[string]string{"env.txt": "y\n"})
	looked := 0

	code, errOut := prePushVuln(t, vsNoScanner(&looked), "HEAD "+tip+" refs/heads/next "+zeroSHA+"\n")

	if code != 0 || errOut != "" || looked != 0 {
		t.Errorf("exit %d, stderr %q, %d lookups; want 0, nothing and no lookup", code, errOut, looked)
	}
}

func TestPrePushSkipsDeletionsAndEntireRefs(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})
	looked := 0
	stdin := "(delete) " + zeroSHA + " refs/heads/gone " + tip + "\n" +
		"refs/entire/checkpoints/v1 " + tip + " refs/entire/checkpoints/v1 " + zeroSHA + "\n"

	code, errOut := prePushVuln(t, vsNoScanner(&looked), stdin)

	if code != 0 || errOut != "" || looked != 0 {
		t.Errorf("exit %d, stderr %q, %d lookups; want 0, nothing and no lookup", code, errOut, looked)
	}
}

// main dropped GO-A after feat split off; the CI range from the tip of main to feat must compare
// with the merge-base, where GO-A already was.
func TestRangeUsesMergeBase(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A")})
	ckGit(t, repo, "checkout", "-qb", "feat")
	head := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A") + "require q v2\n"})
	ckGit(t, repo, "checkout", "-q", "main")
	base := vsCommit(t, repo, map[string]string{"go.mod": "module a\n"})

	code, errOut := runVuln(t, vsScanner(t), "", "range", base, head, "--accept-ref", "main")

	if code != 0 || !strings.Contains(errOut, "1 existing") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and GO-A existing", code, errOut)
	}
}

func TestRangeAcceptRefNotBase(t *testing.T) {
	repo := vsRepo(t)
	ckGit(t, repo, "checkout", "-qb", "feat")
	base := vsCommit(t, repo, map[string]string{"lighthouse.toml": vsAccept("GO-1")})
	head := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})

	code, errOut := runVuln(t, vsScanner(t), "", "range", base, head, "--accept-ref", "main")

	if code != 10 || !strings.Contains(errOut, "vuln-scan: BLOCKED — go.mod: p v1: GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: the accept rule is not on the accept ref", code, errOut)
	}
}

func TestRangeZeroBaseFallsBackToAcceptRef(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A")})
	ckGit(t, repo, "checkout", "-qb", "feat")
	head := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("a v1 GO-A", "b v1 GO-B")})
	for _, base := range []string{zeroSHA, "1234567890abcdef1234567890abcdef12345678"} {
		t.Run(base, func(t *testing.T) {
			code, errOut := runVuln(t, vsScanner(t), "", "range", base, head, "--accept-ref", "main")

			if code != 10 || !strings.Contains(errOut, "GO-B (call unknown) [vuln-scan/new-advisory]") || !strings.Contains(errOut, "1 existing") {
				t.Errorf("exit %d, stderr:\n%s\nwant 10, GO-B new and GO-A existing", code, errOut)
			}
		})
	}
}

func TestCLIExitCodes(t *testing.T) {
	vsRepo(t)
	looked := 0
	for _, tc := range []struct {
		args   []string
		prefix string
	}{
		{[]string{}, "vuln-scan: "},
		{[]string{"bogus"}, "vuln-scan: "},
		{[]string{"pre-push", "origin"}, "pre-push: "},
		{[]string{"pre-push", "origin", "url", "extra"}, "pre-push: "},
		{[]string{"pre-push", "--bogus", "origin", "url"}, "pre-push: "},
		{[]string{"range", "main"}, "vuln-scan: "},
		{[]string{"range", "main", "main"}, "vuln-scan: "},
		{[]string{"range", "main", "nope", "--accept-ref", "main"}, "vuln-scan: "},
	} {
		t.Run(strings.Join(tc.args, " "), func(t *testing.T) {
			code, errOut := runVuln(t, vsNoScanner(&looked), "", tc.args...)
			if code != 10 || !strings.HasPrefix(errOut, tc.prefix+"COULD NOT CHECK — ") ||
				!strings.Contains(errOut, "that is not a green light [vuln-scan/") {
				t.Errorf("exit %d, stderr %q; want 10 and %sCOULD NOT CHECK", code, errOut, tc.prefix)
			}
		})
	}
}

// Classification: a gate-bypass fix; the surface is the exit code. It fails when the stand of
// vuln-scan comes from the pushed tree alone: the push that adds GO-1 also switches the gate off.
func TestPrePushComponentOffOnlyInPushStillBlocks(t *testing.T) {
	repo := vsRepo(t)
	vsBranch(t, repo)
	tip := vsCommit(t, repo, map[string]string{".lighthouse/components.toml": vsOff, "go.mod": vsVuln("p v1 GO-1")})

	code, errOut := prePushVuln(t, vsScanner(t), pushLine("feat", tip, ""))

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: an off in the push itself does not count", code, errOut)
	}
}

// Classification: a gate-bypass fix; the surface is the exit code. It fails when the scope comes
// from the manifest of the PR alone: the PR that adds GO-1 also drops the go pack.
func TestRangeManifestWithoutPackInPushStillBlocks(t *testing.T) {
	repo := vsRepo(t)
	ckGit(t, repo, "checkout", "-qb", "feat")
	head := vsCommit(t, repo, map[string]string{
		".lighthouse/manifest.toml": "version = \"dev\"\npackages = [\"core\"]\n", "go.mod": vsVuln("p v1 GO-1"),
	})

	code, errOut := runVuln(t, vsScanner(t), "", "range", "main", head, "--accept-ref", "main")

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: a pack dropped in the PR itself still counts", code, errOut)
	}
}

// Classification: a gate-bypass fix; the surface is the exit code. It fails when the stand of
// vuln-scan comes from the PR checkout alone.
func TestRangeComponentOffOnlyInPushStillBlocks(t *testing.T) {
	repo := vsRepo(t)
	ckGit(t, repo, "checkout", "-qb", "feat")
	head := vsCommit(t, repo, map[string]string{".lighthouse/components.toml": vsOff, "go.mod": vsVuln("p v1 GO-1")})

	code, errOut := runVuln(t, vsScanner(t), "", "range", "main", head, "--accept-ref", "main")

	if code != 10 || !strings.Contains(errOut, "GO-1 (call unknown) [vuln-scan/new-advisory]") {
		t.Errorf("exit %d, stderr:\n%s\nwant 10: an off in the PR itself does not count", code, errOut)
	}
}

// Classification: a silent-pass fix; the surface is stderr. It fails when a CI run without a usable
// before (a force-push to main, the first push of main) falls back to the accept ref, which is the
// pushed tip itself: the range is then empty and the run exits 0 without a scan or a word.
func TestRangeForcePushToDefaultBranchMeasures(t *testing.T) {
	repo := vsRepo(t)
	head := vsCommit(t, repo, map[string]string{"go.mod": vsVuln("p v1 GO-1")})

	code, errOut := runVuln(t, vsScanner(t), "", "range", zeroSHA, head, "--accept-ref", "main")

	if code != 0 || !strings.Contains(errOut, "vuln-scan: 1 existing advisory(ies) not blocking") {
		t.Errorf("exit %d, stderr:\n%s\nwant 0 and the measurement", code, errOut)
	}
}

const (
	vsFixedNone      = "fixes: none\n"
	vsBare           = "module a\n"
	vsGoModPath      = "go.mod"
	vsComponentsPath = ".lighthouse/components.toml"
)

// runVulnFixed runs `lighthouse vuln-scan fixed <args>` and returns the exit code, stdout and stderr.
func runVulnFixed(t *testing.T, deps vulnscan.Deps, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newVulnScanCommandWith(deps))
	root.SetArgs(append([]string{"vuln-scan", "fixed"}, args...))
	code := execute(root, &errOut)
	return code, out.String(), errOut.String()
}

// vsBump commits baseFiles on main and the headFiles of a PR branch on top of it, and returns both commits.
func vsBump(t *testing.T, repo string, baseFiles, headFiles map[string]string) (base, head string) {
	t.Helper()
	base = vsCommit(t, repo, baseFiles)
	ckGit(t, repo, "checkout", "-qb", "bump")
	return base, vsCommit(t, repo, headFiles)
}

// fixedFrom runs `vuln-scan fixed` for a PR that turns the lockfile lines of before into those of after.
func fixedFrom(t *testing.T, deps vulnscan.Deps, before []string, after string) (int, string, string) {
	t.Helper()
	repo := vsRepo(t)
	base, head := vsBump(t, repo, map[string]string{vsGoModPath: vsVuln(before...)}, map[string]string{vsGoModPath: after})
	return runVulnFixed(t, deps, base, head, "--accept-ref", "main")
}

func TestVulnScanFixedListsWhatThePRRemoves(t *testing.T) {
	code, out, errOut := fixedFrom(t, vsScanner(t), []string{"b v1 GO-B", "a v1 GO-A"}, vsBare)

	if want := "fixes: GO-A a go.mod\nfixes: GO-B b go.mod\n"; code != 0 || out != want {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and %q", code, out, errOut, want)
	}
}

func TestVulnScanFixedNothingRemovedPrintsNone(t *testing.T) {
	code, out, errOut := fixedFrom(t, vsScanner(t), []string{"a v1 GO-A"}, vsVuln("a v2 GO-A"))

	if code != 0 || out != vsFixedNone {
		t.Errorf("exit %d, stdout %q, stderr %q; want 0 and fixes: none", code, out, errOut)
	}
}

func TestVulnScanFixedNoTriggerPrintsNoneWithoutScanner(t *testing.T) {
	repo := vsRepo(t)
	base, head := vsBump(t, repo, map[string]string{vsGoModPath: vsVuln("a v1 GO-A")}, map[string]string{".github/workflows/ci.yml": "name: x\n"})
	looked := 0

	code, out, errOut := runVulnFixed(t, vsNoScanner(&looked), base, head, "--accept-ref", "main")

	if code != 0 || out != vsFixedNone || looked != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q, %d lookups; want 0, fixes: none and no lookup", code, out, errOut, looked)
	}
}

func TestVulnScanFixedComponentOffPrintsNone(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{vsComponentsPath: vsOff})
	base, head := vsBump(t, repo, map[string]string{vsGoModPath: vsVuln("a v1 GO-A")}, map[string]string{vsGoModPath: vsBare})
	looked := 0

	code, out, errOut := runVulnFixed(t, vsNoScanner(&looked), base, head, "--accept-ref", "main")

	if code != 0 || out != vsFixedNone || looked != 0 {
		t.Errorf("exit %d, stdout %q, stderr %q, %d lookups; want 0, fixes: none and no lookup", code, out, errOut, looked)
	}
}

func TestVulnScanFixedCouldNotCheckWithoutScanner(t *testing.T) {
	looked := 0

	code, out, errOut := fixedFrom(t, vsNoScanner(&looked), []string{"a v1 GO-A"}, vsBare)

	if code != vulnscan.Blocked || out != "" || !strings.HasPrefix(errOut, vulnscan.CouldNotCheckFixed) {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d, no stdout and COULD NOT CHECK", code, out, errOut, vulnscan.Blocked)
	}
}

func TestVulnScanFixedNeedsAcceptRef(t *testing.T) {
	repo := vsRepo(t)
	head := vsCommit(t, repo, nil)

	code, out, errOut := runVulnFixed(t, vsScanner(t), head, head)

	if code != vulnscan.Blocked || out != "" || !strings.HasPrefix(errOut, vulnscan.CouldNotCheckFixed) {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d and COULD NOT CHECK", code, out, errOut, vulnscan.Blocked)
	}
}

// A PR that switches the component off itself must not turn a missing accept ref into a green `fixes: none`.
func TestVulnScanFixedMissingAcceptRefCouldNotCheck(t *testing.T) {
	repo := vsRepo(t)
	vsCommit(t, repo, map[string]string{vsComponentsPath: vsOff})
	base, head := vsBump(t, repo, map[string]string{vsGoModPath: vsVuln("a v1 GO-A")}, map[string]string{vsGoModPath: vsBare})

	code, out, errOut := runVulnFixed(t, vsScanner(t), base, head, "--accept-ref", "origin/absent")

	if code != vulnscan.Blocked || out != "" || !strings.HasPrefix(errOut, vulnscan.CouldNotCheckFixed) {
		t.Errorf("exit %d, stdout %q, stderr %q; want %d, no stdout and COULD NOT CHECK", code, out, errOut, vulnscan.Blocked)
	}
}
