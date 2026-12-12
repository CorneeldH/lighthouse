-- recovery_items.kind also allows 'reopen' (an issue reopened after the merge).
-- SQLite cannot alter a CHECK, so the table is rebuilt; ids and rows are kept.
-- No table references recovery_items, so the drop needs no foreign-key handling.
CREATE TABLE recovery_items_new (
  id INTEGER PRIMARY KEY,
  recovery_id INTEGER NOT NULL REFERENCES recoveries(id) ON DELETE CASCADE,
  kind TEXT NOT NULL CHECK (kind IN ('fix', 'revert', 'bug_issue', 'reopen')),
  ref TEXT NOT NULL,
  at TEXT NOT NULL,
  UNIQUE (recovery_id, kind, ref)
);

INSERT INTO recovery_items_new (id, recovery_id, kind, ref, at)
  SELECT id, recovery_id, kind, ref, at FROM recovery_items;

DROP TABLE recovery_items;
ALTER TABLE recovery_items_new RENAME TO recovery_items;
CREATE INDEX recovery_items_recovery ON recovery_items(recovery_id);
