-- Differences between the transcript parser and agentsview per session (#1086). No sync_seq
-- trigger: local analysis state, not synced.
CREATE TABLE source_diff (
  repo TEXT NOT NULL,
  session_key TEXT NOT NULL,
  field TEXT NOT NULL,
  parser_value TEXT NOT NULL,
  agentsview_value TEXT NOT NULL,
  explanation TEXT NOT NULL DEFAULT '',
  first_seen TEXT NOT NULL,
  last_seen TEXT NOT NULL,
  resolved_at TEXT,
  PRIMARY KEY (repo, session_key, field)
);

CREATE TABLE source_compare (
  repo TEXT NOT NULL,
  session_key TEXT NOT NULL,
  first_compared TEXT NOT NULL,
  last_compared TEXT NOT NULL,
  PRIMARY KEY (repo, session_key)
);
