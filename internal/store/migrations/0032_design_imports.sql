-- Design import layers measurement (#385): registers design.imports.violations. No table rebuild:
-- the subject kinds run and cli_run exist (0027). The dimension is the contract name. The migration
-- runner wraps this file and user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('design.imports.violations', 'numeric', 1, 0, NULL, 'required', 'Aantal importregels dat het contract (dimensie: contractnaam) breekt');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('design.imports.violations', 'run'),
  ('design.imports.violations', 'cli_run');
