-- Session signals from agentsview (#832): agentsview.health_grade, the health grade of one session
-- (A to F), and agentsview.friction, the count of one friction kind in one session (the dimension is
-- the friction kind). No table rebuild: the subject kind session exists. The migration runner wraps
-- this file and user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('agentsview.health_grade', 'categorical', 0, NULL, NULL, 'none', 'Gezondheidscijfer van een sessie volgens agentsview (A tot en met F)'),
  ('agentsview.friction', 'numeric', 1, 0, NULL, 'required', 'Aantal wrijvingsmomenten van een soort in een sessie volgens agentsview (dimensie: de soort)');

INSERT INTO score_config_labels (name, label) VALUES
  ('agentsview.health_grade', 'A'), ('agentsview.health_grade', 'B'), ('agentsview.health_grade', 'C'),
  ('agentsview.health_grade', 'D'), ('agentsview.health_grade', 'F');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('agentsview.health_grade', 'session'),
  ('agentsview.friction', 'session');
