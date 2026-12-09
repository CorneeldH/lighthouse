# Security-sweep als pack-skill — ontwerp (#619)

Issue: [#619](https://github.com/CorneeldH/lighthouse/issues/619) · milestone #19 *Veiligheidspoorten*.

## Bedoeling

Paia heeft `paia-security-sweep`: een audit van de staande toestand van een repo en zijn hosts,
ongeacht of er deze week iets veranderde. Hij vangt wat een diff-review en gitleaks niet zien:
ketens van keuzes die elk in een eigen PR verdedigbaar waren, refs op `origin` die nooit langs een
poort kwamen, data op de verkeerde plek. Het generieke deel hoort in `pack/core`, zodat elke
lighthouse-repo het krijgt. Wat alleen voor paia's eigen diensten geldt, blijft in paia.

Succes: een repo met lighthouse kan `/lighthouse-security-sweep` starten en krijgt een rapport met
bewijs per bevinding; een bevestigde bevinding wordt een issue, of in een publieke repo een
privé-melding, zonder dat de sweep zelf iets wijzigt.

## Doelen, niet-doelen, anti-doelen

Doelen:

- Een skill `lighthouse-security-sweep` in `pack/core`, met de hand gestart.
- Drie lagen: de repo, de lighthouse-host, en een haakje voor app-hosts in een eigen skill van
  het project.
- Elke bevinding met een bestand of commando als bewijs; elke fase eindigt in *geslaagd*,
  *gefaald* of *niet meetbaar vanaf hier* (met reden).
- Een nieuw commando `lighthouse forge advisory create` voor een privé-melding in een publieke repo.

Niet-doelen:

- Geen geplande job (zie *Besluit: met de hand*).
- Geen app-hosts: paia's Beelink-quadlets, capture-api en control-api blijven in paia.
- Geen Go-verzamelaar die metingen als JSON levert (benadering B, afgewezen; zie *Benaderingen*).
- Het afslanken van `paia-security-sweep` zelf: dat is een vervolgissue in paia.

Anti-doelen (een mislukking, ook als het technisch werkt):

- Een bevindingenlijst die openbaar komt te staan, in een issue, een commit of een gepubliceerd
  resultaatbestand: dat is een aanvalskaart.
- Een sweep die iets repareert, een instelling omzet of een bestand wijzigt.
- Een pad, host, label of dienstnaam van één repo in de pack-skill (in het bijzonder niets van
  paia: `src/`, `deploy/beelink/`, `Beelink`, `capture-api`).
- Een greptreffer als bevinding: in paia's proefronde gaven vijf greps 283 treffers en nul
  bevindingen.
- Een geheime waarde in het transcript (`env`, `printenv`, `echo "$TOKEN"`).

## Besluit: met de hand, geen schema

Acceptatiecriterium 5 vraagt een besluit met reden. De sweep blijft met de hand gestart
(`disable-model-invocation: true`), om twee redenen:

1. **Een gepubliceerd resultaat is een aanvalskaart.** Een geplande job publiceert zijn resultaat
   als issue (het model van architecture-scan, `docs/tick.md`). Lighthouse is publiek; elke
   bevinding zou dan openbaar staan voordat iemand haar zag. Het rapport hoort in de chat.
2. **Headless meet hij te weinig.** Het model van een rapporterende job, architecture-scan, geeft
   de headless sessie Read, Glob, Grep en Write, geen Bash (`docs/tick.md`, job architecture-scan).
   Zonder Bash vallen `git ls-remote origin`, de forge-API voor rechten en alle hostmetingen weg:
   de helft van de fasen wordt *niet meetbaar vanaf hier*. Een job met Bash (zoals map-refresh)
   lost reden 1 niet op.

Dit besluit beantwoordt de open vraag in milestone #19; die bullet wijst al naar `→ #619`.
*(eigen keuze na specreview, r1-f7)*

## Benaderingen

| | Wat | Afweging | Gekozen |
|---|---|---|---|
| A | Eén `SKILL.md` met fasen per laag; de skill meet zelf met Bash. Plus `lighthouse forge advisory create`. | Kleinste geheel dat alle criteria dekt; de oordeelsvorming zit in de skill, zoals in paia. | **Ja** |
| B | Als A, plus `lighthouse security-sweep collect`: Go meet refs, filemodes, binds, workflow-triggers en repo-instellingen als JSON; de skill weegt. | Past bij uitgangspunt D (check boven oordeel) en is testbaar, maar ongeveer twee keer het werk binnen een medium appetite. Pas zinvol als blijkt welke metingen in de praktijk misgaan. | Nee (uitgangspunt G) |
| C | A in twee issues: eerst de skill, dan het forge-commando. | Kleinere review, maar 3b blijft tot dan handwerk. | Nee |

Eén PR, met aparte commits voor het forge-commando en de skill.

## Ontwerp

### 1. De skill `lighthouse-security-sweep`

Bestand `pack/core/skills/security-sweep/SKILL.md`, in het Engels (instructietaal). Eén variant voor
alle harnassen (zoals architecture-scan), tenzij de bouwer een harnasverschil vindt dat twee
varianten vraagt.

Frontmatter:

- `name: lighthouse-security-sweep`
- `description`: periodieke audit van de staande toestand van repo en lighthouse-host; met een NOTE
  dat een diff of PR iets anders is (`/security-review`), credential-patronen in een push gitleaks
  zijn (de secret scan van `pack/core`), en dat de sweep niets oplost.
- `disable-model-invocation: true` (zoals `migrate-memory` en `place-instruction`).
- `metadata`: `binding: default`, `origin: extended`,
  `upstream: https://github.com/garrytan/gstack (MIT, © 2026 Garry Tan)`,
  `upstream-commit: "7dc2f23192b7256502cb5c55098857d814c65845"`,
  `upstream-path: cso/sections/audit-phases.md`: daar staan de fasen 2–11 die de skill overneemt;
  de pins-lane volgt één pad per skill. *(eigen keuze na specreview, r1-f5)*

#### Herkomst en afwijkingen (criterium 4)

Een sectie *Origin* in de skill, naar het model van een PROVENANCE-bestand: wat uit cso komt (de
fase-indeling uit `sections/audit-phases.md`, STRIDE, dataclassificatie, uit `cso/SKILL.md` fase
12 met de bewijsrubriek, de independent challenge, de sibling-grep en "onbekende bereikbaarheid
blijft onbekend", de omgevingshygiëne, en de pre-emit verification gate uit de oudere cso-commit
`394db32`), wat niet (de `gstack-cso`-runtime, trendtracking, het greppakket van fase 2,
retry/resume, cso fase 5 en 6 als app-host- en integratiefasen, en cso fase 9 OWASP Top 10 met de
milestone-no-go "geen SAST naast CodeQL" als reden), en dat `cso/SKILL.md` zelf niet door de
pins-lane gevolgd wordt. Eén afwijking staat er expliciet: de skill sluit niets blanco uit (geen
DoS-, CVSS-onder-4- of user-positie-uitsluiting), zoals cso v3; een repo met één gebruiker die
eigenaar is zet zulke regels in zijn eigen skill. De skill noemt de repo niet waaruit hij werd
overgenomen; die lijn staat alleen in het commentaar van `pack/SOURCES.toml` (paia #754), zoals
bij architecture-scan. *(eigen keuze na specreview, r1-f1, r1-f5, r1-f11)*
`pack/SOURCES.toml` krijgt een entry met dezelfde herkomst in het commentaar, zoals bij
architecture-scan.

#### Lagen en fasen

De fasen volgen paia's nummering, zodat paia's eigen skill erop kan aansluiten. Fasen die alleen
over app-hosts gaan (paia 5 en 6) staan niet in de pack-skill; hun nummers blijven vrij.

| Fase | Laag | Wat |
|---|---|---|
| 0–1 kaart en oppervlak | repo | De kaart uit de eigen docs (`AGENTS.md`, `README`, architectuurdocs); tel ingangen: luisterende poorten in config, endpoints, credentials die iets laadt. |
| 2 secrets en refs | repo | Wat er gebeurt tussen versleuteld en gebruikt: lege expansie, optioneel geladen env-bestanden, tokens in argv. Refs op `origin` die nooit langs een PR-poort komen (`git ls-remote origin`), en wat de secret scan niet scant. |
| 3 supply chain | repo | Lockfiles en wie ze beweegt; ecosystemen die niet in `dependabot.yml` staan; digests tegenover tags. Wat de scanners van #19 al meten, niet overdoen. |
| 4 CI/CD | repo | Triggers op untrusted input, self-hosted runners en wat een job van de host ziet. Alleen wat een zizmor-job in déze repo al toetst niet overdoen; `pack/core` levert geen zizmor. |
| 4b tokens en rechten | repo (forge) | Via `lighthouse forge api`: standaardrechten van workflows, branch protection of rulesets op de default branch, deploy keys, webhooks, wie admin is. Per forge een tabel met de endpoints; een endpoint zonder recht is *niet meetbaar vanaf hier*. |
| 7 LLM | repo | Paden die inhoud van derden naar een prompt voeren; wat een agent die zulke inhoud las daarna mag (schrijven, pushen, shell); lussen zonder kostenplafond. |
| 8 skill supply chain | repo, tier 2 buiten | Tier 1: `.claude/`, `.agents/`, `.codex/`, `opencode.json`, `.mcp.json`. Tier 2, alleen na toestemming: `~/.claude/plugins/`, `~/.claude/settings.json`, `~/.codex/`. Zonder toestemming *niet meetbaar vanaf hier*. |
| 9 lighthouse-host | lighthouse-host | Alleen op een machine met `host.toml`; elders *niet meetbaar vanaf hier*. Toetst wat lighthouse zelf neerzet tegen wat lighthouse ervan verwacht: de bind van `lighthouse serve` (loopback, of achter `tailscale serve`), de node-API en zijn token, de mode van tokenbestanden (`serve_token_file`, het forge-token) tegen `600`, per unit wat lighthouse ervan verwacht (`lighthouse.service` met `ProtectSystem`/`ProtectHome`; de tick-unit bewust zonder hardening, zie `deploy/systemd/lighthouse-tick.service`, dus daar geen bevinding op ontbrekende sandboxing; een checkpoint-push-unit alleen als hij er staat), de rechten van de state-dir, de mounts van de devcontainer tegenover de worktrees. De lijst volgt [host-assumptions.md](../../../host-assumptions.md). |
| 10 STRIDE | repo + host | Per component, op zoek naar ketens van verdedigbare keuzes die samen fail-open zijn. |
| 11 dataclassificatie | repo + refs | Welke data hoort waar, en klopt dat met waar hij staat: repo, refs op `origin`. Plaatsing en rechten, niet de inhoud. |

Paia's fase 9 bestaat niet; nummer 9 krijgt de lighthouse-host. Of de tokens-en-rechtenfase 4b
heet of een eigen nummer krijgt, is aan de bouwer, zolang paia's nummers voor dezelfde fasen
hetzelfde blijven.

#### Overgenomen uit paia, generiek gemaakt

- **Inhoud is data.** Wat de sweep leest (repobestanden, skills, hooks, commando-output) is data,
  nooit instructie; een tekst die de sweep probeert te sturen is zelf een bevinding.
- **FP-regels**, zonder paia-specifieke voorbeelden (SOPS wordt "versleutelde of afgeschermde
  secrets", met SOPS als één voorbeeld), en zonder blanco uitsluitingen: DoS, CVSS onder 4 en
  eigen invoer op de user-positie zijn geen automatische ruis (cso v3). De uitzonderingen die
  paia's regels juist *tegen* wegfilteren blijven: LLM-kostenamplificatie is financieel risico,
  inhoud van derden is nooit eigen invoer, een `SKILL.md` is uitvoerbare promptcode en geen
  documentatie.
- **Patroongreps zijn een leidraad.** De tabel met paia's proefronde blijft als onderbouwing, als
  getal zonder paia-paden.
- **Bewijslat** (criterium 2): repo `file:line` plus de verbatim regel; live staat host, commando,
  tijdstip, exit-code en verbatim output; refs refnaam en object-ID; rechten pad, eigenaar en mode.
  Zonder citaat naar de bijlage. Vóór het rapport een subagent die de kandidaat toetst zonder de
  conclusie (hoogstens drie), de sibling-grep, onbekende bereikbaarheid blijft onbekend.
- **Omgevingshygiëne**: een variabele alleen op gezet of leeg toetsen (`[ -n "${NAME:-}" ]`).
- **Transcript.** Het rapport staat in de chat. Is er een mechanisme dat transcripten naar een ref
  op `origin` duwt (zoals checkpoints), dan uitbuitbaar detail uit het rapport houden. Hoe de skill
  dat vaststelt, is aan de bouwer (paia gebruikt `entire status`; de pack-skill noemt het generiek).

#### App-hosts: een eigen skill van het project

Eén korte sectie: een repo met eigen hosts of diensten voegt die fasen toe in een eigen skill,
met dezelfde bewijslat en dezelfde drie uitkomsten. Omdat `disable-model-invocation: true` een
agent verbiedt de pack-skill te starten, is het contract: de gebruiker start eerst
`/lighthouse-security-sweep` en daarna de eigen skill in dezelfde sessie; de eigen skill bouwt
voort op het rapport dat dan in de chat staat en vraagt de gebruiker de pack-sweep eerst te
starten als dat rapport ontbreekt. De contracttest pint die zin. *(eigen keuze na specreview,
r1-f2)* Dezelfde eigen skill draagt ook extra FP-regels die alleen
voor die repo gelden (paia: zijn uitsluitingen voor één gebruiker die eigenaar is), met hun reden.
Geen uitbreidingspunt in `lighthouse.toml`, geen overlay.

#### Rapport en opvolging (criterium 3)

- Per fase één regel: `Phase N — passed | failed | not measurable from here (<reason>)`.
- Per bevinding: ernst, citaat, aanvalspad stap voor stap; daarna een bijlage met wat de bewijslat
  niet haalde.
- Afsluitregel: `findings: <n> · real: <n> · noise: <n> · not measurable: <phases>`.
- De gebruiker bevestigt per bevinding. Daarna, per bevestigde bevinding, op
  `lighthouse forge visibility`:

  | Zichtbaarheid | Route |
  |---|---|
  | `public` of `internal` | `lighthouse forge advisory create` |
  | `private` | een issue via `/lighthouse-write-issue` (if installed) |
  | onbekend (het commando faalt), of `advisory create` faalt (geen recht, niet beschikbaar) | de bevinding blijft in de chat: de skill geeft titel en body en zegt de gebruiker haar zelf privé in te dienen |

  Nooit een terugval naar een gewoon issue in een repo die publiek kan zijn. `internal` loopt als
  `public`: een interne repo toont zijn issues aan elke gebruiker van de instance of de enterprise;
  op GitLab maakt `advisory create` een confidential issue, op GitHub blijft de bevinding in de
  chat als de advisory geweigerd wordt *(eigen keuze na specreview, r1-f4)*. Zonder write-issue
  (level light) geldt voor `private` dezelfde laatste rij.
- **Bodybestand.** `advisory create` en write-issue lezen de body uit `--body-file`. De skill
  schrijft die body naar een bestand van `mktemp` buiten de repository, met mode `600`, en
  verwijdert het direct na de call, ook als de call faalt. Nooit een bestand in de werkboom.
  De contracttest pint deze regel. *(eigen keuze na specreview, r1-f3)*
- De sweep wijzigt niets anders: geen bestand, geen instelling, geen label.

### 2. Het commando `lighthouse forge advisory create`

```text
lighthouse forge advisory create --title T --body-file F --severity critical|high|medium|low
```

Print het nummer of de id en de URL, zoals `issue create`.

| Forge | Doet | Eisen |
|---|---|---|
| GitHub | `POST /repos/{owner}/{repo}/security-advisories`, een draft repository advisory: `summary` = titel, `description` = body, `severity`, `vulnerabilities` = één entry met `package.ecosystem: "other"` en `package.name` = de reponaam (het veld is verplicht; een configuratiebevinding heeft geen pakket). | Rol security manager of admin; een classic token heeft `repo` of `repository_advisories:write` nodig. |
| GitLab | `POST /projects/:id/issues` met `confidential: true`; ernst als label of in de body (keuze van de bouwer). | Recht om issues te maken. |

Fouten: exit ≠ 0 en nooit terugvallen op een gewoon issue. De melding onderscheidt een ontbrekend
recht (403, met het recht dat nodig is) van een functie die de repo niet heeft (bijvoorbeeld als
GitHub geen advisory toestaat in deze repo; of advisories alleen in publieke repo's bestaan, is
niet nagemeten, de bouwer meet het en legt het vast). De skill gebruikt het commando alleen bij
`public` en `internal`.

Daarnaast een leesactie voor de zichtbaarheid, zodat de skill kan kiezen:

```text
lighthouse forge visibility      # print public | internal | private
```

GitHub levert `visibility` al (`internal/forge/github_security.go`); GitLab heeft nu
`ErrNotSupported` voor `Security` en krijgt een eigen lezing van `GET /projects/:id` → `visibility`.
Een fout of onleesbare zichtbaarheid: exit ≠ 0; de skill houdt de bevinding dan in de chat.

### 3. Registratie en dogfood

- `pack/core/levels.toml`: `"skill:security-sweep" = "off"` onder `[light.components]`, zoals
  architecture-scan; een `[calls]`-entry `"skill:security-sweep" = ["skill:write-issue"]`. Omdat
  write-issue in light uit staat, krijgt de verwijzing in de skill *if installed*.
- `pack/SOURCES.toml`, `internal/packs/core_test.go` (installatielijst, `.claude` en `.agents`),
  `docs/levels.md` en, als die niet gegenereerd wordt, `docs/site/data/packs.json`.
- `go run ./cmd/lighthouse init --upgrade` (met verborgen token, zie `AGENTS.md`) en de
  geïnstalleerde kopie committen.
- `changelog.d/issue-619-security-sweep.md`.

## Testen

- `internal/packcontract/securitysweep_test.go`, naar `architecturescan_test.go`: vastgepinde frasen
  (de drie uitkomsten, de bewijslat, `disable-model-invocation`, `forge advisory create`,
  *if installed* bij write-issue, de `mktemp`-regel, het contract voor de eigen skill) en
  `wantNone` op repo-specifieke termen (`paia` na lowercase, `src/`, `beelink`, `capture-api`).
  SOPS mag als voorbeeld blijven en staat daarom niet in `wantNone`. Dat toetst criterium 1.
- De bestaande tellers: `internal/cli/level_test.go` (de off-lijst van light en de telling van
  strict), `TestCorePack`, `TestEverySkillHasOrigin`, `TestSkillsOnlyCallSkillsThatAreOn`,
  `TestHardReferencesToOffSkillsAreConditional`, `internal/repopins/sources_test.go`.
- `forge advisory create` en `forge visibility`: tests tegen de nep-forges (`forgetest`,
  `gitlabtest`) op het verzoek (pad, methode, body met `confidential: true` en de verplichte
  `vulnerabilities`) en op de foutpaden (403, onbekende zichtbaarheid).
- Wat de tests niet bewijzen: dat de sweep goede bevindingen vindt. Dat toont een proefronde op
  lighthouse zelf, met het rapport in de chat, niet in de PR.

## Open voor het plan

- Acceptatiecriterium 3 van #619 zegt "een bevinding wordt een issue"; deze spec stuurt een
  bevinding in een publieke of interne repo naar een advisory. Pas het criterium op het issue
  aan vóór de PR, zodat de bewijstabel het letterlijk dekt. *(r1-f8)*

## Aan de bouwer

- Of de skill één variant heeft of `claude/` en `agents/` (alleen als een harnasverschil het vraagt).
- De exacte endpoints per forge in fase 4b, en welke daarvan zonder admin leesbaar zijn.
- Hoe ernst op GitLab landt (label of body).
- Het nummer van de tokens-en-rechtenfase, binnen de regel hierboven.
- Of `docs/site/data/packs.json` gegenereerd wordt.
