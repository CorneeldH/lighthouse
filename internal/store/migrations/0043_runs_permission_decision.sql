-- The decision point permission (#1082) on the row of a run closed on a permission prompt:
-- permission_decision is the full decision key (decision:permission:<session>:<tool>:<path>) the
-- agent judged, by which a later prompt of the same session for that tool and path goes to the
-- human; allow_rule is the allow rule the resume of that session launches with after an allow.
-- NULL on every other run.
ALTER TABLE runs ADD COLUMN permission_decision TEXT;
ALTER TABLE runs ADD COLUMN allow_rule TEXT;
