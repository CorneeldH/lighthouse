-- Design measurements (#385): registers the design.* score names. No table rebuild: the subject
-- kinds run, cli_run and period already exist (0027). The migration runner wraps this file and
-- user_version in one transaction.

INSERT INTO score_configs (name, data_type, integer_only, min_value, max_value, dimension, description) VALUES
  ('design.change_amp.n', 'numeric', 1, 0, NULL, 'none', 'Aantal commits in de maand waarvoor een change-amplification is gemeten'),
  ('design.change_amp.mean', 'numeric', 0, 0, NULL, 'none', 'Gemiddelde change-amplification (aantal bestanden per commit) in de maand'),
  ('design.change_amp.median', 'numeric', 0, 0, NULL, 'none', 'Mediaan van de change-amplification in de maand'),
  ('design.change_amp.p90', 'numeric', 0, 0, NULL, 'none', '90e percentiel van de change-amplification in de maand'),
  ('design.change_amp.share_over_5', 'numeric', 0, 0, 1, 'none', 'Aandeel commits met een change-amplification boven 5 in de maand'),
  ('design.change_amp.covered', 'boolean', 0, NULL, NULL, 'required', 'Of de ronde de maand (dimensie YYYY-MM) heeft vergeleken, zodat die maand gedekt is'),
  ('design.hotspots.top10', 'numeric', 0, 0, NULL, 'none', 'Som van de tien hoogste scores frequentie × complexiteit van de ronde'),
  ('design.hotspots.pairs', 'numeric', 1, 0, NULL, 'none', 'Aantal bestandsparen dat samen verandert in de ronde'),
  ('design.axis.status', 'categorical', 0, NULL, NULL, 'required', 'Status van een ontwerpas (dimensie: asnaam) in de ronde'),
  ('design.round.tree', 'categorical', 0, NULL, NULL, 'required', 'Of de boom van de ronde vers is (dimensie: sha)'),
  ('design.round.decision', 'categorical', 0, NULL, NULL, 'none', 'Besluit van de ronde');

INSERT INTO score_config_labels (name, label) VALUES
  ('design.axis.status', 'gemeten'),
  ('design.axis.status', 'niet gemeten'),
  ('design.axis.status', 'geen contracten'),
  ('design.round.tree', 'vers'),
  ('design.round.tree', 'verouderd'),
  ('design.round.decision', 'gepubliceerd'),
  ('design.round.decision', 'niets'),
  ('design.round.decision', 'open');

INSERT INTO score_config_subjects (name, subject_kind) VALUES
  ('design.change_amp.n', 'period'),
  ('design.change_amp.mean', 'period'),
  ('design.change_amp.median', 'period'),
  ('design.change_amp.p90', 'period'),
  ('design.change_amp.share_over_5', 'period'),
  ('design.change_amp.covered', 'run'),
  ('design.hotspots.top10', 'run'),
  ('design.hotspots.top10', 'cli_run'),
  ('design.hotspots.pairs', 'run'),
  ('design.hotspots.pairs', 'cli_run'),
  ('design.axis.status', 'run'),
  ('design.axis.status', 'cli_run'),
  ('design.round.tree', 'run'),
  ('design.round.tree', 'cli_run'),
  ('design.round.decision', 'run');
