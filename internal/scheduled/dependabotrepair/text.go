package dependabotrepair

import (
	"fmt"
	"strings"
)

// issueText builds the title and the body under the marker line of a repair issue; language nl
// gets Dutch, anything else English. fails are the names of the failing checks.
func issueText(language string, r red, fails []string) (title, body string) {
	checks := "- (none named)"
	if len(fails) > 0 {
		checks = "- `" + strings.Join(fails, "`\n- `") + "`"
	}
	if language == "nl" {
		title = fmt.Sprintf("Dependabot-PR #%d is rood: %s", r.Number, r.Title)
		checks = strings.Replace(checks, "(none named)", "geen genoemd", 1)
		body = fmt.Sprintf("Dependabot-PR [#%d](%s) \"%s\" is rood.\n\n"+
			"Falende checks:\n\n%s\n\n"+
			"Repareer alleen wat de bump brak, op de branch `%s` van de PR. Is er meer nodig dan een kleine fix "+
			"(een API-wijziging die code herschrijft, een major-sprong, een afhankelijkheid die weg moet): push "+
			"niets, zet je bevindingen als comment op dit issue en op de PR, en eindig met een 🤖 Vraag.\n\n"+
			"Gebruik geen [dependabot skip] in een commit.\n",
			r.Number, r.URL, r.Title, checks, r.HeadRef)
		return title, body
	}
	title = fmt.Sprintf("Dependabot PR #%d is red: %s", r.Number, r.Title)
	body = fmt.Sprintf("Dependabot PR [#%d](%s) \"%s\" is red.\n\n"+
		"Failing checks:\n\n%s\n\n"+
		"Repair only what the bump broke, on the PR's branch `%s`. When more than a small fix is needed "+
		"(an API change that rewrites code, a major jump, a dependency that has to go): push nothing, put "+
		"your findings as a comment on this issue and on the PR, and end with a 🤖 Question.\n\n"+
		"Do not use [dependabot skip] in a commit.\n",
		r.Number, r.URL, r.Title, checks, r.HeadRef)
	return title, body
}

// closeComment says why the issue closes, from the state of the PR.
func closeComment(language string, pr int, state string) string {
	if language == "nl" {
		switch state {
		case "MERGED":
			return fmt.Sprintf("Dependabot-PR #%d is gemerged; dit issue is klaar.", pr)
		case "CLOSED":
			return fmt.Sprintf("Dependabot-PR #%d is gesloten; dit issue is klaar.", pr)
		}
		return fmt.Sprintf("Dependabot-PR #%d is weer groen; dit issue is klaar.", pr)
	}
	switch state {
	case "MERGED":
		return fmt.Sprintf("Dependabot PR #%d is merged; this issue is done.", pr)
	case "CLOSED":
		return fmt.Sprintf("Dependabot PR #%d is closed; this issue is done.", pr)
	}
	return fmt.Sprintf("Dependabot PR #%d is green again; this issue is done.", pr)
}
