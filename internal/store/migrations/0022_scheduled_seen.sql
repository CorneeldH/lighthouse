-- How far a human marked the failures of a scheduled job as seen, per repo and schedule.
CREATE TABLE scheduled_seen (
  repo TEXT NOT NULL,
  schedule TEXT NOT NULL,
  seen_through TEXT NOT NULL, -- ended_at of the last failure that is marked
  seen_at TEXT NOT NULL,      -- when the human marked it
  PRIMARY KEY (repo, schedule)
);
