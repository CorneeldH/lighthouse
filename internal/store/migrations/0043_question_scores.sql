-- Decision right per question kind (#877): the subject kind question (the id of one question, free
-- text of the producer) and two scores, question.recommendation (what the agent recommended) and
-- question.answer (what the human chose). Both are categorical; the dimension is the question kind.
-- Labels: the option index as a letter (a..f), own_text (the human typed an answer), no_answer
-- and none (no recommendation).
-- The subject_kind CHECK of score_config_subjects and scores widens, so both tables are rebuilt as
-- 0038 rebuilt runs. scores is referenced by no other table; its two indexes are recreated. The
-- migration runner wraps this file and user_version in one transaction.
PRAGMA defer_foreign_keys = ON;

CREATE TABLE score_config_subjects_stage AS SELECT * FROM score_config_subjects;
DROP TABLE score_config_subjects;
CREATE TABLE score_config_subjects (
  name TEXT NOT NULL REFERENCES score_configs(name),
  subject_kind TEXT NOT NULL CHECK (subject_kind IN
    ('trajectory', 'session', 'run', 'cli_run', 'pr', 'finding', 'period', 'question')),
  PRIMARY KEY (name, subject_kind)
);
INSERT INTO score_config_subjects (name, subject_kind) SELECT name, subject_kind FROM score_config_subjects_stage;
DROP TABLE score_config_subjects_stage;

CREATE TABLE scores_stage AS SELECT * FROM scores;
DROP TABLE scores;
CREATE TABLE scores (
  id INTEGER PRIMARY KEY,
  source TEXT NOT NULL, source_id TEXT NOT NULL, recorded_at TEXT NOT NULL,
  repo TEXT NOT NULL,
  name TEXT NOT NULL REFERENCES score_configs(name),
  dimension TEXT NOT NULL DEFAULT '',
  subject_kind TEXT NOT NULL CHECK (subject_kind IN
    ('trajectory', 'session', 'run', 'cli_run', 'pr', 'finding', 'period', 'question')),
  subject_id TEXT NOT NULL CHECK (subject_id <> ''),
  value REAL, label TEXT,
  annotator_kind TEXT NOT NULL CHECK (annotator_kind IN ('CODE', 'HUMAN', 'LLM', 'AGENT')),
  CHECK ((value IS NULL) <> (label IS NULL)),
  UNIQUE (source, source_id)
);
INSERT INTO scores (id, source, source_id, recorded_at, repo, name, dimension, subject_kind, subject_id,
    value, label, annotator_kind)
  SELECT id, source, source_id, recorded_at, repo, name, dimension, subject_kind, subject_id,
    value, label, annotator_kind FROM scores_stage;
DROP TABLE scores_stage;
CREATE INDEX scores_subject ON scores(repo, subject_kind, subject_id);
CREATE INDEX scores_series ON scores(repo, name, dimension, recorded_at);

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('question.recommendation', 'categorical', 0, NULL, NULL, 'required', 'Wat de agent aanbeval bij een vraag (dimensie: de soort vraag)'),
  ('question.answer', 'categorical', 0, NULL, NULL, 'required', 'Wat de mens koos bij een vraag (dimensie: de soort vraag)');

INSERT INTO score_config_labels (name, label) VALUES
  ('question.recommendation', 'a'), ('question.recommendation', 'b'), ('question.recommendation', 'c'),
  ('question.recommendation', 'd'), ('question.recommendation', 'e'), ('question.recommendation', 'f'),
  ('question.recommendation', 'own_text'), ('question.recommendation', 'no_answer'), ('question.recommendation', 'none'),
  ('question.answer', 'a'), ('question.answer', 'b'), ('question.answer', 'c'),
  ('question.answer', 'd'), ('question.answer', 'e'), ('question.answer', 'f'),
  ('question.answer', 'own_text'), ('question.answer', 'no_answer'), ('question.answer', 'none');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('question.recommendation', 'question'),
  ('question.answer', 'question');
