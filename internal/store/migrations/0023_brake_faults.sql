-- Periods in which a brake stayed closed because a measurement failed, one row per period.
CREATE TABLE brake_faults (
  id INTEGER PRIMARY KEY,
  brake TEXT NOT NULL,        -- usage | memory | markers
  node TEXT NOT NULL DEFAULT '', -- node id for markers, else empty
  reason TEXT NOT NULL,       -- last reason the tick saw
  started_at TEXT NOT NULL,   -- first tick with the fault
  checked_at TEXT NOT NULL,   -- last tick that still saw the fault
  ended_at TEXT,              -- first tick without the fault; NULL: still open
  seen_at TEXT                -- when a human marked the recovered period
);
CREATE UNIQUE INDEX brake_faults_open ON brake_faults(brake, node) WHERE ended_at IS NULL;
