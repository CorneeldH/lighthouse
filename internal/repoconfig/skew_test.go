package repoconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/config"
)

func setBinary(t *testing.T, v string) {
	t.Helper()
	old := config.BinaryVersion
	config.BinaryVersion = func() string { return v }
	t.Cleanup(func() { config.BinaryVersion = old })
}

func writeManifest(t *testing.T, dir, version string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(dir, ".lighthouse"), 0o755); err != nil {
		t.Fatal(err)
	}
	m := "version = \"" + version + "\"\n"
	if err := os.WriteFile(filepath.Join(dir, ".lighthouse", "manifest.toml"), []byte(m), 0o644); err != nil {
		t.Fatal(err)
	}
}

type skewCase struct {
	name, body string
	viaErr     bool   // the error comes from Load; otherwise from TriageErr
	key, key2  string // the two unknown keys, in the order they are reported
}

func skewCases() []skewCase {
	head := "[forge]\nrepo = \"o/r\"\n"
	return []skewCase{
		{"triage", head + "[controller]\n[controller.triage]\nmax_forward = 2\nmax_judgmentz = 1\n", false, "controller.triage.max_forward", "controller.triage.max_judgmentz"},
		{"experiment", head + experimentValid + "bogus = 1\nbogus2 = 1\n", true, "experiment.bogus", "experiment.bogus2"},
		{"schedule", head + "[[schedule]]\nname = \"a\"\njob = \"reflect\"\ncron = \"0 1 * * MON\"\nwekes = 2\nwekes2 = 1\n", true, "schedule.wekes", "schedule.wekes2"},
	}
}

func loadWithRepoVersion(t *testing.T, tt skewCase, repo string) (dir, msg string) {
	t.Helper()
	setBinary(t, "v0.41.2")
	dir = write(t, tt.body)
	writeManifest(t, dir, repo)
	r, err := Load(dir)
	if !tt.viaErr {
		err = r.TriageErr
	}
	if err == nil {
		t.Fatal("want an error")
	}
	return dir, err.Error()
}

// TestStrictReadersNameTheVersionSkew: a key the binary does not know in a repo that is newer
// than the binary gets the version message, not unknown key; with equal versions it is a typo.
func TestStrictReadersNameTheVersionSkew(t *testing.T) {
	for _, tt := range skewCases() {
		t.Run(tt.name+" newer", func(t *testing.T) {
			_, got := loadWithRepoVersion(t, tt, "v0.43.0")
			if want := "lighthouse.toml: repo draait v0.43.0, deze binary is v0.41.2: lighthouse self-update"; got != want {
				t.Errorf("error %q, want exactly %q", got, want)
			}
		})
		t.Run(tt.name+" equal", func(t *testing.T) {
			dir, got := loadWithRepoVersion(t, tt, "v0.41.2")
			p := filepath.Join(dir, "lighthouse.toml")
			want := p + ": unknown key " + tt.key + "\n" + p + ": unknown key " + tt.key2
			if got != want {
				t.Errorf("error %q, want exactly %q", got, want)
			}
		})
	}
}

const unknownJobBody = "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"new\"\njob = \"job-from-the-future\"\ncron = \"0 1 * * *\"\n[[schedule]]\nname = \"old\"\njob = \"reflect\"\ncron = \"0 2 * * *\"\n"

// Classification: config. Fails if a job this binary does not know, in a repo newer than the
// binary, makes Load fail again (every lighthouse call of an older binary, such as
// `lighthouse forge issue view`, then exits 2), or if the other schedules are dropped.
func TestUnknownScheduleJobInNewerRepoLoads(t *testing.T) {
	setBinary(t, "v0.41.2")
	dir := write(t, unknownJobBody)
	writeManifest(t, dir, "v0.43.0")
	r, err := Load(dir)
	if err != nil {
		t.Fatalf("Load err = %v, want nil: the binary is older than the repo", err)
	}
	if len(r.Schedules) != 2 || r.Schedules[0].Job != "job-from-the-future" || r.Schedules[1].Job != "reflect" {
		t.Errorf("schedules = %+v, want both blocks kept", r.Schedules)
	}
	if IsKnownScheduleJob("job-from-the-future") || !IsKnownScheduleJob("reflect") {
		t.Error("IsKnownScheduleJob wrong")
	}
}

// Fails if a typo is accepted when the binary is not older than the repo (equal, repo older, or
// no manifest), or if an empty job is accepted in a newer repo.
func TestUnknownScheduleJobStaysLoudWithoutSkew(t *testing.T) {
	for _, repo := range []string{"v0.41.2", "v0.40.0", ""} {
		setBinary(t, "v0.41.2")
		dir := write(t, unknownJobBody)
		if repo != "" {
			writeManifest(t, dir, repo)
		}
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `job "job-from-the-future" is not one of`) {
			t.Errorf("repo %q: err = %v, want is not one of", repo, err)
		}
	}
	setBinary(t, "v0.41.2")
	dir := write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"a\"\ncron = \"0 1 * * *\"\n")
	writeManifest(t, dir, "v0.43.0")
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `job "" is not one of`) {
		t.Errorf("empty job in newer repo: err = %v", err)
	}
}
