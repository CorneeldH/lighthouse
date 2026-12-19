package cli

import (
	"path/filepath"
	"testing"

	"github.com/CorneeldH/lighthouse/internal/repoconfig"
	"github.com/CorneeldH/lighthouse/internal/scheduled"
)

// Classification: config (the lighthouse.toml of this repo against the real registry). Fails if a
// [[schedule]] of this repo names a job the tick binary does not register, if its params are a
// config error (an unknown key such as the removed output_dir of reflect), or if the weekly reflect
// schedule is gone. tick has no dry run, so this is the check that the schedules bind.
func TestOwnSchedulesBind(t *testing.T) {
	repo, err := repoconfig.Load(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("load lighthouse.toml: %v", err)
	}
	jobs := map[string]bool{}
	for _, s := range repo.Schedules {
		j, ok := scheduled.Lookup(s.Job)
		if !ok {
			t.Errorf("schedule %s: no job %s in the registry", s.Name, s.Job)
			continue
		}
		if _, err := scheduled.Bind(j, s); err != nil {
			t.Errorf("schedule %s: Bind: %v", s.Name, err)
		}
		jobs[s.Job] = true
	}
	if !jobs["reflect"] {
		t.Error("lighthouse.toml has no [[schedule]] for job reflect")
	}
}
