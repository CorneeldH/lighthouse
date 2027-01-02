# Area: core

*Kolom: taste*

## Crux

Een gate moet onbemand te vertrouwen zijn: nooit stil groen, nooit te omzeilen. De hooks en
keten-skills van `pack/core` zijn wat een onbemande run tegenhoudt, in elke repo met lighthouse. Een
gate die stil stopt met kijken, ziet er van buiten uit als schone code, en een gate die met één vlag
opzij gaat, houdt een agent niet tegen. Elke gate blokkeert dus, of zegt luid dat hij niet kon
controleren, en geeft op elke machine hetzelfde oordeel.

## Leidend beleid

- Kan een gate niet controleren (geen binary, kapotte config, ontbrekend gereedschap), dan zegt hij
  `COULD NOT CHECK`; nooit stil groen
  ([zonder Python](https://github.com/CorneeldH/lighthouse/pull/286),
  [roborev lokaal](https://github.com/CorneeldH/lighthouse/issues/119)).
- Een blokkerende regel heeft een canary die bewijst dat de gate hem vangt
  ([canary per regel](https://github.com/CorneeldH/lighthouse/pull/444)).
- Een gate is niet te omzeilen: `--no-verify` blokkeert, en de test-gate draait na elke commit op wat
  die commit raakt ([gate na commit](https://github.com/CorneeldH/lighthouse/pull/122)).
  `[test_gate] on` kiest het moment: bij de commit (standaard), bij de PR-create, of beide
  ([test-gate](../../test-gate.md#wanneer-draait-de-gate-test_gate-on)).
- `pack/core` is generiek: geen pad, label of areanaam van één repo; wat per repo verschilt, staat in
  `lighthouse.toml` ([loop-kaart bij PR](https://github.com/CorneeldH/lighthouse/pull/236),
  [gepland op de kaart](https://github.com/CorneeldH/lighthouse/issues/476)).
- Eén keten voor elke forge, via `lighthouse forge`: geen twee skills per forge, en de GitHub-keten
  wordt er niet stiller of minder streng door
  ([forge-wrapper](https://github.com/CorneeldH/lighthouse/issues/260),
  [close-issue op de forge](https://github.com/CorneeldH/lighthouse/issues/406)).
- Git-paden (`--show-toplevel`, `--git-common-dir`, `--git-dir`, `worktree list`) gaan via
  `internal/gitpath.Native`, want git geeft op Windows schuine strepen en een CRLF-einde; meldingen
  tonen native paden. `TestEveryGitPathReadUsesGitpath` bewaakt dat elk bestand dat zo'n pad leest
  de helper importeert.

## Bewust niet

- **N1** Een model of externe detector in een hook die bij elke write draait: te traag, kost geld,
  werkt niet offline ([codetaal-hook](https://github.com/CorneeldH/lighthouse/pull/51)).
- **N2** Een merge-commando in `lighthouse forge`; alleen de tick merget, deterministisch → dispatcher
  ([close-issue op de forge](https://github.com/CorneeldH/lighthouse/issues/406),
  [tick merget](https://github.com/CorneeldH/lighthouse/issues/294)).
- **N3** De usage-gate, al is hij een hook in `pack/core` → usage ([labels](../labels.md)).
- **N4** Wat `init` in een repo schrijft → init; core gaat over wat de geschreven hook of skill doet
  ([labels](../labels.md)).
- **N5** Hooks op native Windows; de hooks vragen WSL → product
  ([releasebeleid](https://github.com/CorneeldH/lighthouse/pull/125)).
