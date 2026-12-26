-- Scope drift measurement (#855): registers the scope.* scores of a trajectory, the work an agent
-- did outside its plan. No table rebuild: the subject kind trajectory exists (0027). The counts are
-- integers from 0; scope.unmeasurable names why no count could be made. The migration runner wraps
-- this file and user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('scope.files_outside_plan', 'numeric', 1, 0, NULL, 'none', 'Aantal bestanden in de diff van het traject dat niet in het plan staat'),
  ('scope.handoffs', 'numeric', 1, 0, NULL, 'none', 'Aantal overdrachten aan de gebruiker in de sessie van het traject'),
  ('scope.new_issues', 'numeric', 1, 0, NULL, 'none', 'Aantal nieuwe issues dat het traject aanmaakte'),
  ('scope.ignore_candidates', 'numeric', 1, 0, NULL, 'none', 'Aantal tekstblokken die een fout als al bestaand of ongerelateerd markeren, in sessies zonder overdracht of nieuw issue'),
  ('scope.unmeasurable', 'categorical', 0, NULL, NULL, 'none', 'Waarom de scope van het traject niet te meten was');

INSERT INTO score_config_labels (name, label) VALUES
  ('scope.unmeasurable', 'no_plan'),
  ('scope.unmeasurable', 'unreadable_plan'),
  ('scope.unmeasurable', 'no_pr'),
  ('scope.unmeasurable', 'no_session');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('scope.files_outside_plan', 'trajectory'),
  ('scope.handoffs', 'trajectory'),
  ('scope.new_issues', 'trajectory'),
  ('scope.ignore_candidates', 'trajectory'),
  ('scope.unmeasurable', 'trajectory');
