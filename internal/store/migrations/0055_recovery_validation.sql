-- Validation of the Recovered heuristic (#829): a stratified sample of merged PRs per repo, frozen
-- at draw time, and the score name under which a rater records its own judgement of each PR.
-- Local analysis state, not synced.
CREATE TABLE recovery_samples (
  repo TEXT NOT NULL COLLATE NOCASE, name TEXT NOT NULL, seed INTEGER NOT NULL,
  population_recovered INTEGER NOT NULL, population_none INTEGER NOT NULL,
  cutoff TEXT NOT NULL, drawn_at TEXT NOT NULL,
  PRIMARY KEY (repo, name));

CREATE TABLE recovery_sample_prs (
  repo TEXT NOT NULL COLLATE NOCASE, name TEXT NOT NULL, pr INTEGER NOT NULL, issue INTEGER NOT NULL,
  merged_at TEXT NOT NULL, route TEXT, recovered INTEGER NOT NULL CHECK (recovered IN (0, 1)),
  PRIMARY KEY (repo, name, pr),
  FOREIGN KEY (repo, name) REFERENCES recovery_samples(repo, name));

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('recovered.label', 'categorical', 0, NULL, NULL, 'none', 'Herstel na merge volgens een beoordelaar: none, fix, revert of reopen');
INSERT INTO score_config_labels (name, label) VALUES
  ('recovered.label', 'none'), ('recovered.label', 'fix'), ('recovered.label', 'revert'), ('recovered.label', 'reopen');
INSERT INTO score_config_subjects (name, subject_kind) VALUES ('recovered.label', 'pr');
