-- Overgenomen en gerealiseerd (#831): registreert adopted_realized, of een finding dat een mens
-- heeft overgenomen ook daadwerkelijk in het artefact (plan of spec) is verwerkt. Geen tabelherbouw: de onderwerpsoort
-- finding bestaat al (0027). De dimensie is none, want de score hangt aan het finding zelf.
-- De migratieloper omsluit dit bestand en user_version in een transactie.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('adopted_realized', 'categorical', 0, NULL, NULL, 'none', 'Is een overgenomen finding verwerkt in het artefact (plan of spec): yes, no, unknown of not_measurable');

INSERT INTO score_config_labels (name, label) VALUES
  ('adopted_realized', 'yes'),
  ('adopted_realized', 'no'),
  ('adopted_realized', 'unknown'),
  ('adopted_realized', 'not_measurable');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('adopted_realized', 'finding');
