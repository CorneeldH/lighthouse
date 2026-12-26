package archscan

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: unit (the Adopter of archscan over a body). The regression surface is which
// candidates are open, that the still-open line carries the key marker, that the job's own
// parsers still read the body after a mark, and that a mark is idempotent.

func adoptEnv(t *testing.T) scheduled.Env {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "pack", "core", "headings.toml"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "headings.toml"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	return scheduled.Env{Dir: dir}
}

const (
	keyFirst  = "eerste"
	keySecond = "tweede"
)

func adoptBody() string {
	return resultDoc(candidate("Eerste", keyFirst, false)+candidate("Tweede", keySecond, false)+candidate("Derde", "derde", true), "- #12 — Oude kandidaat\n")
}

func keysOf(cs []scheduled.AdoptCandidate) string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return strings.Join(out, ",")
}

func TestAdoptOpenListsUndecidedCandidates(t *testing.T) {
	// Fails if a rejected candidate is listed, or Text is not the verbatim raw block.
	got, err := adopter{}.Open(adoptBody(), adoptEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	if k := keysOf(got); k != "eerste,tweede" {
		t.Fatalf("Open keys = %q, want eerste,tweede", k)
	}
	if got[0].Name != "Eerste" || !strings.HasPrefix(got[0].Text, "### Eerste (`eerste`)") || !strings.Contains(got[0].Text, "Telt 12 bestanden") || strings.Contains(got[0].Text, "Tweede") { // lighthouse: allow-language
		t.Errorf("candidate = %+v", got[0])
	}
}

func TestAdoptMarkAdopted(t *testing.T) {
	// Fails if the line lands outside the still-open section, loses the key marker, breaks
	// parseResult/stillOpenRE, hides the candidate block, or a second call changes the body.
	env, body := adoptEnv(t), adoptBody()
	out, err := adopter{}.MarkAdopted(body, keyFirst, 31, env)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out, "- #31 — Eerste <!-- candidate:eerste -->") || !strings.Contains(out, "### Eerste (`eerste`)") { // lighthouse: allow-language
		t.Fatalf("body = %s", out)
	}
	assertStillReadable(t, out, env)
	if again, err := (adopter{}).MarkAdopted(out, keyFirst, 31, env); err != nil || again != out {
		t.Errorf("second MarkAdopted changed the body or failed: %v", err)
	}
}

// assertStillReadable checks what the job's own readers see of a body after MarkAdopted of the
// first candidate as issue 31.
func assertStillReadable(t *testing.T, out string, env scheduled.Env) {
	t.Helper()
	res, err := parseResult([]byte(out), testHeadings(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.StillOpen) != 2 || res.StillOpen[0] != 12 || res.StillOpen[1] != 31 {
		t.Errorf("StillOpen = %v, want [12 31]", res.StillOpen)
	}
	rejected := RejectedKeys(out)
	if rejected[keyFirst] || !rejected["derde"] {
		t.Errorf("RejectedKeys = %v", rejected)
	}
	got, _ := adopter{}.Open(out, env)
	if k := keysOf(got); k != keySecond {
		t.Errorf("Open after MarkAdopted = %q, want %s", k, keySecond)
	}
}

func TestAdoptMarkAdoptedKeepsTheStillOpenLineBeforeTheNextSection(t *testing.T) {
	// Fails if the new line is put after the next section's heading or after Methode.
	out, err := adopter{}.MarkAdopted(adoptBody(), keySecond, 40, adoptEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	i, j, k := strings.Index(out, "## Nog open"), strings.Index(out, "- #40"), strings.Index(out, "## Methode") // lighthouse: allow-language
	if i >= j || j >= k {
		t.Errorf("order wrong: heading %d, line %d, next section %d", i, j, k)
	}
}

func TestAdoptMarkRejected(t *testing.T) {
	// Fails if the box is not ticked, another candidate is ticked, or a second call changes the body.
	env := adoptEnv(t)
	out, err := adopter{}.MarkRejected(adoptBody(), keyFirst, env)
	if err != nil {
		t.Fatal(err)
	}
	if !RejectedKeys(out)[keyFirst] || RejectedKeys(out)[keySecond] {
		t.Errorf("RejectedKeys = %v", RejectedKeys(out))
	}
	if _, err := parseResult([]byte(out), testHeadings(t)); err != nil {
		t.Error(err)
	}
	if got, _ := (adopter{}).Open(out, env); keysOf(got) != keySecond {
		t.Errorf("Open after MarkRejected = %q", keysOf(got))
	}
	if again, err := (adopter{}).MarkRejected(out, keyFirst, env); err != nil || again != out {
		t.Errorf("second MarkRejected changed the body or failed: %v", err)
	}
}

func TestAdoptMarkUnknownKey(t *testing.T) {
	// Fails if an unknown key is accepted silently.
	env, body := adoptEnv(t), adoptBody()
	if _, err := (adopter{}).MarkAdopted(body, "nope", 3, env); err == nil {
		t.Error("MarkAdopted(nope) = nil error")
	}
	if _, err := (adopter{}).MarkRejected(body, "nope", env); err == nil {
		t.Error("MarkRejected(nope) = nil error")
	}
}

func TestStillOpenMarkerDoesNotBreakTheParserOrTheCheck(t *testing.T) {
	// Fails if a `<!-- candidate:key -->` behind the number changes what stillOpenRE reads, so
	// the number is lost or stillOpenErrors sees another one.
	for _, line := range []string{"- #31 — Eerste <!-- candidate:eerste -->", "* #31 — Eerste <!-- candidate:a-b_c.d -->"} {
		m := stillOpenRE.FindStringSubmatch(line)
		if m == nil || m[1] != "31" {
			t.Errorf("stillOpenRE on %q = %v, want 31", line, m)
		}
	}
}

func TestAdoptMarkAdoptedWithoutStillOpenSectionFails(t *testing.T) {
	// Fails if a body without the still-open section is accepted and the line lands outside any
	// section instead of an error.
	body := strings.Replace(adoptBody(), "## Nog open uit eerdere scans", "## Iets anders", 1) // lighthouse: allow-language
	out, err := adopter{}.MarkAdopted(body, keyFirst, 31, adoptEnv(t))
	if err == nil || out != "" {
		t.Errorf("MarkAdopted = %q, %v, want an error and no body", out, err)
	}
}

func TestCarryAdoptedKeepsTheMarkerOfAStillOpenIssue(t *testing.T) {
	// Fails if a new scan's body loses the marker of an adopted issue it still lists, puts a marker
	// on a line of another issue, or keeps one for an issue the scan dropped.
	env, h := adoptEnv(t), testHeadings(t)
	live, err := adopter{}.MarkAdopted(adoptBody(), keyFirst, 31, env)
	if err != nil {
		t.Fatal(err)
	}
	live, err = adopter{}.MarkAdopted(live, keySecond, 40, env)
	if err != nil {
		t.Fatal(err)
	}
	merged := resultDoc(candidate("Eerste", keyFirst, false)+candidate("Tweede", keySecond, false), "- #12 — Oude kandidaat\n- #31 — Eerste\n") // lighthouse: allow-language
	out := carryAdopted(live, merged, h)
	if !strings.Contains(out, "- #31 — Eerste "+candidateMarker(keyFirst)) || strings.Contains(out, candidateMarker(keySecond)) { // lighthouse: allow-language
		t.Errorf("carried body = %q", out)
	}
	if strings.Contains(out, "#12 — Oude kandidaat <!--") { // lighthouse: allow-language
		t.Errorf("marker on another issue: %q", out)
	}
	if got, _ := (adopter{}).Open(out, env); keysOf(got) != keySecond {
		t.Errorf("Open after carry = %q, want %s", keysOf(got), keySecond)
	}
	if again := carryAdopted(live, out, h); again != out {
		t.Errorf("a second carry changed the body")
	}
	if _, err := parseResult([]byte(out), h); err != nil {
		t.Error(err)
	}
}
