-- Tokens and cost per skill (#1265): one row per (owner, model, skill). A local table, like
-- otel_events: no sync_seq, no sync triggers and not in hubsync.Tables. A delete trigger would
-- write tombstones for a table the hub does not know, and the hub ingest would refuse them.
CREATE TABLE skill_usage (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  run_id INTEGER REFERENCES runs(id), session_id INTEGER REFERENCES sessions(id),
  model TEXT NOT NULL, skill TEXT NOT NULL,
  input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0,
  cache_read_tokens INTEGER NOT NULL DEFAULT 0, cache_write_tokens INTEGER NOT NULL DEFAULT 0,
  cost REAL,
  cost_kind TEXT CHECK (cost_kind IN ('estimate', 'quota', 'actual', 'reported')),
  CHECK ((run_id IS NULL) <> (session_id IS NULL)),
  CHECK ((cost IS NULL) = (cost_kind IS NULL)),
  UNIQUE (run_id, model, skill), UNIQUE (session_id, model, skill),
  UNIQUE (source, source_id)
);
