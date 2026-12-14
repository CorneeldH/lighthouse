package web

import (
	"errors"
	"path/filepath"
	"testing"
	"testing/fstest"

	"github.com/CorneeldH/lighthouse/internal/version"
)

func failGit(t *testing.T) GitLog {
	return func(root, rev string) (string, error) {
		t.Helper()
		t.Fatalf("git must not be called (root %q, rev %q)", root, rev)
		return "", nil
	}
}

func fixedGit(out string, err error) GitLog {
	return func(root, rev string) (string, error) { return out, err }
}

func TestCheckReleaseIsSilent(t *testing.T) {
	got := Check(Stamp{}, false, version.VCSInfo{}, true, failGit(t))
	if got.Status != StatusRelease {
		t.Fatalf("status = %q, want %q", got.Status, StatusRelease)
	}
}

func TestCheckNoStampUnknown(t *testing.T) {
	got := Check(Stamp{}, false, version.VCSInfo{Revision: "aaa"}, false, failGit(t))
	if got.Status != StatusUnknown || got.Commit != "" {
		t.Fatalf("got %+v, want unknown with empty commit", got)
	}
}

func TestCheckEmptyWebCommitUnknown(t *testing.T) {
	got := Check(Stamp{Head: "aaa"}, true, version.VCSInfo{Revision: "aaa"}, false, failGit(t))
	if got.Status != StatusUnknown {
		t.Fatalf("status = %q, want unknown", got.Status)
	}
}

func TestCheckDirtyBuildUnknown(t *testing.T) {
	cases := map[string]struct {
		s   Stamp
		vcs version.VCSInfo
	}{
		"stamp dirty":  {Stamp{WebCommit: "w", Head: "aaa", Dirty: true}, version.VCSInfo{Revision: "aaa"}},
		"vcs modified": {Stamp{WebCommit: "w", Head: "aaa"}, version.VCSInfo{Revision: "aaa", Modified: true}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			got := Check(c.s, true, c.vcs, false, failGit(t))
			if got.Status != StatusUnknown {
				t.Fatalf("status = %q, want unknown", got.Status)
			}
		})
	}
}

func TestCheckNoRevisionUnknown(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa"}, true, version.VCSInfo{}, false, failGit(t))
	if got.Status != StatusUnknown {
		t.Fatalf("status = %q, want unknown", got.Status)
	}
}

func TestCheckSameHeadOK(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa"}, true, version.VCSInfo{Revision: "aaa"}, false, failGit(t))
	if got.Status != StatusOK || got.Commit != "w" {
		t.Fatalf("got %+v, want ok with commit w", got)
	}
}

func TestCheckWebUntouchedOK(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa", Root: "/r"}, true, version.VCSInfo{Revision: "bbb"}, false, fixedGit("w", nil))
	if got.Status != StatusOK {
		t.Fatalf("status = %q, want ok", got.Status)
	}
}

func TestCheckWebChangedStale(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa", Root: "/r"}, true, version.VCSInfo{Revision: "bbb"}, false, fixedGit("other", nil))
	if got.Status != StatusStale || got.Commit != "w" {
		t.Fatalf("got %+v, want stale with commit w", got)
	}
}

func TestCheckGitErrorUnknown(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa", Root: "/r"}, true, version.VCSInfo{Revision: "bbb"}, false, fixedGit("", errors.New("boom")))
	if got.Status != StatusUnknown {
		t.Fatalf("status = %q, want unknown", got.Status)
	}
}

func TestReadStamp(t *testing.T) {
	good := fstest.MapFS{"ui-build.json": {Data: []byte(`{"webCommit":"w","head":"h","root":"/r","dirty":true}`)}}
	s, ok := ReadStamp(good)
	if !ok || s != (Stamp{WebCommit: "w", Head: "h", Root: "/r", Dirty: true}) {
		t.Fatalf("got %+v, %v", s, ok)
	}
	if _, ok := ReadStamp(fstest.MapFS{}); ok {
		t.Fatal("missing stamp must report false")
	}
	if _, ok := ReadStamp(fstest.MapFS{"ui-build.json": {Data: []byte("{nope")}}); ok {
		t.Fatal("broken JSON must report false")
	}
}

func TestCheckEmptyRootUnknown(t *testing.T) {
	got := Check(Stamp{WebCommit: "w", Head: "aaa"}, true, version.VCSInfo{Revision: "bbb"}, false, failGit(t))
	if got.Status != StatusUnknown {
		t.Fatalf("status = %q, want unknown", got.Status)
	}
}

func TestGitLogMissingDirErrors(t *testing.T) {
	if _, err := gitLog(filepath.Join(t.TempDir(), "absent"), "HEAD"); err == nil {
		t.Fatal("want an error for a nonexistent directory")
	}
}
