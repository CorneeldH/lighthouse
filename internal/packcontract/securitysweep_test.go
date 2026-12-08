package packcontract

import (
	"strings"
	"testing"
)

// security-sweep: the audit of the standing state of a repo and its lighthouse host, started by
// hand. It reports in the chat with evidence per finding and one outcome per phase, and routes a
// confirmed finding by the visibility of the repo, so no finding lands in public. It names no
// path, host or service of any one repo.

const securitySweep = "core/skills/security-sweep"

// Classification: fails when the skill becomes model-invocable, drops one of the three phase
// outcomes or the closing count line, stops reading the visibility before routing, routes a
// private repo to write-issue without "if installed", writes the body file anywhere but a file
// of mode 600 in a mktemp -d directory, loses the evidence bar for a file or a live command,
// drops the contract that an app-host skill asks for the pack sweep first, lets the attack path
// into a travelling transcript through the body file, or puts the title on the command line in
// double quotes, where a `$(…)` from the repo would run next to the token.
func TestSecuritySweepSkillContract(t *testing.T) {
	for variant, body := range variants(t, securitySweep) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, frontmatter(t, body), "name: lighthouse-security-sweep", "disable-model-invocation: true")
			f := flat(body)
			wantAll(t, f,
				"Phase N — passed | failed | not measurable from here (<reason>)",
				"findings: <n> · real: <n> · noise: <n> · not measurable: <phases>",
				"lighthouse forge visibility", "lighthouse forge advisory create",
				"`/lighthouse-write-issue` (if installed)",
				"`mktemp`", "mode `600`", "removes it right after the call, also when the call fails",
				"/lighthouse-security-sweep",
				"a repo finding cites `file:line` and the verbatim line",
				"a live finding cites the host, the command, the time, the exit code and the verbatim output",
				"asks the user to start `/lighthouse-security-sweep` first when that report is missing",
				`[ -n "${NAME:-}" ]`,
				"also after filing and also out of the body file",
				"The user adds the attack path in the forge's advisory form after filing",
				"--title '<title>' --body-file",
				"drop every `'` and every control character (a newline included)",
				"Run `mktemp -d` alone", "--body-file /tmp/tmp.Xa81Qe/body.md",
				"rm -rf /tmp/tmp.Xa81Qe; exit $rc")
			wantNone(t, f, `--title "<title>"`)
		})
	}
}

// Classification: fails when the skill names a source path or a term of the repo it was adopted
// from, which would make it right for one repo only. SOPS stays allowed as an example.
func TestSecuritySweepSkillNamesNoRepoTerm(t *testing.T) {
	for variant, body := range variants(t, securitySweep) {
		t.Run(variant, func(t *testing.T) {
			lower := strings.ToLower(body)
			wantNone(t, body, "src/")
			wantNone(t, lower, "paia", "beelink", "capture-api")
		})
	}
}
