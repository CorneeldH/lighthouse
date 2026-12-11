package packcontract

import (
	"strings"
	"testing"
)

// Work files: a spec or plan that git ignores is never committed and lives as a version chain
// in the issue; a tracked one keeps the old behaviour. The chain skills branch on
// `git check-ignore`, post after every review round, fetch a missing work file back, and
// write-pr and close-issue carry the `Docs` row of `lighthouse architecture affected`.

// workFileSkills are the skills that write, review or read a spec or plan.
var workFileSkills = []string{
	"core/skills/review-spec", "core/skills/review-plan", startIssue, writeHandoff, writePR, closeIssue,
}

// Classification: fails when a chain skill stops deciding work file or tracked document by
// `git check-ignore -q`, and so commits a work file or skips the commit of a tracked one.
func TestWorkFileSkillsBranchOnCheckIgnore(t *testing.T) {
	for _, dir := range workFileSkills {
		for variant, body := range variants(t, dir) {
			t.Run(dir+"/"+variant, func(t *testing.T) {
				wantAll(t, body, "git check-ignore -q")
			})
		}
	}
}

// Classification: fails when a review skill stops posting the document after a round, or stops
// committing a tracked document while it no longer commits a work file.
func TestReviewSkillsPostAfterEveryRound(t *testing.T) {
	cliFlags(t, []string{"post-artefact"})
	forEachReviewVariant(t, func(t *testing.T, name, _, body string) {
		f := flat(body)
		wantAll(t, f, "lighthouse post-artefact <issue> <", "A work file is never committed")
		if name == "review-plan" {
			wantAll(t, f, "lighthouse post-artefact <issue> <plan>", "lighthouse post-artefact <issue> <spec>")
		}
	})
}

// Classification: fails when start-issue stops fetching a missing work file back from the issue
// in step 3, stops naming the `-issue-<nr>-` file form write-pr finds a work file by, or stops
// telling writing-plans to add the task that updates the area docs.
func TestStartIssueFetchesTheWorkFile(t *testing.T) {
	cliFlags(t, []string{"post-artefact", "fetch"}, "kind", "file")
	for variant, body := range variants(t, startIssue) {
		t.Run(variant, func(t *testing.T) {
			step3 := flat(section(t, body, "### 3.", "### 4."))
			wantAll(t, step3, "lighthouse post-artefact fetch <nr> --kind <spec|plan>", "--file <name>")
			wantAll(t, flat(body), "a task *Update docs*", "under `[paths] architecture`",
				"`<date>-issue-<nr>-<slug>.md` for a plan", "`<date>-issue-<nr>-<slug>-design.md` for a spec")
		})
	}
}

// Classification: fails when write-pr drops the `Docs` criterion of `lighthouse architecture
// affected` (with `--except` and its reason), its allowlist row, the post of the newest spec and
// plan, or goes back to finding the documents in the diff, where a work file never is.
func TestWritePRDocsRowAndWorkFiles(t *testing.T) {
	cliFlags(t, []string{"architecture", "affected"}, "commit", "except")
	for variant, body := range variants(t, writePR) {
		t.Run(variant, func(t *testing.T) {
			v2 := flat(writePRSection(t, body, "## V2c."))
			wantAll(t, v2, "lighthouse architecture affected", "--except <area>", "`docs(architecture): …`",
				"`not measurable`", "lighthouse post-artefact <nr> <path>")
			row := lineStarting(t, writePRSection(t, body, "## Evidence allowlist"), "| `lighthouse architecture affected` |")
			wantAll(t, row, "`--commit <sha>`", "`--except <area>`")
			v4 := flat(writePRSection(t, body, "## V4."))
			wantAll(t, v4, "`*-issue-<nr>-*.md`", "`lighthouse config paths.specs`", "`lighthouse config paths.plans`",
				"git diff --name-only --diff-filter=d origin/<default branch>...HEAD -- '*specs/*.md' '*plans/*.md'")
			wantNone(t, body, "-- '<paths.specs>/*.md'")
		})
	}
}

// Classification: fails when close-issue stops measuring each `Docs` row against the squash
// commit of its own PR (in B2a and in entry C), drops the `--except` areas, or starts updating
// docs itself.
func TestCloseIssueMeasuresTheDocsRowPerPR(t *testing.T) {
	for variant, body := range variants(t, closeIssue) {
		t.Run(variant, func(t *testing.T) {
			b2a := flat(closeIssueB2a(t, body))
			wantAll(t, b2a, "`Docs` row", "--commit <sha>", "`--except` areas stay",
				"a criterion of its own per PR", "never updates a doc itself")
			c2 := flat(section(t, body, "### C2.", "### C3."))
			wantAll(t, c2, "A `Docs` row", "`--commit <sha>` of the squash commit of `<pr>`")
		})
	}
}

// Classification: fails when a skill names the old planning directory literally instead of
// reading it from `lighthouse config`.
func TestNoSkillNamesThePlanningDirectory(t *testing.T) {
	for _, dir := range skillDirs(t) {
		for name, text := range unitTexts(t, dir) {
			if strings.Contains(text, "developer/planning/") {
				t.Errorf("%s/%s names developer/planning/", dir, name)
			}
		}
	}
}
