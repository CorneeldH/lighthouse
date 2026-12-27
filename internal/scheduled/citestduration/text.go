package citestduration

import (
	"fmt"
	"strings"
	"time"
)

func minutes(d time.Duration) string { return fmt.Sprintf("%.1f", d.Minutes()) }

// issueText builds the title and the body under the marker line of a duration issue; language nl
// gets Dutch, anything else English. slow are the slowest tests of the newest run, maybe none.
func issueText(language string, o overrun, threshold time.Duration, fromPRs bool, slow []string) (title, body string) {
	list := ""
	if len(slow) > 0 {
		list = "- `" + strings.Join(slow, "`\n- `") + "`\n\n"
	}
	if language == "nl" {
		title = fmt.Sprintf("CI-testjob %s is traag: mediaan %s min", o.Name, minutes(o.Median))
		body = fmt.Sprintf("De CI-job `%s` duurt mediaan %s minuten over de laatste %d runs; de drempel is %s minuten. "+
			"Nieuwste run: %s\n\n", o.Name, minutes(o.Median), o.Runs, minutes(threshold), o.Newest.RunURL)
		if fromPRs {
			body += "Gelezen uit de runs van gemergede pull requests: op de standaardbranch draait deze job niet.\n\n"
		}
		if list != "" {
			body += "Traagste tests in de nieuwste run:\n\n" + list
		}
		return title, body + "Moet de suite worden gesplitst of versneld?\n"
	}
	title = fmt.Sprintf("CI test job %s is slow: median %s min", o.Name, minutes(o.Median))
	body = fmt.Sprintf("The CI job `%s` takes a median of %s minutes over the last %d runs; the threshold is %s minutes. "+
		"Newest run: %s\n\n", o.Name, minutes(o.Median), o.Runs, minutes(threshold), o.Newest.RunURL)
	if fromPRs {
		body += "Read from the runs of merged pull requests: this job does not run on the default branch.\n\n"
	}
	if list != "" {
		body += "Slowest tests in the newest run:\n\n" + list
	}
	return title, body + "Should the suite be split or made faster?\n"
}
