-- Score records (#828): a registry of score names and one table of records, one shape for
-- every producer. The migration runner wraps this file and user_version in one transaction.

CREATE TABLE score_configs (
  name TEXT NOT NULL PRIMARY KEY CHECK (name GLOB '[a-z]*' AND name NOT GLOB '*[^a-z0-9._]*'),
  data_type TEXT NOT NULL CHECK (data_type IN ('numeric', 'categorical', 'boolean')),
  integer_only INTEGER NOT NULL DEFAULT 0 CHECK (integer_only IN (0, 1)),
  min_value REAL, max_value REAL,
  dimension TEXT NOT NULL CHECK (dimension IN ('none', 'required')),
  description TEXT NOT NULL,
  CHECK (data_type = 'numeric' OR (integer_only = 0 AND min_value IS NULL AND max_value IS NULL)),
  CHECK (min_value IS NULL OR max_value IS NULL OR min_value <= max_value)
);

CREATE TABLE score_config_labels (
  name TEXT NOT NULL REFERENCES score_configs(name),
  label TEXT NOT NULL,
  PRIMARY KEY (name, label)
);

CREATE TABLE score_config_subjects (
  name TEXT NOT NULL REFERENCES score_configs(name),
  subject_kind TEXT NOT NULL CHECK (subject_kind IN
    ('trajectory', 'session', 'run', 'cli_run', 'pr', 'finding', 'period')),
  PRIMARY KEY (name, subject_kind)
);

CREATE TABLE scores (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  repo TEXT NOT NULL,
  name TEXT NOT NULL REFERENCES score_configs(name),
  dimension TEXT NOT NULL DEFAULT '',
  subject_kind TEXT NOT NULL CHECK (subject_kind IN
    ('trajectory', 'session', 'run', 'cli_run', 'pr', 'finding', 'period')),
  subject_id TEXT NOT NULL CHECK (subject_id <> ''),
  value REAL, label TEXT,
  annotator_kind TEXT NOT NULL CHECK (annotator_kind IN ('CODE', 'HUMAN', 'LLM', 'AGENT')),
  CHECK ((value IS NULL) <> (label IS NULL)),
  UNIQUE (source, source_id)
);

CREATE INDEX scores_subject ON scores(repo, subject_kind, subject_id);
CREATE INDEX scores_series ON scores(repo, name, dimension, recorded_at);
