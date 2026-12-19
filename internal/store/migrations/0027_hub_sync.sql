-- Change sequence number for the hub sync (#870): every row of a synced table carries a
-- sync_seq from one counter, set by triggers on insert and update. A delete of a finding or
-- review run leaves a tombstone. The hub tables hold the received rows' origin, the trajectory
-- attributes' origin, the sender machines and their forwarded log lines. Only ADD COLUMN and
-- CREATE: no table rebuild, so foreign_keys(ON) is no burden.
CREATE TABLE sync_counter (n INTEGER NOT NULL);
INSERT INTO sync_counter (n) VALUES (0);

ALTER TABLE sessions ADD COLUMN sync_seq INTEGER;
ALTER TABLE setups ADD COLUMN sync_seq INTEGER;
ALTER TABLE usage ADD COLUMN sync_seq INTEGER;
ALTER TABLE trajectory_events ADD COLUMN sync_seq INTEGER;
ALTER TABLE findings ADD COLUMN sync_seq INTEGER;
ALTER TABLE review_runs ADD COLUMN sync_seq INTEGER;
ALTER TABLE trajectories ADD COLUMN sync_seq INTEGER;

-- Backfill: contiguous unique numbers per table in id order; the counter ends at the highest.
UPDATE sessions SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM sessions) x WHERE x.id = sessions.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM sessions);
UPDATE setups SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM setups) x WHERE x.id = setups.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM setups);
UPDATE usage SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM usage) x WHERE x.id = usage.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM usage);
UPDATE trajectory_events SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM trajectory_events) x WHERE x.id = trajectory_events.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM trajectory_events);
UPDATE findings SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM findings) x WHERE x.id = findings.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM findings);
UPDATE review_runs SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM review_runs) x WHERE x.id = review_runs.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM review_runs);
UPDATE trajectories SET sync_seq = (SELECT n FROM sync_counter) + (SELECT x.rn FROM (SELECT id, ROW_NUMBER() OVER (ORDER BY id) AS rn FROM trajectories) x WHERE x.id = trajectories.id);
UPDATE sync_counter SET n = n + (SELECT count(*) FROM trajectories);

CREATE TABLE sync_tombstones (
  id INTEGER PRIMARY KEY,
  tbl TEXT NOT NULL,
  source TEXT NOT NULL,
  source_id TEXT NOT NULL,
  seq INTEGER NOT NULL
);
CREATE INDEX sync_tombstones_seq ON sync_tombstones(seq);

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

CREATE TRIGGER setups_sync_ins AFTER INSERT ON setups
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE setups SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER setups_sync_upd AFTER UPDATE ON setups WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE setups SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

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

CREATE TRIGGER trajectory_events_sync_ins AFTER INSERT ON trajectory_events
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE trajectory_events SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER trajectory_events_sync_upd AFTER UPDATE ON trajectory_events WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE trajectory_events SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

CREATE TRIGGER findings_sync_ins AFTER INSERT ON findings
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE findings SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER findings_sync_upd AFTER UPDATE ON findings WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE findings SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

CREATE TRIGGER review_runs_sync_ins AFTER INSERT ON review_runs
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE review_runs SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER review_runs_sync_upd AFTER UPDATE ON review_runs WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE review_runs SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

CREATE TRIGGER trajectories_sync_ins AFTER INSERT ON trajectories
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE trajectories SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;
CREATE TRIGGER trajectories_sync_upd AFTER UPDATE ON trajectories WHEN NEW.sync_seq IS OLD.sync_seq
BEGIN
  UPDATE sync_counter SET n = n + 1;
  UPDATE trajectories SET sync_seq = (SELECT n FROM sync_counter) WHERE id = NEW.id;
END;

CREATE TRIGGER findings_sync_del AFTER DELETE ON findings
BEGIN
  UPDATE sync_counter SET n = n + 1;
  INSERT INTO sync_tombstones (tbl, source, source_id, seq)
    VALUES ('findings', OLD.source, OLD.source_id, (SELECT n FROM sync_counter));
END;

CREATE TRIGGER review_runs_sync_del AFTER DELETE ON review_runs
BEGIN
  UPDATE sync_counter SET n = n + 1;
  INSERT INTO sync_tombstones (tbl, source, source_id, seq)
    VALUES ('review_runs', OLD.source, OLD.source_id, (SELECT n FROM sync_counter));
END;

-- Hub side: the sender machines, the origin of each received row, the origin of each
-- trajectory attribute, and the log lines a machine forwarded.
CREATE TABLE hub_machines (
  machine TEXT PRIMARY KEY,
  last_sent_at TEXT NOT NULL
);

CREATE TABLE hub_origin (
  tbl TEXT NOT NULL,
  row_id INTEGER NOT NULL,
  machine TEXT NOT NULL,
  seq INTEGER NOT NULL,
  PRIMARY KEY (tbl, row_id)
);

CREATE TABLE hub_traj_attr (
  trajectory_id INTEGER NOT NULL REFERENCES trajectories(id) ON DELETE CASCADE,
  attr TEXT NOT NULL CHECK (attr IN ('plan_tasks', 'plan_path', 'route', 'area')),
  machine TEXT NOT NULL,
  seq INTEGER NOT NULL,
  PRIMARY KEY (trajectory_id, attr)
);

CREATE TABLE hub_levellog (
  machine TEXT NOT NULL,
  repo TEXT NOT NULL,
  file_key TEXT NOT NULL,
  byte_offset INTEGER NOT NULL,
  line TEXT NOT NULL,
  PRIMARY KEY (machine, file_key, byte_offset)
);
