# init stelt GitHub-beveiliging voor in een publieke repo Implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `lighthouse init` in een publieke GitHub-repo stelt Dependabot alerts + security updates, `dependency-review-action` en CodeQL default setup voor onder één goedkeuring, en zet de instellingen na die `y`; in elke andere situatie zegt het in één regel waarom het niets voorstelt.

**Architecture:** `forge.Forge` krijgt `Security` (één read) en `EnableSecurity` (één write per onderdeel). `initcmd` leest de stand vóór `buildPlan`, beslist in een zuivere functie (`decideSecurity`) welke unit en welke instellingen er komen, toont de instellingen als blok op stdout vóór dezelfde vraag, en past ze toe ná `applyAll`. Dependency review is een pack-unit; CodeQL en Dependabot zijn instellingen; `security.github` in `lighthouse.toml` zet onderdelen blijvend uit.

**Tech Stack:** Go (`internal/forge`, `internal/initcmd`, `internal/config`, `internal/cli`), GitHub REST, pack-workflow YAML.

**Spec:** [`../specs/2026-12-06-issue-616-publieke-repo-security-design.md`](../specs/2026-12-06-issue-616-publieke-repo-security-design.md)

## Global Constraints

- Alle uitvoer over dit onderdeel gaat naar **stderr**, Engels, prefix `security:`; alleen het instellingenblok en `Set <n> setting(s).` gaan naar stdout. Stdout blijft `No changes.` als er geen bestand én geen instelling te doen is.
- `init` zet alleen aan wat uit staat, nooit iets uit.
- Nooit een instelling zetten onder `--yes`: blok tonen, bestanden schrijven, op stderr `security: settings not set under --yes; run lighthouse init interactively`.
- Een mislukte write is een waarschuwing op stderr met het `gh api`-commando, nooit fataal. Faalt alerts, dan wordt security updates niet geprobeerd.
- Zonder `permissions.admin` is elke stand `unknown` (de feature-endpoints worden niet gevraagd).
- `security.github`: `list[str]`, default `["dependabot", "dependency-review", "codeql"]`; onbekende waarde is een fout van `init` met de geldige waarden in de melding; lege lijst = geen forge-read, geen regel.
- Forge-read alleen bij `forge.kind = github` en niet-lege `security.github`; forge geopend vóór `buildPlan` met de repo die `init` kent (bestaande config, anders voorgestelde, anders git-remote) en hetzelfde token als labels.
- CodeQL-talen: `go`→`go`; `node`,`expo`→`javascript-typescript`; `python`→`python`; altijd `actions`; `shell`,`powershell`,`core`→geen. Default setup al `configured`: niets doen, ook niet bij afwijkende talen.
- Workflowstappen gepind op commit-SHA met `# vN` (`TestEveryWorkflowPinsActionsBySHA`, `internal/repopins/workflows_test.go:175`).
- Dogfood: een wijziging onder `pack/` of in wat `init` schrijft vraagt `go run ./cmd/lighthouse init --upgrade` en een commit van de installatie; CI eist `No changes.`
- Voor elke commit: `lighthouse imports check` naast `[test_gate] command`; Conventional Commits in het Nederlands; nooit `--no-verify`. Code, commentaar en namen in `internal/**` en `pack/**` zijn Engels.

## Review Focus

- Token zonder admin-recht: alle drie `unknown`, geen write-aanroep, per onderdeel één regel `security: <feature> state not readable (...)` met het controle-commando, stdout `No changes.` (Task 4, 5).
- `init --upgrade --yes` in een publieke repo met uitstaande instellingen: nul `EnableSecurity`-aanroepen, het blok staat wel op stdout, de stderr-regel staat er (Task 5).
- Write van alerts faalt: security updates niet geprobeerd, `init` exit 0, waarschuwing met `gh api -X PUT repos/<repo>/vulnerability-alerts` (Task 5).
- Repo met eigen CodeQL-workflow, of eigen `dependency-review-action`-workflow: geen voorstel resp. geen unit, elk één regel met bestandsnaam (Task 4).
- Zichtbaarheid onleesbaar of repo wisselt naar privé: geïnstalleerde unit blijft resp. verdwijnt; een tijdelijke fout verwijdert nooit een unit (Task 4).

---

### Task 1: `security.github` in de config

**Files:**
- Modify: `internal/config/config.go` (schema ~r.113, defaults ~r.168)
- Test: `internal/config/config_test.go`

**Interfaces:**
- Produces: sleutel `security.github` van soort `kStrs`, default `[]any{"dependabot", "dependency-review", "codeql"}`; `lookup("security.github")` van `packs.Lookup` geeft de waarden regel-gescheiden.

- [ ] **Step 1: Test** `TestSecurityGithubDefaultsToAllThree` (`config.Lookup(cfg, "security.github")` zonder `[security]` geeft de drie waarden in volgorde) en `TestSecurityGithubRejectsNonStringList` (`github = [1]` is een schemafout).
- [ ] **Step 2: Run** `go test ./internal/config -run SecurityGithub` — FAIL (onbekende sleutel).
- [ ] **Step 3:** Voeg `{"security.github", kStrs}` toe aan `schema` en de default aan de defaults-map.
- [ ] **Step 4: Run** dezelfde test — PASS. Run `go test ./internal/config ./internal/projectconfig` voor andere tests die alle sleutels tellen (een lijst of doc met alle sleutels kan falen: werk die bij). Werk ook expliciet bij: `tests/pack/fixtures/config-schema.json`, een geval onder `tests/pack/fixtures/config/` (`internal/config/parity_test.go`) en voeg de sleutel `security.github` toe aan `docs/site/data/config.json` met `readers: []` én aan de set `UNREAD` in `docs/site/test/config.test.mjs` (tijdelijk: er is nog geen lezer buiten `internal/config/config.go`, dat de test overslaat). Run `node --test docs/site/test/config.test.mjs` — PASS. Task 4 draait dit terug (zie daar).
- [ ] **Step 5: Commit** `feat(config): sleutel security.github voor de GitHub-beveiliging (#616)`

### Task 2: Forge: `Security` en `EnableSecurity`

**Files:**
- Create: `internal/forge/security.go` (typen, `ErrNotSupported`), `internal/forge/github_security.go` (GitHub), `internal/forge/gitlab_security.go` (GitLab)
- Modify: `internal/forge/forge.go` (interface na `DeleteBranch`) en elke fake die de compiler noemt (`internal/dispatch/apply_test.go` embedt `forge.Forge` al en hoeft niet te veranderen)
- Test: `internal/forge/github_security_test.go`, `internal/forge/gitlab_security_test.go`

**Interfaces:**
- Produces, in `internal/forge/security.go`:

```go
var ErrNotSupported = errors.New("not supported on this forge")

type FeatureStatus string // StatusOn "on", StatusOff "off", StatusUnknown "unknown"

type SecurityFeature string // FeatureAlerts "alerts", FeatureSecurityUpdates "security-updates", FeatureCodeQL "codeql"

type FeatureState struct {
	Status FeatureStatus
	Reason string // why Status is unknown; "" otherwise
}

type SecurityState struct {
	Visibility      string // "public", "private" or "internal"
	Admin           bool
	Alerts          FeatureState
	SecurityUpdates FeatureState
	CodeQL          FeatureState
	CodeQLState     string // raw `state` of default setup: "configured" or "not-configured"; "" when unknown
}

type SecurityRequest struct {
	Feature   SecurityFeature
	Languages []string // FeatureCodeQL only
}
```

- Produces op `Forge`: `Security(ctx context.Context) (SecurityState, error)` en `EnableSecurity(ctx context.Context, r SecurityRequest) error`. (De spec noemde `f SecurityFeature`; CodeQL heeft talen nodig, dus een request-struct.)

- [ ] **Step 1: Tests (GitHub, `httptest` zoals `github_test.go`):**
  - `TestSecurityReadsVisibilityAndAdmin`: `GET /repos/o/r` met `visibility:"public"`, `permissions.admin:true`; `204` op `vulnerability-alerts`, `{"enabled":false}` op `automated-security-fixes`, `{"state":"not-configured"}` op `code-scanning/default-setup` → `Alerts.Status==StatusOn`, `SecurityUpdates==StatusOff`, `CodeQL==StatusOff`.
  - `TestSecurityWithoutAdminIsUnknownAndAsksNoFeatureEndpoint`: `permissions.admin:false` → drie keer `StatusUnknown` met niet-lege `Reason`, de server telt nul feature-requests.
  - `TestSecurityOneEndpointFailingOnlyMakesThatOneUnknown`: `403` op `automated-security-fixes` → alleen `SecurityUpdates` unknown; `Visibility` bruikbaar.
  - `TestSecurityRepoReadFailureIsAnError`: `500` op `GET /repos/o/r` → `err != nil`.
  - `TestSecurityInternalVisibilityIsKept` (`Visibility == "internal"`).
  - `TestEnableSecurityRequests`: alerts → `PUT /repos/o/r/vulnerability-alerts`; security-updates → `PUT .../automated-security-fixes`; codeql met `Languages:{"go","actions"}` → `PATCH .../code-scanning/default-setup` met JSON `{"state":"configured","languages":["go","actions"]}`; een `403` is een fout.
  - GitLab: `TestGitLabSecurityNotSupported`: beide methodes geven `errors.Is(err, forge.ErrNotSupported)`.
- [ ] **Step 2: Run** `go test ./internal/forge -run 'Security'` — FAIL (niet gedefinieerd).
- [ ] **Step 3: Implementeer** typen en methodes. GitHub: `c.do` met `c.configured()` zoals `DeleteBranch` (`write.go:259`). `Security` leest eerst `GET /repos/{repo}` (`visibility`, `permissions.admin`); alleen met admin de drie feature-endpoints; `vulnerability-alerts` 204=on, 404=off; `automated-security-fixes` veld `enabled`; `default-setup` veld `state` (`configured`=on). Elke andere fout of 401/403 → `StatusUnknown` met `Reason` = de foutmelding.
- [ ] **Step 4: Run** `go build ./... && go vet ./...` en voeg de twee methodes toe aan elke fake die de compiler weigert (embed `forge.Forge` waar dat al het patroon is). Run `go test ./internal/forge/... ./internal/dispatch/...` — PASS.
- [ ] **Step 5: Commit** `feat(forge): Security en EnableSecurity op de Forge-interface (#616)`

### Task 3: De pack-unit `lighthouse-dependency-review.yml`

**Files:**
- Create: `pack/core/workflows/dependency-review.yml`
- Modify: `pack/SOURCES.toml` (nieuwe `[[file]]` met `new = true`, zoals `unblock-dependents.yml`), `internal/packs/core_test.go:91` (de lijst van workflow-units) en `docs/site/data/packs.json` (voeg `dependency-review` toe aan de `workflows` van `core`, in de volgorde van de bestandsnamen; `docs/site/test/packs.test.mjs:102-108` eist dat)
- Test: `internal/packcontract/workflowdependencyreview_test.go` (naar het voorbeeld van `workflowunblock_test.go`)

**Interfaces:**
- Produces: unit met pad `.github/workflows/lighthouse-dependency-review.yml`, geen `@@…@@`-placeholders.

- [ ] **Step 1: Test** `TestDependencyReviewWorkflow`: de unit parseert als YAML; `on` is `pull_request`; `permissions` is exact `contents: read`; de job draait op `ubuntu-latest`; stappen `actions/checkout` en `actions/dependency-review-action`, beide met `@<40 hex> # vN`; geen `@@`.
- [ ] **Step 2: Run** `go test ./internal/packcontract -run DependencyReview` — FAIL (bestand ontbreekt).
- [ ] **Step 3: Schrijf de workflow.** Zoek de SHA's op met `gh api repos/actions/dependency-review-action/releases/latest --jq .tag_name` en `gh api repos/actions/dependency-review-action/git/ref/tags/<tag> --jq .object.sha` (bij een annotated tag: ontdek de commit via `git/tags/<sha>`); voor `actions/checkout` gebruik dezelfde SHA en versie als `unblock-dependents.yml:48` (`3d3c42e5aac5ba805825da76410c181273ba90b1 # v7.0.1`). Zet `persist-credentials: false`. Voeg `SOURCES.toml` en de twee lijsten toe.
- [ ] **Step 4: Run** `go test ./internal/packcontract ./internal/packs ./internal/initcmd -run 'DependencyReview|Core|Places'` en `node --test docs/site/test/packs.test.mjs` — PASS.
- [ ] **Step 5: Dogfood.** Task 3 komt vóór de forge-bedrading (Task 6): `init` leest hier nog geen forge. Run `go run ./cmd/lighthouse init --upgrade` (antwoord `y`); controleer dat `.github/workflows/lighthouse-dependency-review.yml` en `.lighthouse/manifest.toml` veranderen; run `go test ./internal/repopins -run TestEveryWorkflowPinsActionsBySHA` — PASS; run opnieuw `init --upgrade` — stdout `No changes.`
- [ ] **Step 6: Commit** `feat(pack): workflow lighthouse-dependency-review.yml als unit (#616)`

### Task 4: Beslissing: `decideSecurity`, CodeQL-talen, eigen workflows

**Files:**
- Create: `internal/initcmd/security.go`
- Test: `internal/initcmd/security_test.go`

**Interfaces:**
- Consumes: `forge.SecurityState`, `forge.SecurityRequest`, `forge.FeatureStatus` (Task 2), `packs.Lookup`, `packs.Unit`.
- Produces:

```go
const dependencyReviewPath = ".github/workflows/lighthouse-dependency-review.yml"

// securityChoices reads security.github through lookup and validates it.
func securityChoices(lookup packs.Lookup) ([]string, error)

// codeqlLanguages maps the chosen package names to the CodeQL languages, always with "actions", sorted.
func codeqlLanguages(names []string) []string

type securitySetting struct {
	Request forge.SecurityRequest
	Line    string // "Dependabot alerts: on", shown after "+ "
	Command string // the gh api command that does it by hand
}

type securityDecision struct {
	Settings []securitySetting // in apply order: alerts, security updates, codeql
	Unit     unitPolicy        // unitAdd, unitKeep or unitRemove for dependencyReviewPath
	Notes    []string          // stderr lines, prefix "security: "
}

// decideSecurity is pure: no I/O but through repoFiles, which lists workflow files under .github/workflows with their content.
func decideSecurity(kind string, choices, names []string, repo string, st *forge.SecurityState, readErr error, workflows map[string]string) securityDecision

// applySecurityUnit adds, keeps (with the installed content: old(rel)) or drops dependencyReviewPath in desired.
func applySecurityUnit(desired []packs.Unit, p unitPolicy, old func(rel string) ([]byte, bool)) []packs.Unit
```

`kind` is `github`, `gitlab` of `""`; een lege `choices` geeft geen noten, geen instellingen en `unitRemove` (dependency-review is dan niet gekozen), zonder naar `kind`, `st` of `readErr` te kijken; `kind == ""` gaat door de rij "geen forge" (`unitKeep`, `visibility not readable (no forge or token)`), alleen `gitlab` geeft de GitLab-regel; `st == nil` met `readErr` = geen forge of mislukte read (`readErr == nil` en `st == nil` = geen forge, reden `no forge or token`). Regels exact als de spec-tabel: gitlab → `security: GitHub only; nothing proposed on GitLab`; onleesbaar → `security: visibility not readable (<reason>); nothing proposed` + `unitKeep`; privé/internal → de private-regel uit de spec + `unitRemove`; publiek → `unitAdd` (alleen als `dependency-review` in `choices`, anders `unitRemove`), instellingen alleen voor `choices` en alleen bij stand `off`; stand `unknown` → geen instelling, regel `security: <feature> state not readable (<reason>); run: gh api repos/<repo>/<endpoint>`.

- [ ] **Step 1: Tests (tabelgedreven, `decideSecurity`):**
  - publiek, alles `off`, packs `core,go,node` → drie instellingen met `Line`s `Dependabot alerts: on`, `Dependabot security updates: on`, `CodeQL default setup: on (actions, go, javascript-typescript)`; `unitAdd`.
  - publiek, alles `on` → geen instellingen, `unitAdd`.
  - `choices = ["codeql"]` → alleen CodeQL; `unitRemove`.
  - `st.Admin == false`-stand (alles `unknown`) → geen instellingen, drie noten met `gh api repos/o/r/vulnerability-alerts`, `…/automated-security-fixes`, `…/code-scanning/default-setup`.
  - `CodeQLState == "configured"` met andere talen → geen CodeQL-instelling.
  - `workflows` bevat een bestand met `github/codeql-action/analyze` → geen CodeQL, note `security: CodeQL workflow ci.yml found; default setup not proposed`.
  - `workflows` bevat een bestand buiten `lighthouse-*.yml` met `actions/dependency-review-action` → `unitRemove` + note `security: dependency review workflow <bestand> found; unit not installed`.
  - privé → note exact uit de spec, `unitRemove`, geen instellingen; `internal` idem.
  - `readErr != nil` → `unitKeep`, note met reden; `gitlab` → één note, geen instellingen.
  - `TestCodeqlLanguages`: `{"core","go","node","expo","python","shell","powershell"}` → `{"actions","go","javascript-typescript","python"}`.
  - `TestSecurityChoicesRejectsUnknownValue`: foutmelding bevat `dependabot, dependency-review, codeql`; lege lijst → `nil, nil`.
  - `TestApplySecurityUnitKeepUsesInstalledContent`.
- [ ] **Step 2: Run** `go test ./internal/initcmd -run 'Security|Codeql'` — FAIL.
- [ ] **Step 3: Implementeer.** `workflows` wordt gevuld door een kleine `readWorkflows(root) map[string]string` (alle `*.yml`/`*.yaml` onder `.github/workflows/`, zonder `lighthouse-*`-prefix voor de dependency-review-detectie; voor CodeQL ook de `lighthouse-*`-bestanden niet uitsluiten).
- [ ] **Step 4: Run** dezelfde tests — PASS; `go vet ./internal/initcmd`. Zet nu `internal/initcmd/security.go` als lezer van `security.github` in `docs/site/data/config.json`, haal `security.github` uit `UNREAD` in `docs/site/test/config.test.mjs` en run `node --test docs/site/test/config.test.mjs` — PASS.
- [ ] **Step 5: Commit** `feat(init): beslissing over de GitHub-beveiliging per situatie (#616)`

### Task 5: `init` toont het blok en zet de instellingen

**Files:**
- Modify: `internal/initcmd/initcmd.go` (`Options`, `execute`, `configTables` + `existingForge`), `internal/initcmd/security.go` (weergave + apply)
- Test: `internal/initcmd/security_init_test.go`

**Interfaces:**
- Consumes: `decideSecurity`, `applySecurityUnit`, `securityChoices`, `readWorkflows` (Task 4); `forge.Forge` (Task 2).
- Produces: `Options.SecurityForge func(root, repo string) forge.Forge` — opent de forge van `repo` (`owner/name`); nil of nil-resultaat = geen forge. `configTables` geeft als extra vierde waarde `repo string` (bestaande `forge.repo`, anders die van de remote, anders `""`; voeg `Repo` toe aan `existingForge`).

Volgorde in `execute`: na `configTables` en `lookup` → `securityChoices(lookup)` → bij `kind == "github"` en niet-lege keuze `o.SecurityForge(root, repo)` en `Security(ctx)` → `decideSecurity` → noten naar `o.Err` → `applySecurityUnit` op `desired` (na `fillWorkflows`) → `buildPlan` → `paths`. Geen forge-read bij `kind != "github"` (alleen `kind == "gitlab"` geeft de GitLab-regel; `""` gaat door `decideSecurity` met `st == nil`) of een lege `choices`; `decideSecurity` wordt altijd aangeroepen. `Wrote <n> file(s).` alleen bij `len(paths) > 0` (assert in `TestSecurityOnlySettingsStillAsksOnce`).

- [ ] **Step 1: Tests** met een `fakeSecurityForge` die `forge.Forge` embedt en `Security`/`EnableSecurity` overschrijft en de aanroepen telt; init in een tijdelijke git-repo zoals `labels_test.go`:
  - `TestSecurityProposalOnStdoutAndSetAfterYes`: publiek, alles `off`, antwoord `y` → stdout bevat het blok `GitHub security settings (set after approval):` met de drie `+`-regels vóór `Apply these changes? [y/N]`, en `Wrote <n> file(s).` en `Set 3 setting(s).`; `EnableSecurity` precies in de volgorde alerts, security-updates, codeql.
  - `TestSecurityAnswerNoSetsNothing`: antwoord `N` → nul writes, exit 1.
  - `TestSecurityOnlySettingsStillAsksOnce`: bestanden al up-to-date, alleen instelling te doen → blok + één vraag, geen `No changes.`.
  - `TestSecurityNothingToDoIsNoChanges`: alles `on` → stdout exact `No changes.`.
  - `TestSecurityYesWritesFilesButSetsNoSetting`: `o.Yes` → blok op stdout, nul writes, stderr bevat `security: settings not set under --yes; run lighthouse init interactively`.
  - `TestSecurityAlertsFailureSkipsSecurityUpdates`: alerts-write faalt → security-updates niet aangeroepen, CodeQL wel; stderr bevat `gh api -X PUT repos/o/r/vulnerability-alerts`; exit 0.
  - `TestSecurityNoAdminProposesNothing`: stand allemaal `unknown` → stdout `No changes.`, stderr heeft per onderdeel de `state not readable`-regel.
  - `TestSecurityPrivateRemovesInstalledUnit` en `TestSecurityReadFailureKeepsInstalledUnit` (init, dan `--upgrade` met de fake in de andere stand).
  - `TestSecurityOptOutNeverReadsForge`: `security.github = []` in `lighthouse.toml` → `Security` niet aangeroepen, geen regel, en `.github/workflows/lighthouse-dependency-review.yml` is niet geschreven; `["codeql"]` → alleen CodeQL voorgesteld.
  - `TestSecurityGitLabNoRead`: `forge.kind = gitlab` → `Security` niet aangeroepen, één regel.
- [ ] **Step 2: Run** `go test ./internal/initcmd -run 'SecurityInit|Security.*Init'` (kies één naamprefix `TestSecurityInit…` voor deze tests en run op dat prefix) — FAIL.
- [ ] **Step 3: Implementeer** in `execute`: het blok (`printSecurityBlock(w, settings)`) wordt geprint na `showDiffs`/`reportBudget` en vóór de vraag; `No changes.` alleen bij `len(paths)==0 && len(settings)==0`; na `applyAll` `applySecurity(o, f, settings) (set int)` die onder `o.Yes` niets schrijft en anders per instelling `EnableSecurity` aanroept, bij een fout `warning: security: <feature> not set (<err>); run: <Command>` naar `o.Err`, en na een falende alerts-write security-updates overslaat; daarna `Set %d setting(s).` op `o.Out` als `set > 0`. Het blok blijft staan bij `o.Yes`.
- [ ] **Step 4: Run** `go test ./internal/initcmd/...` — PASS; run `lighthouse imports check` en `[test_gate] command`.
- [ ] **Step 5: Commit** `feat(init): stel GitHub-beveiliging voor en zet haar na dezelfde goedkeuring (#616)`

### Task 6: CLI-bedrading, documentatie en changelog

**Files:**
- Modify: `internal/cli/init.go` (zet `o.SecurityForge`), `internal/cli/forge_label.go` (nieuwe `defaultSecurityForge`)
- Create: `docs/security.md`, `changelog.d/feat-publieke-repo-security.md`
- Modify: `docs/getting-started.md` (één verwijzing, zoals naar `dependabot.md`)
- Test: `internal/cli/forge_label_test.go` (of `forge_security_test.go`)

**Interfaces:**
- Consumes: `forgeOpener.forRepo` (`internal/cli/forges.go:58`), `initcmd.Options.SecurityForge` (Task 5).
- Produces: `func defaultSecurityForge() func(root, repo string) forge.Forge` — zelfde opener, tokens en loopback-regel als `defaultLabelForge`, maar met `repoconfig.Repo{Slug: repo, Kind: "github", TokenEnv: <forge.token_env uit lighthouse.toml, "" als niet gezet>}` (zoals `internal/cli/forges.go:58-60`, zodat het token gelijk is aan dat van labels) in plaats van `config.Path()`; `nil` bij lege `repo` of een tokenfout.

- [ ] **Step 1: Tests** `TestSecurityForgeNeedsRepoAndToken`: lege `repo` → nil; zonder token (env leeg, `ghToken` geeft `""`) → nil; met `GITHUB_TOKEN` → niet-nil met `Kind() == "github"`. Naar het voorbeeld van `TestLabelForgeFallsBackToGhAuthTokenThenNil`.
- [ ] **Step 2: Run** `go test ./internal/cli -run SecurityForge` — FAIL.
- [ ] **Step 3: Implementeer** `defaultSecurityForge` en zet `o.SecurityForge = defaultSecurityForge()` naast `o.LabelForge`.
- [ ] **Step 4: Schrijf `docs/security.md`** (Nederlands, relatieve links): wat `init` in een publieke repo voorstelt; de rechten (admin-leesrecht voor de reads; `PUT /vulnerability-alerts`, `PUT /automated-security-fixes`; `PATCH /code-scanning/default-setup` vraagt scope `repo` of `public_repo`); `security.github` met de drie waarden en een voorbeeld; dat `--yes` nooit instellingen zet; wat een privérepo krijgt (niets; de scanner per taalpack); GitLab (niets). Changelog-fragment met `type: added` en de regel in het Engels in de stijl van de andere fragmenten.
- [ ] **Step 5: Run** `go test ./internal/cli ./internal/mdlinks/...` (of wat `md-link-check` draait) en de volledige `[test_gate] command`; run de dogfood met het token verborgen, zodat `init` nooit instellingen op de echte repo voorstelt of zet: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` — stdout `No changes.` (alle `init`-runs na Task 5, ook in Task 5, zo draaien; nooit `y` antwoorden op een blok `GitHub security settings`, dat is aan de gebruiker).
- [ ] **Step 5b: Pas het bewijs van de upgrade-skill aan** in beide varianten, `pack/core/skills/upgrade/claude/SKILL.md` en `pack/core/skills/upgrade/agents/SKILL.md` (stap 6, punt 4, regel 126, nu "`lighthouse init --upgrade </dev/null` once more must print exactly `No changes.`"): het bewijs draait met het token verborgen (zelfde `env -u … GH_CONFIG_DIR=$(mktemp -d)`-vorm), of negeert het blok `GitHub security settings`; run `go run ./cmd/lighthouse init --upgrade` (token verborgen) werk de verwachte regel bij in `TestUpgradeEvidenceInOrder` (`internal/packcontract/upgrade_test.go:186`, beide varianten) en commit de geïnstalleerde kopieën mee (`.claude/skills/lighthouse-upgrade/SKILL.md` en de `.agents`-variant, als `init --upgrade` die schrijft).
- [ ] **Step 6: Commit** `docs(security): pagina over GitHub-beveiliging via init, changelog (#616)`

## Zelfreview

- **Spec-dekking:** configuratie → T1; forge-read/write, `ErrNotSupported`, admin-poort → T2; unit + pins + dogfood → T3; situatietabel, CodeQL, eigen workflows, `unknown`-regels → T4; blok, één vraag, volgorde, `--yes`, mislukte writes, `No changes.` → T5; wiring, docs, changelog → T6. AC 5 (lighthouse zelf): de unit gaat mee in T3; de instellingen zet de gebruiker na de merge (`lighthouse init` met admin-token, `y`) en het bewijs staat in de spec (*Lighthouse zelf*): dat is geen taak van dit plan.
- **Open keuzes aan de bouwer, hier vastgelegd:** de tabel pack→taal is een Go-map in `initcmd` (`codeqlLanguages`); `SecurityRequest` in plaats van `SecurityFeature` als parameter; `ErrNotSupported` in `internal/forge/security.go`; een uitgezette `dependency-review` verwijdert een geïnstalleerde unit net als privé (`unitRemove`), want het onderdeel is dan niet meer gewenst.
- **Typeconsistentie:** `SecurityState`, `FeatureState`, `SecurityRequest`, `securityDecision`, `unitPolicy` (`unitAdd`/`unitKeep`/`unitRemove`, te definiëren in T4) komen in T2, T4 en T5 met dezelfde namen voor.
