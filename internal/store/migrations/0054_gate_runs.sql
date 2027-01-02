-- One row per run of a gate (#1261), folded from the run logbook the hooks write; the coconut audit
-- reads it. repo is the RemoteKey of origin, as in test_gate_runs. run_id is the id of the logbook
-- line, so a line that is folded twice counts once. duration_us is in microseconds: most runs take
-- less than a millisecond. Local, with no sync trigger.
CREATE TABLE gate_runs (
  id INTEGER PRIMARY KEY,
  repo TEXT NOT NULL,
  run_id TEXT NOT NULL,
  gate TEXT NOT NULL,
  ts TEXT NOT NULL,
  duration_us INTEGER NOT NULL,
  outcome TEXT NOT NULL CHECK (outcome IN ('passed', 'notice', 'blocked', 'cnc'))
);
CREATE INDEX gate_runs_repo_gate_ts ON gate_runs (repo, gate, ts);
CREATE UNIQUE INDEX gate_runs_repo_run_id ON gate_runs (repo, run_id);

-- The totals per gate and UTC day of the runs that are past the retention of gate_runs.
CREATE TABLE gate_run_days (
  repo TEXT NOT NULL,
  gate TEXT NOT NULL,
  day TEXT NOT NULL,
  runs INTEGER NOT NULL,
  passed INTEGER NOT NULL,
  notices INTEGER NOT NULL,
  blocked INTEGER NOT NULL,
  cnc INTEGER NOT NULL,
  duration_us INTEGER NOT NULL,
  PRIMARY KEY (repo, gate, day)
);
