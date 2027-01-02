package repoconfig

import (
	"strings"
	"testing"
	"time"
)

const scheduleBlocks = `
[[schedule]]
name = "codebase-map"
job  = "map-refresh"
cron = "0 4 1 * *"

[schedule.params]
command   = "/gsd-map-codebase"
documents = ["STACK", "INTEGRATIONS", "ARCHITECTURE", "STRUCTURE", "CONVENTIONS", "TESTING", "CONCERNS"]

[[schedule]]
name    = "reflect"
job     = "reflect"
cron    = "0 1 * * MON"
weeks   = 2
anchor  = "2026-10-12"
profile = "writing"

[schedule.params]
command = "/paia-reflect-skills"
`

func TestLoadSchedules(t *testing.T) {
	r, err := Load(write(t, full+scheduleBlocks))
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Schedules) != 2 {
		t.Fatalf("schedules: %+v", r.Schedules)
	}
	m, f := r.Schedules[0], r.Schedules[1]
	if m.Name != "codebase-map" || m.Job != "map-refresh" || m.Cron != "0 4 1 * *" || m.Weeks != 0 || !m.Anchor.IsZero() {
		t.Errorf("map: %+v", m)
	}
	if m.Profile != "writing" {
		t.Errorf("profile default = %q, want the [controller] profile", m.Profile)
	}
	if docs, ok := m.Params["documents"].([]any); !ok || len(docs) != 7 || docs[0] != "STACK" {
		t.Errorf("documents: %#v", m.Params["documents"])
	}
	want := time.Date(2026, 10, 12, 0, 0, 0, 0, time.Local)
	if f.Weeks != 2 || !f.Anchor.Equal(want) || f.Anchor.Location() != time.Local {
		t.Errorf("reflect: %+v", f)
	}
	if f.Params["command"] != "/paia-reflect-skills" {
		t.Errorf("params: %#v", f.Params)
	}
}

func TestLoadScheduleProfileDefaultsWithoutController(t *testing.T) {
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"a\"\njob = \"reflect\"\ncron = \"0 1 * * *\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Profile != "software" {
		t.Errorf("profile = %q", r.Schedules[0].Profile)
	}
}

func TestLoadScheduleExplicitProfileWins(t *testing.T) {
	r, err := Load(write(t, strings.Replace(full, `profile = "writing"`, `profile = "software"`, 1)+scheduleBlocks))
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Schedules[1].Profile; got != "writing" {
		t.Errorf("explicit profile = %q, want writing", got)
	}
}

func TestLoadScheduleInvalid(t *testing.T) {
	block := func(body string) string {
		return "[[schedule]]\nname = \"a\"\njob = \"reflect\"\ncron = \"0 1 * * MON\"\n" + body
	}
	// want is a fragment of the message after the path, so the subtest name (which ends up in
	// the temp dir inside the path) cannot satisfy it.
	tests := []struct {
		name, toml, want string
	}{
		{"missing name", "[[schedule]]\njob = \"reflect\"\ncron = \"0 1 * * *\"\n", "schedule[0]: name is required"},
		{"uppercase name", strings.Replace(block(""), `"a"`, `"Map_Refresh"`, 1), `schedule[0] "Map_Refresh": name "Map_Refresh" must match`},
		{"duplicate name", block("") + block(""), `schedule[1] "a": duplicate name "a"`},
		{"unknown job", strings.Replace(block(""), `"reflect"`, `"shell"`, 1), `schedule[0] "a": job "shell" is not one of`},
		{"missing job", "[[schedule]]\nname = \"a\"\ncron = \"0 1 * * *\"\n", `schedule[0] "a": job "" is not one of`},
		{"four fields", strings.Replace(block(""), "0 1 * * MON", "0 1 * *", 1), `schedule[0] "a": cron "0 1 * *":`},
		{"missing cron", "[[schedule]]\nname = \"a\"\njob = \"reflect\"\n", `schedule[0] "a": cron "":`},
		{"weeks without anchor", block("weeks = 2\n"), `schedule[0] "a": weeks needs anchor`},
		{"anchor without weeks", block("anchor = \"2026-10-12\"\n"), `schedule[0] "a": anchor needs weeks`},
		{"weeks zero", block("weeks = 0\nanchor = \"2026-10-12\"\n"), `schedule[0] "a": weeks must be at least 1`},
		{"weeks negative", block("weeks = -1\nanchor = \"2026-10-12\"\n"), `schedule[0] "a": weeks must be at least 1`},
		{"bad anchor", block("weeks = 2\nanchor = \"morgen\"\n"), `schedule[0] "a": anchor "morgen" is not a date`},
		{"unknown key", block("wekes = 2\n"), "unknown key schedule.wekes"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := Load(write(t, full+tt.toml))
			if err == nil {
				t.Fatal("Load = nil error")
			}
			if !strings.Contains(err.Error(), tt.want) {
				t.Errorf("error %q does not mention %q", err, tt.want)
			}
		})
	}
}

func TestLoadScheduleAcceptsMapPlanned(t *testing.T) {
	// Fails if map-planned is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"map-planned\"\njob = \"map-planned\"\ncron = \"0 5 * * *\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "map-planned" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}

func TestScheduleAcceptsArchitectureScan(t *testing.T) {
	// Fails if architecture-scan is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"architecture-scan\"\njob = \"architecture-scan\"\ncron = \"0 5 1 * *\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "architecture-scan" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}

// Classification: wiring. Fails if issue-contradictions is missing from scheduleJobs: its
// schedule would not load.
func TestScheduleAcceptsIssueContradictions(t *testing.T) {
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"issue-contradictions\"\njob = \"issue-contradictions\"\ncron = \"0 7 * * 1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "issue-contradictions" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}

func TestScheduleAcceptsDesignMetrics(t *testing.T) {
	// Fails if design-metrics is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"design-metrics\"\njob = \"design-metrics\"\ncron = \"0 4 * * 1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "design-metrics" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}

// Classification: wiring. Fails if coconut-audit is missing from scheduleJobs: its schedule in
// lighthouse.toml would not load.
func TestLoad_CoconutAuditScheduleAccepted(t *testing.T) {
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"coconut-audit\"\njob = \"coconut-audit\"\ncron = \"0 6 2 1,4,7,10 *\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "coconut-audit" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}

func TestScheduleJobMeasureRecovery(t *testing.T) {
	// Fails if measure-recovery is missing from scheduleJobs: its schedule would not load. The
	// params stay untyped here; the job validates days (internal/scheduled/measurerecovery).
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"recovery\"\njob = \"measure-recovery\"\ncron = \"0 3 * * *\"\n\n[schedule.params]\ndays = 45\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s := r.Schedules[0]; s.Job != "measure-recovery" || s.Params["days"] != int64(45) {
		t.Errorf("schedule = %+v", s)
	}
}

func TestScheduleJobBacklogSuggest(t *testing.T) {
	// Fails if backlog-suggest is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"backlog\"\njob = \"backlog-suggest\"\ncron = \"0 4 * * *\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if s := r.Schedules[0]; s.Job != "backlog-suggest" {
		t.Errorf("schedule = %+v", s)
	}
}

func TestSchedulesAcceptDependabotRepair(t *testing.T) {
	// Fails if dependabot-repair is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"dependabot-repair\"\njob = \"dependabot-repair\"\ncron = \"0 6 * * 2\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "dependabot-repair" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
	// A misspelled job is still refused.
	_, err = Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"dependabot-repair\"\njob = \"dependabot-repiar\"\ncron = \"0 6 * * 2\"\n"))
	if err == nil || !strings.Contains(err.Error(), "is not one of") {
		t.Errorf("err = %v, want \"is not one of\"", err)
	}
}

func TestSchedulesAcceptCITestDuration(t *testing.T) {
	// Fails if ci-test-duration is missing from scheduleJobs: its schedule would not load.
	r, err := Load(write(t, "[forge]\nrepo = \"o/r\"\n[[schedule]]\nname = \"ci-test-duration\"\njob = \"ci-test-duration\"\ncron = \"0 6 * * 1\"\n"))
	if err != nil {
		t.Fatal(err)
	}
	if r.Schedules[0].Job != "ci-test-duration" {
		t.Errorf("job = %q", r.Schedules[0].Job)
	}
}
