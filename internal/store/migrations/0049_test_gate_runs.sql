-- One row per genuine run of the commit test gate (#1344): green or red, never a run that could
-- not check. The coconut audit reads it as the measured "ran" of the test side. repo is the
-- RemoteKey of origin, so every worktree of a project counts under one key.
CREATE TABLE test_gate_runs (
  id INTEGER PRIMARY KEY,
  repo TEXT NOT NULL,
  ts TEXT NOT NULL,
  mode TEXT NOT NULL,
  red INTEGER NOT NULL CHECK (red IN (0, 1))
);
CREATE INDEX test_gate_runs_repo_ts ON test_gate_runs (repo, ts);
