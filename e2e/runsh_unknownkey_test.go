//go:build e2e

// Black-box tests of run.sh for a checkout binary that stops on a key of lighthouse.toml it does
// not know (a merge of main before the rebuild): the retry with `lighthouse` on the PATH, and the
// block when no binary knows the key. In a file of its own: the repeated-strings counter counts
// per file, and this file adds no string that the others already repeat.
package e2e

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/stubbin"
)

const unknownKeyErr = "config: /repo/lighthouse.toml: unknown key paths.retired\n"

const unknownKeyPayload = "{\"payload\":1}"

// fakeLHEnv sets what the fake PATH `lighthouse` prints on stdout and stderr, and its exit code.
func fakeLHEnv(out, errText, rc string) map[string]string {
	return map[string]string{"FAKE_LH_OUT": out, "FAKE_LH_ERR": errText, "FAKE_LH_RC": rc}
}

// pathBinary is the fake `lighthouse` on the PATH, checkoutBinary the one in .lighthouse/bin.
func (r *runShRepo) pathBinary() string { return filepath.Join(r.pathDir, "lighthouse") }

func (r *runShRepo) checkoutBinary() string { return filepath.Join(r.bin, "lighthouse") }

// unknownKeyCheckoutBinary is a checkout binary whose stamp is HEAD, that stops on a key it does not know.
func (r *runShRepo) unknownKeyCheckoutBinary() {
	r.t.Helper()
	stubbin.MakeScript(r.t, r.bin, filepath.Base(r.pathBinary()),
		"cat >/dev/null\nprintf '%s' '"+unknownKeyErr+"' >&2\nexit 2\n")
	writeFile(r.t, r.bin, "stamp", r.head()+"\n")
}

func TestRunShUnknownKeyRetriesWithThePathBinary(t *testing.T) {
	const blocked = "Main-commit gate: blocked\n"
	cases := []struct {
		name       string
		env        map[string]string
		wantCode   int
		wantStdout string
		wantStderr string
	}{
		{"the PATH binary knows the key: its pass goes through", fakeLHEnv("path-ok\n", "", "0"), 0, "path-ok\n", ""},
		{"the PATH binary knows the key: its block (a commit on main) stays a block",
			fakeLHEnv("", blocked, "2"), 2, "", blocked},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRunShRepo(t, runShOpts{})
			r.unknownKeyCheckoutBinary()
			got := r.call(callOpts{stdin: unknownKeyPayload, env: tc.env}, blockingHook)
			checkRunSh(t, got, tc.wantCode, tc.wantStdout, tc.wantStderr)
			if data, err := os.ReadFile(r.stdin); err != nil || string(data) != unknownKeyPayload {
				t.Errorf("the PATH binary read stdin %q (%v), want %q", data, err, unknownKeyPayload)
			}
		})
	}
}

func TestRunShUnknownKeyUnknownToBothBlocks(t *testing.T) {
	cases := []struct {
		name string
		opts runShOpts
		env  map[string]string
		bin  func(r *runShRepo) string
	}{
		{"both binaries lack the key", runShOpts{}, fakeLHEnv("", unknownKeyErr, "2"),
			(*runShRepo).pathBinary},
		{"no lighthouse on the PATH", runShOpts{noLH: true}, nil,
			(*runShRepo).checkoutBinary},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := newRunShRepo(t, tc.opts)
			r.unknownKeyCheckoutBinary()
			got := r.call(callOpts{env: tc.env}, blockingHook)
			if got.code != 2 || got.stdout != "" {
				t.Fatalf("run.sh = rc %d, stdout %q, want a block", got.code, got.stdout)
			}
			for _, want := range []string{unknownKeyErr, "COULD NOT CHECK: " + tc.bin(r),
				"the key paths.retired", ".lighthouse/bin/use-path"} {
				if !strings.Contains(got.stderr, want) {
					t.Errorf("stderr %q lacks %q", got.stderr, want)
				}
			}
		})
	}
}

func TestRunShUnknownKeyNeedsTheCheckoutBinary(t *testing.T) {
	// A PATH binary (a release) that reports an unknown key is not retried: it is the only binary.
	r := newRunShRepo(t, runShOpts{version: releaseVersion})
	checkRunSh(t, r.call(callOpts{env: fakeLHEnv("", unknownKeyErr, "2")}, blockingHook), 2, "", unknownKeyErr)
}

func TestRunShUnknownKeyPathBinaryWithoutHookCommandNamesIt(t *testing.T) {
	r := newRunShRepo(t, runShOpts{})
	r.unknownKeyCheckoutBinary()
	env := fakeLHEnv("", "Error: unknown command \"hook\" for \"x\"\n", "1")
	got := r.call(callOpts{env: env}, blockingHook)
	want := "COULD NOT CHECK: lighthouse has no hook command (" + r.pathBinary() + " is older"
	// At dev a binary without the hook command only warns; the point is that it is named.
	if !strings.Contains(got.stdout, want) {
		t.Errorf("run.sh = rc %d, stdout %q, want it to contain %q", got.code, got.stdout, want)
	}
}
