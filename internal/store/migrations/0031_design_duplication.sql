-- Design duplication measurement (#385): registers the design.duplication.* score names. No table
-- rebuild: the subject kinds run and cli_run exist (0027). The migration runner wraps this file and
-- user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('design.duplication.ratio', 'numeric', 0, 0, 1, 'none', 'Aandeel van de code dat gedupliceerd is, eenmaal geteld per kloongroep (de eerste plek)'),
  ('design.duplication.lines', 'numeric', 1, 0, NULL, 'none', 'Aantal regelposities in de eerste plek van elke kloongroep'),
  ('design.duplication.clones', 'numeric', 1, 0, NULL, 'none', 'Aantal kloongroepen in de ronde');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('design.duplication.ratio', 'run'),
  ('design.duplication.ratio', 'cli_run'),
  ('design.duplication.lines', 'run'),
  ('design.duplication.lines', 'cli_run'),
  ('design.duplication.clones', 'run'),
  ('design.duplication.clones', 'cli_run');
