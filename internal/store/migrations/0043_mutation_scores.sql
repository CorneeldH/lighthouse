-- Mutation measurement (#620): registers test.mutation.score, the share of covered mutants that the
-- tests of one Go package kill. No table rebuild: the subject kind cli_run exists. The dimension is
-- the package. The migration runner wraps this file and user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('test.mutation.score', 'numeric', 0, 0, 1, 'required', 'Aandeel van de gedekte mutanten dat de tests van het Go-package doden (gedood gedeeld door gedood plus overleefd)');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('test.mutation.score', 'cli_run');
