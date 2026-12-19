-- The resume prompt of a run stopped on its first permission prompt for a path that does not
-- exist: the next tick resumes the session with it (#942). NULL for every other run.
ALTER TABLE runs ADD COLUMN permission_prompt TEXT;
