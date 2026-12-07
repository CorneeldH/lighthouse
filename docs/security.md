# GitHub-beveiliging via `init`

Een publieke GitHub-repo krijgt drie beveiligingsonderdelen gratis: Dependabot (alerts en security
updates), dependency review op elke PR en CodeQL. `lighthouse init` stelt ze voor waar ze ontbreken,
op dezelfde diff en onder dezelfde goedkeuring als de bestanden. Het zet nooit iets uit: wat al aan
staat, of wat de repo zelf heeft ingericht, laat het zoals het is.

De notities en waarschuwingen over dit onderdeel gaan naar stderr en beginnen met `security:`. Het
blok met de voorgestelde instellingen en de regel `Set <n> setting(s).` staan op stdout, naast de
diffs. Stdout blijft `No changes.` wanneer er geen bestand en geen instelling te doen is.

## Wat `init` in een publieke repo voorstelt

`init` leest vóór het voorstel de zichtbaarheid van de repo en de stand van elke instelling. In een
publieke repo komt:

- **een bestand**: de workflow `.github/workflows/lighthouse-dependency-review.yml`. Die draait
  `actions/dependency-review-action` op elke PR en faalt de PR op een toegevoegde dependency met
  een bekende kwetsbaarheid. Het is een unit van `pack/core`: `init --upgrade` werkt hem bij, en
  [`dependabot.yml`](dependabot.md) sluit hem uit. Heeft de repo al een eigen workflow met
  `actions/dependency-review-action`, dan komt de unit er niet bij
  (`security: dependency review workflow <bestand> found; unit not installed`).
- **instellingen**, elk alleen als de stand `off` is, in een blok na de diffs:

  ```text
  GitHub security settings (set after approval):
  + Dependabot alerts: on
  + Dependabot security updates: on
  + CodeQL default setup: on (actions, go)
  ```

  De talen van CodeQL komen uit de geïnstalleerde packs: `go` geeft `go`, `node` en `expo` geven
  `javascript-typescript`, `python` geeft `python`, en `actions` staat er altijd bij. Staat de
  default setup al aan, of heeft de repo een eigen CodeQL-workflow (een workflow met
  `github/codeql-action/analyze`), dan stelt `init` geen default setup voor.

Is alleen een instelling te doen, dan volgt hetzelfde blok en dezelfde vraag
`Apply these changes? [y/N]`. Na `y` schrijft `init` eerst de bestanden en zet het daarna de
instellingen, in de volgorde alerts, security updates, CodeQL, met `Set <n> setting(s).` op stdout.
Een mislukte write is een waarschuwing met het `gh api`-commando dat hem met de hand zet; `init`
faalt er niet op. Faalt de write van de alerts, dan probeert `init` de security updates niet meer,
want die hebben de alerts nodig.

Een instelling waarvan de stand niet leesbaar is, stelt `init` niet voor. Het noemt dan het
commando om hem te controleren:
`security: <onderdeel> state not readable (<reden>); run: gh api …`.

## `--yes` zet nooit een instelling

Onder `--yes` schrijft `init` de bestanden en toont het het blok, maar zet het geen instelling. Op
stderr staat dan `security: settings not set under --yes; run lighthouse init interactively`. Zo
wijzigt een agent die `init --upgrade --yes` draait nooit de echte repo met jouw token. Ook zonder
antwoord (`</dev/null`) zet `init` niets. Alleen een uitdrukkelijk antwoord `y` op de vraag zet de
instellingen. `init` controleert niet of dat antwoord van een terminal komt: een `y` die je in
`init` pipet, zet ze ook. Pipe daarom nooit `y` in `init`.

## Rechten

`init` opent de forge met hetzelfde token als voor labels: de variabele van `[forge] token_env`,
anders `GH_TOKEN` of `GITHUB_TOKEN`, anders `gh auth token`. Zonder token of repo leest het niets
en zegt het `security: visibility not readable (<reden>); nothing proposed`.

- **Lezen** vraagt admin-leesrecht op de repo. GitHub geeft voor "uit" en voor "geen recht"
  hetzelfde antwoord, dus zonder admin-recht is elke stand onbekend en stelt `init` geen
  instelling voor.
- **Schrijven** vraagt admin-recht: `PUT /repos/{owner}/{repo}/vulnerability-alerts`,
  `PUT /repos/{owner}/{repo}/automated-security-fixes` en
  `PATCH /repos/{owner}/{repo}/code-scanning/default-setup`. Die laatste vraagt bij een classic
  token de scope `repo` of `public_repo`.

Een run met een zwak token, zoals in CI, blijft daardoor stil op stdout: er is niets voor te
stellen.

## Een onderdeel uitzetten

`[security] github` in `lighthouse.toml` is de lijst van onderdelen die `init` mag voorstellen. De
default is alle drie:

| Waarde | Onderdeel |
|---|---|
| `dependabot` | Dependabot alerts en security updates samen: security updates werken niet zonder alerts |
| `dependency-review` | de workflow `lighthouse-dependency-review.yml` |
| `codeql` | CodeQL default setup |

Wat niet in de lijst staat, stelt `init` nooit meer voor. Ontbreekt `dependency-review`, dan
verwijdert `init` een geïnstalleerde `lighthouse-dependency-review.yml` zodra het de repo als
publiek leest. Zonder CodeQL bijvoorbeeld:

```toml
[security]
github = ["dependabot", "dependency-review"]
```

Een lege lijst (`github = []`) zet het hele onderdeel uit: geen forge-read, geen regel, en een
geïnstalleerde `lighthouse-dependency-review.yml` gaat weg. Een
onbekende waarde laat `init` falen, met de geldige waarden in de melding.

## Een privérepo

In een privé- of internal repo vragen dependency review en code scanning GitHub Advanced Security.
`init` stelt daar niets voor, ook geen Dependabot, en verwijdert een geïnstalleerde
`lighthouse-dependency-review.yml`, die er zonder Advanced Security rood zou zijn. De regel is:

```text
security: private repository; GitHub's dependency review and code scanning need Advanced Security here — use the scanner of each language pack
```

De bron voor kwetsbare dependencies is daar de scanner van elk taalpack.

## Een onleesbare zichtbaarheid

Is de zichtbaarheid niet te lezen (geen token, een netwerkfout), dan stelt `init` niets voor en
blijft een geïnstalleerde `lighthouse-dependency-review.yml` staan; een nieuwe komt er niet bij.

## GitLab

Op GitLab stelt `init` niets voor en zegt het `security: GitHub only; nothing proposed on GitLab`.
Een `lighthouse-dependency-review.yml` gaat daar weg: het is een GitHub-workflow.
