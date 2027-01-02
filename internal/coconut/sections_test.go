package coconut_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/CorneeldH/lighthouse/internal/coconut"
	"github.com/CorneeldH/lighthouse/internal/forge"
)

const evidenceBody = "## Summary\nx\n\n### Evidence #12\n\n| AC | Command | Result |\n|---|---|---|\n| AC1 | `go test ./...` | ok |\n\n## Other\ntext\n"

func TestExtractSectionEvidence(t *testing.T) {
	got, ok := coconut.ExtractSection(coconut.KindEvidence, evidenceBody, nil)
	if !ok {
		t.Fatal("ok = false, want true")
	}
	if !strings.Contains(got, "`go test ./...`") || strings.Contains(got, "Other") {
		t.Errorf("text = %q, want the table only", got)
	}
}

func TestExtractSectionNoIssue(t *testing.T) {
	got, ok := coconut.ExtractSection(coconut.KindNoIssue, "## Summary\n\nNo issue: a typo in the docs\n", nil)
	if !ok || got != "a typo in the docs" {
		t.Errorf("= %q, %v, want the reason", got, ok)
	}
}

func TestExtractSectionFragment(t *testing.T) {
	got, ok := coconut.ExtractSection(coconut.KindFragment, "", []string{"one", "two"})
	if !ok || got != "one\n\ntwo" {
		t.Errorf("= %q, %v, want the fragments joined", got, ok)
	}
}

func TestExtractSectionAbsent(t *testing.T) {
	for _, k := range []coconut.SectionKind{coconut.KindEvidence, coconut.KindNoIssue, coconut.KindFragment} {
		if got, ok := coconut.ExtractSection(k, "## Summary\nnothing here\n", nil); ok {
			t.Errorf("%s: ok = true with %q, want false", k, got)
		}
	}
	if _, ok := coconut.ExtractSection(coconut.KindNoIssue, "No issue:   \n", nil); ok {
		t.Error("an empty No issue reason is absent")
	}
	if _, ok := coconut.ExtractSection(coconut.KindEvidence, "### Evidence #3\nno table\n", nil); ok {
		t.Error("an Evidence heading without a table is absent")
	}
}

func prs(n int) []forge.PRSummary {
	base := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	out := make([]forge.PRSummary, n)
	for i := range out {
		out[i] = forge.PRSummary{Number: i + 1, MergedAt: base.Add(time.Duration(i) * time.Hour)}
	}
	return out
}

func numbers(in []forge.PRSummary) []int {
	var out []int
	for _, p := range in {
		out = append(out, p.Number)
	}
	return out
}

func TestPickSampleDeterministic(t *testing.T) {
	in := prs(23)
	a, b := coconut.PickSample(in, coconut.SampleMax), coconut.PickSample(slices.Clone(in), coconut.SampleMax)
	if !slices.Equal(numbers(a), numbers(b)) {
		t.Errorf("two runs differ: %v vs %v", numbers(a), numbers(b))
	}
	if len(a) != 5 || a[0].Number != 23 {
		t.Errorf("sample = %v, want 5 starting with the newest", numbers(a))
	}
	if all := coconut.PickSample(prs(3), 5); !slices.Equal(numbers(all), []int{3, 2, 1}) {
		t.Errorf("fewer than max = %v, want all, newest first", numbers(all))
	}
	if got := coconut.PickSample(prs(3), 0); len(got) != 0 {
		t.Errorf("max 0 = %v", numbers(got))
	}
}

func TestPickSampleSpread(t *testing.T) {
	got := numbers(coconut.PickSample(prs(10), 5))
	if !slices.Equal(got, []int{10, 8, 6, 4, 2}) {
		t.Errorf("sample = %v, want evenly spaced", got)
	}
}

func TestPickSamplePerSectionFiltersFirst(t *testing.T) {
	all := prs(20)
	all[2].Body = "No issue: only this one"
	got := coconut.SampleSection(coconut.KindNoIssue, all, coconut.SampleMax)
	if len(got) != 1 || got[0].Number != 3 {
		t.Errorf("no-issue sample = %v, want PR 3 only", numbers(got))
	}
	if plain := coconut.PickSample(all, coconut.SampleMax); slices.Contains(numbers(plain), 3) {
		t.Fatalf("plain sample %v already holds PR 3: the test proves nothing", numbers(plain))
	}
}

func fragmentServer(t *testing.T, files string, status int) *forge.GitHub {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/pulls/5/files" {
			t.Errorf("unexpected request %s", r.URL)
		}
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, files)
	}))
	t.Cleanup(srv.Close)
	g := forge.New("o/r", "tok")
	g.BaseURL = srv.URL
	return g
}

func TestChangelogFragments(t *testing.T) {
	files := `[{"filename":"changelog.d/x.md","status":"added","patch":"@@ -0,0 +1,3 @@\n+---\n+type: fixed\n+Text here"},
{"filename":"changelog.d/old.md","status":"modified","patch":"@@ -1 +1 @@\n-a\n+b"},
{"filename":"main.go","status":"added","patch":"@@ -0,0 +1 @@\n+package main"}]`
	got, err := coconut.ChangelogFragments(context.Background(), fragmentServer(t, files, 200), 5)
	if err != nil || len(got) != 1 || got[0] != "---\ntype: fixed\nText here" {
		t.Errorf("= %q, %v, want the one added fragment", got, err)
	}
	none, err := coconut.ChangelogFragments(context.Background(), fragmentServer(t, `[{"filename":"main.go","status":"added","patch":"+x"}]`, 200), 5)
	if err != nil || len(none) != 0 {
		t.Errorf("no fragment = %q, %v, want empty and no error", none, err)
	}
}

func TestChangelogFragmentsUnreadable(t *testing.T) {
	if _, err := coconut.ChangelogFragments(context.Background(), fragmentServer(t, `{"message":"boom"}`, 500), 5); err == nil {
		t.Error("a failing read is an error, never an empty list")
	}
	// A fragment without a patch (too large) cannot be read either.
	if _, err := coconut.ChangelogFragments(context.Background(), fragmentServer(t, `[{"filename":"changelog.d/x.md","status":"added"}]`, 200), 5); err == nil {
		t.Error("an added fragment without patch is an error")
	}
}

func TestWithFragments(t *testing.T) {
	read := func(_ context.Context, pr int) ([]string, error) {
		switch pr {
		case 1:
			return []string{"text"}, nil
		case 2:
			return nil, nil
		}
		return nil, fmt.Errorf("unreadable")
	}
	eligible, frags, skipped := coconut.WithFragments(context.Background(), []forge.PRSummary{{Number: 1}, {Number: 2}, {Number: 3}}, coconut.SampleMax, read)
	if len(eligible) != 1 || eligible[0].Number != 1 || skipped != 1 || len(frags[1]) != 1 {
		t.Errorf("eligible = %v, skipped = %d, want PR 1 and 1 skipped (PR 2 has none, PR 3 unreadable)", numbers(eligible), skipped)
	}
}

// At risk: one forge call per merged PR of the period (hundreds) before the sample is picked.
func TestWithFragmentsReadsOnlyUntilTheSampleIsFull(t *testing.T) {
	var prs []forge.PRSummary
	for i := 1; i <= 200; i++ {
		prs = append(prs, forge.PRSummary{Number: i, MergedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).Add(time.Duration(i) * time.Hour)})
	}
	var reads []int
	read := func(_ context.Context, pr int) ([]string, error) {
		reads = append(reads, pr)
		if pr == 199 {
			return nil, fmt.Errorf("unreadable")
		}
		return []string{"text"}, nil
	}
	eligible, _, skipped := coconut.WithFragments(context.Background(), prs, coconut.SampleMax, read)
	if len(eligible) != coconut.SampleMax || skipped != 1 || len(reads) != coconut.SampleMax+1 {
		t.Fatalf("eligible %v, skipped %d, reads %d; want %d eligible, 1 skipped, %d reads", numbers(eligible), skipped, len(reads), coconut.SampleMax, coconut.SampleMax+1)
	}
	if reads[0] != 200 {
		t.Errorf("first read = PR %d, want the newest merge (200)", reads[0])
	}
}

// pagedServer serves 100 plain files on page 1 and page2 on page 2, linked by a Link header.
func pagedServer(t *testing.T, page2 string, status2 int) *forge.GitHub {
	t.Helper()
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("page") == "2" {
			w.WriteHeader(status2)
			_, _ = fmt.Fprint(w, page2)
			return
		}
		w.Header().Set("Link", fmt.Sprintf(`<%s%s?per_page=100&page=2>; rel="next"`, srv.URL, r.URL.Path))
		var items []string
		for i := range 100 {
			items = append(items, fmt.Sprintf(`{"filename":"f%d.go","status":"added","patch":"+x"}`, i))
		}
		_, _ = fmt.Fprintf(w, "[%s]", strings.Join(items, ","))
	}))
	t.Cleanup(srv.Close)
	g := forge.New("o/r", "tok")
	g.BaseURL = srv.URL
	return g
}

func TestChangelogFragmentsOnSecondPage(t *testing.T) {
	g := pagedServer(t, `[{"filename":"changelog.d/late.md","status":"added","patch":"+late"}]`, 200)
	got, err := coconut.ChangelogFragments(context.Background(), g, 5)
	if err != nil || len(got) != 1 || got[0] != "late" {
		t.Errorf("= %q, %v, want the fragment of page 2", got, err)
	}
}

func TestChangelogFragmentsSecondPageFails(t *testing.T) {
	g := pagedServer(t, `{"message":"boom"}`, 500)
	if got, err := coconut.ChangelogFragments(context.Background(), g, 5); err == nil {
		t.Errorf("= %q, nil, want an error when page 2 fails", got)
	}
}
