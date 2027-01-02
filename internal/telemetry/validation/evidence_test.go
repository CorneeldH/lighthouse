package validation

import (
	"context"
	"reflect"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/telemetry"
)

// Classification: pure function over a fake source. The test fails if Gather
// selects the evidence on anything but the window and the files, or counts the
// changelog fragments as shared.

type fakeSource struct {
	merge   telemetry.Commit
	commits []telemetry.Commit
	issues  []telemetry.BugIssue
	reopens []telemetry.Reopen
}

func (f fakeSource) MergeCommit(context.Context, int) (telemetry.Commit, error) { return f.merge, nil }

func (f fakeSource) CommitsAfter(context.Context, time.Time, time.Time) ([]telemetry.Commit, error) {
	return f.commits, nil
}

func (f fakeSource) IssuesMentioning(context.Context, int) ([]telemetry.BugIssue, error) {
	return f.issues, nil
}

func (f fakeSource) Reopens(context.Context, int) ([]telemetry.Reopen, error) { return f.reopens, nil }

func TestGatherDoesNotFilterOnClassification(t *testing.T) {
	merged := time.Date(2026, 11, 10, 12, 0, 0, 0, time.UTC)
	day := func(n int) time.Time { return merged.Add(time.Duration(n) * 24 * time.Hour) }
	commit := func(sha, subject string, at time.Time, files ...string) telemetry.Commit {
		return telemetry.Commit{SHA: sha, Subject: subject, At: at, Files: files}
	}
	merge := commit("m", "feat: maak a (#7)", merged, "pkg/a/a.go", "changelog.d/7.md")
	same := commit("s", "feat: verder", day(1), "changelog.d/7.md", "pkg/a/a.go")
	fragment := commit("f", "feat: ander", day(5), "changelog.d/8.md", "web/x.ts")
	sameFragment := commit("g", "chore: tekst", day(6), "changelog.d/7.md")
	sibling := commit("d", "chore: buur", day(2), "pkg/a/b.go")
	other := commit("o", "docs: elders", day(7), "docs/x.md")
	late := commit("l", "fix: laat", day(8), "pkg/a/a.go")
	issue := telemetry.BugIssue{Number: 20, Title: "na #7", CreatedAt: day(3)}
	reopen := telemetry.Reopen{At: day(4), Closer: 99}
	src := fakeSource{
		merge:   merge,
		commits: []telemetry.Commit{merge, same, sibling, fragment, sameFragment, other, late},
		issues:  []telemetry.BugIssue{issue, {Number: 21, CreatedAt: day(8)}},
		reopens: []telemetry.Reopen{reopen, {At: day(9), Closer: 7}},
	}

	got, err := Gather(context.Background(), src, 7, 3, merged)
	if err != nil {
		t.Fatal(err)
	}
	want := Evidence{
		Title: "feat: maak a (#7)", Merge: merge,
		Shared: []telemetry.Commit{same}, Nearby: []telemetry.Commit{sibling},
		Others: []telemetry.Commit{fragment, sameFragment, other},
		Issues: []telemetry.BugIssue{issue}, Reopens: []telemetry.Reopen{reopen},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("evidence = %+v, want %+v", got, want)
	}
	if files := got.SharedFiles(same); !reflect.DeepEqual(files, []string{"pkg/a/a.go"}) {
		t.Errorf("SharedFiles(same) = %v, want pkg/a/a.go only", files)
	}
}
