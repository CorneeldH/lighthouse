package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/testpath"
)

const (
	auditGuardKey = "overlap:main-commit-gate|project/.claude/hooks/check-branch.sh"
	auditStaleKey = "overlap:main-commit-gate|project/.claude/hooks/gone.sh"
	auditGuardSh  = "#!/bin/sh\n# refuses a git commit on main\ncase \"$1\" in *\"git commit\"*) exit 2;; esac\n"
)

// auditFindingsFiles is a repository with a conflict (an unregistered script), an overlap
// candidate and a stale overlap ignore key, so every --only filter has something to remove.
func auditFindingsFiles() map[string]string {
	return map[string]string{
		auditSettings: `{"hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [` +
			`{"type": "command", "command": ".claude/hooks/check-branch.sh"}]}]}}`,
		".claude/hooks/check-branch.sh": auditGuardSh,
		".claude/hooks/oud.sh":          "#!/bin/sh\nexit 0\n",
		".lighthouse/manifest.toml":     "version = \"0.0.0\"\npackages = [\"core\"]\n",
		"lighthouse.toml":               "[agent_audit]\nignore = [\"" + auditStaleKey + "\"]\n",
	}
}

type auditJSONCase struct {
	name, golden string
	files        map[string]string
	args         []string
	code         int
}

func auditJSONCases() []auditJSONCase {
	clean := map[string]string{auditSettings: `{}`}
	broken := map[string]string{auditSettings: `{not json`}
	return []auditJSONCase{
		{"clean", "agent_audit_clean.json", clean, []string{"--repo-only"}, 0},
		{"findings", "agent_audit.json", auditFindingsFiles(), []string{"--repo-only"}, 0},
		{"strict findings", "agent_audit_strict.json", auditFindingsFiles(), []string{"--repo-only", "--strict"}, 1},
		{"strict could not check", "agent_audit_could_not_check.json", broken, []string{"--repo-only", "--strict"}, 3},
		{"only surface", "agent_audit_only_surface.json", auditFindingsFiles(), []string{"--repo-only", "--only", "surface"}, 0},
		{"only conflicts", "agent_audit_only_conflicts.json", auditFindingsFiles(), []string{"--repo-only", "--only", "conflicts"}, 0},
	}
}

// Red when `agent-audit --json` changes its bytes, its exit code, or prints more than one line.
func TestAgentAuditJSON_Golden(t *testing.T) {
	for _, tc := range auditJSONCases() {
		var out string
		ok := t.Run(tc.name, func(t *testing.T) {
			agentAuditTree(t, tc.files)
			code, o, errOut := runAgentAudit(t, append([]string{"--json"}, tc.args...)...)
			if code != tc.code || strings.Count(o, "\n") != 1 {
				t.Fatalf(outFmt, code, o, errOut)
			}
			out = o
		})
		if ok {
			compareGolden(t, tc.golden, out)
		}
	}
}

// Red when `--json` changes the exit code of `agent-audit`, or the stderr line of a COULD NOT CHECK.
func TestAgentAuditJSONExitCodesUnchanged(t *testing.T) {
	for _, tc := range auditJSONCases() {
		t.Run(tc.name, func(t *testing.T) {
			agentAuditTree(t, tc.files)
			plain, _, _ := runAgentAudit(t, tc.args...)
			withJSON, _, _ := runAgentAudit(t, append([]string{"--json"}, tc.args...)...)
			if plain != tc.code || withJSON != tc.code {
				t.Errorf("exit without --json %d, with %d, want %d", plain, withJSON, tc.code)
			}
		})
	}
}

// Red when a usage error under `--json` prints anything on stdout, or changes exit code or stderr:
// the existing exit is 2, so stdout stays empty.
func TestAgentAuditUsageErrorJSON_Golden(t *testing.T) {
	for _, args := range [][]string{{"--json", "--only", "bogus"}, {"--json", "extra"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			agentAuditTree(t, map[string]string{auditSettings: `{}`})
			code, out, errOut := runAgentAudit(t, args...)
			plainCode, plainOut, plainErr := runAgentAudit(t, args[1:]...)
			if code != 2 || out != "" || errOut == "" {
				t.Fatalf(outFmt, code, out, errOut)
			}
			if plainCode != code || plainOut != out || plainErr != errOut {
				t.Errorf("usage error differs without --json: %d %q %q", plainCode, plainOut, plainErr)
			}
		})
	}
}

// Red when a COULD NOT CHECK before the audit (no repository root, a broken lighthouse.toml) prints
// no envelope under `--json`, or changes the exit code or the stderr line.
func TestAgentAuditJSONCouldNotCheckBeforeMeasure(t *testing.T) {
	setups := map[string]func(t *testing.T){
		"no repo root": func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("LIGHTHOUSE_REPO_ROOT", "")
			t.Setenv("LIGHTHOUSE_TOML", "")
			t.Setenv("GIT_CEILING_DIRECTORIES", filepath.Dir(dir))
			testpath.SetHome(t, t.TempDir())
			t.Chdir(dir)
		},
		"broken lighthouse.toml": func(t *testing.T) {
			root := agentAuditTree(t, map[string]string{auditSettings: `{}`})
			if err := os.WriteFile(filepath.Join(root, "lighthouse.toml"), []byte("[agent_audit\n"), 0o644); err != nil {
				t.Fatal(err)
			}
		},
	}
	for name, setup := range setups {
		t.Run(name, func(t *testing.T) {
			setup(t)
			plainCode, plainOut, plainErr := runAgentAudit(t)
			code, out, errOut := runAgentAudit(t, "--json")
			if code != 3 || plainCode != code || plainOut != "" || errOut != plainErr ||
				!strings.Contains(errOut, "agent-audit: COULD NOT CHECK") {
				t.Fatalf(outFmt, code, out, errOut)
			}
			if strings.Count(out, "\n") != 1 || !strings.Contains(out, `"status":"could_not_check"`) {
				t.Errorf("no envelope on stdout: %q", out)
			}
		})
	}
}
