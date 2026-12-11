package review

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/orderedjson"
	"github.com/CorneeldH/lighthouse/internal/protocol"
	"github.com/CorneeldH/lighthouse/internal/testpath"
)

// metaReviewedSHA is the key of the reviewed commit in attempt.json.
const metaReviewedSHA = "reviewed_sha"

// planKind is the review kind of a plan.
const planKind = "plan"

// The cases that patch the code itself: the host judgment, a
// failing rename and the skill directories. Hosts come from a real host.toml here, where
// pytest patched `recognize`.

func TestRecordSkillDirsAreLighthouse(t *testing.T) {
	want := map[string]string{
		planKind: ".claude/skills/lighthouse-review-plan",
		"spec":   ".claude/skills/lighthouse-review-spec",
	}
	if !reflect.DeepEqual(DefaultSkillDirs, want) {
		t.Errorf("DefaultSkillDirs = %v, want %v", DefaultSkillDirs, want)
	}
}

func hostToml(t *testing.T, text string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "host.toml")
	writeFile(t, path, text)
	t.Setenv("LIGHTHOUSE_HOST_TOML", path)
}

func TestReserveWritesWithoutHostToml(t *testing.T) {
	data := t.TempDir()
	t.Setenv("LIGHTHOUSE_DATA", data)
	t.Setenv("XDG_DATA_HOME", "")
	testpath.SetHome(t, "")
	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("LIGHTHOUSE_HOST_TOML", filepath.Join(t.TempDir(), "missing.toml"))
	attemptDir := t.TempDir()
	writeFile(t, filepath.Join(attemptDir, "attempt.json"),
		`{"kind":"plan","chain_key":"chain","attempt":"att"}`)

	var stderr strings.Builder
	Reserve(attemptDir, DefaultDeps(), &stderr)

	if _, err := os.Stat(filepath.Join(data, "plan-review", "chain", ".att.tmp", "attempt.json")); err != nil {
		t.Errorf("reservation not written without host.toml: %v", err)
	}
	if stderr.Len() != 0 {
		t.Errorf("stderr = %q, want empty", stderr.String())
	}
}

func TestRecognizeController(t *testing.T) {
	tests := []struct {
		name string
		body string
		want bool
	}{
		{"true", "controller = true\n", true},
		{"false", "controller = false\ntailscale_ip = \"192.0.2.1\"\n", false},
		{"absent without ip", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hostToml(t, "[host]\nname = \"box\"\n"+tt.body)
			got, err := config.Recognize()
			if err != nil || got != tt.want {
				t.Errorf("Recognize() = %v, %v; want %v, nil", got, err, tt.want)
			}
		})
	}
}

func TestRecordWriteFailureLeavesOnlyStaging(t *testing.T) {
	attempt := t.TempDir()
	writeFile(t, filepath.Join(attempt, "attempt.json"), `{}`)
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"findings":[]}`)
	dataRoot := t.TempDir()
	record := orderedjson.NewObject()
	record.Set("kind", planKind)
	record.Set("chain_key", "chain")
	record.Set("attempt", "att")

	boom := errors.New("schijf vol")
	defer func(old func(string, string) error) { rename = old }(rename)
	rename = func(string, string) error { return boom }
	_, err := Write(attempt, record, dataRoot, "")
	if !errors.Is(err, boom) {
		t.Fatalf("Write error = %v, want %v", err, boom)
	}
	entries, _ := os.ReadDir(filepath.Join(dataRoot, "plan-review", "chain"))
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if want := []string{".att.tmp"}; !reflect.DeepEqual(names, want) {
		t.Errorf("chain dir holds %v, want only %v", names, want)
	}
	if _, err := os.Stat(filepath.Join(dataRoot, "plan-review", "chain", ".att.tmp", "record.json")); err != nil {
		t.Errorf("staging has no record.json: %v", err)
	}
}

func TestStartReservesAnAttemptWithTheReviewedCommit(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	deps := Deps{Now: func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) }}

	tmp := t.TempDir()
	attempt, err := Start(docsDir+"plan.md", repo, tmp, planKind, deps)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`/plan-review/plan/20261108T123045Z-[0-9a-f]{6}$`).MatchString(attempt) {
		t.Errorf("attempt = %s", attempt)
	}
	meta, err := ReadMeta(attempt)
	if err != nil {
		t.Fatal(err)
	}
	if meta[metaReviewedSHA] != run("rev-parse", "HEAD") || meta["plan"] != docsDir+"plan.md" || meta["chain_key"] != planKind {
		t.Errorf("attempt.json = %v", meta)
	}

	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# changed\n")
	_, err = Start(docsDir+"plan.md", repo, tmp, planKind, deps)
	var invalid *InvalidError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "commit first") {
		t.Errorf("Start on an uncommitted plan: error = %v, want an InvalidError with 'commit first'", err)
	}
}

func TestBuildRecordTrajectory(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	skill := filepath.Join(repo, ".claude", "skills", "lighthouse-review-plan")
	writeFile(t, filepath.Join(skill, "reviewer-prompt.md"), "prompt\n")
	writeFile(t, filepath.Join(skill, "findings.schema.json"), "{}\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	deps := Deps{
		CodexVersion: func() *string { v := "codex 1"; return &v },
		Now:          func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) },
	}
	attempt, err := Start(docsDir+"plan.md", repo, t.TempDir(), "plan", deps)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"review_markdown":"x","status":"s","findings":[]}`)
	in := RecordInput{
		Repo: repo, Outcome: "converged", ReviewMode: "codex", FinalSHA: run("rev-parse", "HEAD"),
		SkillDir: DefaultSkillDirs[planKind], CodexHome: t.TempDir(),
	}

	rec, err := BuildRecord(attempt, in, deps)
	if err != nil {
		t.Fatal(err)
	}
	if v, ok := rec.Get("trajectory"); !ok || v != nil {
		t.Errorf("trajectory without input = %v (present %v), want present and nil", v, ok)
	}
	if v, _ := rec.Get("schema_version"); fmt.Sprint(v) != "6" {
		t.Errorf("schema_version = %v, want 6", v)
	}

	in.Trajectory = &Trajectory{Repo: "CorneeldH/lighthouse", Issue: 376}
	rec, err = BuildRecord(attempt, in, deps)
	if err != nil {
		t.Fatal(err)
	}
	v, _ := rec.Get("trajectory")
	o, ok := v.(*orderedjson.Object)
	if !ok {
		t.Fatalf("trajectory = %#v, want an object", v)
	}
	if r, _ := o.Get("repo"); r != "CorneeldH/lighthouse" {
		t.Errorf("trajectory.repo = %v", r)
	}
	if n, _ := o.Get("issue"); fmt.Sprint(n) != "376" {
		t.Errorf("trajectory.issue = %v", n)
	}
}

func TestRecordAssignmentFields(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	skill := filepath.Join(repo, ".claude", "skills", "lighthouse-review-plan")
	writeFile(t, filepath.Join(skill, "reviewer-prompt.md"), "prompt\n")
	writeFile(t, filepath.Join(skill, "findings.schema.json"), "{}\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	deps := Deps{
		CodexVersion: func() *string { v := "codex 1"; return &v },
		Now:          func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) },
	}
	attempt, err := Start(docsDir+"plan.md", repo, t.TempDir(), "plan", deps)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"review_markdown":"x","status":"s","findings":[]}`)
	base := RecordInput{
		Repo: repo, Outcome: "converged", ReviewMode: "codex", FinalSHA: run("rev-parse", "HEAD"),
		SkillDir: DefaultSkillDirs[planKind], CodexHome: t.TempDir(),
	}
	yes, no := true, false
	const variant = "variant:plan_review=codex"

	tests := []struct {
		name        string
		assignment  string
		applied     *bool
		want        string
		wantApplied any
		wantErr     bool
	}{
		{"none given", "", nil, "standard", nil, false},
		{"standard", "standard", nil, "standard", nil, false},
		{"variant applied", variant, &yes, variant, true, false},
		{"variant not applied", variant, &no, variant, false, false},
		{"variant without applied", variant, nil, "", nil, true},
		{"unknown form", "codex", &yes, "", nil, true},
		{"variant without component and choice", "variant:foo", &yes, "", nil, true},
		{"variant with empty component", "variant:=codex", &yes, "", nil, true},
		{"variant with empty choice", "variant:plan_review=", &yes, "", nil, true},
		{"variant with unknown component", "variant:code_review=codex", &yes, "", nil, true},
		{"variant with unknown choice", "variant:plan_review=gpt", &yes, "", nil, true},
		// A variant of another component than this review's kind is rejected, not recorded.
		{"variant of another component", "variant:spec_review=codex", &yes, "", nil, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			in := base
			in.Assignment, in.AssignmentApplied = tt.assignment, tt.applied
			rec, err := BuildRecord(attempt, in, deps)
			if tt.wantErr {
				if err == nil {
					t.Fatal("BuildRecord: nil error, want one")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if v, ok := rec.Get("assignment"); !ok || v != tt.want {
				t.Errorf("assignment = %v (present %v), want %q", v, ok, tt.want)
			}
			if v, ok := rec.Get("assignment_applied"); !ok || v != tt.wantApplied {
				t.Errorf("assignment_applied = %v (present %v), want %v", v, ok, tt.wantApplied)
			}
			if v, _ := rec.Get("schema_version"); fmt.Sprint(v) != "6" {
				t.Errorf("schema_version = %v, want 6", v)
			}
		})
	}
}

// recordFixture is a committed repo with a plan and the required skill files, and an attempt
// with an empty round 1: BuildRecord on it with in succeeds.
func recordFixture(t *testing.T) (attempt string, in RecordInput, deps Deps) {
	t.Helper()
	repo := t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	skill := filepath.Join(repo, ".claude", "skills", "lighthouse-review-plan")
	writeFile(t, filepath.Join(skill, "reviewer-prompt.md"), "prompt\n")
	writeFile(t, filepath.Join(skill, "findings.schema.json"), "{}\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	deps = Deps{
		CodexVersion: func() *string { v := "codex 1"; return &v },
		Now:          func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) },
	}
	attempt, err := Start(docsDir+"plan.md", repo, t.TempDir(), "plan", deps)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"review_markdown":"x","status":"s","findings":[]}`)
	in = RecordInput{
		Repo: repo, Outcome: "converged", ReviewMode: "codex", FinalSHA: run("rev-parse", "HEAD"),
		SkillDir: DefaultSkillDirs[planKind], CodexHome: t.TempDir(),
	}
	return attempt, in, deps
}

// The error branches of BuildRecord, each with its exact message, and the order in which they
// are checked when more than one applies.
func TestBuildRecordErrors(t *testing.T) {
	const badSHA = "0000000000000000000000000000000000000000"
	yes := true
	tests := []struct {
		name    string
		change  func(t *testing.T, attempt string, in *RecordInput)
		want    string // the whole message, or with a trailing * its prefix
		wantErr error
	}{
		{"no attempt.json", func(t *testing.T, attempt string, _ *RecordInput) {
			if err := os.Remove(filepath.Join(attempt, "attempt.json")); err != nil {
				t.Fatal(err)
			}
		}, "open {attempt}/attempt.json: no such file or directory", os.ErrNotExist},
		{"unknown kind", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"code"}`)
		}, "unknown kind 'code'", nil},
		{"no document key", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"plan"}`)
		}, "attempt.json: missing key 'plan'", nil},
		{"no reviewed_sha", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"plan","plan":"p"}`)
		}, "attempt.json: missing key 'reviewed_sha'", nil},
		{"no chain_key", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"plan","plan":"p","reviewed_sha":"s"}`)
		}, "attempt.json: missing key 'chain_key'", nil},
		{"no attempt", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "attempt.json"), `{"kind":"plan","plan":"p","reviewed_sha":"s","chain_key":"c"}`)
		}, "attempt.json: missing key 'attempt'", nil},
		{"no rounds", func(t *testing.T, attempt string, _ *RecordInput) {
			if err := os.Remove(filepath.Join(attempt, "round-1.json")); err != nil {
				t.Fatal(err)
			}
		}, "no round-<n>.json in {attempt}", nil},
		{"fallback without reviewer model", func(_ *testing.T, _ string, in *RecordInput) {
			in.ReviewMode = "fallback"
		}, "--reviewer-model is required with --review-mode fallback", nil},
		{"reviewer model before the document sums", func(_ *testing.T, _ string, in *RecordInput) {
			in.ReviewMode, in.FinalSHA = "fallback", badSHA
		}, "--reviewer-model is required with --review-mode fallback", nil},
		{"final sha unknown", func(_ *testing.T, _ string, in *RecordInput) {
			in.FinalSHA = badSHA
		}, "git show " + badSHA + ":" + docsDir + "plan.md: exit status 128: fatal: *", nil},
		{"spec not in the final commit", func(_ *testing.T, _ string, in *RecordInput) {
			in.Specs = []string{"notes/missing.md"}
		}, "git show {final}:notes/missing.md: exit status 128: fatal: *", nil},
		{"spec before the skill files", func(t *testing.T, _ string, in *RecordInput) {
			in.Specs = []string{"notes/missing.md"}
			in.SkillDir = t.TempDir()
		}, "git show {final}:notes/missing.md: exit status 128: fatal: *", nil},
		{"required skill file missing", func(t *testing.T, _ string, in *RecordInput) {
			in.SkillDir = filepath.Join(t.TempDir(), "skill")
		}, "open {skill}/reviewer-prompt.md: no such file or directory", os.ErrNotExist},
		{"skill files before the assignment", func(t *testing.T, _ string, in *RecordInput) {
			in.SkillDir = filepath.Join(t.TempDir(), "skill")
			in.Assignment, in.AssignmentApplied = "codex", &yes
		}, "open {skill}/reviewer-prompt.md: no such file or directory", os.ErrNotExist},
		{"assignment before the budget checks", func(t *testing.T, attempt string, in *RecordInput) {
			writeFile(t, filepath.Join(attempt, "round-99999999999999999999.x.budget.json"), `{}`)
			in.Assignment, in.AssignmentApplied = "variant:spec_review=codex", &yes
		}, `assignment "variant:spec_review=codex" belongs to another component than plan_review: record --assignment standard`, nil},
		{"budget file number out of range", func(t *testing.T, attempt string, _ *RecordInput) {
			writeFile(t, filepath.Join(attempt, "round-99999999999999999999.x.budget.json"), `{}`)
		}, `strconv.Atoi: parsing "99999999999999999999": value out of range`, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			attempt, in, deps := recordFixture(t)
			tt.change(t, attempt, &in)
			want := strings.NewReplacer("{attempt}", attempt, "{final}", in.FinalSHA,
				"{skill}", in.SkillDir).Replace(tt.want)
			rec, err := BuildRecord(attempt, in, deps)
			if err == nil {
				t.Fatalf("BuildRecord = %v, nil error; want %q", rec, want)
			}
			if prefix, ok := strings.CutSuffix(want, "*"); ok {
				if !strings.HasPrefix(err.Error(), prefix) {
					t.Errorf("BuildRecord error = %q, want prefix %q", err, prefix)
				}
			} else if err.Error() != want {
				t.Errorf("BuildRecord error = %q, want %q", err, want)
			}
			if tt.wantErr != nil && !errors.Is(err, tt.wantErr) {
				t.Errorf("BuildRecord error = %v, want it to wrap %v", err, tt.wantErr)
			}
		})
	}
}

// A level given on the command line wins over the review mode and the Codex config.
func TestBuildRecordLevelGiven(t *testing.T) {
	for _, mode := range []string{"codex", "fallback"} {
		t.Run(mode, func(t *testing.T) {
			attempt, in, deps := recordFixture(t)
			writeFile(t, filepath.Join(in.CodexHome, "config.toml"), `model_reasoning_effort = "low"`+"\n")
			in.ReviewMode, in.ReviewerModel, in.Level = mode, "opus", "high"
			rec, err := BuildRecord(attempt, in, deps)
			if err != nil {
				t.Fatal(err)
			}
			if v, ok := rec.Get("level"); !ok || v != "high" {
				t.Errorf("level = %v (present %v), want high", v, ok)
			}
		})
	}
}

func TestRepoRelDoc(t *testing.T) {
	repo := t.TempDir()
	outside := filepath.Join(t.TempDir(), "x.md")
	cases := []struct{ name, doc, want, errHas string }{
		{"relative stays", "docs/p.md", "docs/p.md", ""},
		{"absolute inside becomes relative", filepath.Join(repo, "docs", "p.md"), "docs/p.md", ""},
		{"absolute outside names the given path", outside, "", outside},
		{"relative escaping the repo", "../x.md", "", "../x.md"},
	}
	for _, c := range cases {
		got, err := RepoRelDoc(repo, c.doc)
		if c.errHas != "" {
			var invalid *InvalidError
			if !errors.As(err, &invalid) || !strings.Contains(err.Error(), c.errHas) || strings.Contains(err.Error(), repo+"/") && c.name != "absolute outside names the given path" {
				t.Errorf("%s: error = %v", c.name, err)
			}
			continue
		}
		if err != nil || got != c.want {
			t.Errorf("%s: got %q, %v; want %q", c.name, got, err, c.want)
		}
	}
}

func TestStartAcceptsAnAbsoluteDocInsideTheRepo(t *testing.T) {
	repo := t.TempDir()
	run := func(args ...string) {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	deps := Deps{Now: func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) }}
	attempt, err := Start(filepath.Join(repo, "docs", "plan.md"), repo, t.TempDir(), "plan", deps)
	if err != nil {
		t.Fatal(err)
	}
	meta, err := ReadMeta(attempt)
	if err != nil {
		t.Fatal(err)
	}
	if meta["plan"] != "docs/plan.md" || meta["chain_key"] != planKind {
		t.Errorf("attempt.json = %v, want a repo-relative plan", meta)
	}
}

// workRepo is a git repo with one commit whose .gitignore hides .lighthouse/work/, and the work
// file plan at that path with text; it returns the repo, the repo-relative doc and HEAD.
func workRepo(t *testing.T, text string) (repo, doc, head string) {
	t.Helper()
	repo = t.TempDir()
	run := func(args ...string) string {
		out, err := exec.Command("git", append([]string{"-C", repo, "-c", "user.name=t", "-c", "user.email=t@t"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	writeFile(t, filepath.Join(repo, ".gitignore"), ".lighthouse/work/\n")
	skill := filepath.Join(repo, ".claude", "skills", "lighthouse-review-plan")
	writeFile(t, filepath.Join(skill, "reviewer-prompt.md"), "prompt\n")
	writeFile(t, filepath.Join(skill, "findings.schema.json"), "{}\n")
	run("init", "-q")
	run("add", "-A")
	run("commit", "-qm", "init")
	doc = ".lighthouse/work/plans/2026-01-01-issue-1-x.md"
	writeFile(t, filepath.Join(repo, doc), text)
	return repo, doc, run("rev-parse", "HEAD")
}

var workDeps = Deps{
	CodexVersion: func() *string { v := "codex 1"; return &v },
	Now:          func() time.Time { return time.Date(2026, 11, 8, 12, 30, 45, 0, time.UTC) },
}

func TestStartIgnoredDocNeedsNoCommit(t *testing.T) {
	repo, doc, head := workRepo(t, "# v1\n")
	attempt, err := Start(doc, repo, t.TempDir(), "plan", workDeps)
	if err != nil {
		t.Fatalf("Start on an ignored, uncommitted doc: %v", err)
	}
	meta, err := ReadMeta(attempt)
	if err != nil {
		t.Fatal(err)
	}
	if meta[metaReviewedSHA] != head {
		t.Errorf("reviewed_sha = %v, want HEAD %s", meta[metaReviewedSHA], head)
	}
	if meta["plan_sha256_reviewed"] != Sum([]byte("# v1\n")) {
		t.Errorf("plan_sha256_reviewed = %v", meta["plan_sha256_reviewed"])
	}
	if meta["plan_artefact_reviewed"] != protocol.ArtefactHash([]byte("# v1\n")) {
		t.Errorf("plan_artefact_reviewed = %v", meta["plan_artefact_reviewed"])
	}
}

func TestStartTrackedDocStillNeedsCommit(t *testing.T) {
	repo, _, _ := workRepo(t, "")
	writeFile(t, filepath.Join(repo, "docs", "plan.md"), "# plan\n")
	_, err := Start(docsDir+"plan.md", repo, t.TempDir(), "plan", workDeps)
	var invalid *InvalidError
	if !errors.As(err, &invalid) || !strings.Contains(err.Error(), "commit first") {
		t.Errorf("Start on an untracked, not ignored doc: error = %v, want 'commit first'", err)
	}
}

// buildWork starts an attempt on the work file, writes round 1 and builds the record.
func buildWork(t *testing.T, repo, doc, head string) (attempt string, rec *orderedjson.Object) {
	t.Helper()
	attempt, err := Start(doc, repo, t.TempDir(), "plan", workDeps)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"review_markdown":"x","status":"s","findings":[]}`)
	writeFile(t, filepath.Join(attempt, "round-1.snapshot.md"), "# v1\n")
	in := RecordInput{Repo: repo, Outcome: "converged", ReviewMode: "codex", FinalSHA: head,
		SkillDir: DefaultSkillDirs[planKind], CodexHome: t.TempDir()}
	rec, err = BuildRecord(attempt, in, workDeps)
	if err != nil {
		t.Fatal(err)
	}
	return attempt, rec
}

func TestRoundRecordsSnapshotArtefactHash(t *testing.T) {
	repo, doc, head := workRepo(t, "# v1\n")
	_, rec := buildWork(t, repo, doc, head)
	got, _ := rec.Get("round_artefacts")
	want := []any{protocol.ArtefactHash([]byte("# v1\n"))}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("round_artefacts = %v, want %v", got, want)
	}
}

func TestFinalSumDiffersWhenTextChangedAfterRound1(t *testing.T) {
	repo, doc, head := workRepo(t, "# v1\n")
	attempt, err := Start(doc, repo, t.TempDir(), "plan", workDeps)
	if err != nil {
		t.Fatal(err)
	}
	writeFile(t, filepath.Join(attempt, "round-1.json"), `{"review_markdown":"x","status":"s","findings":[]}`)
	writeFile(t, filepath.Join(repo, doc), "# v2\n")
	in := RecordInput{Repo: repo, Outcome: "converged", ReviewMode: "codex", FinalSHA: head,
		SkillDir: DefaultSkillDirs[planKind], CodexHome: t.TempDir()}
	rec, err := BuildRecord(attempt, in, workDeps)
	if err != nil {
		t.Fatal(err)
	}
	reviewed, _ := rec.Get("plan_sha256_reviewed")
	final, _ := rec.Get("plan_sha256_final")
	if reviewed != Sum([]byte("# v1\n")) || final != Sum([]byte("# v2\n")) || reviewed == final {
		t.Errorf("reviewed = %v, final = %v", reviewed, final)
	}
}

func TestWriteCopiesWorkFileIntoRecordDir(t *testing.T) {
	repo, doc, head := workRepo(t, "# v1\n")
	attempt, rec := buildWork(t, repo, doc, head)
	dataRoot := t.TempDir()
	final, err := Write(attempt, rec, dataRoot, "")
	if err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(final, "plan.md"))
	if err != nil || string(got) != "# v1\n" {
		t.Errorf("record copy = %q, %v; want the work file", got, err)
	}
}
