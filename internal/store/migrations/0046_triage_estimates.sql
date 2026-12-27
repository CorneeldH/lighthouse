-- The triage estimate of an issue (#1227): one T-shirt size per clock (dev, agent, lead), kept
-- per version so a new triage never overwrites an earlier estimate. No sync_seq trigger: local
-- analysis state, not synced. A size of 'unknown' needs a reason; a known size carries none.
CREATE TABLE triage_estimates (
  repo TEXT NOT NULL,
  issue INTEGER NOT NULL,
  version INTEGER NOT NULL,
  clock TEXT NOT NULL CHECK (clock IN ('dev','agent','lead')),
  size TEXT NOT NULL CHECK (size IN ('XS','S','M','L','XL','unknown')),
  reason TEXT NOT NULL DEFAULT '',
  model TEXT NOT NULL,
  triage_version INTEGER NOT NULL,
  estimated_at TEXT NOT NULL,
  PRIMARY KEY (repo, issue, version, clock),
  CHECK ((size = 'unknown') = (reason <> ''))
);
