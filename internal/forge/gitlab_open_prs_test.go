package forge_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
)

// ListOpenPRs lists the open merge requests with their author; only an open, non-draft merge
// request of the project itself costs the single read for its pipeline. Red when the author is
// dropped, a closed one is listed, or a draft or fork is read again.
func TestListOpenPRsGitLab(t *testing.T) {
	srv, f := gitlabOn(t, "g/p")
	by := func(extra map[string]any) map[string]any {
		extra["author"] = map[string]any{"username": "dependabot[bot]"}
		extra["head_pipeline"] = map[string]any{"status": "success"}
		return extra
	}
	srv.AddMR(mr(1, by(map[string]any{"updated_at": "2026-11-01T12:00:00Z"})))
	srv.AddMR(mr(2, by(map[string]any{"state": "merged"})))
	srv.AddMR(mr(3, by(map[string]any{"draft": true})))
	srv.AddMR(mr(4, by(map[string]any{"source_project_id": 2})))
	prs, err := f.ListOpenPRs(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var got [][2]string
	for _, p := range prs {
		got = append(got, [2]string{p.Author, p.Checks})
	}
	want := [][2]string{{"dependabot[bot]", "SUCCESS"}, {"dependabot[bot]", ""}, {"dependabot[bot]", ""}}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ListOpenPRs author and checks = %v, want %v (merged #2 left out)", got, want)
	}
	details := slices.DeleteFunc(srv.Requests(), func(r string) bool {
		return !strings.HasPrefix(r, "GET /api/v4/projects/g%2Fp/merge_requests/")
	})
	if !prs[0].UpdatedAt.Equal(time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)) {
		t.Errorf("UpdatedAt of #1 = %v, want the updated_at of the list", prs[0].UpdatedAt)
	}
	if want := []string{"GET /api/v4/projects/g%2Fp/merge_requests/1"}; !slices.Equal(details, want) {
		t.Errorf("single merge request reads = %q, want %q", details, want)
	}
}
