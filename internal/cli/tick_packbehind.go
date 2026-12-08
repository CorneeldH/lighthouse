package cli

import (
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/pins"
)

// minorOf parses v (a leading `v` is allowed) and keeps only major.minor:
// patch is zero, prerelease and build are dropped.
func minorOf(v string) (pins.Version, error) {
	p, err := pins.ParseVersion(strings.TrimPrefix(v, "v"))
	if err != nil {
		return pins.Version{}, err
	}
	return pins.Version{Major: p.Major, Minor: p.Minor}, nil
}

// packBehind reports whether the installed pack (manifestVersion) is a minor or major
// behind the binary. A `dev` version on either side is never behind.
func packBehind(manifestVersion, binaryVersion string) (bool, error) {
	if manifestVersion == "dev" || binaryVersion == "dev" {
		return false, nil
	}
	m, err := minorOf(manifestVersion)
	if err != nil {
		return false, err
	}
	b, err := minorOf(binaryVersion)
	if err != nil {
		return false, err
	}
	return b.Compare(m) > 0, nil
}

const packBehindMarker = "<!-- lighthouse-pack-behind -->"

const packReleaseURL = "https://github.com/CorneeldH/lighthouse/releases/tag/"

func packFromMarker(v string) string {
	return "<!-- lighthouse-pack-from: " + withV(v) + " -->"
}

func packTargetMarker(v string) string {
	return "<!-- lighthouse-pack-target: " + withV(v) + " -->"
}

// packMarkerValue reads the value of the `from` or `target` machine line in body.
func packMarkerValue(body, name string) (string, bool) {
	prefix := "<!-- lighthouse-pack-" + name + ": "
	for _, line := range strings.Split(body, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, prefix) && strings.HasSuffix(line, " -->") {
			return strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(line, prefix), " -->")), true
		}
	}
	return "", false
}

func packTitle(language, from, target string) string {
	if language == "nl" {
		return fmt.Sprintf("Pakket loopt achter: %s → %s", withV(from), withV(target))
	}
	return fmt.Sprintf("Pack is behind: %s → %s", withV(from), withV(target))
}

// packIssueText writes the title and body of the pack-behind issue. The criteria name no
// version, so a refreshed target does not break them.
func packIssueText(language, headingAC, from, target string) (title, body string) {
	from, target = withV(from), withV(target)
	title = packTitle(language, from, target)
	machine := packBehindMarker + "\n" + packFromMarker(from) + "\n" + packTargetMarker(target) + "\n"
	if language == "nl" {
		body = fmt.Sprintf("Het geïnstalleerde lighthouse-pakket in deze repo is %s, de binary is %s.\n\n"+
			"De skills komen uit de repo, niet uit de binary: fixes uit de nieuwere versies komen zo niet aan. "+
			"Zie de release notes van [%s](%s%s) en [%s](%s%s).\n\n"+
			"Vervolgstap: sleep dit issue naar `Controller` voor een run van `/lighthouse-upgrade`, of draai "+
			"`/lighthouse-upgrade` (of `lighthouse init --upgrade`) zelf. Heeft de repo een oud pakket, dan kent het "+
			"nog geen controller-modus van `/lighthouse-upgrade`: draai dan `/lighthouse-upgrade` of "+
			"`lighthouse init --upgrade` zelf in plaats van het issue naar `Controller` te slepen.\n\n"+
			"### %s\n\n"+
			"- [ ] `.lighthouse/manifest.toml` staat op een hogere minor dan de `from` in de machineregel\n"+
			"- [ ] de testgate is groen (of is niet ingesteld, en dat staat in de PR)\n"+
			"- [ ] `lighthouse check-instructions` is groen\n\n%s",
			from, target, from, packReleaseURL, from, target, packReleaseURL, target, headingAC, machine)
		return title, body
	}
	body = fmt.Sprintf("The installed lighthouse pack in this repo is %s, the binary is %s.\n\n"+
		"The skills come from the repo, not from the binary: fixes in the newer versions do not reach it this way. "+
		"See the release notes of [%s](%s%s) and [%s](%s%s).\n\n"+
		"Next step: drag this issue to `Controller` for a run of `/lighthouse-upgrade`, or run "+
		"`/lighthouse-upgrade` (or `lighthouse init --upgrade`) yourself. A repo with an old pack does not have "+
		"the controller mode of `/lighthouse-upgrade` yet: then run `/lighthouse-upgrade` or "+
		"`lighthouse init --upgrade` yourself instead of dragging the issue to `Controller`.\n\n"+
		"### %s\n\n"+
		"- [ ] `.lighthouse/manifest.toml` is on a higher minor than the `from` in the machine line\n"+
		"- [ ] the test gate is green (or is not configured, and the PR says so)\n"+
		"- [ ] `lighthouse check-instructions` is green\n\n%s",
		from, target, from, packReleaseURL, from, target, packReleaseURL, target, headingAC, machine)
	return title, body
}

// packRefresh brings an existing issue body to a new target: the title and the text before
// the criteria heading are rewritten, the criteria section (heading up to the first machine
// line) stays literal and `from` stays. Without the heading only the `target` line changes.
func packRefresh(language, headingAC, body, target string) (title, newBody string) {
	from, hasFrom := packMarkerValue(body, "from")
	if hasFrom {
		title = packTitle(language, from, target)
	}
	head := "### " + headingAC
	i := strings.Index(body, head)
	if !hasFrom || i < 0 || (i > 0 && body[i-1] != '\n') {
		lines := strings.Split(body, "\n")
		for k, line := range lines {
			if strings.HasPrefix(strings.TrimSpace(line), "<!-- lighthouse-pack-target: ") {
				lines[k] = packTargetMarker(target)
			}
		}
		return title, strings.Join(lines, "\n")
	}
	criteria := body[i:]
	if j := strings.Index(criteria, packBehindMarker); j >= 0 {
		criteria = criteria[:j]
	}
	_, fresh := packIssueText(language, headingAC, from, target)
	k := strings.Index(fresh, head)
	m := strings.Index(fresh, packBehindMarker)
	return title, fresh[:k] + criteria + fresh[m:]
}
