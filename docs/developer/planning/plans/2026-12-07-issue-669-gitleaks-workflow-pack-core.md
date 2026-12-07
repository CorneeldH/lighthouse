# Gitleaks-workflow in pack/core Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `init` zet in elke repo een CI-workflow die het commitbereik van een PR en van een push met de gepinde gitleaks scant, en lighthouse gebruikt die workflow zelf.

**Architecture:** Een nieuwe pack-workflow `pack/core/workflows/secret-scan.yml`, geïnstalleerd als `.github/workflows/lighthouse-secret-scan.yml` en gevuld met `packs.Fill` (alleen `@@forge.default_branch@@`). Hij wordt altijd geplaatst (workflows zijn base, besluit 2b: geen nieuw plaatsingsmechanisme); de scan slaat zichzelf over als `.gitleaks.toml` ontbreekt, want `init` zaait dat bestand alleen als de component `secret-scan` aan staat. De installatiestap (download, `sha256sum -c`) volgt de job `secret-scan` in `.github/workflows/ci.yml`.

**Tech Stack:** Go (tests met `gopkg.in/yaml.v3`), GitHub Actions YAML, gitleaks 8.30.1.

**Spec:** [spec van #618](../specs/2026-12-06-issue-618-secret-scan-pack-core-design.md) (pin, component `secret-scan`, `.gitleaks.toml`); #669 heeft geen eigen spec, de AC van de issue zijn het contract.

## Global Constraints

- Pin: `secretscan.GitleaksVersion` = `8.30.1` in `internal/secretscan/pin.go`; sha256 van `gitleaks_8.30.1_linux_x64.tar.gz` = `551f6fc83ea457d62a0d98237cbad105af8d557003051f41f3e7ca7b3f2470eb` (uit `ci.yml`).
- Scan met `--config .gitleaks.toml --no-banner --redact --exit-code 1`, zoals `ci.yml`.
- Een pack-bestand heeft precies één entry in `pack/SOURCES.toml` (`new = true`).
- Een wijziging onder `pack/` vraagt `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null` en een commit van de geïnstalleerde kopie (AGENTS.md, Dogfood).
- Elke PR een fragment in `changelog.d/`; artefacten in het Nederlands, instructies en YAML-commentaar in het Engels.
- Voor elke commit naast `[test_gate] command`: `lighthouse imports check`.
- Een push die `.github/workflows/` raakt loopt in een controller-run via de workflow pusher (`workflow-push-gate`): de uitvoerder pusht dat niet zelf maar post `next: push-workflows`.

## Review Focus

- Eerste push van een nieuwe branch (`before` is `0000…0`): scan `origin/<default>..<after>`, nooit een lege of mislukte range.
- Push op de default-branch zelf met `before` = nullen (eerste push van de repo): scan alles tot `<after>`.
- Force-push waarvan `before` niet meer in de clone zit: val terug op de default-branch-range, nooit groen op een mislukte `git log`.
- Repo zonder `.gitleaks.toml` (component uit): de job is groen en zegt in de log dat hij overslaat; geen `COULD NOT CHECK`-rood.
- Een `pull_request` van een fork heeft geen secrets nodig: `permissions: contents: read`, geen token naar de scan.

---

### Task 1: De pack-workflow met versietest

**Files:**
- Create: `pack/core/workflows/secret-scan.yml`
- Create: `internal/packcontract/workflowsecretscan_test.go`
- Modify: `pack/SOURCES.toml` (entry na `pack/core/workflows/unblock-dependents.yml`, `new = true`)
- Modify: `internal/packs/core_test.go:90-92` (lijst met bestanden, `.github/workflows/lighthouse-secret-scan.yml` tussen `lighthouse-dependency-review.yml` en `lighthouse-unblock-dependents.yml`)
- Modify: `docs/site/data/packs.json` (`workflows` van de core-pack: `secret-scan` tussen `dependency-review` en `unblock-dependents`) en `docs/site/data/config.json` (de lezers van `forge.default_branch` bij `:222`: de nieuwe workflow erbij); zie `docs/site/test/packs.test.mjs:102-109` en `docs/site/test/config.test.mjs:105-135,163-172`

**Interfaces:**
- Consumes: `readPack(t, rel string) string` en `packs.Fill([]byte, packs.Lookup)` uit `internal/packcontract/workflowunblock_test.go`; `secretscan.GitleaksVersion`.
- Produces: `const secretScanWorkflow = "core/workflows/secret-scan.yml"` en `secretScanFilled(t) secretScanLane` in de testfile; het workflowbestand met jobs `gitleaks`, stap `install gitleaks` (env `VERSION`, `SHA256`), stap `stand` (id `stand`, output `scan`).

- [ ] **Step 1: Schrijf de falende tests** in `internal/packcontract/workflowsecretscan_test.go`, naar het model van `workflowunblock_test.go` (zelfde `yaml.v3`-structs, vul met `forge.default_branch` = `trunk-from-config`):
  - `TestSecretScanWorkflowPinMatchesBinary`: de `VERSION` van de stap `install gitleaks` is gelijk aan `secretscan.GitleaksVersion`; faalt met beide waarden in de melding.
  - `TestSecretScanWorkflowChecksSha256`: de `SHA256` is 64 hex-tekens en de run van die stap bevat `sha256sum -c`.
  - `TestSecretScanWorkflowScansPRAndPushRange`: triggers `pull_request` en `push`; de scanstap voor een PR gebruikt `github.event.pull_request.base.sha`..`head.sha`, de stap voor een push `github.event.before`..`github.sha`; beide met `--config .gitleaks.toml`; de gevulde YAML bevat geen `@@` meer en wel `trunk-from-config`.
  - `TestSecretScanWorkflowSkipsWithoutGitleaksToml`: stap `stand` zet output `scan=false` als `.gitleaks.toml` ontbreekt (run hem als script in een tempdir met en zonder het bestand, zoals `workflowunblock_test.go` `Get lighthouse` als script draait) en elke latere stap heeft `if: steps.stand.outputs.scan == 'true'`.
  - `TestSecretScanWorkflowPushRangeFallsBack`: draai de rangebepaling als script in een tempdir-repo: `before` = nullen levert `origin/trunk-from-config..<after>`; een onbekende `before` (`git cat-file -e` faalt) levert dezelfde fallback; op de default-branch zelf met nullen of een onbekende `before` levert de range alleen `<after>`; een range waarvan `origin/trunk-from-config` niet bestaat (de default-branch is niet `main`/de gevulde waarde) laat de stap met een niet-nul exit falen, want `gitleaks` geeft op een ongeldige range `fatal: Invalid revision range` en toch exit 0.
  - `TestSecretScanWorkflowPinsActionsBySHA`: elke `uses` in de pack-workflow is een volledige SHA met versiecommentaar (hergebruik de `pinnedUses`-check uit `workflowdependencyreview_test.go`).
  - In `internal/packs/core_test.go` staat de nieuwe regel al in de lijst, dus die test faalt tot het bestand er is.

- [ ] **Step 2: Draai ze, verwacht rood.**
  Run: `go test ./internal/packcontract/ ./internal/packs/ -run 'SecretScanWorkflow|Core' -count=1`
  Expected: FAIL (bestand ontbreekt).

- [ ] **Step 3: Schrijf `pack/core/workflows/secret-scan.yml`.** Naam `Secret scan`, `on: pull_request` en `push`, `permissions: contents: read`, job `gitleaks` op `ubuntu-latest` (de archive is `linux_x64`), `timeout-minutes: 10`. Stappen: checkout van de pin uit `ci.yml` (de volledige `uses`-regel inclusief het commentaar `# v7.0.1`, `actions/checkout@3d3c42e5aac5ba805825da76410c181273ba90b1`, `fetch-depth: 0`, `persist-credentials: false`); `stand` (`[ -f .gitleaks.toml ]`, schrijft `scan=` naar `$GITHUB_OUTPUT` en logt bij overslaan dat `.gitleaks.toml` ontbreekt omdat `secret-scan` uit staat); `install gitleaks` met env `VERSION: 8.30.1` en `SHA256` uit de constraints en de download-, `sha256sum -c`- en `tar`-regels van `ci.yml:110-120`; `scan the commits of this PR` (`if` PR) als `ci.yml:126`; `scan the commits of this push` (`if` push) met `BEFORE`/`AFTER` uit `github.event.before`/`github.sha`: range `$BEFORE..$AFTER`, bij nullen of onbekende `BEFORE` `origin/@@forge.default_branch@@..$AFTER`, en op de default-branch zelf (nullen of onbekende `BEFORE`) alleen `$AFTER`. Elk eindpunt van de gekozen range gaat door `git rev-parse --verify` voor `gitleaks` draait; lost er één niet op, dan faalt de stap rood met een melding (nooit groen op een ongeldige range: `gitleaks` zelf geeft dan exit 0). Commentaar bovenaan: wat de workflow doet, dat `lighthouse init` `@@forge.default_branch@@` vult, en dat `VERSION` de pin van `internal/secretscan` is die `TestSecretScanWorkflowPinMatchesBinary` bewaakt.

- [ ] **Step 4: Voeg de entry toe aan `pack/SOURCES.toml`** en draai de tests opnieuw.
  Run: `go test ./internal/packcontract/ ./internal/packs/ ./internal/repopins/ -count=1 && node --test docs/site/test/*.test.mjs`
  Expected: PASS (de sources-test in `internal/repopins` accepteert de entry; de site-tests zien `packs.json` en `config.json`).

- [ ] **Step 5: Commit**

```bash
git add pack/core/workflows/secret-scan.yml pack/SOURCES.toml internal/packcontract/workflowsecretscan_test.go internal/packs/core_test.go docs/site/data/packs.json docs/site/data/config.json
git commit -m "feat(pack): gitleaks-workflow in pack/core voor CI van elke repo (#669)"
```

### Task 2: Dogfood en de eigen job in ci.yml

**Files:**
- Create (door init): `.github/workflows/lighthouse-secret-scan.yml`
- Modify (door init): `.lighthouse/manifest.toml`
- Modify: `.github/workflows/ci.yml:98-126` (job `secret-scan`)
- Modify: `e2e/prepushscan_test.go:768-780` (`ciScanCommand` leest de ene `run: gitleaks git`-regel uit `ci.yml`)
- Modify: `internal/repopins/workflows_test.go:96` (alleen als `assertGateFlags` verschuift) en `TestGitleaksPinMatchesCI` (`:608`) alleen als de regex stuk gaat

**Interfaces:**
- Consumes: de workflow uit Task 1.
- Produces: lighthouse scant PR en push via de pack-workflow.

- [ ] **Step 1: Draai de dogfood-init** (zie constraints) en controleer dat `lighthouse-secret-scan.yml` plus een manifest-entry verschijnen.
  Run: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null && git status --short`
  Expected: de twee bestanden nieuw/gewijzigd, verder niets.

- [ ] **Step 2: Haal de scanstap `scan the commits of this PR` uit de job `secret-scan` van `ci.yml`.** De job blijft: de installstap (met `VERSION` en `SHA256`) is nodig omdat de tests met `LIGHTHOUSE_REQUIRE_GITLEAKS` gitleaks verplicht hebben. Pas het commentaarblok erboven aan: de scan zelf staat in `lighthouse-secret-scan.yml`; deze job voert de tests van het blok en het subcommando uit. Pas `ciScanCommand` in `e2e/prepushscan_test.go` aan: lees voortaan de regel van de stap `scan the commits of this PR` uit `.github/workflows/lighthouse-secret-scan.yml` (precies één `run: gitleaks git`-regel in die stap; de pushstap mag de regex niet raken, houd haar scan-aanroep in een script of op een andere vorm, of selecteer op stapnaam via `yaml.v3`); `TestSecretScanCIStepIsRedOnASecretInsideThePRRange` en buren (`:784-805`) blijven dezelfde canary. Zo staat er één scan in CI en blijft `TestGitleaksPinMatchesCI` de pin van `ci.yml` bewaken (de pack-workflow heeft zijn eigen test).

- [ ] **Step 3: Draai de bewakers.**
  Run: `LIGHTHOUSE_REQUIRE_GITLEAKS=1 go test -tags e2e -run 'TestPrePushScan|TestSecretScan' ./e2e/ -count=1 && go test ./internal/repopins/ ./internal/packcontract/ ./internal/initcmd/ -count=1`, daarna de init uit Step 1 opnieuw.
  Expected: PASS en `No changes.` met een schone `git status` (`init` kent geen `--check`).

- [ ] **Step 4: Commit**

```bash
git add .github/workflows .lighthouse/manifest.toml internal/repopins/workflows_test.go e2e/prepushscan_test.go
git commit -m "ci(secret-scan): lighthouse gebruikt de pack-workflow voor de scan (#669)"
```

Push van deze commit raakt `.github/workflows/`: pusher is de workflow pusher (`next: push-workflows`).

### Task 3: Documentatie en changelog

**Files:**
- Modify: `docs/secret-scan.md` (nieuw kopje na "De gitleaks-pin", en de zin op regel 94-96 over `ci.yml`)
- Create: `changelog.d/issue-669-gitleaks-workflow-pack.md`

- [ ] **Step 1: Schrijf in `docs/secret-scan.md` een sectie "De workflow in CI"** (Nederlands): `lighthouse init` installeert `.github/workflows/lighthouse-secret-scan.yml` in elke repo; hij scant het commitbereik van een PR (`base..head`) en van een push (`before..after`, met de fallback voor een nieuwe branch en een niet meer aanwezige `before`); installeert dezelfde gitleaks als de pre-push-scan met sha256-controle; slaat zichzelf over zonder `.gitleaks.toml` (dat bestand zaait `init` alleen als `secret-scan` aan staat, dus de stand `off` van `light` geeft een groene, overgeslagen job); ophogen van de pin is nu één PR die constante, `VERSION`+`SHA256` in `pack/core/workflows/secret-scan.yml` én in `ci.yml` wijzigt. Leg de afwijking van AC1 vast: de workflow volgt de stand van `secret-scan` via de aanwezigheid van `.gitleaks.toml`, niet via een eigen plaatsing; een repo op `light` met een eigen `.gitleaks.toml` (of een repo die van `standard` naar `light` ging en het bestand hield) draait de scan dus wel, en `init` verwijdert een bestaande `.gitleaks.toml` nooit. Noem dit ook in de PR-body. Pas de alinea over `ci.yml` (regel 94-96) en de ophoog-instructie daarop aan. Noem dat lighthouse de pack-workflow gebruikt en dat `ci.yml` alleen de tests met gitleaks houdt.

- [ ] **Step 2: Changelog-fragment** `changelog.d/issue-669-gitleaks-workflow-pack.md`, `type: added`, één Engelse zin in de stijl van `issue-617-dependabot-yml.md`: `lighthouse init` installs a `lighthouse-secret-scan.yml` workflow that scans the commit range of a PR and of a push with the pinned gitleaks and the repo's `.gitleaks.toml`, and skips itself when the repo has no `.gitleaks.toml` (#669).

- [ ] **Step 3: Controleer en commit.**
  Run: `lighthouse imports check && go test ./... -count=1 2>&1 | tail -5 && .claude/hooks/lighthouse/run.sh md-link-check </dev/null; echo rc=$?`
  Expected: PASS; geen kapotte links.

```bash
git add docs/secret-scan.md changelog.d/issue-669-gitleaks-workflow-pack.md
git commit -m "docs(secret-scan): de gitleaks-workflow in CI (#669)"
```

## Self-review

- AC1 (installeren, stand): Task 1 + Step "stand"; besluit 2b vastgelegd in Architecture. AC2 (pin, sha256, PR- en pushbereik): Task 1 tests. AC3 (versietest): `TestSecretScanWorkflowPinMatchesBinary`. AC4 (lighthouse gebruikt de pack-workflow): Task 2. AC5 (docs): Task 3.
- Bewuste afwijking van AC1 (besluit uit plan review): geen plaatsing op de stand van `secret-scan`, wel overslaan zonder `.gitleaks.toml`; beschreven in Task 3 en te melden in de PR-body.
- Open punt voor de uitvoerder, geen gok: staat `secret-scan` als required status check op `main`, dan verdwijnt de checknaam `secret-scan` niet (de job blijft bestaan) en komt `gitleaks` er bij; meld dat in de PR-body.
