# Workflow-template voor de complexiteitsgrens — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** `lighthouse init` installeert voor een repo met pack `go` of `node` een GitHub-workflow die `lighthouse complexity check` draait en rood wordt op een functie boven de harde grens en op `COULD NOT CHECK`.

**Architectuur:** Twee pack-workflows, één per taalpack: `pack/go/workflows/go-complexity.yml` en `pack/node/workflows/node-complexity.yml`. De loader zet ze op `.github/workflows/lighthouse-go-complexity.yml` en `.github/workflows/lighthouse-node-complexity.yml` (`internal/packs/packs.go:419-424`). Een pack-workflow komt dus alleen mee met zijn pack. Twee namen in plaats van één, omdat een repo met beide packs (lighthouse zelf) anders twee units op hetzelfde pad krijgt. Het binary halen volgt letterlijk de stappen `Which lighthouse` en `Get lighthouse` van `pack/core/workflows/unblock-dependents.yml:52-118`: de versie uit `.lighthouse/manifest.toml`, release-asset plus `SHA256SUMS`, en `dev` bouwt uit de bron. De Node-roots komen uit een nieuw subcommando `lighthouse complexity roots --lang node`, dat `importcheck.Discover` print. Zo telt de workflow dezelfde roots als de meting, workspaces inbegrepen.

**Tech stack:** Go (cobra), GitHub Actions-YAML, `gopkg.in/yaml.v3` in contracttests.

**Spec:** geen aparte spec; issue #762 is de bron (AC hieronder), met de spec van #384 als achtergrond: [2026-12-06-complexiteitsgrens-packs-design.md](../specs/2026-12-06-complexiteitsgrens-packs-design.md), sectie *CI van een adopter*.

AC van #762:

1. `lighthouse init` installeert een workflow die `lighthouse complexity check` draait voor een repo met pack `go` of `node`, met gepinde actions en een gepinde lighthouse-versie.
2. Bij een Node-pack draait de workflow `npm ci` in elke Node-root vóór de meting.
3. Een functie boven de harde grens maakt de workflow rood; `COULD NOT CHECK` ook (exit 3 is geen groen).
4. `docs/complexity.md` verwijst naar de workflow in plaats van de losse stap.

## Globale randvoorwaarden

- Elke `uses:` gepind op een volledige SHA met `# vX.Y.Z`-commentaar; hergebruik de SHA's van `unblock-dependents.yml` (checkout, setup-go) en `ci.yml:352` (setup-node `949feb2413d6458794dcd2491c4babbbce0c15c1 # v7.1.0`). `TestEveryWorkflowPinsActionsBySHA` (`internal/repopins/workflows_test.go:241`) bewaakt de geïnstalleerde kopie.
- De lighthouse-versie is de `version =` van `.lighthouse/manifest.toml`, gecontroleerd tegen `SHA256SUMS`; nooit `latest`.
- Geen `continue-on-error`, geen `|| true`, geen `if: always()` rond de meetstap: elke exit ≠ 0 is rood.
- `permissions: contents: read` op workflow-niveau, `persist-credentials: false` bij checkout, `timeout-minutes` op de job.
- Placeholders alleen `@@forge.default_branch@@` en `@@ci.runs_on@@` (default `ubuntu-latest`, `internal/config/config.go:164`), zodat de workflow zonder `[ci]`-tabel installeert.
- Commentaar in pack-bestanden en Go-code in het Engels; plan, changelog-tekst volgt `changelog.d/`-vorm (Engels, zie `changelog.d/issue-669-gitleaks-workflow-pack.md`).
- Milestone-no-go: geen ongepind gereedschap. eslint komt uit de lockfile via `npm ci`; de Node-runtime is `lts/*` (zie Review Focus 4).
- Dogfood: na elke wijziging onder `pack/` draait `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`, en de geïnstalleerde kopie wordt meegecommit.

## Review Focus

1. **Node-root zonder `package-lock.json`** (pnpm, yarn, bun of geen lockfile): `npm ci` faalt. Verwacht: de workflow wordt rood met `::error::<root>: no package-lock.json; npm ci needs one`, niet een stille skip. Test in taak 3 (`TestNodeComplexityInstallFailsWithoutLockfile`).
2. **Repo met pack `node` maar zonder Node-root** (bijv. alleen een `package.json` onder `testdata/`): `roots` print niets. Verwacht: de installatiestap doet niets, de meting meldt zelf wat ze meldt; geen fout in de lus. Test in taak 3 (`TestNodeComplexityInstallNoRoots`).
3. **Workspace-kind**: een `package.json` onder een workspace-root krijgt geen eigen `npm ci`. Verwacht: één `npm ci` in de workspace-root. Gedekt door `Discover`; test in taak 1 (`TestComplexityRootsDropsWorkspaces`).
4. **Node-versie**: geen `.nvmrc` bekend bij een adopter. Keuze: `node-version: lts/*`. Een adopter met een eigen eis past de geïnstalleerde kopie niet aan (init overschrijft die); dat is een vervolgissue, geen werk hier. Vermeld in `docs/complexity.md`.
5. **Rootpad met spatie**: de lus leest `roots` per regel, niet per woord. Test in taak 3 (`TestNodeComplexityInstallRunsNpmCiPerRoot` gebruikt een root `web app`).

---

### Taak 1: `lighthouse complexity roots --lang node`

**Bestanden:**
- Wijzigen: `internal/cli/complexity.go` (nieuw subcommando naast `check|show|tighten`; `Use` van de parent wordt `complexity check|show|tighten|roots`)
- Test: `internal/cli/complexity_test.go`

**Interfaces:**
- Levert: `lighthouse complexity roots --lang node` print elke Node-root van `importcheck.Discover(root, "node")` als `p.Dir` (repo-relatief, `.` voor de root), één per regel, gesorteerd zoals `Discover` levert. Exit 0. Elke fout (geen git-repo, onbekende of ontbrekende `--lang`, `--lang go`) gaat via `complexityUnchecked`: exit 3.
- Alleen `--lang node` is geldig: Go meet in-process en heeft geen install-stap nodig.

- [ ] **Stap 1: Schrijf de falende tests**

  - `TestComplexityRootsPrintsNodeRoots`: tijdelijke git-repo met getrackte `package.json` in `web/` en `tools/x/` (geen in de root), plus `node_modules/y/package.json` en `testdata/z/package.json`. Verwacht stdout precies `"tools/x\nweb\n"`, exit 0.
  - `TestComplexityRootsDropsWorkspaces`: root-`package.json` met `"workspaces": ["packages/*"]` en `packages/a/package.json`. Verwacht stdout `".\n"`.
  - `TestComplexityRootsRejectsGo`: `--lang go` geeft exit 3 en op stderr `COULD NOT CHECK` plus de afwijzingsreden die het nieuwe subcommando zelf geeft (de test beweert die specifieke tekst, niet alleen exit 3: het oude ouder-commando geeft al exit 3 voor elk `roots`-argument, zodat een test op exit 3 alleen vóór de implementatie al slaagt).
  - `TestComplexityRootsWithoutLangIsUnchecked`: zonder `--lang` exit 3 met de eigen reden-tekst van het subcommando (zelfde reden als hierboven). De verwachte FAIL in stap 2 is voor deze twee tests een ontbrekende reden-tekst, niet `unknown subcommand roots`.

  Volg de opzet van `TestComplexityUnknownLangIsUnchecked` (`internal/cli/complexity_test.go:53`) voor het aanroepen en de exitcode.

- [ ] **Stap 2: Draai ze, verwacht FAIL** — `go test ./internal/cli/ -run TestComplexityRoots -v` → `unknown subcommand roots`.

- [ ] **Stap 3: Implementeer** `newComplexityRootsCommand() *cobra.Command` in `internal/cli/complexity.go` en voeg het toe aan `parent.AddCommand`. Repo-root zoals `runComplexity` hem bepaalt; `SetFlagErrorFunc` en `Args` zoals `newComplexitySub`.

- [ ] **Stap 4: Draai ze, verwacht PASS** — zelfde commando; daarna `go test ./internal/cli/ ./internal/complexity/`.

- [ ] **Stap 5: Commit** — `feat(complexity): lighthouse complexity roots print de Node-roots (#762)`

### Taak 2: Go-workflow in `pack/go`

**Bestanden:**
- Maken: `pack/go/workflows/go-complexity.yml`
- Wijzigen: `pack/SOURCES.toml` (`[[file]] path = "pack/go/workflows/go-complexity.yml" new = true`), `internal/packs/core_test.go:126-133` (`.github/workflows/lighthouse-go-complexity.yml` in de `go`-rij)
- Maken: `internal/packcontract/workflowcomplexity_test.go`

**Interfaces:**
- Levert: een gedeelde testhelper in `workflowcomplexity_test.go`: `complexityFilled(t *testing.T, file string) complexityLane` (vult `forge.default_branch` en `ci.runs_on`, parset YAML, zoals `secretScanFilled`; de testwaarde voor de branch is een gewone naam, `main`, niet `secretScanDefaultBranch` = `release'candidate` uit `workflowsecretscan_test.go:22`: die quote maakt `branches: ['…']` onparseerbaar), en `complexityStepNamed(t, lane, name) complexityStep`. Taak 3 gebruikt ze.
- Workflow-inhoud: `name: Complexity (go)`; `on: pull_request` en `push` op `branches: ['@@forge.default_branch@@']`; één job `complexity` op `@@ci.runs_on@@`, `timeout-minutes: 10`; stappen `checkout`, `Which lighthouse`, `Set up Go` (alleen bij `build == 'true'`), `Get lighthouse` (letterlijk uit `unblock-dependents.yml`), en `Measure` met `run: lighthouse complexity check --lang go`.

- [ ] **Stap 1: Schrijf de falende tests**

  - `TestGoComplexityWorkflowMeasuresGo`: de stap `Measure` heeft `Run == "lighthouse complexity check --lang go"`.
  - `TestComplexityWorkflowsNeverMaskFailure` (tabel over beide workflows; de node-rij komt in taak 3): de stappen `Install` (alleen Node) en `Measure` hebben geen `continue-on-error`, geen `if:` en hun `Run` bevat geen `|| true`; de job heeft geen `continue-on-error`. Niet op de hele `raw`: de gekopieerde `Get lighthouse`-run bevat `| head -n 1 || true` (`unblock-dependents.yml:80`, bewust: de `[ -z "$version" ]`-controle erna vangt dat af), en `TestComplexityWorkflowsPinLighthouse` eist die run letterlijk.
  - `TestComplexityWorkflowsPinLighthouse` (tabel): de stap `Get lighthouse` heeft dezelfde `Run` als die in `core/workflows/unblock-dependents.yml`. Zo kan de pin niet uiteenlopen.
  - `TestComplexityWorkflowsPermissions` (tabel): `permissions` is `{contents: read}`, elke `actions/checkout` heeft `persist-credentials: false`.
  - In `TestLanguagePacks` het nieuwe pad in de `go`-rij.

- [ ] **Stap 2: Draai ze, verwacht FAIL** — `go test ./internal/packcontract/ ./internal/packs/ -run 'Complexity|TestLanguagePacks' -v` → bestand bestaat niet / file list verschilt.

- [ ] **Stap 3: Schrijf `pack/go/workflows/go-complexity.yml`** met een Engelse kop van enkele regels: wat hij meet, dat init `@@<key>@@` vult, dat een rode meting de PR blokkeert, dat exit 3 rood is. Voeg de `SOURCES.toml`-entry toe.

- [ ] **Stap 4: Draai ze, verwacht PASS**; daarna `go test ./internal/packs/ ./internal/packcontract/ ./internal/initcmd/`.

- [ ] **Stap 5: Commit** — `feat(pack/go): workflow voor de complexiteitsgrens (#762)`

### Taak 3: Node-workflow in `pack/node`

**Bestanden:**
- Maken: `pack/node/workflows/node-complexity.yml`
- Wijzigen: `pack/SOURCES.toml`, `internal/packs/core_test.go:141-150` (node-rij), `internal/packcontract/workflowcomplexity_test.go`

**Interfaces:**
- Gebruikt: `lighthouse complexity roots --lang node` (taak 1), `complexityFilled`/`complexityStepNamed` (taak 2).
- Workflow-inhoud: als taak 2, met `name: Complexity (node)`, `timeout-minutes: 15`, extra `actions/setup-node` (`node-version: lts/*`) na `Get lighthouse`, dan stap `Install`, dan `Measure` met `run: lighthouse complexity check --lang node`.
- Stap `Install` (`shell: bash`), de enige logica die de YAML zelf draagt:

  ```bash
  set -euo pipefail
  roots=$(lighthouse complexity roots --lang node)
  while IFS= read -r root; do
    [ -n "$root" ] || continue
    if [ ! -f "$root/package-lock.json" ]; then
      echo "::error::$root: no package-lock.json; npm ci needs one"
      exit 1
    fi
    (cd "$root" && npm ci)
  done <<< "$roots"
  ```

  `roots=$(…)` vóór de lus, zodat een exit 3 van `roots` de stap stopt (`set -e` vangt een fout binnen een process substitution niet).

- [ ] **Stap 1: Schrijf de falende tests**

  De gedragstests halen de `Run` van stap `Install` uit de gevulde YAML en draaien hem met `bash -c` in een tijdelijke map, met stubs `lighthouse` en `npm` vooraan op `PATH`. De `npm`-stub schrijft `$PWD` naar een logbestand; de `lighthouse`-stub print een vaste rootlijst of eindigt met een gegeven code.

  - `TestNodeComplexityInstallRunsNpmCiPerRoot`: roots `web app` en `tools`, beide met `package-lock.json`. Verwacht exit 0 en log precies `<tmp>/web app`, `<tmp>/tools` (`<tmp>` = `filepath.EvalSymlinks(t.TempDir())`, zoals `internal/cli/imports_test.go:29`: op macOS staat `t.TempDir()` achter een symlink en `macos.yml` draait elk pakket) in die volgorde, elk met argument `ci`.
  - `TestNodeComplexityInstallFailsWithoutLockfile`: root `web` zonder lockfile. Verwacht exit ≠ 0, stdout bevat `::error::web: no package-lock.json`, `npm` niet aangeroepen.
  - `TestNodeComplexityInstallNoRoots`: lege rootlijst. Verwacht exit 0, `npm` niet aangeroepen.
  - `TestNodeComplexityInstallStopsWhenRootsFails`: `lighthouse`-stub exit 3. Verwacht exit ≠ 0, `npm` niet aangeroepen.
  - `TestNodeComplexityWorkflowOrder`: stapvolgorde `Get lighthouse` < `actions/setup-node` < `Install` < `Measure`; `Measure.Run == "lighthouse complexity check --lang node"`.
  - Node-rij toevoegen aan de drie tabeltests van taak 2 en aan `TestLanguagePacks`.

- [ ] **Stap 2: Draai ze, verwacht FAIL** — `go test ./internal/packcontract/ ./internal/packs/ -run 'Complexity|TestLanguagePacks' -v`.

- [ ] **Stap 3: Schrijf `pack/node/workflows/node-complexity.yml`** en de `SOURCES.toml`-entry.

- [ ] **Stap 4: Draai ze, verwacht PASS**, daarna de mutatiecheck van `lighthouse-test-standard`: haal `exit 1` uit de lockfile-tak en zie `TestNodeComplexityInstallFailsWithoutLockfile` rood worden; zet terug.

- [ ] **Stap 5: Commit** — `feat(pack/node): workflow voor de complexiteitsgrens met npm ci per root (#762)`

### Taak 4: Docs, changelog en dogfood

**Bestanden:**
- Wijzigen: `docs/complexity.md:189-198` (sectie *De CI-stap voor een adopter*)
- Wijzigen: `docs/architecture/meta.md` (de twee nieuwe geïnstalleerde workflows in de lijst rond regel 22-24; alleen de front matter en de lijst, in het Engels want `docs/architecture/**` is een `code_language_path`. De tabel tussen de `lighthouse:begin architecture`-markers is gegenereerd: nooit met de hand, maar `go run ./cmd/lighthouse architecture generate`)
- Maken: `changelog.d/issue-762-complexity-workflow.md` (`type: added`)
- Gegenereerd en gecommit: `.github/workflows/lighthouse-go-complexity.yml`, `.github/workflows/lighthouse-node-complexity.yml`, `.lighthouse/manifest.toml`

- [ ] **Stap 1: Herschrijf de docs-sectie.** Kop blijft *De CI-stap voor een adopter*. Inhoud: `lighthouse init` installeert `lighthouse-go-complexity.yml` (pack `go`) en `lighthouse-node-complexity.yml` (pack `node`); ze halen de lighthouse-versie van het manifest; de Node-workflow draait `npm ci` in elke root die `lighthouse complexity roots --lang node` noemt en eist een `package-lock.json`; Node draait op `lts/*`; exit 3 is rood. Geen losse `- run:`-stap meer. Het usage-blok bovenaan (regel 8, `check|show|tighten`) krijgt het nieuwe subcommando `roots` erbij. Op GitLab installeert init geen workflows (`dropWorkflows`); noem dat in één zin.

- [ ] **Stap 2: Changelog-fragment**, één zin in de vorm van `issue-669-gitleaks-workflow-pack.md`.

- [ ] **Stap 3: Dogfood-init** — `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`. Verwacht: de twee workflows en het manifest gewijzigd. Tweede run: `No changes.`

- [ ] **Stap 4: Verifieer** — `[test_gate] command` uit `lighthouse.toml`, `lighthouse imports check`, en `go test ./internal/repopins/ -run TestEveryWorkflowPinsActionsBySHA`, en `go run ./cmd/lighthouse architecture check` (CI draait die, `ci.yml:215`). Alles groen. In deze repo is het manifest `dev`: de geïnstalleerde workflows bouwen uit de bron. De `web`-job van `ci.yml:364` meet Node al; de dubbele meting blijft, opruimen valt buiten #762.

- [ ] **Stap 5: Commit** — `docs(complexity): CI-stap wordt de pack-workflow (#762)` voor docs plus changelog, en apart `chore(dogfood): installeer de complexiteitsworkflows (#762)` voor de gegenereerde bestanden.

**Pushen in een controller-run:** de branch raakt `.github/workflows/`. `workflow-push-gate` blokkeert dan een gewone push; de handoff vraagt `next: push-workflows`.
