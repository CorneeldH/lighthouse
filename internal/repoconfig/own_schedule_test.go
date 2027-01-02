package repoconfig

import (
	"path/filepath"
	"regexp"
	"testing"
)

// monthlyCron matches five fields with a number as day of the month and "*" as month.
var monthlyCron = regexp.MustCompile(`^\d+ \d+ \d+ \* \S+$`)

func TestOwnLighthouseTomlSchedulesDesignMetrics(t *testing.T) {
	repo, err := LoadFile(filepath.Join(ownRepoRoot(t), "lighthouse.toml"))
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	var got []Schedule
	for _, s := range repo.Schedules {
		if s.Job == "design-metrics" {
			got = append(got, s)
		}
	}
	if len(got) != 1 {
		t.Fatalf("design-metrics schedules = %+v, want exactly one", got)
	}
	if !monthlyCron.MatchString(got[0].Cron) {
		t.Errorf("cron = %q, want a monthly one (number as day of the month, * as month)", got[0].Cron)
	}
}
