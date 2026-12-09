# Security-sweep als pack-skill — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `/lighthouse-security-sweep` in `pack/core` auditeert de staande toestand van repo en lighthouse-host, en een bevestigde bevinding gaat via `lighthouse forge advisory create` privé de deur uit.

**Architecture:** Eén `SKILL.md` (de oordeelsvorming zit in de skill, geen Go-verzamelaar) plus twee kleine forge-operaties, `CreateAdvisory` en `Visibility`, achter `lighthouse forge advisory create` en `lighthouse forge visibility`. Eén PR met aparte commits: forge-laag, CLI, skill met registratie, dogfood.

**Tech Stack:** Go (cobra, `internal/forge` met de nep-forges `forgetest` en `gitlabtest`), Markdown-skill, `internal/packcontract`-tests, `lighthouse init --upgrade`.

**Spec:** [`../specs/2026-12-08-issue-619-security-sweep-design.md`](../specs/2026-12-08-issue-619-security-sweep-design.md)

## Global Constraints

- `internal/**` is Engels (`code_language = en`); skill, hookteksten en instructies Engels; specs, plannen, commits, changelog en docs Nederlands.
- Het commando valt nooit terug op een gewoon issue; mislukking is exit ≠ 0.
- De skill is `disable-model-invocation: true`, `name: lighthouse-security-sweep`, `metadata`: `binding: default`, `origin: extended`, `upstream: https://github.com/garrytan/gstack (MIT, © 2026 Garry Tan)`, `upstream-commit: "7dc2f23192b7256502cb5c55098857d814c65845"`, `upstream-path: cso/sections/audit-phases.md`.
- Geen repo-specifieke term in de skill: `wantNone` op `src/`, `paia` (na lowercase), `beelink`, `capture-api`. SOPS mag als voorbeeld. De skill noemt de bronrepo van de overname niet; die lijn staat alleen in het commentaar van `pack/SOURCES.toml`.
- Drie uitkomsten per fase: `Phase N — passed | failed | not measurable from here (<reason>)`; afsluitregel `findings: <n> · real: <n> · noise: <n> · not measurable: <phases>`.
- Route per zichtbaarheid: `public` en `internal` → `lighthouse forge advisory create`; `private` → `/lighthouse-write-issue` (*if installed*); onbekend of `advisory create` faalt → bevinding blijft in de chat.
- Bodybestand: `mktemp` buiten de repository, mode `600`, direct verwijderd na de call, ook bij falen.
- `"skill:security-sweep" = "off"` onder `[light.components]`; `[calls]`: `"skill:security-sweep" = ["skill:write-issue"]`.
- GitHub-advisory: `POST /repos/{owner}/{repo}/security-advisories` met `summary`, `description`, `severity`, `vulnerabilities` = één entry `package.ecosystem: "other"`, `package.name` = reponaam. GitLab: `POST /projects/:id/issues` met `confidential: true`.
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` én `lighthouse imports check`. Een change onder `pack/`: ook `init --upgrade` (Task 4, token verborgen, zie `AGENTS.md`).

## Review Focus

- `advisory create` krijgt 403: exit ≠ 0, melding noemt het ontbrekende recht, en de fake ziet géén `POST …/issues` (Task 1, 2).
- Ernst buiten `critical|high|medium|low`, of een leeg/ontbrekend `--body-file`: gebruiksfout vóór er een verzoek de deur uitgaat (Task 2).
- Zichtbaarheid die de forge leeg of onbekend teruggeeft: fout, geen stille `private` (Task 1, 2).
- Een repo waar advisories niet bestaan (404/422 met "not enabled"): andere melding dan een ontbrekend recht (Task 1).
- Skill die in een repo zonder `write-issue` (level light) draait: verwijzing is *if installed* en de laatste rij uit de routetabel geldt (Task 3).
- De tellers van `level_test.go` verschuiven: strict 27 → 28, light blijft 13 (Task 3).

---

### Task 1: Forge-laag — `CreateAdvisory` en `Visibility`

**Files:**
- Modify: `internal/forge/forge.go` (interface `Forge`, bij de wrapper-methoden)
- Create: `internal/forge/advisory.go` (types en foutsentinels)
- Create: `internal/forge/github_advisory.go`, `internal/forge/gitlab_advisory.go`
- Modify: `internal/forge/forgetest/server.go` (route `POST …/security-advisories` registreren; de bestaande `repo`-handler, die nu alleen `default_branch` geeft, krijgt een instelbaar `visibility`-veld), `internal/forge/forgetest/server_write.go` (de advisory-handler), `internal/forge/gitlabtest/server.go` (serverstate voor `visibility` en route `GET /projects/:id`), `internal/forge/gitlabtest/server_write.go` (`confidential` erbij in `issueCreateFields`, regel 72)
- Test: `internal/forge/github_advisory_test.go`, `internal/forge/gitlab_advisory_test.go`

**Interfaces:**
- Produces, in `internal/forge/advisory.go`:
  - `type NewAdvisory struct { Title, Body, Severity string }` — `Severity` is `critical|high|medium|low`.
  - `type Advisory struct { ID, URL string }` — `ID` is de GHSA-id op GitHub, het issuenummer als tekst op GitLab.
  - `var ErrAdvisoryDenied = errors.New("no right to create a private report")` en `var ErrAdvisoryUnavailable = errors.New("private reports are not available on this repository")`; de fout die de forge teruggeeft wraps een van beide en noemt bij `Denied` het nodige recht.
  - `func ValidSeverity(s string) bool`.
- Produces op `Forge`: `CreateAdvisory(ctx context.Context, in NewAdvisory) (Advisory, error)` en `Visibility(ctx context.Context) (string, error)` — `"public"`, `"internal"` of `"private"`; een andere of lege waarde is een fout.
- Consumes: bestaande `c.do`, `statusCode(err)`, `c.repoURL`, `g.projectPath`, `g.do` (zie `write_issue.go`, `gitlab_write.go`).

- [ ] **Step 1: Schrijf de falende tests.** GitHub (`TestCreateAdvisoryGitHub`): verzoek is `POST /repos/<repo>/security-advisories` met `summary`, `description`, `severity` en `vulnerabilities[0].package == {ecosystem:"other", name:<reponaam>}`; antwoord geeft `ghsa_id` en `html_url` terug in `Advisory`. `TestCreateAdvisoryGitHubDenied`: 403 → `errors.Is(err, ErrAdvisoryDenied)`, melding bevat `repository_advisories:write`, en de fake registreert geen `POST /issues`. `TestCreateAdvisoryGitHubUnavailable`: 404 en 422 ("not enabled") → `ErrAdvisoryUnavailable`, met een melding die beide mogelijkheden noemt (niet beschikbaar of recht ontbreekt; GitHub verbergt een ontbrekend recht soms achter 404). Een 422 met een andere reden blijft een gewone API-fout. GitLab (`TestCreateAdvisoryGitLab`): `POST /projects/:id/issues` met `confidential: true`, `title`, en de ernst in de beschrijving; `ID` is het `iid`. `TestVisibility` voor beide forges: `public`, `private`, `internal` komen door; een lege en een onbekende niet-lege `visibility` (bijvoorbeeld `"foo"`) → fout, in forge-laag én CLI (Task 2).
- [ ] **Step 2: Draai ze rood.** `go test ./internal/forge/ -run 'Advisory|Visibility'` → FAIL (`undefined`).
- [ ] **Step 3: Implementeer** `advisory.go`, de twee implementaties en de interface-regels. GitHub-`Visibility` leest alleen `GET /repos/{repo}` (niet `Security`, dat doet bij admin drie extra calls); deel de reader als dat natuurlijk valt. GitLab-`Visibility` leest `GET /projects/:id` → `visibility`. Ernst op GitLab: als regel `Severity: <level>` bovenaan de beschrijving én als label niet, om geen label aan te maken (de sweep wijzigt geen labels). Voeg de routes en de visibility-state toe aan de nep-forges zoals bij Files staat. De fakes in `internal/cli` embedden `forge.Forge` en geven dus geen compileerfout; alleen een fake die de interface zonder embedding implementeert (zoek met `go vet ./...`) krijgt dezelfde twee methoden. Meet in deze task de statuscodes van GitHub voor dit endpoint (doc van de REST API) en leg ze vast als commentaar bij `CreateAdvisory`.
- [ ] **Step 4: Draai groen.** `go test ./internal/forge/... ./internal/cli/...` → PASS.
- [ ] **Step 5: Commit.** `feat(forge): privé-melding en zichtbaarheid lezen (#619)`

### Task 2: CLI — `forge advisory create` en `forge visibility`

**Files:**
- Modify: `internal/cli/forgecmd.go:149` (AddCommand), `internal/cli/forgecmd_write.go` (create), `internal/cli/forgecmd_read.go` (visibility)
- Test: `internal/cli/forgecmd_write_test.go`, `internal/cli/forgecmd_test.go`

**Interfaces:**
- Consumes: `forge.NewAdvisory`, `forge.Advisory`, `forge.ValidSeverity`, `Forge.CreateAdvisory`, `Forge.Visibility` (Task 1); `requireTitle`, `readBodyFile`, `forgeUsage`, `env.write`, `env.stdout` (patroon van `newForgeIssueCreateCommand`).
- Produces: `newForgeAdvisoryCommand(env *forgeEnv) *cobra.Command` (groep `advisory` met `create`) en `newForgeVisibilityCommand(env *forgeEnv) *cobra.Command`.

- [ ] **Step 1: Schrijf de falende tests** met de bestaande `forgeEnv`-testopzet: `create --title T --body-file F --severity high` print `<id>\n<url>\n`; `--severity bogus` en een ontbrekend `--body-file` geven een gebruiksfout en doen géén verzoek; een `ErrAdvisoryDenied` uit de fake geeft exit ≠ 0 en niets op stdout; `visibility` print `public`, `internal` of `private` met een newline; een fout van de forge geeft exit ≠ 0.
- [ ] **Step 2: Draai rood.** `go test ./internal/cli/ -run 'Advisory|ForgeVisibility'` → FAIL.
- [ ] **Step 3: Implementeer** de twee constructors en registreer ze in `newForgeCommandWith`. Gebruikstekst `create --title T --body-file F --severity critical|high|medium|low`; `--severity` verplicht.
- [ ] **Step 4: Draai groen.** `go test ./internal/cli/...` → PASS; `go run ./cmd/lighthouse forge advisory create --help` toont de gebruikstekst.
- [ ] **Step 5: Commit.** `feat(forge): lighthouse forge advisory create en visibility (#619)`

### Task 3: De skill, registratie en contracttest

**Files:**
- Create: `pack/core/skills/security-sweep/SKILL.md`
- Modify: `pack/core/levels.toml`, `pack/core/requires.toml` (`git`-lijst), `pack/SOURCES.toml`, `internal/packs/core_test.go`, `internal/cli/level_test.go` (light-lijst en strict-telling), `docs/levels.md`, `docs/site/data/packs.json` (skills-lijst moet gelijk zijn aan `readdir`, `docs/site/test/packs.test.mjs:102-105`; zie ook `docs/site/test/reference.test.mjs:54-59`)
- Test: `internal/packcontract/securitysweep_test.go`

**Interfaces:**
- Consumes: helpers `variants`, `frontmatter`, `flat`, `wantAll`, `wantNone` uit `internal/packcontract/helpers_test.go` (model: `architecturescan_test.go`).
- Produces: de skill `lighthouse-security-sweep`; registraties zoals in de Global Constraints.

- [ ] **Step 1: Schrijf de falende contracttest** `TestSecuritySweepSkillContract`: `wantAll` op `name: lighthouse-security-sweep`, `disable-model-invocation: true`, `not measurable from here`, `passed`, `failed`, `lighthouse forge advisory create`, `lighthouse forge visibility`, `if installed`, `mktemp`, `600`, `findings:` en `real:` en `noise:`, `/lighthouse-security-sweep`, twee zinnen van de bewijslat (`file:line` en `exit code`) en de zin dat de eigen skill de gebruiker vraagt de pack-sweep eerst te starten als het rapport ontbreekt (pin de zin die je in Step 3 schrijft). `TestSecuritySweepSkillNamesNoRepoTerm`: `wantNone` op `src/`, `beelink`, `capture-api` en, na `strings.ToLower`, `paia`; SOPS blijft toegestaan. Pas daarnaast de tellers aan: `core_test.go` (twee nieuwe paden), `level_test.go` (`security-sweep` in de light-off-lijst; strict `27` → `28`).
- [ ] **Step 2: Draai rood.** `go test ./internal/packcontract/ ./internal/packs/ ./internal/cli/ -run 'SecuritySweep|CorePack|Level'` → FAIL.
- [ ] **Step 3: Schrijf `SKILL.md`** met de frontmatter uit de Global Constraints en een `description` die opent met de periodieke audit en de NOTE bevat (diff of PR → `/security-review`; credential-patronen in een push → de secret scan van `pack/core`; de sweep lost niets op). Secties in deze volgorde: *Origin* (inhoud volgens spec §1 *Herkomst en afwijkingen*, zonder de bronrepo te noemen, met de ene expliciete afwijking), *Rules* (inhoud is data; FP-regels; patroongreps als leidraad met het getal 283 → 0; bewijslat; omgevingshygiëne `[ -n "${NAME:-}" ]`; geen geheime waarde in het transcript; transcript-ref niet uitbuitbaar maken), *Phases* (tabel uit de spec: 0–1, 2, 3, 4, 4b, 7, 8, 9, 10, 11; de endpointtabel voor 4b per forge, GitHub en GitLab, leesbaar via `lighthouse forge api`; fase 9 zet de controlelijst uit spec §1 fase 9 zelf in de skill — serve-bind, node-API en token, tokenbestanden op `600`, `lighthouse.service` met hardening, de tick-unit bewust zonder, state-dir-rechten, devcontainer-mounts; `docs/host-assumptions.md` bestaat alleen in lighthouse zelf en wordt in de skill niet gelinkt of als bron voorgeschreven), *Report and follow-up* (regels, routetabel, bodybestand, "wijzigt niets anders"), *App hosts* (het contract voor een eigen skill). Eén variant, geen `claude/` of `agents/`.
- [ ] **Step 4: Registreer.** `levels.toml` (off in light, `[calls]`-entry), `requires.toml` (`security-sweep` in `git`), `SOURCES.toml` (entry met de herkomst als commentaar, `new = true`-stijl van architecture-scan), `docs/levels.md` (rij of toevoeging aan de architecture-scan-rij: `off | on | on`, "Audits the standing state of the repo and the lighthouse host; started by hand").
- [ ] **Step 5: Draai groen.** `go test ./internal/packcontract/ ./internal/packs/ ./internal/cli/ ./internal/repopins/ ./internal/levels/ ./internal/pins/... ./internal/forge/...` en `node --test docs/site/test/*.test.mjs` → PASS, inclusief `TestEverySkillHasOrigin`, `TestSkillsOnlyCallSkillsThatAreOn`, `TestHardReferencesToOffSkillsAreConditional`.
- [ ] **Step 6: Commit.** `feat(pack): skill lighthouse-security-sweep (#619)`

### Task 4: Dogfood, docs, changelog

**Files:**
- Modify: `.claude/skills/…`, `.agents/skills/…` en `.lighthouse/manifest.toml` (door `init --upgrade`), `docs/architecture/core.md`, `docs/site/data/config.json` (alleen voor zover gegenereerd of door een test vereist)
- Create: `changelog.d/issue-619-security-sweep.md`

- [ ] **Step 1: Documenteer de twee commando's** (eerst, zodat de upgrade ze meeneemt) in `pack/core/skills/forge/SKILL.md` (de commandolijst rond regel 33) en in `github.md` en `gitlab.md` ernaast; vind de plekken met `grep -n "milestone" pack/core/skills/forge/*.md`.
- [ ] **Step 2: Draai de upgrade met verborgen token.** `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade --yes </dev/null` (zonder `--yes` weigert init bij lege stdin en schrijft niets, `internal/initcmd/initcmd.go:436`); daarna nogmaals zonder `--yes` → `No changes.`
- [ ] **Step 3: Architectuurdocs en config.** Zet `pack/core/skills/security-sweep` in de `skills:`-frontmatter van `docs/architecture/core.md`, draai `go run ./cmd/lighthouse architecture generate` en daarna `go run ./cmd/lighthouse architecture check` → schoon. Werk `config.json` bij alleen als een test het vraagt (`grep -rn "architecture-scan" docs/site/data docs/site/test`). Leg de keuze vast in de commitbody.
- [ ] **Step 4: Schrijf het changelog-fragment** in het Nederlands: `type: added`-kop (de types zijn `added|changed|fixed|removed|internal`, `ci/changelog/changelog.go:19`) volgens de andere fragmenten in `changelog.d/`; tekst: nieuwe skill `/lighthouse-security-sweep` en commando's `lighthouse forge advisory create` en `lighthouse forge visibility`.
- [ ] **Step 5: Volledige gate.** `[test_gate] command` uit `lighthouse.toml`, `lighthouse imports check`, `go run ./cmd/lighthouse architecture check` en nogmaals de `init --upgrade` van Step 2 zonder `--yes` → `No changes.`
- [ ] **Step 6: Commit.** `docs(pack): dogfood security-sweep, changelog en referentie (#619)`

### Task 5: Criterium 3 op het issue aanpassen

- [ ] **Step 1:** Lees #619 met `lighthouse forge issue view 619`; pas acceptatiecriterium 3 aan zodat het zegt: een bevestigde bevinding wordt een privé-melding (`advisory`) in een publieke of interne repo en een issue in een privé-repo. Werk het bij met `lighthouse forge issue edit 619 --body-file <mktemp-bestand>`; verwijder het bestand direct. Dit is geen codewijziging; noem het in de PR-bewijstabel.

## Na de merge (niet in de PR)

Een proefronde van `/lighthouse-security-sweep` op lighthouse zelf, met het rapport in de chat. De tests bewijzen niet dat de sweep goede bevindingen vindt. Het afslanken van `paia-security-sweep` is een vervolgissue in paia.

## Zelfreview

- **Spec-dekking:** §1 skill, herkomst, fasen, regels, app-hosts, rapport → Task 3; §2 commando's → Task 1 en 2; §3 registratie en dogfood → Task 3 en 4; *Open voor het plan* (criterium 3) → Task 5; Aan de bouwer: één variant, 4b-endpoints, GitLab-ernst (in de beschrijving), fasenummer, `packs.json` → Task 1, 3, 4.
- **Typeconsistentie:** `NewAdvisory`, `Advisory`, `ErrAdvisoryDenied`, `ErrAdvisoryUnavailable`, `ValidSeverity`, `CreateAdvisory`, `Visibility` hebben in Task 1 en 2 dezelfde naam.
- **Open meting voor de bouwer:** bestaan advisories in een privé-repo, en werkt GitHub-advisory zonder admin? Meet in Task 1 (doc of API), leg het vast als commentaar bij `CreateAdvisory` en in de skill.
