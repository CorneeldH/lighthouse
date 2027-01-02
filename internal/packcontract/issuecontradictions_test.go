package packcontract

import "testing"

// issue-contradictions: the skill the scheduled job issue-contradictions starts. Headless it reads
// the corpus and writes one JSON result file that internal/scheduled/issuecontradictions checks
// and publishes; it never writes to an issue.

const issueContradictions = "core/skills/issue-contradictions"

// Classification: fails when the skill stops naming the two arguments, one of the four candidate
// types or a key of the result format the job parses, the exclusion list of the fixed rules, the
// literal quote per issue, or that it only reports.
func TestIssueContradictionsSkillContract(t *testing.T) {
	for variant, body := range variants(t, issueContradictions) {
		t.Run(variant, func(t *testing.T) {
			wantAll(t, frontmatter(t, body), "name: lighthouse-issue-contradictions")
			f := flat(body)
			wantAll(t, f, "`--corpus", "`--out",
				"`missing-relation`", "`opposite`", "`superseded`", "`duplicate`",
				`"candidates"`, `"type"`, `"issues"`, `"number"`, `"quote"`, `"summary"`,
				"`excluded_rules`", "**literal quote**", "This skill only reports",
				"changes no issue, no label, no relation")
		})
	}
}
