package repoconfig

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/BurntSushi/toml"

	"github.com/CorneeldH/lighthouse/internal/config"
	"github.com/CorneeldH/lighthouse/internal/cron"
	"github.com/CorneeldH/lighthouse/internal/versionskew"
)

// Schedule is one [[schedule]] block. Params stay untyped: the job validates them after Load.
type Schedule struct {
	Name, Job, Cron string
	// Weeks and Anchor are set together or both zero: only the weeks that are a multiple of
	// Weeks after the week of Anchor count. Anchor is midnight local time.
	Weeks  int
	Anchor time.Time
	// Profile is the profile of the run; the [controller] profile when the block has none.
	Profile string
	Params  map[string]any
}

type rawSchedule struct {
	Name    string         `toml:"name"`
	Job     string         `toml:"job"`
	Cron    string         `toml:"cron"`
	Weeks   *int           `toml:"weeks"`
	Anchor  string         `toml:"anchor"`
	Profile string         `toml:"profile"`
	Params  map[string]any `toml:"params"`
}

// scheduleJobs are the jobs a schedule can name.
var scheduleJobs = []string{"architecture-scan", "backlog-suggest", "ci-test-duration", "coconut-audit", "dependabot-repair", "design-metrics", "issue-contradictions", "map-planned", "map-refresh", "map-review", "measure-recovery", "reflect"}

// scheduleName is a branch-name-safe key.
var scheduleName = regexp.MustCompile(`^[a-z0-9-]+$`)

// schedulesFrom validates the [[schedule]] blocks and fills Profile. It reports every problem,
// naming the block by its position and, when it has one, its name.
func schedulesFrom(raws []rawSchedule, md toml.MetaData, c *Controller, path string) ([]Schedule, error) {
	errs := unknownKeyErrs(md, path, func(key string) bool { return key == "schedule" || strings.HasPrefix(key, "schedule.") })
	defaultProfile := "software"
	if c != nil {
		defaultProfile = c.Profile
	}
	var out []Schedule
	seen := map[string]bool{}
	for i, r := range raws {
		at := fmt.Sprintf("schedule[%d]", i)
		if r.Name != "" {
			at = fmt.Sprintf("schedule[%d] %q", i, r.Name)
		}
		fail := func(format string, a ...any) {
			errs = append(errs, fmt.Errorf("%s: %s: %s", path, at, fmt.Sprintf(format, a...)))
		}
		checkScheduleName(r, seen, fail)
		seen[r.Name] = true
		if jobRefused(r.Job, path) {
			fail("job %q is not one of %s", r.Job, strings.Join(scheduleJobs, ", "))
		}
		if _, err := cron.Parse(r.Cron); err != nil {
			fail("cron %q: %v", r.Cron, err)
		}
		s := Schedule{Name: r.Name, Job: r.Job, Cron: r.Cron, Profile: r.Profile, Params: r.Params}
		if s.Profile == "" {
			s.Profile = defaultProfile
		}
		setScheduleWeeks(r, &s, fail)
		out = append(out, s)
	}
	return out, errors.Join(errs...)
}

// repoNewerThanBinary reports whether the repo of the lighthouse.toml at path was upgraded with a
// newer lighthouse than this binary: then a job this binary does not know is a job it is too old
// for, not a typo. The tick planner skips such a schedule and names it (see planRepo).
func repoNewerThanBinary(path string) bool {
	return versionskew.Compare(versionskew.RepoVersion(filepath.Dir(path)), config.BinaryVersion()) == versionskew.RepoNewer
}

// jobRefused reports whether job is a config error: empty, or unknown to this binary in a repo
// that is not newer than the binary (a typo).
func jobRefused(job, path string) bool {
	if slices.Contains(scheduleJobs, job) {
		return false
	}
	return job == "" || !repoNewerThanBinary(path)
}

// IsKnownScheduleJob reports whether this binary knows job.
func IsKnownScheduleJob(job string) bool { return slices.Contains(scheduleJobs, job) }

// checkScheduleName reports an empty, malformed or duplicate name through fail.
func checkScheduleName(r rawSchedule, seen map[string]bool, fail func(string, ...any)) {
	switch {
	case r.Name == "":
		fail("name is required")
	case !scheduleName.MatchString(r.Name):
		fail("name %q must match [a-z0-9-]+", r.Name)
	case seen[r.Name]:
		fail("duplicate name %q", r.Name)
	}
}

// setScheduleWeeks validates weeks and anchor of r and fills them in s.
func setScheduleWeeks(r rawSchedule, s *Schedule, fail func(string, ...any)) {
	switch {
	case r.Weeks != nil && r.Anchor == "":
		fail("weeks needs anchor")
	case r.Weeks == nil && r.Anchor != "":
		fail("anchor needs weeks")
	case r.Weeks != nil && *r.Weeks < 1:
		fail("weeks must be at least 1")
	case r.Weeks != nil:
		a, err := time.ParseInLocation(time.DateOnly, r.Anchor, time.Local)
		if err != nil {
			fail("anchor %q is not a date YYYY-MM-DD", r.Anchor)
			return
		}
		s.Weeks, s.Anchor = *r.Weeks, a
	}
}
