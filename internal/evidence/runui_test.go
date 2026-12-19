//go:build !windows

package evidence

import (
	"bytes"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// The UI-form tests of Run: the image part, its provenance and `ui_setup`.

const (
	uiConfigTOML = "[project]\nlanguage = \"en\"\n[evidence]\nui_command = \"uitest\"\nui_test_dir = \"e2e/\"\n"
	uiRowCell    = "`uitest e2e/a.ts`"
	shotPath     = "5/20261219-x-scherm één.png"
)

// uiFixture is an evidence repo with one published screenshot of uiRowCell, stubs for the UI test
// and the setup commands, and the files they write.
type uiFixture struct {
	repo             evidenceRepo
	link             string
	uiMarker, setLog string
}

// newUIFixture writes the config (extra after the UI keys) and the stubs. uitest prints
// $UI_OUT (default `1 passed`) and exits $UI_EXIT; setup-a and setup-b append their name to the
// log, setup-fail exits 1, setup-slow sleeps.
func newUIFixture(t *testing.T, extra string) uiFixture {
	t.Helper()
	withConfig(t, uiConfigTOML+extra)
	f := uiFixture{repo: newEvidenceRepo(t)}
	sha := f.repo.commit(t, shotPath, "png", trailer(uiRowCell))
	f.repo.push(t)
	f.link = "https://github.com/Acme/widgets/blob/" + sha + "/5/" + url.PathEscape(strings.TrimPrefix(shotPath, "5/")) + "?raw=true"
	dir := t.TempDir()
	f.uiMarker, f.setLog = filepath.Join(dir, "ui-ran"), filepath.Join(dir, "setup.log")
	t.Setenv("UI_MARKER", f.uiMarker)
	t.Setenv("SETUP_LOG", f.setLog)
	stubBin(t, "stub UI test and setup commands", map[string]string{
		"uitest":     "touch \"$UI_MARKER\"\necho \"${UI_OUT:-1 passed}\"\nexit \"${UI_EXIT:-0}\"\n",
		"setup-a":    "echo a >> \"$SETUP_LOG\"\n",
		"setup-b":    "echo b >> \"$SETUP_LOG\"\n",
		"setup-fail": "echo kapot\nexit 1\n",
		"setup-slow": "exec sleep 30\n",
	})
	return f
}

func (f uiFixture) image() string { return "![AC 2 één](" + f.link + ")" }

// run runs the rows in the work clone and returns rc and stdout.
func (f uiFixture) run(t *testing.T, rows []row3, beforePR bool) (int, string) {
	t.Helper()
	bodyFile := filepath.Join(t.TempDir(), "body.md")
	writeFile(t, bodyFile, body(5, rows), 0o644)
	var out bytes.Buffer
	rc := Run(5, bodyFile, f.repo.work, beforePR, &out)
	return rc, out.String()
}

func wantRun(t *testing.T, rc int, out string, wantRC int, lines ...string) {
	t.Helper()
	if rc != wantRC {
		t.Errorf("rc %d, want %d; stdout:\n%s", rc, wantRC, out)
	}
	for _, line := range lines {
		if !strings.Contains(out, line) {
			t.Errorf("stdout lacks %q:\n%s", line, out)
		}
	}
}

const setupAB = "ui_setup = [\"setup-a\", \"setup-b\"]\n"

func TestRunUIRowWithScreenshotHolds(t *testing.T) {
	f := newUIFixture(t, setupAB)
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "`1 passed` · " + f.image()}}, false)
	wantRun(t, rc, out, 0, "| 1. een | holds | exit code 0, `1 passed` found |")
}

// A UI row that the built-in pytest form also allows (ui_test_dir under the default tests/) is
// still a UI row: its screenshot counts and ui_setup runs.
func TestRunUIRowOverlappingBuiltInPytestIsUI(t *testing.T) {
	withConfig(t, "[project]\nlanguage = \"en\"\n[evidence]\nui_command = \"uv run pytest\"\nui_test_dir = \"tests/e2e/\"\n"+setupAB)
	repo := newEvidenceRepo(t)
	cell := "`uv run pytest tests/e2e/a.py`"
	sha := repo.commit(t, shotPath, "png", trailer(cell))
	repo.push(t)
	link := "https://github.com/Acme/widgets/blob/" + sha + "/5/" + url.PathEscape(strings.TrimPrefix(shotPath, "5/")) + "?raw=true"
	setLog := filepath.Join(t.TempDir(), "setup.log")
	t.Setenv("SETUP_LOG", setLog)
	stubBin(t, "stub uv and setup commands", map[string]string{
		"uv":      "echo 1 passed\n",
		"setup-a": "echo a >> \"$SETUP_LOG\"\n",
		"setup-b": "echo b >> \"$SETUP_LOG\"\n",
	})
	bodyFile := filepath.Join(t.TempDir(), "body.md")
	writeFile(t, bodyFile, body(5, []row3{{"1. een", cell, "`1 passed` · ![AC 2 één](" + link + ")"}}), 0o644)
	var out bytes.Buffer
	rc := Run(5, bodyFile, repo.work, false, &out)
	wantRun(t, rc, out.String(), 0, "| 1. een | holds |")
	if raw, _ := os.ReadFile(setLog); string(raw) != "a\nb\n" {
		t.Errorf("setup log %q, want ui_setup to run for the overlapping UI row", raw)
	}
}

func TestRunImagePartOnANonUIRowIsInvalid(t *testing.T) {
	f := newUIFixture(t, setupAB)
	rc, out := f.run(t, []row3{{"1. een", "`grep -F png " + shotPath + "`", "png · " + f.image()}}, false)
	wantRun(t, rc, out, 1, "| 1. een | invalid | image part on a row that is not the UI form |")
}

func TestRunImagePartWithoutUICommandIsInvalid(t *testing.T) {
	f := newUIFixture(t, setupAB)
	withConfig(t, "[project]\nlanguage = \"en\"\n")
	rc, out := f.run(t, []row3{{"1. een", "`grep -F png " + shotPath + "`", "png · " + f.image()}}, false)
	wantRun(t, rc, out, 1, "| 1. een | invalid | image part without evidence.ui_command |")
}

func TestRunUIRowWithoutImageIsTestEvidence(t *testing.T) {
	f := newUIFixture(t, setupAB)
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed"}}, false)
	wantRun(t, rc, out, 0, "| 1. een | holds | exit code 0, `1 passed` found |")
}

func TestRunProvenanceInvalidDoesNotRunTheTest(t *testing.T) {
	f := newUIFixture(t, setupAB)
	git(t, f.repo.work, "checkout", "-q", "-b", "other")
	sha := f.repo.commit(t, "5/los.png", "los", trailer(uiRowCell))
	link := "https://github.com/Acme/widgets/blob/" + sha + "/5/los.png?raw=true"
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed · ![x](" + link + ")"}}, false)
	wantRun(t, rc, out, 1, "| 1. een | invalid | screenshot commit "+sha+" is not on origin/lighthouse-evidence |")
	if exists(f.uiMarker) || exists(f.setLog) {
		t.Error("the UI test or the setup ran for a screenshot without provenance")
	}
}

func TestRunOriginUnreachableIsUnmeasurable(t *testing.T) {
	f := newUIFixture(t, setupAB)
	git(t, f.repo.work, "remote", "set-url", "origin", filepath.Join(t.TempDir(), "gone.git"))
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}}, false)
	wantRun(t, rc, out, 4, "| 1. een | not measurable | cannot fetch origin/lighthouse-evidence")
	if exists(f.uiMarker) {
		t.Error("the UI test ran although the provenance could not be checked")
	}
}

func TestRunImageLinkOfAnotherRepoIsInvalid(t *testing.T) {
	f := newUIFixture(t, setupAB)
	link := strings.Replace(f.link, "Acme/widgets", "Evil/widgets", 1)
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed · ![x](" + link + ")"}}, false)
	wantRun(t, rc, out, 1, "| 1. een | invalid | image link: the link points to Evil/widgets, not Acme/widgets |")
}

func TestRunImageWithoutForgeRepoIsUnmeasurable(t *testing.T) {
	f := newUIFixture(t, setupAB)
	path := filepath.Join(t.TempDir(), "lighthouse.toml")
	writeFile(t, path, "[forge]\nkind = \"github\"\n"+uiConfigTOML+setupAB, 0o644)
	t.Setenv("LIGHTHOUSE_TOML", path)
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}}, false)
	wantRun(t, rc, out, 4, "| 1. een | not measurable | cannot check the image link: no forge.repo |")
}

func TestRunWithoutUISetupIsUnmeasurable(t *testing.T) {
	for name, extra := range map[string]string{"missing": "", "empty": "ui_setup = []\n"} {
		t.Run(name, func(t *testing.T) {
			f := newUIFixture(t, extra)
			rows := []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}, {"2. twee", "`grep -F x notes.txt`", "x"}}
			writeFile(t, filepath.Join(f.repo.work, "notes.txt"), "x\n", 0o644)
			rc, out := f.run(t, rows, false)
			wantRun(t, rc, out, 4, "| 1. een | not measurable | evidence.ui_setup is empty: the UI test is not prepared |",
				"| 2. twee | holds |")
			if exists(f.uiMarker) {
				t.Error("the UI test ran without ui_setup")
			}
			rc, out = f.run(t, rows, true)
			wantRun(t, rc, out, 0, "| 1. een | holds | exit code 0, `1 passed` found |")
		})
	}
}

func TestRunSetupFailsMakesUIRowsUnmeasurable(t *testing.T) {
	f := newUIFixture(t, "ui_setup = [\"setup-a\", \"setup-fail\", \"setup-b\"]\n")
	rows := []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}, {"2. twee", "`uitest e2e/b.ts`", "1 passed"}}
	rc, out := f.run(t, rows, false)
	reason := "ui_setup `setup-fail`: exit code 1"
	wantRun(t, rc, out, 4, "| 1. een | not measurable | "+reason+" |", "| 2. twee | not measurable | "+reason+" |")
	if raw, _ := os.ReadFile(f.setLog); string(raw) != "a\n" {
		t.Errorf("setup log %q, want the commands after the failing one not to run", raw)
	}
}

func TestRunTestFailsAfterSetupFails(t *testing.T) {
	f := newUIFixture(t, setupAB)
	t.Setenv("UI_EXIT", "1")
	t.Setenv("UI_OUT", "1 failed")
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}}, false)
	wantRun(t, rc, out, 1, "| 1. een | does not hold | exit code 1; missing from output: '1 passed' |")
}

func TestRunSetupRunsOnceInOrder(t *testing.T) {
	f := newUIFixture(t, setupAB)
	rows := []row3{{"1. een", uiRowCell, "1 passed · " + f.image()}, {"2. twee", "`uitest e2e/b.ts`", "1 passed"}}
	rc, out := f.run(t, rows, false)
	wantRun(t, rc, out, 0)
	if raw, _ := os.ReadFile(f.setLog); string(raw) != "a\nb\n" {
		t.Errorf("setup log %q, want \"a\\nb\\n\"", raw)
	}
	if err := os.Remove(f.setLog); err != nil {
		t.Fatal(err)
	}
	rc, out = f.run(t, rows, true)
	wantRun(t, rc, out, 0)
	if exists(f.setLog) {
		t.Error("ui_setup ran under --before-pr")
	}
}

func TestRunSetupTimeout(t *testing.T) {
	f := newUIFixture(t, "ui_setup = [\"setup-slow\"]\n")
	old := setupTimeout
	setupTimeout = time.Second
	t.Cleanup(func() { setupTimeout = old })
	rc, out := f.run(t, []row3{{"1. een", uiRowCell, "1 passed"}}, false)
	wantRun(t, rc, out, 4, "| 1. een | not measurable | ui_setup `setup-slow`: timeout after 1 s |")
}

func TestExpectedDropsTheImagePart(t *testing.T) {
	useHeadings(t)
	for result, want := range map[string]string{
		"`x` · ![a](u)":            "x",
		"`na PR: x` · ![a b](u)":   "x",
		"![logo](assets/logo.png)": "![logo](assets/logo.png)",
	} {
		if got, _ := Expected(result); got != want {
			t.Errorf("Expected(%q) = %q, want %q", result, got, want)
		}
	}
}
