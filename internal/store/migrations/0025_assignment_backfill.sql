-- Backfill: a trajectory without an assignment gets the provisional default
-- `standard`, so that every trajectory has an assignment. Trajectories that
-- already carry one (for example a variant) are left alone.
UPDATE trajectories SET assignment = 'standard' WHERE assignment IS NULL;
