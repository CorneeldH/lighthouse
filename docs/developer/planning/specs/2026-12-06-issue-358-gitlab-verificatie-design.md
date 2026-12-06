# Verificatie van de handmatige keten op een echte GitLab-repo — ontwerp (#358)

## Waarom

De DoD van de milestone GitLab-forge vraagt: "Een repo op GitLab brengt één echt issue tot een MR
via de handmatige keten, met de hooks actief." De GitLab-client is geschreven voor GitLab 19.4 en
alleen tegen een nepserver getest ([`docs/install.md`](../../../install.md), *A GitLab
repository*). Dit issue is de eerste run tegen een echte server. Het levert geen code op, maar
bevindingen: wat werkt staat als comment op #358, wat misgaat wordt een eigen issue.

## Besluiten

De drie open vragen van de milestone die dit issue raakt, zijn beslist:

- **Doel:** self-hosted GitLab, betaalde tier: `git.sdp.surf.nl`. Daarmee bestaan
  `is_blocked_by`-links en de ingebouwde issue-status, dus alle criteria zijn haalbaar. Het pad
  met `forge.host` wordt meegetest.
- **Eerste gebruiker:** de maintainer zelf, op de CEDA-repo text-analysis
  (`surf-internal/npuls/ceda/…`; het precieze pad volgt bij de clone).
- **Dispatcher:** niet in deze run. Alleen de handmatige keten, interactief, zoals de
  acceptatiecriteria vragen.

De gebruiker gaf akkoord dat `lighthouse init` in text-analysis normaal schrijft, ook
`AGENTS.md` en `CLAUDE.md`. Dat dekt de no-go "nooit zonder akkoord in `AGENTS.md`/`CLAUDE.md`
van een projectrepo". Alles gebeurt op een aparte branch; `main` van text-analysis blijft
onaangeraakt en niemand merget.

## Aanpak

Overwogen:

- **a) Gestapeld (gekozen).** Branch `lighthouse-init` krijgt de init-commit en wordt gepusht. De
  issue-branch staat daarbovenop. Eén Draft-MR naar `main` met init en het werk aan het issue.
- **b) Twee MR's.** Een init-MR naar `main` en een issue-MR met `lighthouse-init` als target.
  Schonere diffs, maar `write-pr` en de Evidence gaan uit van de default branch als target: dan
  test je een pad dat normaal niet voorkomt.

Gekozen is a: de keten loopt zoals bij een gewone gebruiker, met de hooks actief, en `main` blijft
leeg. De prijs: `/lighthouse-start-issue` maakt de worktree vanaf `origin/<default branch>`, waar
lighthouse nog niet staat. De run laat de issue-branch eenmalig vanaf `lighthouse-init` vertrekken
en noteert dat als bevinding.

## De run

Voorwaarden:

- Een clone van text-analysis naast deze repo: `/home/corneel/repositories/text-analysis`.
- Een personal access token op `git.sdp.surf.nl` met scope `api`, als `GITLAB_TOKEN` in de
  omgeving.
- `lighthouse` uit een release of uit `main` van deze repo.

Stappen, interactief in een sessie in text-analysis:

1. Branch `lighthouse-init`; `lighthouse init` met `[forge] kind = "gitlab"`,
   `host = "git.sdp.surf.nl"` en `repo` als het volledige groepspad. Commit en push.
2. Kies een klein, echt open issue van text-analysis. Voor criterium 4 heeft de repo minstens één
   `is_blocked_by`-link nodig; bestaat die niet, dan legt de run er een tussen twee echte issues
   met `lighthouse forge issue block`.
3. `/lighthouse-start-issue <nr>` → route → uitvoering, op een issue-branch vanaf
   `lighthouse-init`.
4. `/lighthouse-write-pr`: eerst een MR-body zonder geldige vorm (de gates moeten blokkeren), dan
   de geldige body met de Evidence-tabel via `lighthouse evidence`. De MR wordt Draft.
5. `lighthouse serve` met text-analysis: het tabblad Prioritering moet de open issues, de
   milestones met open en gesloten, en de `blocked_by`-relaties tonen.
6. Comment op #358: link naar de MR, de tier, de GitLab-versie (`lighthouse forge api version`)
   en self-hosted. Per defect een eigen issue in deze repo.

## Doelen

- De zes acceptatiecriteria van #358 aangetoond, of per criterium een defect-issue dat zegt
  waarom niet.
- Het eerste DoD-punt van de milestone afvinkbaar.

## Niet-doelen

- De dispatcher, de controller en `tick` op GitLab.
- `/lighthouse-close-issue`, CI en roborev op GitLab: `init` schrijft op GitLab geen workflows.
- Defecten repareren in deze run. Een fix is een eigen issue en een eigen PR.
- Mergen in text-analysis.

## Anti-doelen

- Een run die alleen slaagt doordat de sessie een stap met de hand doet die de keten zelf hoort te
  doen. Elke handmatige omweg (zoals de start van de branch in stap 3) is een bevinding.

## Beperkingen

- De board (`[forge.board]`) vraagt de statussen *To do*, *In progress* en *Done* in de lifecycle
  van de topgroep. Wie geen rechten heeft op `surf-internal`, laat `[forge.board]` weg; de keten
  meldt dan `board: skipped`. De criteria vragen geen board.
- De versie van de SURF-instantie is vooraf onbekend. Een oudere versie dan 19.4 kan API-verschillen
  geven: die zijn bevindingen, geen blokkade van de run.

## Aan de uitvoerder

- De keuze van het issue in text-analysis.
- Of `[forge.board]` meegaat, afhankelijk van de rechten.
