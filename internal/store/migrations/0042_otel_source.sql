-- The OTel source (#821): usage gets cost_kind 'reported' (cost the harness itself reports),
-- source_status gets the state 'untranslated', sessions get chain_part, and two tables hold the
-- OTel files read and the events taken from them. Rebuild recipe of 0033_agentsview_source.sql:
-- usage is referenced by nothing, but it carries sync_seq and the triggers of 0029, so sync_seq is
-- copied (no number is reissued) and the triggers are created again after the copy.
PRAGMA defer_foreign_keys = ON;
CREATE TABLE usage_stage AS SELECT * FROM usage;
DROP TABLE usage;
CREATE TABLE usage (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  run_id INTEGER REFERENCES runs(id), session_id INTEGER REFERENCES sessions(id),
  model TEXT NOT NULL,
  input_tokens INTEGER NOT NULL DEFAULT 0, output_tokens INTEGER NOT NULL DEFAULT 0,
  cache_read_tokens INTEGER NOT NULL DEFAULT 0, cache_write_tokens INTEGER NOT NULL DEFAULT 0,
  cost REAL,
  cost_kind TEXT CHECK (cost_kind IN ('estimate', 'quota', 'actual', 'reported')),
  sync_seq INTEGER,
  CHECK ((run_id IS NULL) <> (session_id IS NULL)),
  CHECK ((cost IS NULL) = (cost_kind IS NULL)),
  UNIQUE (run_id, model), UNIQUE (session_id, model),
  UNIQUE (source, source_id)
);
INSERT INTO usage (id, source, source_id, recorded_at, run_id, session_id, model, input_tokens,
    output_tokens, cache_read_tokens, cache_write_tokens, cost, cost_kind, sync_seq)
  SELECT id, source, source_id, recorded_at, run_id, session_id, model, input_tokens,
    output_tokens, cache_read_tokens, cache_write_tokens, cost, cost_kind, sync_seq
  FROM usage_stage;
DROP TABLE usage_stage;

CREATE TRIGGER usage_sync_ins AFTER INSERT ON usage
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE usage SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER usage_sync_upd AFTER UPDATE ON usage WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE usage SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER usage_sync_del AFTER DELETE ON usage
BEGIN
  UPDATE sync_counter SET n = n + 1;
  INSERT INTO sync_tombstones (tbl, source, source_id, seq)
    VALUES ('usage', OLD.source, OLD.source_id, (SELECT n FROM sync_counter));
END;

CREATE TABLE source_status_stage AS SELECT * FROM source_status;
DROP TABLE source_status;
CREATE TABLE source_status (
  repo TEXT NOT NULL,
  source TEXT NOT NULL,
  state TEXT NOT NULL CHECK (state IN ('ok', 'not_configured', 'disabled', 'unreachable', 'auth_required', 'no_codex_source', 'untranslated', 'unknown')),
  checked_at TEXT NOT NULL,
  detail TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (repo, source)
);
INSERT INTO source_status (repo, source, state, checked_at, detail)
  SELECT repo, source, state, checked_at, detail FROM source_status_stage;
DROP TABLE source_status_stage;

ALTER TABLE sessions ADD COLUMN chain_part TEXT;

-- cumulative counters per file: lines no translation exists for, and lines deliberately ignored
CREATE TABLE otel_files (
  path TEXT PRIMARY KEY,
  inode INTEGER NOT NULL,
  size INTEGER NOT NULL,
  offset INTEGER NOT NULL,
  untranslated INTEGER NOT NULL DEFAULT 0,
  ignored INTEGER NOT NULL DEFAULT 0,
  checked_at TEXT NOT NULL
);

CREATE TABLE otel_events (
  source_id TEXT PRIMARY KEY,
  harness TEXT NOT NULL,
  session_key TEXT NOT NULL,
  at TEXT NOT NULL,
  model TEXT NOT NULL,
  input_tokens INTEGER NOT NULL DEFAULT 0,
  output_tokens INTEGER NOT NULL DEFAULT 0,
  cache_read_tokens INTEGER NOT NULL DEFAULT 0,
  cache_write_tokens INTEGER NOT NULL DEFAULT 0,
  cost REAL,
  issue INTEGER NOT NULL DEFAULT 0,
  run_id INTEGER NOT NULL DEFAULT 0,
  chain_part TEXT NOT NULL DEFAULT '',
  version TEXT NOT NULL DEFAULT '',
  repo_hint TEXT NOT NULL DEFAULT ''
);
CREATE INDEX otel_events_session ON otel_events(harness, session_key);
