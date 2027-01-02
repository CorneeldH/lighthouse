package dispatch

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// assertWrittenInstructions writes the instructions for one round-limit setting and checks path,
// content and modes.
func assertWrittenInstructions(t *testing.T, atRoundLimit, wantContent string) {
	t.Helper()
	state := t.TempDir()
	path, err := WriteInstructions(state, freshSession, atRoundLimit)
	if err != nil {
		t.Fatalf("WriteInstructions: %v", err)
	}
	if want := filepath.Join(state, "runs", freshSession, "instructions.md"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != wantContent {
		t.Errorf("content differs from instructions/*.md:\n%s", got)
	}
	skipOnWindows(t, "NTFS has no POSIX mode bits")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
	dir, err := os.Stat(filepath.Dir(path))
	if err != nil {
		t.Fatal(err)
	}
	if dir.Mode().Perm() != 0o700 {
		t.Errorf("dir mode = %v, want 0700", dir.Mode().Perm())
	}
}

func TestWriteInstructions(t *testing.T) {
	t.Parallel()
	run, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	appendix, err := os.ReadFile(filepath.Join("instructions", "round_limit_question.md"))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		atRoundLimit string
		want         string
	}{
		{"stop", string(run)},
		{"", string(run)},
		{"vraag", string(run) + string(appendix)},
	}
	for _, tc := range cases {
		t.Run("at round limit "+tc.atRoundLimit, func(t *testing.T) {
			assertWrittenInstructions(t, tc.atRoundLimit, tc.want)
		})
	}
}

func TestWriteInstructionsTightensAnExistingFile(t *testing.T) {
	t.Parallel()
	skipOnWindows(t, "NTFS has no POSIX mode bits")
	state := t.TempDir()
	dir := filepath.Join(state, "runs", freshSession)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "instructions.md"), []byte("old, longer than nothing"), 0o644); err != nil {
		t.Fatal(err)
	}
	path, err := WriteInstructions(state, freshSession, "stop")
	if err != nil {
		t.Fatalf("WriteInstructions: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("file mode = %v, want 0600", info.Mode().Perm())
	}
	if d, err := os.Stat(dir); err != nil || d.Mode().Perm() != 0o700 {
		t.Errorf("dir = %v, %v; want mode 0700", d, err)
	}
	run, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	if got, _ := os.ReadFile(path); string(got) != string(run) {
		t.Errorf("content = %q, want run.md", got)
	}
}

func TestWriteInstructionsRejectsSessionPath(t *testing.T) {
	t.Parallel()
	for _, session := range []string{"", ".", "..", "../x", "a/b"} {
		if _, err := WriteInstructions(t.TempDir(), session, "stop"); err == nil {
			t.Errorf("WriteInstructions(%q): want an error", session)
		}
	}
}

func TestWriteInstructionsContentWritesBytesVerbatim(t *testing.T) {
	t.Parallel()
	state := t.TempDir()
	path, err := WriteInstructionsContent(state, freshSession, []byte("instructies van de tick\n"))
	if err != nil {
		t.Fatalf("WriteInstructionsContent: %v", err)
	}
	if want := filepath.Join(state, "runs", freshSession, "instructions.md"); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "instructies van de tick\n" {
		t.Errorf("content = %q", got)
	}
	for _, session := range []string{"", "..", "a/b"} {
		if _, err := WriteInstructionsContent(t.TempDir(), session, []byte("x")); err == nil {
			t.Errorf("WriteInstructionsContent(%q): want an error", session)
		}
	}
	skipOnWindows(t, "NTFS has no POSIX mode bits")
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("file = %v, %v; want mode 0600", info, err)
	}
}

// run.md is the product here: these lines are what a run must read to act right.
func TestRunInstructionsPinnedText(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	// run.md wraps lines; compare on single spaces.
	text := strings.Join(strings.Fields(string(raw)), " ")
	for _, want := range []string{
		// spec §4 rule 5: the close check measures what landed, not the worktree branch.
		"First run `git fetch origin` and measure the acceptance criteria against `origin/<default branch>`, not against the worktree branch.",
		// a served repo cannot read lighthouse's docs; the binary describes its own flags.
		"`lighthouse ask --help`",
		// the hint covers every refusal before the post, not only a wrong shape.
		"When it says `nothing posted`, nothing is on the issue: fix what the message names (the shape of the call, `LIGHTHOUSE_CONTROLLER_RUN`, `lighthouse.toml` or the GitHub token) and run it again.",
		// #204: ask renders only its fixed parts in the project language; the run writes the rest.
		"Write the text you pass to `lighthouse ask` (`--task`, `--where`, `--what`, `--question`, `--option`) in the `[project] language` of `lighthouse.toml`, also when these instructions and their example are English.",
		// the flag names the run uses must be the flags of `lighthouse ask`.
		"--issue", "--phase", "--task", "--where", "--what", "--question", "--option", "--recommended",
		"--command", "--dry-run",
		// #203: a handoff after the question becomes the last turn, and the answer resumes nothing.
		"stop after it, without `/lighthouse-write-handoff`",
		"End every phase with `/lighthouse-write-handoff`, except a phase that ends with `lighthouse ask`",
		// #147: a build run pushes and hands over to write-pr; write-pr opens the PR.
		"A run that builds opens no PR itself, whatever command started it.",
		"run step V2b of `/lighthouse-write-pr`",
		"push the branch yourself with `git push -u origin HEAD`, then post the handoff `next: /lighthouse-write-pr <nr>` and stop.",
		"At `finishing-a-development-branch` this replaces push + PR.",
		"A run started with `/lighthouse-write-pr <nr>` verifies the acceptance criteria and opens the PR, the body through `--body-file`.",
		"When it opens no PR (red tests, `lighthouse evidence` exit 3 or 4, a block of `pr-create-gate`, a PR that already exists), it posts no handoff",
		"after the merge it starts `/lighthouse-close-issue`",
		"End every phase with `/lighthouse-write-handoff`, except a phase that ends with `lighthouse ask` (see above) or a `/lighthouse-write-pr` run that opened no PR",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("run.md lacks %q", want)
		}
	}
}

// Every `/lighthouse-<name>` run.md tells a run to start must be a skill of pack/core: a renamed
// skill left behind here is a command the run cannot start.
func TestRunInstructionsNameExistingSkills(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	for _, gone := range []string{"Before push + PR", "choose push + PR"} {
		if strings.Contains(text, gone) {
			t.Errorf("run.md still carries %q: a build run hands over to /lighthouse-write-pr", gone)
		}
	}
	names := regexp.MustCompile("/lighthouse-([a-z0-9-]+)").FindAllStringSubmatch(text, -1)
	if len(names) == 0 {
		t.Fatal("run.md names no /lighthouse- skill")
	}
	for _, m := range names {
		if _, err := os.Stat(filepath.Join("..", "..", "pack", "core", "skills", m[1], "SKILL.md")); err == nil {
			continue
		}
		if _, err := os.Stat(filepath.Join("..", "..", "pack", "core", "skills", m[1], "claude", "SKILL.md")); err != nil {
			t.Errorf("run.md names /lighthouse-%s, which is no skill in pack/core/skills", m[1])
		}
	}
	// The dispatcher starts fix-pr only on a red PR (#119): run.md carries no roborev rule.
	if strings.Contains(text, "roborev") {
		t.Error("run.md still carries a roborev rule")
	}
}

// #168: a Vraag whose answer is a human action is asked with `--need do`, a decision keeps `decide`.
func TestRunInstructionsNeedDoForHumanAction(t *testing.T) {
	t.Parallel()
	raw, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(raw)), " ")
	for _, want := range []string{
		"pass `--need do`",
		"a decision keeps the default `--need decide`",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("run.md lacks %q", want)
		}
	}
}

func TestBrainstormHeadlessInstructions(t *testing.T) {
	t.Parallel()
	run, err := os.ReadFile(filepath.Join("instructions", "run.md"))
	if err != nil {
		t.Fatal(err)
	}
	state := t.TempDir()
	path, err := WriteBrainstormInstructions(state, freshSession)
	if err != nil {
		t.Fatalf("WriteBrainstormInstructions: %v", err)
	}
	if want := InstructionsPath(state, freshSession); path != want {
		t.Errorf("path = %q, want %q", path, want)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.HasPrefix(got, string(run)) {
		t.Errorf("instructions do not start with run.md")
	}
	for _, want := range []string{
		"🤖 Vraag",
		"lighthouse ask",
		"AskUserQuestion",
		"lighthouse post-artefact",
		"/lighthouse-review-spec",
		"next: /superpowers:writing-plans",
		"gate 4c",
		"design questions",
		"of the handoff",
		"derive them yourself from the issue",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("instructions lack %q", want)
		}
	}
	appendix := got[len(run):]
	if strings.Contains(appendix, "round_limit") {
		t.Errorf("brainstorm appendix refers to round_limit")
	}
	if !strings.Contains(appendix, "Never `AskUserQuestion`") {
		t.Errorf("appendix does not forbid AskUserQuestion")
	}
}
