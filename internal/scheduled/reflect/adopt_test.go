package reflect

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: unit (the Adopter of reflect over a body). The regression surface is which
// lessons are open for adopt, that a mark is read back by the job's own parser, and that a mark
// is idempotent. Each test names the production change that makes it fail.

// adoptEnv is an Env whose Dir holds the headings of the pack, where the job reads them.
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

// adoptBody holds an undecided lesson, one with an issue, a rejected one and a skill candidate.
func adoptBody() string {
	issued := strings.Replace(valid("les-issue"), "Voorstel: een regel.\n", "Voorstel: een regel.\n→ #7\n", 1) // lighthouse: allow-language
	return doc(candidateBlock("kand", false), valid("les-open")+issued+lesson("les-rej", destHook, true, "rr:1"))
}

func keysOf(cs []scheduled.AdoptCandidate) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Key)
	}
	return out
}

func TestAdoptOpenListsUndecidedLessons(t *testing.T) {
	// Fails if Open lists a lesson with an issue or a tick, or a skill candidate, or loses the
	// verbatim block in Text.
	got, err := adopter{}.Open(adoptBody(), adoptEnv(t))
	if err != nil {
		t.Fatal(err)
	}
	if k := strings.Join(keysOf(got), ","); k != "les-open" {
		t.Fatalf("Open keys = %q, want les-open", k)
	}
	c := got[0]
	if c.Name != "Les les-open" || !strings.HasPrefix(c.Text, "### Les les-open (`les-open`)") || !strings.Contains(c.Text, "Voorstel: een regel.") { // lighthouse: allow-language
		t.Errorf("candidate = %+v", c)
	}
	if strings.Contains(c.Text, "les-issue") {
		t.Errorf("Text runs into the next block: %q", c.Text)
	}
}

func TestAdoptMarkAdopted(t *testing.T) {
	// Fails if the issue number is not written where issueRE reads it, lands on another lesson,
	// or a second call changes the body.
	env, body := adoptEnv(t), adoptBody()
	out, err := adopter{}.MarkAdopted(body, "les-open", 12, env)
	if err != nil {
		t.Fatal(err)
	}
	lb, _ := loadLabels(packHeadings(t))
	res, errs := parseBody(out, lb)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	if l, _ := res.lesson("les-open"); l.Issue != 12 {
		t.Errorf("Issue = %d, want 12", l.Issue)
	}
	if l, _ := res.lesson("les-issue"); l.Issue != 7 {
		t.Errorf("other lesson Issue = %d, want 7", l.Issue)
	}
	again, err := adopter{}.MarkAdopted(out, "les-open", 12, env)
	if err != nil || again != out {
		t.Errorf("second MarkAdopted changed the body or failed: %v", err)
	}
	if got, _ := (adopter{}).Open(out, env); len(got) != 0 {
		t.Errorf("Open after MarkAdopted = %v, want none", keysOf(got))
	}
}

func TestAdoptMarkRejected(t *testing.T) {
	// Fails if the box is not ticked through WithCheckboxes, another lesson is ticked, or a
	// second call changes the body.
	env, body := adoptEnv(t), adoptBody()
	out, err := adopter{}.MarkRejected(body, "les-open", env)
	if err != nil {
		t.Fatal(err)
	}
	lb, _ := loadLabels(packHeadings(t))
	res, errs := parseBody(out, lb)
	if len(errs) > 0 {
		t.Fatal(errs)
	}
	_, lessons := res.rejected()
	if !lessons["les-open"] || lessons["les-issue"] {
		t.Errorf("rejected = %v, want only les-open (and les-rej)", lessons)
	}
	if !strings.Contains(out, "- [x] Afgewezen") { // lighthouse: allow-language
		t.Errorf("body has no ticked box:\n%s", out)
	}
	if again, err := (adopter{}).MarkRejected(out, "les-open", env); err != nil || again != out {
		t.Errorf("second MarkRejected changed the body or failed: %v", err)
	}
}

func TestAdoptMarkUnknownKey(t *testing.T) {
	// Fails if an unknown key, or the key of a skill candidate, is accepted silently.
	env, body := adoptEnv(t), adoptBody()
	for _, key := range []string{"nope", "kand"} {
		if _, err := (adopter{}).MarkAdopted(body, key, 3, env); err == nil {
			t.Errorf("MarkAdopted(%q) = nil error", key)
		}
		if _, err := (adopter{}).MarkRejected(body, key, env); err == nil {
			t.Errorf("MarkRejected(%q) = nil error", key)
		}
	}
}

func TestAdoptMarkAdoptedOnABlockEndingInTheBox(t *testing.T) {
	// Fails if the issue line is lost or misplaced when the box is the very last line of the body.
	env := adoptEnv(t)
	body := strings.TrimRight(doc("", valid("les-last")), "\n")
	if !strings.HasSuffix(body, box(false)) {
		t.Fatalf("fixture does not end in the box: %q", body)
	}
	out, err := adopter{}.MarkAdopted(body, "les-last", 21, env)
	if err != nil {
		t.Fatal(err)
	}
	lb, _ := loadLabels(packHeadings(t))
	res, errs := parseBody(out, lb)
	if l, _ := res.lesson("les-last"); len(errs) > 0 || l.Issue != 21 {
		t.Errorf("Issue = %d, errs = %v, want 21", l.Issue, errs)
	}
}
