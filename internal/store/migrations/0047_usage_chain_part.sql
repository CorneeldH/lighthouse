-- Usage per chain part (#826): one row per (owner, model, chain_part), so the cost of an
-- interactive spec or plan review is visible apart from the rest of its session. An existing row
-- gets the empty part. Rebuild recipe of 0042_otel_source.sql: sync_seq is copied (no number is
-- reissued) and the triggers of 0029 are created again after the copy.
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
  chain_part TEXT NOT NULL DEFAULT '',
  CHECK ((run_id IS NULL) <> (session_id IS NULL)),
  CHECK ((cost IS NULL) = (cost_kind IS NULL)),
  UNIQUE (run_id, model, chain_part), UNIQUE (session_id, model, chain_part),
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
