package web

import (
	"context"
	"encoding/json"
	"io/fs"
	"os/exec"
	"strings"
	"time"

	"github.com/CorneeldH/lighthouse/internal/version"
)

// Stamp is what the UI build records in ui-build.json next to the built app.
type Stamp struct {
	WebCommit string `json:"webCommit"` // last commit that touched web/ at build time
	Head      string `json:"head"`      // HEAD of the checkout at build time
	Root      string `json:"root"`      // absolute path of that checkout
	Dirty     bool   `json:"dirty"`     // the checkout had uncommitted changes
}

// Status says whether the embedded UI matches the commit the binary was built from.
type Status string

const (
	StatusOK      Status = "ok"      // the UI is current for the build commit
	StatusStale   Status = "stale"   // web/ changed after the UI was built
	StatusUnknown Status = "unknown" // it cannot be told
	StatusRelease Status = "release" // a release build: the UI is built by CI
)

// Info is the embedded UI's build commit and its status.
type Info struct {
	Commit string
	Status Status
}

// GitLog returns the last commit in root, up to rev, that touched web/.
type GitLog func(root, rev string) (string, error)

// ReadStamp reads ui-build.json from the chosen site; false when absent or broken.
func ReadStamp(site fs.FS) (Stamp, bool) {
	data, err := fs.ReadFile(site, "ui-build.json")
	if err != nil {
		return Stamp{}, false
	}
	var s Stamp
	if err := json.Unmarshal(data, &s); err != nil {
		return Stamp{}, false
	}
	return s, true
}

// Check decides the status of the embedded UI. It does no I/O of its own:
// git is the only thing it may call, and only when the heads differ.
func Check(s Stamp, haveStamp bool, vcs version.VCSInfo, released bool, git GitLog) Info {
	if released {
		return Info{Commit: s.WebCommit, Status: StatusRelease}
	}
	info := Info{Commit: s.WebCommit, Status: StatusUnknown}
	if !haveStamp || s.WebCommit == "" || s.Dirty || vcs.Modified || vcs.Revision == "" {
		return info
	}
	if s.Head == vcs.Revision {
		info.Status = StatusOK
		return info
	}
	if s.Root == "" {
		return info
	}
	last, err := git(s.Root, vcs.Revision)
	switch {
	case err != nil:
	case last == s.WebCommit:
		info.Status = StatusOK
	default:
		info.Status = StatusStale
	}
	return info
}

// Inspect checks the UI embedded in the running binary.
func Inspect() Info {
	s, ok := ReadStamp(FS())
	return Check(s, ok, version.VCS(), version.Released(), gitLog)
}

func gitLog(root, rev string) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, "git", "-C", root, "log", "-1", "--format=%H", rev, "--", "web/").Output()
	return strings.TrimSpace(string(out)), err
}
