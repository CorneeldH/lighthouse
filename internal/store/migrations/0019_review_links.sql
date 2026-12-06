-- How a review run or finding got its trajectory, and why a review run has none. linked_by names the
-- derivation step (e.g. chain_key+reviewed_sha); `record` for a record that carried the trajectory itself; NULL for rows of other sources.
-- review_runs is rebuilt to widen the CHECK on unlinked_reason; ids and rows are kept.
ALTER TABLE findings ADD COLUMN linked_by TEXT;

CREATE TABLE review_runs_new (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  trajectory_id INTEGER REFERENCES trajectories(id),
  unlinked_reason TEXT CHECK (unlinked_reason IN ('no_trajectory', 'no_repos', 'no_repo', 'no_issue', 'issue_conflict')),
  component TEXT NOT NULL CHECK (component IN ('plan_review', 'spec_review')),
  record_path TEXT NOT NULL, record_sum TEXT NOT NULL,
  ran_at TEXT NOT NULL,
  outcome TEXT,
  finding_count INTEGER NOT NULL,
  review_mode TEXT,
  reviewers TEXT,
  assignment TEXT NOT NULL DEFAULT 'standard'
    CHECK (assignment = 'standard' OR assignment GLOB 'shadow:?*' OR assignment GLOB 'variant:?*=?*'),
  assignment_applied INTEGER CHECK (assignment_applied IS NULL OR assignment_applied IN (0, 1)),
  linked_by TEXT,
  CHECK ((trajectory_id IS NULL) = (unlinked_reason IS NOT NULL)),
  UNIQUE (source, source_id)
);

INSERT INTO review_runs_new (id, source, source_id, recorded_at, trajectory_id, unlinked_reason, component,
    record_path, record_sum, ran_at, outcome, finding_count, review_mode, reviewers, assignment, assignment_applied)
  SELECT id, source, source_id, recorded_at, trajectory_id, unlinked_reason, component,
    record_path, record_sum, ran_at, outcome, finding_count, review_mode, reviewers, assignment, assignment_applied
  FROM review_runs;

DROP TABLE review_runs;
ALTER TABLE review_runs_new RENAME TO review_runs;
CREATE INDEX review_runs_trajectory ON review_runs(trajectory_id);
