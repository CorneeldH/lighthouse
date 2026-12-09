package cli

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"

	"github.com/CorneeldH/lighthouse/internal/checkpointscan"
)

const zeroSHA = "0000000000000000000000000000000000000000"

// fakePrePushDeps is a gitleaks of the pinned version whose bounded run fails the test unless run is set.
func fakePrePushDeps(t *testing.T, run func(argv []string) (checkpointscan.Run, error)) prePushDeps {
	t.Helper()
	return prePushDeps{
		lookGitleaks:       func() (string, error) { return "/fake/gitleaks", nil },
		runGitleaksVersion: func() (string, error) { return "v8.30.1\n", nil },
		runBounded: func(argv []string, _ checkpointscan.Limits, _ string) (checkpointscan.Run, error) {
			if run == nil {
				t.Fatalf("unexpected bounded run: %v", argv)
			}
			return run(argv)
		},
	}
}

// runPrePush runs `lighthouse secret-scan pre-push <args>` in-process with deps and stdin.
func runPrePush(t *testing.T, deps prePushDeps, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	var out, errOut bytes.Buffer
	root := &cobra.Command{Use: "lighthouse", SilenceUsage: true, SilenceErrors: true}
	root.SetIn(strings.NewReader(stdin))
	root.SetOut(&out)
	root.SetErr(&errOut)
	root.AddCommand(newSecretScanCommandWith(deps))
	root.SetArgs(append([]string{"secret-scan", "pre-push"}, args...))
	code = execute(root, &errOut)
	return code, out.String(), errOut.String()
}

// prePushCommit makes one commit on the current branch of repo and returns it.
func prePushCommit(t *testing.T, repo string) string {
	t.Helper()
	ckGit(t, repo, "commit", "-q", "--allow-empty", "-m", "work")
	return ckGit(t, repo, "rev-parse", "HEAD")
}

func writeEntireSettings(t *testing.T, repo, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(repo, ".entire"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".entire", "settings.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestSecretScanPrePushNothingToSendSkipsGitleaks(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	deps := prePushDeps{
		lookGitleaks: func() (string, error) {
			t.Error("gitleaks was looked up for a push that sends nothing")
			return "", errors.New("not found")
		},
		runGitleaksVersion: func() (string, error) { return "", errors.New("not found") },
	}

	code, _, errOut := runPrePush(t, deps, "(delete) "+zeroSHA+" refs/heads/gone "+sha+"\n", "ckpt", "https://github.com/acme/widgets.git")

	if code != 0 || errOut != "" {
		t.Errorf("code %d, stderr %q; want 0 and nothing", code, errOut)
	}
}

func TestSecretScanPrePushWithoutGitleaksIsCouldNotCheck(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	deps := prePushDeps{
		lookGitleaks:       func() (string, error) { return "", errors.New("executable file not found in $PATH") },
		runGitleaksVersion: func() (string, error) { return "", errors.New("not found") },
	}
	for _, url := range []string{"https://github.com/acme/widgets.git", filepath.Join(filepath.Dir(repo), "ckpt.git")} {
		t.Run(url, func(t *testing.T) {
			code, _, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "ckpt", url)

			if code != 10 || !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "8.30.1") {
				t.Errorf("code %d, stderr %q; want 10, COULD NOT CHECK and the pin", code, errOut)
			}
		})
	}
}

func TestSecretScanPrePushOtherVersionIsCouldNotCheck(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	deps := fakePrePushDeps(t, nil)
	deps.runGitleaksVersion = func() (string, error) { return "8.18.0\n", nil }

	code, _, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "ckpt", "https://github.com/acme/widgets.git")

	if code != 10 || !strings.Contains(errOut, "COULD NOT CHECK") || !strings.Contains(errOut, "8.30.1") || !strings.Contains(errOut, "8.18.0") {
		t.Errorf("code %d, stderr %q; want 10, COULD NOT CHECK, the pin and the version found", code, errOut)
	}
}

func TestSecretScanPrePushEntireSelfPushBlocks(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	writeEntireSettings(t, repo, `{"enabled": true}`)

	code, _, errOut := runPrePush(t, fakePrePushDeps(t, nil), "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "ckpt", "https://github.com/acme/widgets.git")

	want := "pre-push: BLOCKED — entire may push checkpoints by itself here.\n" +
		"          It does so with 'git push --no-verify', past this scan (#194).\n" +
		"          Set strategy_options.push_sessions to false in .entire/settings.json.\n"
	if code != 10 || errOut != want {
		t.Errorf("code %d, stderr %q; want 10 and %q", code, errOut, want)
	}
}

func TestSecretScanPrePushEntireRefToOtherRemoteBlocks(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	writeEntireSettings(t, repo, `{"strategy_options": {"push_sessions": false, "checkpoint_remote": {"provider": "github", "repo": "acme/ckpt"}}}`)
	url := "https://github.com/acme/widgets.git"

	code, _, errOut := runPrePush(t, fakePrePushDeps(t, nil), "refs/entire/checkpoints/01/a "+sha+" refs/entire/checkpoints/01/a "+zeroSHA+"\n", "origin", url)

	want := "pre-push: BLOCKED — refs/entire/checkpoints/01/a -> refs/entire/checkpoints/01/a is an entire ref, and 'origin' (" + url + ") is not the checkpoint remote.\n" +
		"          Checkpoints hold agent transcripts; they go only to the private checkpoint remote.\n"
	if code != 10 || errOut != want {
		t.Errorf("code %d, stderr %q; want 10 and %q", code, errOut, want)
	}
}

func TestSecretScanPrePushCeilingHitIsCouldNotCheck(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	deps := fakePrePushDeps(t, func([]string) (checkpointscan.Run, error) {
		return checkpointscan.Run{ReturnCode: -9, CeilingHit: true, Output: "partial\n"}, nil
	})

	code, _, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "ckpt", "https://github.com/acme/widgets.git")

	want := "pre-push: BLOCKED — the scan did not complete:\n" +
		"partial\n" +
		"secret-scan: ABORTED at memory ceiling (2G); raise host.scan_memory_max\n"
	if code != 10 || errOut != want {
		t.Errorf("code %d, stderr %q; want 10 and %q", code, errOut, want)
	}
}

func TestSecretScanPrePushFindingBlocksWithLabels(t *testing.T) {
	repo := ckRepo(t)
	// The hook runs in the resolved cwd; a TMPDIR behind a symlink differs from repo.
	resolved, err := filepath.EvalSymlinks(repo)
	if err != nil {
		t.Fatal(err)
	}
	sha := prePushCommit(t, repo)
	var got []string
	deps := fakePrePushDeps(t, func(argv []string) (checkpointscan.Run, error) {
		got = argv
		return checkpointscan.Run{ReturnCode: 1, Output: "Finding: REDACTED\n"}, nil
	})

	code, _, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "ckpt", "https://github.com/acme/widgets.git")

	want := "pre-push: BLOCKED — gitleaks found a secret (or could not scan) in the commits this push sends:\n" +
		"          refs/heads/main -> refs/heads/main\n" +
		"Finding: REDACTED\n" +
		"          Rotate the secret, then rewrite the commit or drop the checkpoint before pushing.\n" +
		"          A false positive belongs in .gitleaks.toml, so CI agrees with this hook.\n"
	if code != 10 || errOut != want {
		t.Errorf("code %d, stderr %q; want 10 and %q", code, errOut, want)
	}
	if len(got) < 4 || got[0] != "/fake/gitleaks" || got[1] != "git" || got[2] != resolved || got[3] != "--log-opts="+sha+" --not --remotes=ckpt" {
		t.Errorf("argv %q", got)
	}
}

func TestSecretScanPrePushCleanRangeExits0(t *testing.T) {
	repo := ckRepo(t)
	base := prePushCommit(t, repo)
	sha := prePushCommit(t, repo)
	var got []string
	deps := fakePrePushDeps(t, func(argv []string) (checkpointscan.Run, error) {
		got = argv
		return checkpointscan.Run{ReturnCode: 0, Output: "no leaks found\n"}, nil
	})

	code, _, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+base+"\n", "elsewhere", "https://github.com/acme/widgets.git")

	if code != 0 || errOut != "" {
		t.Errorf("code %d, stderr %q; want 0 and nothing", code, errOut)
	}
	if len(got) < 4 || got[3] != "--log-opts="+sha+" ^"+base {
		t.Errorf("argv %q; want the remote sha excluded and no --not for an unknown remote", got)
	}
}

func TestSecretScanPrePushUsageErrorIsCouldNotCheck(t *testing.T) {
	code, _, errOut := runPrePush(t, fakePrePushDeps(t, nil), "", "only-remote")

	if code != 10 || !strings.Contains(errOut, "COULD NOT CHECK") {
		t.Errorf("code %d, stderr %q; want 10 and COULD NOT CHECK", code, errOut)
	}
}

func TestSecretScanIsRegisteredAndHidden(t *testing.T) {
	code, out, _ := runCK(t, "--help")
	if code != 0 || strings.Contains(out, "secret-scan") {
		t.Errorf("root --help: code %d, mentions secret-scan: %v", code, strings.Contains(out, "secret-scan"))
	}
	code, _, errOut := runCK(t, "secret-scan", "pre-push")
	if code != 10 || !strings.Contains(errOut, "pre-push: COULD NOT CHECK") {
		t.Errorf("secret-scan pre-push without arguments: code %d, stderr %q", code, errOut)
	}
}

// Red when pre-push scans (or even looks for gitleaks) although components.toml has secret-scan off, as it does
// when only vuln-scan keeps the shared block installed.
func TestSecretScanPrePushOffIsSilent(t *testing.T) {
	repo := ckRepo(t)
	sha := prePushCommit(t, repo)
	if err := os.MkdirAll(filepath.Join(repo, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(repo, ".lighthouse", "components.toml"), []byte("level = \"strict\"\n\n[components]\n\"secret-scan\" = \"off\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	deps := prePushDeps{
		lookGitleaks:       func() (string, error) { return "", errors.New("executable file not found in $PATH") },
		runGitleaksVersion: func() (string, error) { return "", errors.New("not found") },
	}

	code, out, errOut := runPrePush(t, deps, "refs/heads/main "+sha+" refs/heads/main "+zeroSHA+"\n", "origin", "https://github.com/acme/widgets.git")

	if code != 0 || out != "" || errOut != "" {
		t.Errorf("code %d, stdout %q, stderr %q; want 0 and nothing", code, out, errOut)
	}
}
