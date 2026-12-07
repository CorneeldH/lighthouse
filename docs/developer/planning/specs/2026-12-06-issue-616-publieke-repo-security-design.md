# `init` stelt in een publieke repo de gratis GitHub-beveiliging voor

Datum: 2026-12-06. Issue: #616. Milestone: #19 *Veiligheidspoorten*. Status: ontwerp, ter
goedkeuring; bijgewerkt na de bouwer-check.

## Aanleiding

Een publieke GitHub-repo krijgt Dependabot alerts en security updates, `dependency-review-action`
en CodeQL gratis. In een privérepo vragen de laatste twee GitHub Advanced Security (GHAS);
Dependabot is ook daar gratis, maar daar is de lokale scanner per taalpack de bron (keuze 5). Lighthouse is
publiek, maar gebruikt daarvan alleen secret scanning en push protection;
`dependabot_security_updates` staat uit. Andere publieke repo's die lighthouse installeren, missen
hetzelfde zonder het te weten.

`init` stelt al voor wat een repo nodig heeft, op één diff met één goedkeuring. Het kan nu alleen
bestanden voorstellen: de goedkeuring (`Apply these changes? [y/N]`) dekt alleen het plan van
bestanden (`internal/initcmd/initcmd.go:289-317`). De forge gaat pas ná de apply open, en alleen
voor `--labels` (`initcmd.go:336-350`). Twee van de drie onderdelen zijn geen bestand maar een
repo-instelling.

## Doel

`init` in een publieke GitHub-repo stelt de drie onderdelen voor, onder dezelfde goedkeuring als de
bestanden, en zet ze na die goedkeuring aan. In elke andere situatie zegt het in één regel waarom
het niets voorstelt.

## Niet-doelen

- Geen scanner per taalpack, geen `dependabot.yml` (#617, al gemerged), geen secret scan in
  `pack/core`: andere onderdelen van milestone #19.
- Geen GitLab-equivalent (Dependency Scanning, SAST). Op GitLab zegt `init` dat dit niet geldt.
- Geen bevindingen wegwerken; geen andere SAST naast CodeQL; geen betaalde GHAS (no-go's van de
  milestone).
- Geen beheer van instellingen die al aan staan of die de repo zelf anders heeft ingericht: `init`
  zet aan wat uit staat, en zet nooit iets uit.

## Anti-doelen (werkt technisch, maar is mislukt)

- De CI-check `installed pack/core matches pack/` (`.github/workflows/ci.yml:209-213`, stdout
  exact `No changes.`) wordt rood of wisselvallig door een netwerkread of een zwak token.
- Een privérepo krijgt een workflow die zonder GHAS rood is (`dependency-review-action` vraagt in
  een privérepo GHAS).
- Een tijdelijk onleesbare zichtbaarheid (geen token, netwerkfout) verwijdert een geïnstalleerde
  workflow.
- Een repo die een onderdeel niet wil, krijgt het bij elke `init` opnieuw voorgesteld.
- Een mislukte forge-write laat `init` falen terwijl de bestanden al geschreven zijn.

## Randvoorwaarden

- De notities en waarschuwingen over dit onderdeel gaan naar **stderr**, net als de
  `dependabot:`-regels (`dependabot.go:133-157`). Het blok met het voorstel en
  `Set <n> setting(s).` staan op stdout (zie *Het voorstel*). Stdout blijft `No changes.` wanneer
  er niets te doen is.
- De drie writes vragen admin-recht op de repo (GitHub REST-docs: `PUT /vulnerability-alerts`,
  `PUT /automated-security-fixes`; `PATCH /code-scanning/default-setup` vraagt scope `repo` of
  `public_repo`). De reads van de stand vragen admin-leesrecht.
- Workflowstappen zijn gepind op een commit-SHA met `# vN`-commentaar, zoals
  `pack/core/workflows/unblock-dependents.yml:48`. `TestEveryWorkflowPinsActionsBySHA`
  (`internal/repopins/workflows_test.go:175-194`) controleert de geïnstalleerde kopie in
  `.github/workflows/`.
- Dogfood (`AGENTS.md`): de pack-wijziging gaat met `go run ./cmd/lighthouse init --upgrade` en de
  geïnstalleerde kopie in dezelfde PR.
- Een nieuwe methode op `forge.Forge` raakt `GitHub`, `GitLab` en elke fake.

## Aanpakken

Vier keuzes, elk met de gebruiker in het gesprek beslist.

**1. Hoe vallen repo-instellingen onder de goedkeuring?**

| | Aanpak | Afweging |
|---|---|---|
| **a (gekozen)** | Instellingen staan als regels in het voorstel; na dezelfde `y` zet `init` ze via de forge-API | Eén goedkeuring, echt "op de diff". Kost een forge-read vóór het plan en een write na de apply |
| b | `init` print alleen de `gh api`-commando's | Geen admin-token nodig, maar het valt buiten de goedkeuring; AC 1 maar half |
| c | Een losse subcommand die `init` aanraadt | Tweede stap die mensen vergeten |

**2. CodeQL: default setup of advanced workflow?**

| | Aanpak | Afweging |
|---|---|---|
| **a (gekozen)** | Default setup als instelling, `languages` uit de geïnstalleerde packs | Geen bestand, geen pins, GitHub onderhoudt CodeQL. Geen reviewbaar bestand; botst met een eigen CodeQL-workflow |
| b | Pack-unit `lighthouse-codeql.yml` met taalmatrix | Zichtbaar en gepind, maar een nieuw soort placeholder (lijst) en een pin-bump per CodeQL-release |

Met keuze 1a is de mechaniek voor instellingen er al; default setup kost dan alleen één write meer.

**3. Waar komt `dependency-review-action`?** Er is maar één zinnige weg: een eigen pack-unit
`lighthouse-dependency-review.yml`. Het is een workflow, geen instelling. Een extra job in de
`ci.yml` van de repo zou `init` in een bestand laten schrijven dat van de repo is.

**4. Hoe zeg je blijvend nee?**

| | Aanpak | Afweging |
|---|---|---|
| **a (gekozen)** | `[security] github` in `lighthouse.toml`, een lijst met default alle drie; wat eruit is, stelt `init` nooit meer voor | Eén sleutel; de regel verschijnt pas wanneer iemand afwijkt |
| b | Geen opt-out | Simpeler, maar elke `init` stelt het geweigerde opnieuw voor, en `N` weigert ook de bestanden |

**5. Krijgt een privérepo Dependabot?** Dependabot alerts en security updates zijn ook in een
privérepo gratis; dependency review en CodeQL niet.

| | Aanpak | Afweging |
|---|---|---|
| **a (gekozen)** | Privé krijgt niets van `init`; de lokale scanner per taalpack is daar de bron | Eén bron per spoor (risico van de milestone); geen Dependabot-PR's op een self-hosted runner |
| b | Privé krijgt ook Dependabot alerts en security updates | Gratis extra dekking, maar twee bronnen voor dezelfde melding |

## Ontwerp

### Configuratie

Nieuwe sleutel `security.github`, soort `list[str]` (`kStrs`, `internal/config/config.go:72`),
default `["dependabot", "dependency-review", "codeql"]`.

- `dependabot` dekt Dependabot alerts én security updates samen: security updates werken niet
  zonder alerts.
- Een onbekende waarde is een fout van `init`, met de geldige waarden in de melding.
- Een lege lijst zet het onderdeel uit: geen forge-read, geen regel.

### Forge: één read, één write

De `Forge`-interface (`internal/forge/forge.go:28`) krijgt:

```go
// Security reads the visibility of the repository and the state of the free GitHub security
// features. GitLab returns ErrNotSupported.
Security(ctx context.Context) (SecurityState, error)
// EnableSecurity turns one feature on. It never turns anything off.
EnableSecurity(ctx context.Context, f SecurityFeature) error
```

`SecurityState` draagt:

- `Visibility`: `public`, `private` of `internal` (uit `GET /repos/{o}/{r}`, veld `visibility`).
  `internal` telt als privé.
- `Admin`: `permissions.admin` uit dezelfde `GET /repos/{o}/{r}`. *(Keuze na de bouwer-check.)*
  `GET /vulnerability-alerts` geeft 404 voor "uit" én voor een token zonder admin-recht. Zonder
  admin is daarom elke stand hieronder `unknown`, zonder de endpoints te vragen: geen voorstel, en
  geen write die toch zou falen.
- per instelling een stand `on`, `off` of `unknown`:
  - Dependabot alerts: `GET /vulnerability-alerts` (204 aan, 404 uit);
  - Dependabot security updates: `GET /automated-security-fixes` (`enabled`);
  - CodeQL default setup: `GET /code-scanning/default-setup` (`state`, `languages`).

  Een 401 of 403, of elke andere fout op één endpoint, maakt alleen die stand `unknown`; de
  zichtbaarheid blijft bruikbaar.

`SecurityFeature` is `alerts`, `security-updates` of `codeql` (met talen). GitLab geeft
`ErrNotSupported` op beide methodes.

### Wanneer de read gebeurt

`init` opent de forge **vóór** `buildPlan` (`initcmd.go:289`), alleen als `forge.kind` `github` is
en `security.github` niet leeg is. *(Keuze na de bouwer-check.)* `labelForgeWith`
(`internal/cli/forge_label.go:24-40`) leest `forge.repo` uit de `lighthouse.toml` op schijf; die
bestaat bij een eerste `init` nog niet. De security-read opent de forge daarom met de repo die
`init` voor het plan al kent (uit de bestaande of de voorgestelde config, anders de git-remote; zie
`haveRepo` in `configTables`), met hetzelfde token als labels. Zonder repo of token is er geen
forge. In tests komt de read via `Options`, net als `LabelForge`.

### Wat `init` doet, per situatie

Alle notities naar stderr, Engels, met prefix `security:`.

| Situatie | Bestanden | Instellingen | Regel |
|---|---|---|---|
| `forge.kind` is `gitlab` | geen | geen | `security: GitHub only; nothing proposed on GitLab` |
| geen forge, of `Security` faalt | geïnstalleerde unit blijft, geen nieuwe | geen | `security: visibility not readable (<reden>); nothing proposed` |
| `private` of `internal` | unit wordt verwijderd als hij er staat | geen | `security: private repository; GitHub's dependency review and code scanning need Advanced Security here — use the scanner of each language pack` |
| `public` | unit `lighthouse-dependency-review.yml` | elke instelling die `off` is | per voorgestelde instelling één regel in het voorstel (hieronder) |

Een instelling met stand `unknown` wordt niet voorgesteld. Daarvoor komt één regel
`security: <feature> state not readable (<reden>); run: gh api …` met het commando om hem te
controleren. Zo blijft een run met een zwak token, zoals in CI, stil op stdout.

### Het voorstel

Na de diffs van de bestanden, op stdout, een blok:

```text
GitHub security settings (set after approval):
+ Dependabot alerts: on
+ Dependabot security updates: on
+ CodeQL default setup: on (go, actions)
```

- `No changes.` verschijnt alleen als er geen bestand én geen instelling te doen is.
- Is alleen een instelling te doen, dan volgt hetzelfde blok en dezelfde vraag
  `Apply these changes? [y/N]`.
- Na `y`: eerst de bestanden (`applyAll`), dan de instellingen in de volgorde alerts → security
  updates → CodeQL.
- Een mislukte write is een waarschuwing op stderr, met het `gh api`-commando dat hem met de hand
  zet. Hij is niet fataal (zoals labels, `initcmd.go:348`). Hangt security updates af van alerts en
  faalde alerts, dan wordt security updates niet meer geprobeerd.
- Daarna `Set <n> setting(s).` op stdout, naast `Wrote <n> file(s).`.
- *(Keuze na de bouwer-check.)* **Nooit onder `--yes`.** `confirm` (`initcmd.go:147`) keurt met
  `--yes` alles goed. Een agent die `init --upgrade --yes` draait (dogfood, `lighthouse-upgrade`)
  zou dan met het admin-token van de gebruiker de echte repo wijzigen. Onder `--yes` schrijft
  `init` de bestanden, toont het blok wel, en zet geen instelling; op stderr volgt
  `security: settings not set under --yes; run lighthouse init interactively`. Ook zonder antwoord
  (`</dev/null`) zet `init` niets. Alleen een uitdrukkelijk antwoord `y` op de vraag zet ze;
  `init` controleert niet of dat van een terminal komt, dus een gepipete `y` zet ze ook. Pipe
  nooit `y` in `init`.

### CodeQL

- Talen uit de gekozen packs (`names`, `initcmd.go:194`):
  - `go` → `go`;
  - `node` en `expo` → `javascript-typescript`;
  - `python` → `python`;
  - altijd `actions`, want een lighthouse-repo heeft workflows;
  - `shell`, `powershell` en `core` → geen.
- Staat de default setup al op `configured`, dan doet `init` niets, ook niet als de talen
  afwijken: de repo heeft hem dan zelf ingericht.
- Heeft de repo een eigen CodeQL-workflow (een bestand onder `.github/workflows/` met
  `github/codeql-action/analyze`), dan stelt `init` geen default setup voor. Dan volgt één regel
  `security: CodeQL workflow <bestand> found; default setup not proposed`.

### `lighthouse-dependency-review.yml`

Een nieuwe pack-unit `pack/core/workflows/dependency-review.yml`, geïnstalleerd als
`.github/workflows/lighthouse-dependency-review.yml`.

- `on: pull_request`; `permissions: contents: read`; hosted runner `ubuntu-latest`.
- Stappen: `actions/checkout` en `actions/dependency-review-action`, beide gepind op een
  commit-SHA met `# vN`.
- De actie faalt de PR op een toegevoegde dependency met een bekende kwetsbaarheid (default
  `fail-on-severity`).
- Een unit, geen seed: lighthouse beheert hem, `--upgrade` werkt hem bij, en `dependabot.yml`
  sluit `lighthouse-*.yml` al uit (`dependabot.go:104`).

*(Keuze na de bouwer-check.)* Heeft de repo al een eigen workflow met
`actions/dependency-review-action` (buiten `lighthouse-*.yml`), dan komt de unit er niet bij, met
één regel `security: dependency review workflow <bestand> found; unit not installed`. Anders draait
de check twee keer per PR.

Hij hoort alleen bij de gewenste units als de zichtbaarheid `public` is én `dependency-review` in
`security.github` staat. Is de zichtbaarheid niet leesbaar, dan geldt de regel van
`fillWorkflows` (`internal/initcmd/workflows.go:36`): een geïnstalleerde unit blijft staan, met de
inhoud van het pakket, zodat een run zonder token de drift van `pack/` nog ziet; een nieuwe komt
er niet bij.

### Lighthouse zelf

- In de PR: de dogfood-`--upgrade` installeert `lighthouse-dependency-review.yml` en zet hem in
  `.lighthouse/manifest.toml`. De CI-check blijft `No changes.`: daar is geen token, dus de
  geïnstalleerde unit blijft staan.
- Na de merge draait de gebruiker `lighthouse init` met een admin-token en antwoordt `y`. Dat is
  een write op de echte repo, en die doet de gebruiker zelf, geen agent.
- Bewijs voor AC 5:
  - `gh api repos/CorneeldH/lighthouse --jq .security_and_analysis.dependabot_security_updates.status`;
  - `gh api repos/CorneeldH/lighthouse/code-scanning/default-setup --jq .state`;
  - een groene run van `lighthouse-dependency-review.yml` op een PR.

### Documentatie

Een pagina `docs/security.md`. Die beschrijft:

- wat `init` in een publieke repo voorstelt;
- welke rechten de writes vragen;
- hoe `security.github` een onderdeel uitzet;
- wat een privérepo in plaats daarvan krijgt.

Verder een fragment in `changelog.d/`.

## Acceptatiecriteria, naar dit ontwerp

| AC | Gedekt door |
|---|---|
| Publiek: drie onderdelen voorgesteld, op de diff, onder dezelfde goedkeuring | unit in de diff, instellingenblok vóór dezelfde vraag |
| Privé: niet voorgesteld, één regel waarom | rij `private` |
| Zichtbaarheid onleesbaar: zegt het, stelt niets voor | rij `geen forge, of Security faalt` |
| Workflowstappen gepind op commit-SHA | unit gepind; `TestEveryWorkflowPinsActionsBySHA` op de geïnstalleerde kopie |
| Lighthouse heeft het aan | dogfood-unit in de PR; instellingen na de merge door de gebruiker, bewijs hierboven |

## Aan de bouwer

- Waar de tabel pack → CodeQL-taal staat: een Go-map in `initcmd` of een veld in de
  pack-metadata.
- De exacte Go-typen en namen (`SecurityState`, `SecurityFeature`), en hoe de fakes de nieuwe
  methodes krijgen.
- Hoe `buildPlan` en de weergave een instelling naast een bestand dragen, zolang `No changes.` en
  de ene vraag kloppen.
- Welke SHA en versie van `actions/checkout` en `actions/dependency-review-action`, en hoe ze later
  gebumpt worden. Volg wat `unblock-dependents.yml` doet.
- Hoe `ErrNotSupported` heet en waar het staat.
