-- Widen the reviewer_source CHECK of findings with 'roborev', the reviewer of a pr_review finding.
-- Rebuild recipe of 0020_runs_investigate.sql: findings has an index and references runs,
-- sessions and trajectories, so the foreign key check is deferred to COMMIT. Every column of
-- 0010 + 0017 + 0019 is kept, in the same order; ids and rows stay.
PRAGMA defer_foreign_keys = ON;
CREATE TABLE findings_stage AS SELECT * FROM findings;
DROP TABLE findings;
CREATE TABLE findings (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  trajectory_id INTEGER NOT NULL REFERENCES trajectories(id),
  run_id INTEGER REFERENCES runs(id), session_id INTEGER REFERENCES sessions(id),
  component TEXT NOT NULL,
  finding_key TEXT NOT NULL,
  severity TEXT NOT NULL DEFAULT '',
  decision TEXT CHECK (decision IN ('adopted', 'rejected', 'left_open')),
  record_path TEXT NOT NULL, record_sum TEXT NOT NULL,
  reviewer_source TEXT CHECK (reviewer_source IS NULL OR reviewer_source IN ('codex', 'fallback', 'both', 'roborev')),
  severity_codex TEXT,
  severity_fallback TEXT,
  linked_by TEXT,
  CHECK (run_id IS NULL OR session_id IS NULL),
  UNIQUE (source, source_id)
);
INSERT INTO findings (id, source, source_id, recorded_at, trajectory_id, run_id, session_id, component,
    finding_key, severity, decision, record_path, record_sum, reviewer_source, severity_codex,
    severity_fallback, linked_by)
  SELECT id, source, source_id, recorded_at, trajectory_id, run_id, session_id, component,
    finding_key, severity, decision, record_path, record_sum, reviewer_source, severity_codex,
    severity_fallback, linked_by FROM findings_stage;
DROP TABLE findings_stage;
CREATE INDEX findings_trajectory ON findings(trajectory_id);
