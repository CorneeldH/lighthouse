-- Widen the trigger CHECK of runs with 'investigate' and add the measure columns of an
-- investigation run (measure_dirty, measure_unpushed, measure_remote_sha, all nullable).
-- Rebuild recipe (see TestRebuildRunsWithChildrenCommits): setups, usage, findings,
-- trajectory_events and others reference runs(id), so the foreign key check is deferred to
-- COMMIT, where every child row points at a run again. Not the pattern of 0008.
PRAGMA defer_foreign_keys = ON;
CREATE TABLE runs_stage AS SELECT * FROM runs;
DROP TABLE runs;
CREATE TABLE runs (
  id INTEGER PRIMARY KEY,
  repo TEXT NOT NULL, issue INTEGER, schedule TEXT,
  session_id TEXT NOT NULL,
  mode TEXT NOT NULL CHECK (mode IN ('start', 'resume')),
  trigger TEXT NOT NULL CHECK (trigger IN ('handoff', 'answer', 'usage', 'closecheck', 'manual', 'fixpr', 'scheduled', 'investigate')),
  trigger_key TEXT NOT NULL,
  attempt INTEGER NOT NULL CHECK (attempt IN (1, 2)),
  command TEXT NOT NULL DEFAULT '', prompt TEXT NOT NULL DEFAULT '',
  branch TEXT NOT NULL DEFAULT '', workspace_id TEXT NOT NULL DEFAULT '',
  workplace_session TEXT NOT NULL DEFAULT '', profile TEXT NOT NULL DEFAULT '',
  started_at TEXT NOT NULL, ended_at TEXT,
  outcome TEXT CHECK (outcome IN ('start_failed', 'handoff', 'question', 'parked', 'done', 'returned', 'failed', 'retry')),
  reason TEXT NOT NULL DEFAULT '',
  workspace_removed_at TEXT,
  merge_sha TEXT NOT NULL DEFAULT '',
  merge_error TEXT NOT NULL DEFAULT '',
  node TEXT NOT NULL DEFAULT '',
  start_sha TEXT NOT NULL DEFAULT '',
  verdict TEXT NOT NULL DEFAULT '',
  pr_at TEXT, pushed_sha TEXT NOT NULL DEFAULT '', trajectory_id INTEGER REFERENCES trajectories(id), assignment TEXT NOT NULL DEFAULT 'standard'
  CHECK (assignment = 'standard' OR assignment GLOB 'shadow:?*' OR assignment GLOB 'variant:?*=?*'),
  measure_dirty INTEGER CHECK (measure_dirty IS NULL OR measure_dirty IN (0, 1)),
  measure_unpushed INTEGER CHECK (measure_unpushed IS NULL OR measure_unpushed IN (0, 1)),
  measure_remote_sha TEXT,
  CHECK ((ended_at IS NULL) = (outcome IS NULL)),
  CHECK ((issue IS NULL) <> (schedule IS NULL))
);
INSERT INTO runs (id, repo, issue, schedule, session_id, mode, trigger, trigger_key, attempt, command, prompt,
    branch, workspace_id, workplace_session, profile, started_at, ended_at, outcome, reason,
    workspace_removed_at, merge_sha, merge_error, node, start_sha, verdict, pr_at, pushed_sha,
    trajectory_id, assignment)
  SELECT id, repo, issue, schedule, session_id, mode, trigger, trigger_key, attempt, command, prompt,
    branch, workspace_id, workplace_session, profile, started_at, ended_at, outcome, reason,
    workspace_removed_at, merge_sha, merge_error, node, start_sha, verdict, pr_at, pushed_sha,
    trajectory_id, assignment FROM runs_stage;
DROP TABLE runs_stage;
CREATE UNIQUE INDEX runs_open_issue ON runs(repo, issue) WHERE ended_at IS NULL AND issue IS NOT NULL;
CREATE UNIQUE INDEX runs_open_schedule ON runs(repo, schedule) WHERE ended_at IS NULL AND schedule IS NOT NULL;
CREATE INDEX runs_trigger ON runs(repo, trigger_key);
CREATE INDEX runs_trajectory ON runs(trajectory_id);
