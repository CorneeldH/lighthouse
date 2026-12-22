package lane

import (
	"fmt"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/forge"
)

// checkMarkerPrefix opens the marker of an integration check issue; it shares no prefix with
// markerPrefix, so the two tracks never find each other's items.
const checkMarkerPrefix = "<!-- lighthouse-pin-check: "

// CheckMarker is the hidden line that lets the lane find its integration check issue again:
// pin key, the version last checked (from) and the version to check (to), each escaped.
func CheckMarker(key, from, to string) string {
	return checkMarkerPrefix + escape(key) + " " + escape(from) + " " + escape(to) + markerSuffix
}

// ParseCheckMarker finds a check marker in body. ok is false without a marker, with a malformed
// one or with a field count other than three.
func ParseCheckMarker(body string) (key, from, to string, ok bool) {
	start := strings.Index(body, checkMarkerPrefix)
	if start < 0 {
		return "", "", "", false
	}
	rest := body[start+len(checkMarkerPrefix):]
	end := strings.Index(rest, markerSuffix)
	if end < 0 {
		return "", "", "", false
	}
	fields := strings.Split(rest[:end], " ")
	if len(fields) != 3 {
		return "", "", "", false
	}
	key, ok1 := unescape(fields[0])
	from, ok2 := unescape(fields[1])
	to, ok3 := unescape(fields[2])
	if !ok1 || !ok2 || !ok3 {
		return "", "", "", false
	}
	return key, from, to, true
}

// checkFindPrefix is what every check marker of one pin key begins with, trailing space included
// so a key that is a prefix of another does not match it.
func checkFindPrefix(key string) string { return checkMarkerPrefix + escape(key) + " " }

// CheckTitle is the title of the integration check issue.
func CheckTitle(name, from, to string) string {
	return fmt.Sprintf("pins: %s %s naar %s nalopen", name, from, to)
}

// checkSteps is the short version of "Een pin-integratie nalopen" in docs/pins.md; keep them in
// agreement.
const checkSteps = `Zo loop je deze integratie na (uitleg: docs/pins.md, sectie "Een pin-integratie nalopen"):

1. Leg de releasenotes hieronder naast het pack: wat voegt de nieuwe versie toe, wijzigt of verwijdert ze?
2. Zoek in de skills, agents, hooks en docs van het pack naar wat daarop leunt of ermee overlapt.
3. Deel elke bevinding in: tegenspraak (het pack moet worden aangepast), dubbel (geen conflict, eventueel opschonen) of geen effect.
4. Uitkomst: maak voor elke tegenspraak een vervolgissue; zijn er geen, zet dan een comment "geen actie" met de tabel van bevindingen. Sluit daarna dit issue.
`

// RenderCheckBody is the body of the integration check issue for a pin raised from from to to by
// the pull request prRef names: #N, or !N for a merge request on GitLab (Applier.ref). It never carries a closing keyword and shows the releases only inside
// fences, cut to MaxExcerpt and MaxBody.
func RenderCheckBody(marker, name, from, to string, prRef string, rels []forge.Release, compareURL string) string {
	var b strings.Builder
	link := safeURL(compareURL)
	b.WriteString(marker + "\n\n")
	fmt.Fprintf(&b, "Pull request %s hoogt een pin op; dit issue vraagt het pack na te lopen op wat de nieuwe versie raakt. ", prRef)
	b.WriteString("Doe dat bij voorkeur vóór de merge; dit issue blokkeert de merge niet.\n\n")
	b.WriteString(checkSteps + "\n")
	b.WriteString(Fence(fmt.Sprintf("Pin: %s\nVorige controle: %s\nNaar: %s", cut(name, 200), cut(from, 200), cut(to, 200))) + "\n\n")
	fmt.Fprintf(&b, "Vergelijk: %s\n\n", link)
	writeReleases(&b, link, rels)
	return b.String()
}
