# Area: init

*Kolom: intent*

## Crux

Installeren en upgraden zonder iets van de gebruiker kapot te maken. `lighthouse init` schrijft in
een repo die niet van lighthouse is: skills, hooks, een blok in `AGENTS.md`, regels in
`.claude/settings.json`. Bij elke upgrade moet vaststaan wat van lighthouse is en wat van de
gebruiker, zodat een eigen wijziging nooit stil verdwijnt en een upgrade niets anders meeneemt dan
wat `init` schreef.

## Leidend beleid

- Het manifest is de bron van waarheid: wat lokaal afwijkt van pack en manifest, is een conflict;
  `--upgrade` weigert dan, toont de diff en vraagt `--force`
  ([M0](https://github.com/CorneeldH/lighthouse/issues/1),
  [repokaart bij upgrade](https://github.com/CorneeldH/lighthouse/issues/192)).
- Lighthouse schrijft nooit zonder akkoord in `AGENTS.md` of `CLAUDE.md` van een projectrepo; `init`
  beheert alleen zijn eigen blok ([M2](https://github.com/CorneeldH/lighthouse/milestone/3),
  [Product](https://github.com/CorneeldH/lighthouse/milestone/6)).
- Een repo-upgrade gebeurt in een worktree, en de commit bevat alleen wat `init --upgrade` schreef
  ([lighthouse-upgrade](https://github.com/CorneeldH/lighthouse/issues/46)).
- Wat projectafhankelijk is, is optioneel: zonder sleutel slaat een stap over en meldt dat
  ([M0](https://github.com/CorneeldH/lighthouse/issues/1),
  [gepland op de kaart](https://github.com/CorneeldH/lighthouse/issues/476)).

## Bewust niet

- **N1** Een plugin (Claude Code, Codex of OpenCode): er zijn drie formaten en drie installatieroutes
  en geen gedeeld pluginformaat; een plugin leeft per gebruiker of host en niet in de repo, dus een
  clone, de CI of een controller-run heeft hem niet; en een plugin schrijft geen repo-bestanden (geen
  blok in `AGENTS.md`, geen workflows, geen `lighthouse.toml`)
  ([M0](https://github.com/CorneeldH/lighthouse/issues/1)).
- **N2** Een automatische upgrade van een repo; `/lighthouse-upgrade` start altijd met de hand
  ([lighthouse-upgrade](https://github.com/CorneeldH/lighthouse/issues/46)).
- **N3** De binary zelf bijwerken; dat is `lighthouse self-update` met release en checksum → product
  ([automatische upgrade](https://github.com/CorneeldH/lighthouse/issues/267),
  [lighthouse-upgrade](https://github.com/CorneeldH/lighthouse/issues/46)).
- **N4** Wat de geschreven hook of skill doet → core ([labels](../labels.md)).
