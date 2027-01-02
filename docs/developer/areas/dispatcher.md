# Area: dispatcher

*Kolom: intent*

## Crux

Onbemand betrouwbaar draaien binnen de rem, zonder dubbele start. De tick start, hervat, merget en
geeft terug zonder dat iemand meekijkt, op een host met een beperkt venster, beperkt geheugen en
beperkte plekken. Een run die twee keer start, een keten die stilvalt zonder spoor, of een rem die
meer doorlaat dan hij zegt, kost meer menswerk dan de controller bespaart.

## Leidend beleid

- De claim is de open runrij: één claimfunctie, één tick tegelijk, en een open run zonder runstaat
  wordt teruggegeven, nooit dubbel gestart
  ([M2](https://github.com/CorneeldH/lighthouse/pull/123),
  [plek vrij in dezelfde tick](https://github.com/CorneeldH/lighthouse/issues/359)).
- Elke start, ook een geplande run, gaat door dezelfde rem: usage, geheugen, plekken
  ([geplande runs](https://github.com/CorneeldH/lighthouse/issues/121),
  [M2](https://github.com/CorneeldH/lighthouse/pull/123)).
- Mergen is een deterministische stap van de tick op de gemeten SHA; geen sessie krijgt merge-rechten
  of een token met `workflow`-scope
  ([tick merget](https://github.com/CorneeldH/lighthouse/issues/294),
  [workflow-pusher](https://github.com/CorneeldH/lighthouse/issues/396)).
- Een rode job van een eigen PR draait alleen opnieuw na een besluit (`ci-rerun`), met een plafond:
  onder `human` drie besluiten per head; onder `agent` drie reruns en drie fix-pr-runs per PR, over
  alle heads. Alleen als de fix-pr-runs op zijn, draait de job zonder beoordelaar, en als beide op
  zijn beslist een mens. `forge.RerunJob` voert de rerun uit, en `fixPR` in
  `internal/dispatch/decide.go` roept `ciRerun` of `ciRerunAgent` aan vóór de fix-pr-start
  ([ci-rerun](https://github.com/CorneeldH/lighthouse/issues/1035),
  [beslisser agent](https://github.com/CorneeldH/lighthouse/issues/1263)).
- Een keten die niet verder kan, stopt met een eerlijke reden, niet met een stille of verkeerde
  ([mislukte post](https://github.com/CorneeldH/lighthouse/pull/449),
  [forge via REST](https://github.com/CorneeldH/lighthouse/pull/421)).
- De werkplek is een adapter achter één contract, met één gedeelde contract-suite
  ([werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/pull/291),
  [forge-nodes](https://github.com/CorneeldH/lighthouse/issues/187)).

## Bewust niet

- **N1** Een tweede harness voor runs; Codex blijft reviewer
  ([M2](https://github.com/CorneeldH/lighthouse/pull/123),
  [Werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/milestone/8)).
- **N2** De dispatcher op Windows of macOS
  ([Werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/milestone/8),
  [werkplek zonder kenn-forge](https://github.com/CorneeldH/lighthouse/pull/291)).
- **N3** Een schakelaar die mergen per repo uitzet. Een merge van een PR die niet van de run is mag wel,
  via het beslispunt `merge-auto` (#813): de soort (dependabot, scheduled, release, pins) volgt uit auteur
  en branchprefix, een PR uit een fork nooit, en een soort zonder eigen instelling doet niet mee. Een
  beslisser per beslispunt via `[decisions]` mag ook: standaard merget een groene eigen PR zichzelf, en
  `[decisions.merge] decider = "human"` zet die merge niet uit maar legt hem eerst voor
  ([tick merget](https://github.com/CorneeldH/lighthouse/issues/294),
  [workflow-beslispunten](https://github.com/CorneeldH/lighthouse/issues/812),
  [merge van automatische PR's](https://github.com/CorneeldH/lighthouse/issues/813); de spec van #417, §6, §8 en §9)).
- **N4** Een eigen sandbox-techniek; podman, systemd en Unix-rechten volstaan
  ([Isolatie](https://github.com/CorneeldH/lighthouse/milestone/15)).
- **N5** Fixes in kenn-forge zelf; een defect daar wordt een issue hier
  ([Controller](https://github.com/CorneeldH/lighthouse/milestone/18),
  [AGENTS.md](../../../AGENTS.md)).
- **N6** Wat je van de controller ziet in de SPA → server ([labels](../labels.md)).
