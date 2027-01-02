package dispatch

import (
	"context"
	"crypto/rand"
	"os"
	"path/filepath"
	"strings"

	"github.com/CorneeldH/lighthouse/internal/runs"
	"github.com/CorneeldH/lighthouse/internal/telemetry/chainparts"
	"github.com/CorneeldH/lighthouse/internal/workplace"
)

// Lanes of a started run in its OTel resource attributes; the native lane is laneNative.
const (
	laneStandard  = "standard"
	laneScheduled = "scheduled"
)

// otelRun is what otelFor needs of a run about to launch.
type otelRun struct {
	RunID     int64
	Session   string
	Repo      string
	Issue     int // 0 for a scheduled run
	Prompt    string
	Node      string // "" is self
	Native    bool
	Scheduled bool
}

// otelFor gives a run about to launch its OTel settings file and W3C traceparent (#823). It
// returns "", "", nil when OTel is off or the run does not start on this host: a run on another
// node gets a LaunchSpec without these fields. It records the trace id on the run once the
// settings file is written; a restart of the same run keeps the trace id it already has. The
// settings file is
// <StateDir>/runs/<session>/settings.json, next to the instructions and never under
// <StateDir>/otel, where the collector's output is read as OTLP.
func (ap applier) otelFor(ctx context.Context, r otelRun) (settingsFile, traceparent string, err error) {
	env := ap.env
	if env.OtelEndpoint == "" || r.Node != "" {
		return "", "", nil
	}
	if err := checkFileName(r.Session); err != nil {
		return "", "", err
	}
	path := filepath.Join(filepath.Dir(InstructionsPath(env.StateDir, r.Session)), "settings.json")
	traceID, traceparent, err := workplace.NewTraceparent(rand.Reader)
	if err != nil {
		return "", "", err
	}
	stored, err := runs.TraceID(ctx, env.DB, r.RunID)
	if err != nil {
		return "", "", err
	}
	spec := workplace.OtelSpec{
		Endpoint: env.OtelEndpoint, Repo: r.Repo, Issue: r.Issue, RunID: r.RunID,
		ChainPart: chainPartOf(r.Prompt), Lane: laneOf(r),
		UserResourceAttrs: workplace.UserResourceAttributes(ap.userClaudeSettings(), ap.getenv),
	}
	data, err := spec.SettingsJSON()
	if err != nil {
		return "", "", err
	}
	if err := workplace.WriteFileAtomic(path, data); err != nil {
		return "", "", err
	}
	// Recorded only after the write, so a run that starts without OTel keeps no trace id.
	if stored != "" {
		traceparent = strings.Replace(traceparent, traceID, stored, 1)
	} else if err := runs.SetTraceID(ctx, env.DB, r.RunID, traceID); err != nil {
		return "", "", err
	}
	return path, traceparent, nil
}

// otelLaunch is otelFor for a launch: an error is logged in one line and the run starts
// without OTel, since telemetry never blocks a run.
func (ap applier) otelLaunch(ctx context.Context, r otelRun) (settingsFile, traceparent string) {
	settingsFile, traceparent, err := ap.otelFor(ctx, r)
	if err != nil {
		ap.logf("run %d: start without OTel: %s", r.RunID, logLine(err.Error()))
		return "", ""
	}
	return settingsFile, traceparent
}

// chainPartOf is the chain part of the skill the prompt starts with; "" when it names none.
func chainPartOf(prompt string) string {
	fields := strings.Fields(prompt)
	if len(fields) == 0 {
		return ""
	}
	part, _ := chainparts.ForSkill(strings.TrimPrefix(fields[0], "/"))
	return part
}

func laneOf(r otelRun) string {
	switch {
	case r.Scheduled:
		return laneScheduled
	case r.Native:
		return laneNative
	default:
		return laneStandard
	}
}

func (ap applier) getenv(key string) string {
	if ap.env.Getenv == nil {
		return os.Getenv(key)
	}
	return ap.env.Getenv(key)
}

// userClaudeSettings is the user settings file of Claude Code: settings.json in
// CLAUDE_CONFIG_DIR when that is set, as Claude Code reads it, else in $HOME/.claude.
func (ap applier) userClaudeSettings() string {
	if ap.env.UserClaudeSettings != "" {
		return ap.env.UserClaudeSettings
	}
	if dir := ap.getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return filepath.Join(dir, "settings.json")
	}
	home := ap.getenv("HOME")
	if home == "" {
		return "" // no home: only the process environment counts
	}
	return filepath.Join(home, ".claude", "settings.json")
}
