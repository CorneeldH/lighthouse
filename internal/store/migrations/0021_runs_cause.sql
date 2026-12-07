-- The cause of a fix-pr run: what made the PR red (the check, the merge refusal), kept with the run.
ALTER TABLE runs ADD COLUMN cause TEXT NOT NULL DEFAULT '';
