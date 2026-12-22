-- Decision shadow measurement (#812): registers decision.shadow, whether the machine would have
-- answered yes at a decision point while a human decided. No table rebuild: the subject kind run
-- exists (0027). The dimension is the decision point. The migration runner wraps this file and
-- user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('decision.shadow', 'categorical', 0, NULL, NULL, 'required', 'Zou de machine ja hebben gezegd bij een beslispunt (dimensie: het beslispunt) terwijl een mens besliste');

INSERT INTO score_config_labels (name, label) VALUES
  ('decision.shadow', 'yes'),
  ('decision.shadow', 'no');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('decision.shadow', 'run');
