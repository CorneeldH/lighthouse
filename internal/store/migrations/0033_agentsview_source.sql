-- Sessions of a harness that is not linked to a trajectory (Codex, OpenCode read through
-- agentsview, #793): widen the unlinked_reason CHECK of sessions with 'harness_not_linked', and add
-- source_status, the durable state of one telemetry source per repo.
-- Rebuild recipe of 0028_findings_reviewer_roborev.sql, with two additions for sessions: it is
-- referenced by setups, usage, trajectory_events, findings and deploys, so the foreign key check
-- is deferred to COMMIT, and it carries sync_seq and the triggers of 0029, so sync_seq is copied
-- (no number is reissued, the hub receives nothing again) and the triggers are created again
-- after the copy. Every column of 0010 + 0029 is kept, in the same order; ids and rows stay.
PRAGMA defer_foreign_keys = ON;
CREATE TABLE sessions_stage AS SELECT * FROM sessions;
DROP TABLE sessions;
CREATE TABLE sessions (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  repo TEXT NOT NULL,
  harness TEXT NOT NULL,
  session_key TEXT NOT NULL,
  transcript_path TEXT NOT NULL,
  branch TEXT NOT NULL DEFAULT '',
  trajectory_id INTEGER REFERENCES trajectories(id),
  link_basis TEXT CHECK (link_basis IN ('branch', 'transcript')),
  unlinked_reason TEXT CHECK (unlinked_reason IN ('main_only', 'no_issue_branch', 'no_issue_number', 'harness_not_linked')),
  assignment TEXT NOT NULL DEFAULT 'standard'
    CHECK (assignment = 'standard' OR assignment GLOB 'shadow:?*' OR assignment GLOB 'variant:?*=?*'),
  started_at TEXT NOT NULL, ended_at TEXT,
  sync_seq INTEGER,
  CHECK ((trajectory_id IS NULL) = (unlinked_reason IS NOT NULL)),
  CHECK ((trajectory_id IS NULL) = (link_basis IS NULL)),
  UNIQUE (harness, session_key),
  UNIQUE (source, source_id)
);
INSERT INTO sessions (id, source, source_id, recorded_at, repo, harness, session_key, transcript_path,
    branch, trajectory_id, link_basis, unlinked_reason, assignment, started_at, ended_at, sync_seq)
  SELECT id, source, source_id, recorded_at, repo, harness, session_key, transcript_path,
    branch, trajectory_id, link_basis, unlinked_reason, assignment, started_at, ended_at, sync_seq
  FROM sessions_stage;
DROP TABLE sessions_stage;
CREATE INDEX sessions_trajectory ON sessions(trajectory_id);

CREATE TRIGGER sessions_sync_ins AFTER INSERT ON sessions
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE sessions SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER sessions_sync_upd AFTER UPDATE ON sessions WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE sessions SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

CREATE TABLE source_status (
  repo TEXT NOT NULL,
  source TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('ok', 'not_configured', 'disabled', 'unreachable', 'auth_required', 'no_codex_source', 'unknown')),
  checked_at TEXT NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (repo, source)
);
