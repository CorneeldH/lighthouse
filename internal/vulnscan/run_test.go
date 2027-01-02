package vulnscan

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

const runManifest = "version = \"dev\"\npackages = [\"core\", \"go\"]\n"

var runToday = time.Date(2026, 12, 8, 0, 0, 0, 0, time.UTC)

// fakeOSV is an osv-scanner of the pinned version that reports one finding per line
// "//vuln <package> <version> <id> [called|notcalled]" of the scanned lockfile.
func fakeOSV(t *testing.T) Deps {
	t.Helper()
	return Deps{
		LookPath: func(string) (string, error) { return "osv-scanner", nil },
		Run: func(_ context.Context, _ string, args []string, _ string) ([]byte, int, error) {
			if len(args) == 1 && args[0] == "--version" {
				return []byte("osv-scanner version: " + OSVScannerVersion + "\n"), 0, nil
			}
			return fakeReport(t, args)
		},
	}
}

func fakeReport(t *testing.T, args []string) ([]byte, int, error) {
	t.Helper()
	var lockfile string
	for _, a := range args {
		if v, ok := strings.CutPrefix(a, "--lockfile="); ok {
			lockfile = v
		}
	}
	data, err := os.ReadFile(lockfile)
	if err != nil {
		t.Fatalf("fake osv-scanner: %v", err)
	}
	var pkgs []string
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) < 4 || f[0] != "//vuln" {
			continue
		}
		analysis := ""
		if len(f) > 4 {
			analysis = fmt.Sprintf(`,"experimental_analysis":{%q:{"called":%t}}`, f[3], f[4] == "called")
		}
		pkgs = append(pkgs, fmt.Sprintf(`{"package":{"name":%q,"version":%q,"ecosystem":"Go"},"groups":[{"ids":[%q]%s}]}`, f[1], f[2], f[3], analysis))
	}
	if len(pkgs) == 0 {
		return []byte(`{"results":[]}`), 0, nil
	}
	return []byte(fmt.Sprintf(`{"results":[{"source":{"path":%q},"packages":[%s]}]}`, lockfile, strings.Join(pkgs, ","))), 1, nil
}

// noOSV is a PATH without osv-scanner.
func noOSV() Deps {
	return Deps{
		LookPath: func(string) (string, error) { return "", errors.New("executable file not found in $PATH") },
		Run: func(context.Context, string, []string, string) ([]byte, int, error) {
			return nil, 0, errors.New("nothing to run")
		},
	}
}

// commitFiles writes files in the repo at dir, commits them and returns the commit.
func commitFiles(t *testing.T, dir string, files map[string]string) string {
	t.Helper()
	writeFiles(t, dir, files)
	scanGit(t, dir, "add", "-A")
	scanGit(t, dir, "commit", "-q", "--allow-empty", "-m", "x")
	return scanGit(t, dir, "rev-parse", "HEAD")
}

func runOnce(t *testing.T, deps Deps, top string, ranges []Range, acceptRef string) (int, string) {
	t.Helper()
	var errOut bytes.Buffer
	code := Run(t.Context(), deps, top, ranges, acceptRef, runToday, "pre-push", &errOut)
	return code, errOut.String()
}

func runAcceptTOML(id, until string) string {
	return fmt.Sprintf("[[vuln_scan.accept]]\nid = %q\nreason = \"r\"\nuntil = %q\n", id, until)
}

func TestExpiredAcceptBlocks(t *testing.T) {
	for _, tc := range []struct {
		until string
		want  int
	}{{"2026-12-07", 10}, {"2026-12-08", 0}} {
		t.Run(tc.until, func(t *testing.T) {
			top, base := repoWith(t, map[string]string{
				".lighthouse/manifest.toml": runManifest, "go.mod": "module a\n",
				"lighthouse.toml": runAcceptTOML("GO-1", tc.until),
			})
			head := commitFiles(t, top, map[string]string{"go.mod": "module a\n//vuln p v1 GO-1 called\n"})

			code, errOut := runOnce(t, fakeOSV(t), top, []Range{{Base: base, Head: head}}, base)

			if code != tc.want {
				t.Errorf("until %s: exit %d, want %d; stderr:\n%s", tc.until, code, tc.want, errOut)
			}
		})
	}
}

func TestNotCalledStillBlocks(t *testing.T) {
	top, base := repoWith(t, map[string]string{".lighthouse/manifest.toml": runManifest, "go.mod": "module a\n"})
	head := commitFiles(t, top, map[string]string{"go.mod": "module a\n//vuln p v1 GO-1 notcalled\n"})

	code, errOut := runOnce(t, fakeOSV(t), top, []Range{{Base: base, Head: head}}, base)

	want := "pre-push: BLOCKED — go.mod: p v1: GO-1 (not called) [vuln-scan/new-advisory]"
	if code != 10 || !strings.Contains(errOut, want) {
		t.Errorf("exit %d, stderr:\n%s\nwant 10 and %q", code, errOut, want)
	}
}

func TestNoBaseNeverBlocks(t *testing.T) {
	top, head := repoWith(t, map[string]string{
		fixesManifest: runManifest, fixesLock: "module a\n//vuln p v1 GO-1 called\n",
	})
	t.Run("without osv-scanner", func(t *testing.T) {
		code, errOut := runOnce(t, noOSV(), top, []Range{{Head: head}}, "refs/remotes/origin/main")
		if code != 0 || strings.Count(strings.TrimSpace(errOut), "\n") != 0 || !strings.Contains(errOut, "osv-scanner") {
			t.Errorf("exit %d, stderr:\n%s\nwant 0 and one note line on osv-scanner", code, errOut)
		}
		if strings.Contains(errOut, "BLOCKED") || strings.Contains(errOut, "COULD NOT CHECK") {
			t.Errorf("a push without a base blocked: %s", errOut)
		}
	})
	t.Run("with a finding", func(t *testing.T) {
		code, errOut := runOnce(t, fakeOSV(t), top, []Range{{Head: head}}, "refs/remotes/origin/main")
		if code != 0 || !strings.Contains(errOut, "vuln-scan: 1 existing advisory(ies) not blocking") {
			t.Errorf("exit %d, stderr:\n%s\nwant 0 and the measurement", code, errOut)
		}
	})
}

func TestRunWithoutTriggerLooksUpNoTool(t *testing.T) {
	top, base := repoWith(t, map[string]string{".lighthouse/manifest.toml": runManifest, "go.mod": "module a\n"})
	head := commitFiles(t, top, map[string]string{"README.md": "hi\n"})
	deps := noOSV()
	deps.LookPath = func(string) (string, error) {
		t.Error("osv-scanner was looked up for a range without a trigger path")
		return "", errors.New("not found")
	}

	code, errOut := runOnce(t, deps, top, []Range{{Base: base, Head: head}}, "refs/remotes/origin/absent")

	if code != 0 || errOut != "" {
		t.Errorf("exit %d, stderr %q; want 0 and nothing", code, errOut)
	}
}

const (
	fixesManifest = ".lighthouse/manifest.toml"
	fixesLock     = "go.mod"
	fixesBare     = "module a\n"
	fixesLockA    = fixesBare + "//vuln a v1 GO-A\n"
	fixesRef      = "refs/remotes/origin/absent"
)

// fixesRepo has main with GO-A in go.mod, branches feat from it and returns the repo and both tips.
func fixesRepo(t *testing.T, headLock string) (top, mainTip, featTip string) {
	t.Helper()
	top, _ = repoWith(t, map[string]string{fixesManifest: runManifest, fixesLock: fixesLockA})
	scanGit(t, top, "checkout", "-q", "-b", "feat")
	featTip = commitFiles(t, top, map[string]string{fixesLock: headLock})
	scanGit(t, top, "checkout", "-q", "-")
	return top, scanGit(t, top, "rev-parse", "HEAD"), featTip
}

func fixesOnce(t *testing.T, deps Deps, top, base, head string) ([]Finding, int, string) {
	t.Helper()
	var errOut bytes.Buffer
	fixed, code := Fixes(t.Context(), deps, top, base, head, fixesRef, &errOut)
	return fixed, code, errOut.String()
}

func TestFixesListsAdvisoryThePRRemoves(t *testing.T) {
	top, mainTip, featTip := fixesRepo(t, fixesBare)

	fixed, code, errOut := fixesOnce(t, fakeOSV(t), top, mainTip, featTip)

	if code != 0 || len(fixed) != 1 || fixed[0].ID != "GO-A" {
		t.Errorf("fixed %v, exit %d, stderr %q; want [GO-A] and 0", fixed, code, errOut)
	}
}

// main gained GO-B after feat split off; feat does not have it, but that is no fix of feat.
func TestFixesUsesMergeBase(t *testing.T) {
	top, _, featTip := fixesRepo(t, fixesLockA+"require q v2\n")
	mainTip := commitFiles(t, top, map[string]string{fixesLock: fixesLockA + "//vuln b v1 GO-B\n"})

	fixed, code, errOut := fixesOnce(t, fakeOSV(t), top, mainTip, featTip)

	if code != 0 || len(fixed) != 0 {
		t.Errorf("fixed %v, exit %d, stderr %q; want none and 0: GO-B is not in the merge-base", fixed, code, errOut)
	}
}

func TestFixesNoTriggerPrintsNothingAndNeedsNoTool(t *testing.T) {
	top, mainTip, _ := fixesRepo(t, fixesBare)
	scanGit(t, top, "checkout", "-q", "-b", "bump")
	head := commitFiles(t, top, map[string]string{".github/workflows/ci.yml": "name: x\n"})
	deps := noOSV()
	deps.LookPath = func(string) (string, error) {
		t.Error("osv-scanner was looked up for a range without a trigger path")
		return "", errors.New("not found")
	}

	fixed, code, errOut := fixesOnce(t, deps, top, mainTip, head)

	if code != 0 || len(fixed) != 0 || errOut != "" {
		t.Errorf("fixed %v, exit %d, stderr %q; want none, 0 and nothing", fixed, code, errOut)
	}
}

func TestFixesWithoutScannerCouldNotCheck(t *testing.T) {
	top, mainTip, featTip := fixesRepo(t, fixesBare)

	fixed, code, errOut := fixesOnce(t, noOSV(), top, mainTip, featTip)

	if code != Blocked || len(fixed) != 0 || !strings.HasPrefix(errOut, CouldNotCheckFixed) {
		t.Errorf("fixed %v, exit %d, stderr %q; want COULD NOT CHECK and %d", fixed, code, errOut, Blocked)
	}
}

func TestFixesUnknownBaseCouldNotCheck(t *testing.T) {
	top, _, featTip := fixesRepo(t, fixesBare)

	_, code, errOut := fixesOnce(t, fakeOSV(t), top, "1234567890abcdef1234567890abcdef12345678", featTip)

	if code != Blocked || !strings.HasPrefix(errOut, CouldNotCheckFixed) {
		t.Errorf("exit %d, stderr %q; want COULD NOT CHECK", code, errOut)
	}
}
