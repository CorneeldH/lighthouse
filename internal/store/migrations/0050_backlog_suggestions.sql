-- Backlog milestone suggestions (#439): the last valid judgment per repo and the judgment slot.
-- No sync_seq trigger: local analysis state, not synced. backlog_suggestions holds only a valid
-- judgment (the validated JSON of the contract); backlog_judgment is the slot (one judgment at a
-- time per repo) and the last error line.
CREATE TABLE backlog_suggestions (
  repo TEXT PRIMARY KEY,
  generated_at TEXT NOT NULL,
  model TEXT NOT NULL,
  payload TEXT NOT NULL
);
CREATE TABLE backlog_judgment (
  repo TEXT PRIMARY KEY,
  state TEXT NOT NULL CHECK (state IN ('idle','running')),
  started_at TEXT NOT NULL DEFAULT '',
  finished_at TEXT NOT NULL DEFAULT '',
  last_error TEXT NOT NULL DEFAULT ''
);
