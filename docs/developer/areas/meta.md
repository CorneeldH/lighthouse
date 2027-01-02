# Area: meta

*Kolom: context*

## Crux

De repo als snelste lus voor agents, en als dogfood. Agents compileren, testen en lezen in deze repo
veel vaker dan een mens, dus elke seconde CI, elke overbodige test en elk woord instructie telt mee.
Tegelijk draait lighthouse zijn eigen `pack/core`: wat hier niet werkt, werkt nergens, en wat hier
alleen met de hand blijft kloppen, drijft af.

## Leidend beleid

- Snelheid van CI en van de ontwikkellus weegt zwaar: Go boven Python in de repo, en een PR zonder
  Go-wijziging start geen Go-jobs
  ([repo zonder Python](https://github.com/CorneeldH/lighthouse/pull/371),
  [CI zonder Go-jobs](https://github.com/CorneeldH/lighthouse/issues/151)).
- Een test blijft alleen als een productiewijziging hem rood maakt; tests worden gesorteerd, niet
  vertaald ([repo zonder Python](https://github.com/CorneeldH/lighthouse/pull/371),
  [gen_code_language_freq weg](https://github.com/CorneeldH/lighthouse/pull/447)).
- Een regel in de instructies blijft alleen met een toetssteen: een hook die hem draagt, een feit dat
  het model niet kan afleiden, of een recente fout
  ([beoordelingstabel](https://github.com/CorneeldH/lighthouse/issues/390),
  [spec-adversary opgeheven](https://github.com/CorneeldH/lighthouse/issues/143)).
- Lighthouse draait zijn eigen pack: een wijziging die verandert wat `init` schrijft, komt met de
  geïnstalleerde kopie, en CI eist `No changes.`
  ([AGENTS.md](../../../AGENTS.md), [zonder Python](https://github.com/CorneeldH/lighthouse/pull/286)).

## Bewust niet

- **N1** Richting of status in altijd-geladen context (`AGENTS.md`, `CLAUDE.md`)
  ([richting per repo](https://github.com/CorneeldH/lighthouse/issues/372),
  [verslag](https://github.com/CorneeldH/lighthouse/issues/372)).
- **N2** Een roadmapdocument; de milestones in hun rangorde zijn de roadmap
  ([richting per repo](https://github.com/CorneeldH/lighthouse/issues/372),
  [milestoneprioriteit](https://github.com/CorneeldH/lighthouse/pull/468)).
- **N3** Sneller door minder te testen of door betaalde runners
  ([CI zonder Go-jobs](https://github.com/CorneeldH/lighthouse/issues/151)).
- **N4** Harness-geheugen als drager van een regel; een regel die moet blijven, staat in de repo
  ([AGENTS.md](../../../AGENTS.md)).
- **N5** Documentatie voor wie lighthouse gebruikt → product ([labels](../labels.md)).
