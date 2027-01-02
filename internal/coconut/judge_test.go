package coconut_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

// fakeJudge gives a scripted verdict per text; a text in fail is an error, one in slow blocks
// until the context ends.
type fakeJudge struct {
	formOnly map[string]bool
	fail     map[string]bool
	slow     bool
	calls    int
}

func (j *fakeJudge) Judge(ctx context.Context, _ coconut.SectionKind, text string) (coconut.Verdict, error) {
	j.calls++
	if j.slow {
		<-ctx.Done()
		return coconut.Verdict{}, ctx.Err()
	}
	if j.fail[text] {
		return coconut.Verdict{}, errors.New("judge broke")
	}
	return coconut.Verdict{Substance: !j.formOnly[text], Reason: "because " + text}, nil
}

func prBodyWith(marker string) string {
	return "### Evidence #1\n\n| AC | Result |\n|---|---|\n| " + marker + " | ok |\n"
}

func evidencePRs(n int) []forge.PRSummary {
	var prs []forge.PRSummary
	for i := 1; i <= n; i++ {
		prs = append(prs, forge.PRSummary{
			Number:   i,
			MergedAt: time.Date(2026, 11, i, 0, 0, 0, 0, time.UTC),
			Body:     prBodyWith(fmt.Sprintf("c%d", i)),
		})
	}
	return prs
}

const evidenceName = "evidence"

func noFragments(context.Context, int) ([]string, error) { return nil, nil }

func TestSampleSectionsCountsFormOnly(t *testing.T) {
	prs := evidencePRs(5)
	j := &fakeJudge{formOnly: map[string]bool{}}
	for _, pr := range prs[:2] {
		text, _ := coconut.ExtractSection(coconut.KindEvidence, pr.Body, nil)
		j.formOnly[text] = true
	}
	got := coconut.SampleSections(context.Background(), prs, j, noFragments)[evidenceName]
	if got.Judged != 5 || len(got.FormOnly) != 2 || got.Unmeasured != "" {
		t.Fatalf("got %+v, want 5 judged, 2 form-only, measured", got)
	}
	for _, c := range got.FormOnly {
		if c.PR != 1 && c.PR != 2 || !strings.HasPrefix(c.Reason, "because") {
			t.Errorf("candidate %+v: want PR 1 or 2 with the judge's reason", c)
		}
	}
}

func TestSampleSectionsJudgeErrorSkips(t *testing.T) {
	prs := evidencePRs(3)
	text, _ := coconut.ExtractSection(coconut.KindEvidence, prs[0].Body, nil)
	j := &fakeJudge{fail: map[string]bool{text: true}}
	got := coconut.SampleSections(context.Background(), prs, j, noFragments)[evidenceName]
	if got.Judged != 2 || len(got.FormOnly) != 0 {
		t.Fatalf("got %+v, want 2 judged and none form-only (an error is never caught)", got)
	}
	if got.Skipped != 1 {
		t.Errorf("the sample must note 1 skipped: %+v", got)
	}
}

func TestAllSkippedIsUnmeasured(t *testing.T) {
	prs := evidencePRs(2)
	j := &fakeJudge{fail: map[string]bool{}}
	for _, pr := range prs {
		text, _ := coconut.ExtractSection(coconut.KindEvidence, pr.Body, nil)
		j.fail[text] = true
	}
	got := coconut.SampleSections(context.Background(), prs, j, noFragments)[evidenceName]
	if got.Judged != 0 || got.Unmeasured == "" || !strings.Contains(got.Unmeasured, "2 skipped") {
		t.Fatalf("got %+v, want unmeasured with `2 skipped`", got)
	}
}

func TestNoEligiblePRIsUnmeasured(t *testing.T) {
	got := coconut.SampleSections(context.Background(), evidencePRs(2), &fakeJudge{}, noFragments)
	for _, name := range []string{"no-issue", "changelog-fragment"} {
		if got[name].Unmeasured == "" || got[name].Judged != 0 {
			t.Errorf("%s: got %+v, want unmeasured without a PR that has it", name, got[name])
		}
	}
}

func TestFragmentsSkippedAndUnsupported(t *testing.T) {
	prs := evidencePRs(3)
	read := func(_ context.Context, pr int) ([]string, error) {
		if pr == 1 {
			return nil, errors.New("boom")
		}
		return []string{"fragment " + fmt.Sprint(pr)}, nil
	}
	got := coconut.SampleSections(context.Background(), prs, &fakeJudge{}, read)["changelog-fragment"]
	if got.Judged != 2 || got.Skipped != 1 {
		t.Fatalf("got %+v, want 2 judged, 1 skipped", got)
	}
	unsupported := func(context.Context, int) ([]string, error) {
		return nil, fmt.Errorf("x: %w", forge.ErrReportUnsupported)
	}
	got = coconut.SampleSections(context.Background(), prs, &fakeJudge{}, unsupported)["changelog-fragment"]
	if got.Unmeasured != "not supported on this forge" {
		t.Fatalf("got %+v, want `not supported on this forge`", got)
	}
}

func TestSampleDeadline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	got := coconut.SampleSections(ctx, evidencePRs(2), &fakeJudge{slow: true}, noFragments)
	for name, s := range got {
		if s.Judged != 0 || s.Unmeasured == "" {
			t.Errorf("%s: got %+v, want unmeasured", name, s)
		}
	}
	if !strings.Contains(got[evidenceName].Unmeasured, "sample deadline reached") {
		t.Errorf("evidence reason: %q", got[evidenceName].Unmeasured)
	}
}

// fakeCodex puts a `codex` script on PATH that writes body to the file after -o, and a login in
// CODEX_HOME. It returns the log of the arguments.
func fakeCodex(t *testing.T, script string) string {
	t.Helper()
	bin := t.TempDir()
	log := filepath.Join(bin, "args.log")
	body := "#!/bin/sh\necho \"$@\" > " + log + "\necho \"$CODEX_HOME\" > " + log + ".home\n" + script
	if err := os.WriteFile(filepath.Join(bin, "codex"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "auth.json"), []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("CODEX_HOME", home)
	t.Setenv("CODEX_SPECREVIEW_HOME", filepath.Join(t.TempDir(), "clean"))
	t.Setenv("PATH", bin)
	return log
}

const outScript = `out=""
while [ $# -gt 0 ]; do
  if [ "$1" = "-o" ]; then out="$2"; fi
  shift
done
`

func TestCodexJudgeParsesOutput(t *testing.T) {
	log := fakeCodex(t, outScript+`printf '{"substance": false, "reason": "only restates"}' > "$out"`+"\n")
	j, reason := coconut.NewCodexJudge(t.TempDir())
	if j == nil {
		t.Fatalf("no judge: %s", reason)
	}
	v, err := j.Judge(context.Background(), coconut.KindEvidence, "SECTION TEXT")
	if err != nil || v.Substance || v.Reason != "only restates" {
		t.Fatalf("got %+v, %v", v, err)
	}
	args, _ := os.ReadFile(log)
	clean := os.Getenv("CODEX_SPECREVIEW_HOME")
	if home, _ := os.ReadFile(log + ".home"); strings.TrimSpace(string(home)) != clean {
		t.Errorf("codex ran with CODEX_HOME %q, want the clean home %q", home, clean)
	}
	for _, want := range []string{"exec", "--sandbox read-only", "--output-schema", "-o", "SECTION TEXT"} {
		if !strings.Contains(string(args), want) {
			t.Errorf("codex args lack %q: %s", want, args)
		}
	}
}

func TestCodexJudgeMalformedOutputIsError(t *testing.T) {
	for name, out := range map[string]string{
		"invalid json":      "not json",
		"missing substance": `{"reason": "x"}`,
	} {
		t.Run(name, func(t *testing.T) {
			fakeCodex(t, outScript+"printf '%s' '"+out+"' > \"$out\"\n")
			j, reason := coconut.NewCodexJudge(t.TempDir())
			if j == nil {
				t.Fatalf("no judge: %s", reason)
			}
			if v, err := j.Judge(context.Background(), coconut.KindEvidence, "x"); err == nil {
				t.Fatalf("got %+v, want an error (never form-only)", v)
			}
		})
	}
}

func TestCodexJudgeExitNonZeroIsError(t *testing.T) {
	fakeCodex(t, "exit 3\n")
	j, _ := coconut.NewCodexJudge(t.TempDir())
	prs := evidencePRs(2)
	got := coconut.SampleSections(context.Background(), prs, j, noFragments)[evidenceName]
	if got.Judged != 0 || got.Unmeasured == "" {
		t.Fatalf("got %+v, want unmeasured (fake codex exits non-zero)", got)
	}
}

func TestNoCodexIsReason(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	j, reason := coconut.NewCodexJudge(t.TempDir())
	if j != nil || !strings.Contains(reason, "codex") {
		t.Fatalf("got %v, %q, want no judge and a reason naming codex", j, reason)
	}
}

func TestNoCodexLoginIsReason(t *testing.T) {
	fakeCodex(t, "exit 0\n")
	t.Setenv("CODEX_HOME", t.TempDir())
	j, reason := coconut.NewCodexJudge(t.TempDir())
	if j != nil || !strings.Contains(reason, "auth.json") {
		t.Fatalf("got %v, %q, want no judge and a reason naming auth.json", j, reason)
	}
}
