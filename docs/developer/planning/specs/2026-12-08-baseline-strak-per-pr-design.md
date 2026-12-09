# Complexiteitsbaseline strak per PR (#761)

## Waarom

`lighthouse complexity` (#384) houdt per taal een teller bij in `complexity-baseline.toml`. De
teller mag niet stijgen en daalt alleen door `lighthouse complexity tighten`. Dat gebeurt nu met de
hand: `check` en de Stop-hooks melden een gedaalde teller, maar blokkeren niet. Blijft `tighten`
uit, dan staat de baseline te hoog en mag een volgende PR de winst weer opmaken zonder dat de poort
rood wordt.

## Doel

De PR die een teller verlaagt, verlaagt ook de baseline. Een PR die dat nalaat, is rood.

## Niet-doelen

- Geen workflow of scheduled job die na een merge een bot-PR opent.
- Geen wijziging aan de Stop-hooks `go-complexity-gate` en `node-complexity-gate`: die blijven
  melden zonder te blokkeren.
- Geen workflow-template voor adopters: dat is het andere vervolgissue uit de spec van #384.

## Aanpakken

| Aanpak | Afweging | Keuze |
|---|---|---|
| Per PR: CI is rood bij een gedaalde teller | geen bot, geen App-token, geen extra PR; werkt bij elke adopter. Twee parallelle PR's die allebei verlagen laten de baseline te hoog achter; de volgende PR is dan rood door andermans werk, herstel is één `tighten` | **gekozen** (Corneel) |
| Workflow op `main` die na elke merge `tighten` draait en een PR opent | geen last voor de auteur en geen race. Wel een extra PR per verlaging, een App met `[ci]`-sleutels, en tot die PR gemerged is mag de winst nog op | afgewezen |
| Scheduled job in `internal/scheduled` | elke niet-`Direct` job start een LLM-agent voor één deterministisch commando, een `Direct` job opent geen PR; adopters hebben een controller nodig en de cron loopt achter op de merge | afgewezen |

## Ontwerp

**`lighthouse complexity check --require-tight`.** Een nieuwe vlag op `check`. Met de vlag is een
teller onder zijn baseline rood: exit `1`, met de regel die `check` nu al als hint geeft:

```text
go.cognitive_over_15 dropped from 5 to 3: run lighthouse complexity tighten
```

Verder verandert er niets:

- een teller gelijk aan de baseline is groen;
- een taal die niet meetbaar is, blijft `COULD NOT CHECK`, exit `3`; de vlag maakt die niet rood;
- de harde grens en een stijgende teller zijn rood zoals nu;
- zonder de vlag is een gedaalde teller een hint en blijft `check` groen. De Stop-hooks roepen
  `check` zonder de vlag aan en houden dus hun gedrag.

**CI van lighthouse.** Beide stappen in `.github/workflows/ci.yml` krijgen de vlag:
`complexity check --lang go --require-tight` in de job `go` en `--lang node --require-tight` in de
job `web`. `ci.yml` draait alleen op `pull_request` en `workflow_dispatch`, dus `main` wordt nooit
rood door een race. De pin in `internal/repopins/workflows_test.go` volgt de nieuwe tekst.

**Adopters.** `docs/complexity.md`, sectie *De CI-stap voor een adopter*, wordt
`lighthouse complexity check --require-tight`, met twee regels erbij: draai de stap op
`pull_request`, niet op een push naar `main`, en de race met wat je dan doet (`tighten` draaien en
committen). De zin "Je verlaagt de baseline met `lighthouse complexity tighten`" krijgt de
verwijzing naar de vlag.

**Issue.** De acceptatiecriteria van #761 gaan uit van een PR na de merge. Ze worden aangepast:

- AC1: gekozen voor per PR, reden in deze spec.
- AC2: een PR die een teller verlaagt zonder `tighten`, is rood in CI, met de `dropped`-regel.
- AC3: is de meting gelijk aan de baseline, dan is de check groen; is ze niet meetbaar, dan blijft
  het exit `3` (`COULD NOT CHECK`), niet de drop-regel.
- AC4: ongewijzigd.

## Aan de bouwer

- Mijn keuze: de naam `--require-tight`. `--strict` zegt niet waar het streng op is.
- Mijn keuze: een ontbrekende sectie (`no baseline for <taal>: run lighthouse complexity tighten
  --init`) blijft onder de vlag wat hij is. Dat hoort niet bij een gedaalde teller.
- Tests in `internal/complexity/run_test.go` (gedaald met en zonder vlag, gelijk met vlag, niet
  meetbaar met vlag) en `internal/cli/complexity_test.go` (de vlag komt aan).
- Een fragment in `changelog.d/`.
