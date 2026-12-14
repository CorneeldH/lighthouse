package review

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
)

// fixtureDir holds the cases shared with tests/pack/fixtures/plan_review_record/.
const fixtureDir = "../../tests/pack/fixtures/plan_review_record"

// useHeadings points the config at the nl headings table and a lighthouse.toml of language.
func useHeadings(t *testing.T, language string) {
	t.Helper()
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	writeFile(t, toml, "[project]\nlanguage = \""+language+"\"\n")
	t.Setenv("LIGHTHOUSE_TOML", toml)
	t.Setenv("LIGHTHOUSE_HEADINGS", "../../pack/core/headings.toml")
}

func writeFile(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func readFixture(t *testing.T, name string, into any) {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fixtureDir, name+".json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		t.Fatal(err)
	}
}

func TestOpenSectionOnlyMatchesTheLastSectionOutsideFences(t *testing.T) {
	useHeadings(t, "nl")
	var fx struct {
		Cases []struct {
			Text string `json:"text"`
			Span []int  `json:"span"`
		} `json:"cases"`
	}
	readFixture(t, "49-open-section-only-matches-the-last-section-outside-fences", &fx)
	for _, c := range fx.Cases {
		start, end, ok, err := OpenSection(c.Text)
		if err != nil {
			t.Fatal(err)
		}
		switch {
		case c.Span == nil && ok:
			t.Errorf("OpenSection(%q) = (%d, %d), want no block", c.Text, start, end)
		case c.Span != nil && (!ok || start != c.Span[0] || end != c.Span[1]):
			t.Errorf("OpenSection(%q) = (%d, %d, %v), want (%d, %d)", c.Text, start, end, ok, c.Span[0], c.Span[1])
		}
	}
}

func TestOpenAfterReviewHeadingFollowsLanguage(t *testing.T) {
	for _, language := range []string{"nl", "en"} {
		t.Run(language, func(t *testing.T) {
			useHeadings(t, language)
			var fx struct {
				Round int `json:"round"`
				Point struct {
					FindingID string `json:"finding_id"`
					Severity  string `json:"severity"`
					Section   string `json:"section"`
					Problem   string `json:"problem"`
				} `json:"point"`
				StartsWith string   `json:"starts_with"`
				Contains   []string `json:"contains"`
			}
			readFixture(t, "72-open-after-review-heading-follows-language-"+language, &fx)
			p := Point{fx.Point.FindingID, fx.Point.Severity, fx.Point.Section, fx.Point.Problem}
			block, err := RenderOpen(fx.Round, []Point{p}, "")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(block, fx.StartsWith) {
				t.Errorf("block = %q, want prefix %q", block, fx.StartsWith)
			}
			for _, want := range fx.Contains {
				if !strings.Contains(block, want) {
					t.Errorf("block = %q, want it to contain %q", block, want)
				}
			}
			// OpenSection finds the block again in every language.
			if _, _, ok, err := OpenSection("# Plan\n\n" + block); err != nil || !ok {
				t.Errorf("OpenSection does not find the block again: ok=%v err=%v", ok, err)
			}
		})
	}
}

// attemptWithRound3 is an attempt dir with one round-3 of MAJOR, BLOCKER and MINOR, the
// MAJOR decided accept, the BLOCKER reject and the MINOR minor_no.
func attemptWithRound3(t *testing.T) (attempt, sidecar string) {
	t.Helper()
	attempt = t.TempDir()
	writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"plan","chain_key":"c","attempt":"a","plan":"p.md","reviewed_sha":"x"}`)
	writeFile(t, filepath.Join(attempt, "round-3.json"), `{"findings":[
		{"severity":"MAJOR","plan_section":"Taak 1","problem":"p"},
		{"severity":"BLOCKER","plan_section":"Taak 2","problem":"q"},
		{"severity":"MINOR","problem":"r"}]}`)
	sidecar = filepath.Join(attempt, "round-3.decisions.json")
	writeFile(t, sidecar, `[{"finding_id":"r3-f1","decision":"accept","reason":"fix"},
		{"finding_id":"r3-f2","decision":"reject","reason":"no"},
		{"finding_id":"r3-f3","decision":"minor_no","reason":"x"}]`)
	return attempt, sidecar
}

func TestAcceptOpenRewritesSidecarAndDocument(t *testing.T) {
	useHeadings(t, "nl")
	attempt, sidecar := attemptWithRound3(t)
	doc := filepath.Join(t.TempDir(), "plan.md")
	writeFile(t, doc, "# Plan\n")
	block, err := AcceptOpen(attempt, doc)
	if err != nil {
		t.Fatal(err)
	}
	wantBlock := "## Open na review\n\n" +
		"Ronde 3 haalde de rondegrens met deze punten open. Ze zijn aanvaard als `accepted_open`;\n" +
		"de volgende fase of de PR-review weegt ze opnieuw.\n\n" +
		"- **r3-f1** (MAJOR, Taak 1): p\n"
	if block != wantBlock {
		t.Errorf("block = %q, want %q", block, wantBlock)
	}
	gotDoc, _ := os.ReadFile(doc)
	if string(gotDoc) != "# Plan\n\n"+wantBlock {
		t.Errorf("document = %q", gotDoc)
	}
	var rows []map[string]any
	data, _ := os.ReadFile(sidecar)
	if err := json.Unmarshal(data, &rows); err != nil {
		t.Fatal(err)
	}
	if rows[0]["decision"] != "accepted_open" || rows[0]["reason"] != "round_limit; was accept: fix" ||
		rows[1]["decision"] != "reject" || rows[2]["decision"] != "minor_no" {
		t.Errorf("sidecar = %v", rows)
	}
}

func TestAcceptOpenTwiceChangesNothing(t *testing.T) {
	useHeadings(t, "nl")
	attempt, sidecar := attemptWithRound3(t)
	doc := filepath.Join(t.TempDir(), "plan.md")
	writeFile(t, doc, "# Plan\n")
	first, err := AcceptOpen(attempt, doc)
	if err != nil {
		t.Fatal(err)
	}
	sidecarBytes, _ := os.ReadFile(sidecar)
	docBytes, _ := os.ReadFile(doc)
	second, err := AcceptOpen(attempt, doc)
	if err != nil {
		t.Fatalf("second AcceptOpen: %v: an accepted_open point must stay an open point", err)
	}
	sidecarAgain, _ := os.ReadFile(sidecar)
	docAgain, _ := os.ReadFile(doc)
	if second != first || string(sidecarAgain) != string(sidecarBytes) || string(docAgain) != string(docBytes) {
		t.Errorf("second run changed something:\nblock %q vs %q\ndoc %q vs %q", second, first, docAgain, docBytes)
	}
}

func TestAcceptOpenWithNothingOpenWritesNothing(t *testing.T) {
	useHeadings(t, "nl")
	attempt := t.TempDir()
	writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"spec","chain_key":"c","attempt":"a","spec":"s.md","reviewed_sha":"x"}`)
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"findings":[{"severity":"MAJOR","spec_section":"§1","problem":"p"}]}`)
	sidecar := filepath.Join(attempt, "round-1.decisions.json")
	writeFile(t, sidecar, `[{"finding_id":"r1-f1","decision":"defer","reason":"later"}]`)
	doc := filepath.Join(t.TempDir(), "spec.md")
	writeFile(t, doc, "# Spec\n")
	_, err := AcceptOpen(attempt, doc)
	if !errors.Is(err, ErrNoOpenPoints) {
		t.Fatalf("AcceptOpen error = %v, want ErrNoOpenPoints (defer closes a spec finding)", err)
	}
	if got, _ := os.ReadFile(doc); string(got) != "# Spec\n" {
		t.Errorf("document = %q, want it untouched", got)
	}
	if got, _ := os.ReadFile(sidecar); !strings.Contains(string(got), `"defer"`) {
		t.Errorf("sidecar = %q, want it untouched", got)
	}
}

// A config or headings error stops PROpenPoints with that error.
func TestPROpenPointsConfigErrors(t *testing.T) {
	t.Run("bad lighthouse.toml", func(t *testing.T) {
		useHeadings(t, "nl")
		toml := filepath.Join(t.TempDir(), "lighthouse.toml")
		writeFile(t, toml, "[project\n")
		t.Setenv("LIGHTHOUSE_TOML", toml)
		_, err := PROpenPoints([]string{filepath.Join(t.TempDir(), "missing.md")}, t.TempDir())
		// The rest of the message is the TOML parser's own wording.
		if want := toml + ": unreadable or not valid TOML: "; err == nil || !strings.HasPrefix(err.Error(), want) {
			t.Errorf("PROpenPoints error = %v, want prefix %q", err, want)
		}
	})
	t.Run("no headings table", func(t *testing.T) {
		useHeadings(t, "nl")
		headings := filepath.Join(t.TempDir(), "headings.toml")
		t.Setenv("LIGHTHOUSE_HEADINGS", headings)
		dir := t.TempDir()
		doc := filepath.Join(dir, "spec.md")
		writeFile(t, doc, "# Spec\n")
		_, err := PROpenPoints([]string{doc}, dir)
		if want := headings + ": file is missing"; err == nil || err.Error() != want {
			t.Errorf("PROpenPoints error = %v, want %q", err, want)
		}
	})
}

// With paths.* pointing at the work directories, a spec in the old directory is not read.
func TestOpenPointsIgnoresOldDir(t *testing.T) {
	useHeadings(t, "en")
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	writeFile(t, toml, "[project]\nlanguage = \"en\"\n[paths]\nspecs = \".lighthouse/work/specs\"\nplans = \".lighthouse/work/plans\"\n")
	t.Setenv("LIGHTHOUSE_TOML", toml)
	repo := t.TempDir()
	block, err := RenderOpen(3, []Point{{FindingID: "r3-f1", Severity: "MAJOR", Section: "S", Problem: "P"}}, "en")
	if err != nil {
		t.Fatal(err)
	}
	oldSpecs := docsDir + "developer/" + "planning/specs/"
	oldPlans := docsDir + "developer/" + "planning/plans/"
	writeFile(t, filepath.Join(repo, oldSpecs, "s.md"), "# Spec\n\n"+block)
	plan := filepath.Join(repo, oldPlans, "p.md")
	writeFile(t, plan, "# Plan\n\n**Spec:** "+oldSpecs+"s.md\n")
	out, err := PROpenPoints([]string{plan}, repo)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, oldSpecs+"s.md") {
		t.Errorf("PROpenPoints = %q, want the spec in the old directory ignored", out)
	}
}

// Classification: behaviour. Fails when configDirs adds a dir beyond the configured one, or stops
// returning the default dir for a repo without paths.*.
func TestConfigDirsOnlyTheConfiguredDir(t *testing.T) {
	toml := filepath.Join(t.TempDir(), "lighthouse.toml")
	t.Setenv("LIGHTHOUSE_TOML", toml)
	writeFile(t, toml, "[project]\nlanguage = \"en\"\n")
	def, _ := config.Default("paths.specs")
	got, err := configDirs("paths.specs")
	if want := []string{strings.Trim(fmt.Sprint(def), "/")}; err != nil || !slices.Equal(got, want) {
		t.Errorf("without paths: configDirs = %v, %v, want %v", got, err, want)
	}
	writeFile(t, toml, "[project]\nlanguage = \"en\"\n[paths]\nspecs = \".lighthouse/work/specs/\"\n")
	got, err = configDirs("paths.specs")
	if want := []string{".lighthouse/work/specs"}; err != nil || !slices.Equal(got, want) {
		t.Errorf("configured: configDirs = %v, %v, want %v", got, err, want)
	}
}
