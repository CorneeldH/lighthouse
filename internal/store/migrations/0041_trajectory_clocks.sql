-- The three clocks per issue (#852): development, agent work and lead time. No sync_seq trigger:
-- local analysis state, not synced. value is seconds for the time clocks, a count for
-- dev_interventions and dollars for agent_cost.
CREATE TABLE trajectory_clocks (
  trajectory_id INTEGER NOT NULL REFERENCES trajectories(id),
  clock TEXT NOT NULL CHECK (clock IN ('dev_shape','dev_interventions','dev_verification','agent_active','agent_cost','lead_from_created','lead_from_needs_mind','lead_from_todo')),
  value REAL,
  reason TEXT NOT NULL DEFAULT '',
  state TEXT NOT NULL CHECK (state IN ('measured','running','not_measurable','not_applicable')),
  measured_at TEXT NOT NULL,
  PRIMARY KEY (trajectory_id, clock),
  CHECK ((state IN ('measured','running')) = (value IS NOT NULL)),
  CHECK ((state IN ('not_measurable','not_applicable')) = (reason <> ''))
);
