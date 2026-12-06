# Secret-scan in `pack/core` — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** Elke repo met lighthouse op `standard` of `strict` scant elke push met gitleaks (commitbereik en `refs/entire/*`), uit één binary, via een door `init` geschreven blok in `.git/hooks/pre-push`.

**Architectuur:** Pure onderdelen (pin, ref-regels, blokbeheer) in een nieuw pakket `internal/secretscan`. De orkestratie van `pre-push-secret-scan.sh` wordt het subcommando `lighthouse secret-scan pre-push` in `internal/cli`, dat de bestaande `internal/checkpointscan`-functies hergebruikt. `init` schrijft en haalt het blok weg als stand van component `secret-scan`; `level-check` waarschuwt als het ontbreekt. `tools/hooks/` verdwijnt.

**Tech Stack:** Go (cobra), POSIX sh (het blok), gitleaks 8.30.1, e2e-tests met `-tags e2e`.

**Spec:** [2026-12-06-issue-618-secret-scan-pack-core-design.md](../specs/2026-12-06-issue-618-secret-scan-pack-core-design.md)

## Globale randvoorwaarden

- Gitleaks-pin: exact `8.30.1` (sha256 blijft alleen in `ci.yml`). Vergelijking na `strings.TrimSpace` en weghalen van één voorloop-`v`.
- Exitcodes van `secret-scan pre-push`: `0` doorgaan, `10` geblokkeerd. Elke andere waarde leest het blok als "binary kent het subcommando niet".
- Elke situatie waarin de scan niet kan draaien eindigt in `COULD NOT CHECK`, nooit in stille doorgang; geen uitzondering voor een remote die een lokaal pad is.
- Meldingen van de scan blijven woordelijk gelijk aan `tools/hooks/pre-push-secret-scan.sh` (prefix `pre-push: BLOCKED — …`).
- `.gitleaks.toml` uit de toplevel van de pushende checkout; ontbreekt hij, dan tijdelijk bestand met `[extend]\nuseDefault = true\n`.
- Component `secret-scan`: uit op `light`, aan op `standard` en `strict`; geen stand `log`; **niet** in `pack/core/hooks/blocking`.
- Meldingen van `init` over het blok (`secret-scan block installed|removed|unchanged`) naar stderr, nooit stdout (CI eist `No changes.` op stdout).
- `core.hooksPath` gezet: geen blok, `COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed`.
- Code, namen, commentaar en testnamen in het Engels (`code_language = en`); artefacten (docs, changelog, commitberichten) in het Nederlands.
- Voor elke commit naast `[test_gate] command`: `lighthouse imports check`. Nooit `--no-verify`.
- Wijzigingen onder `pack/` of `internal/` die schrijven wat `init` schrijft: `go run ./cmd/lighthouse init --upgrade` en het geïnstalleerde resultaat committen.

## Review Focus

- Push van een nieuwe branch naar een remote waarvan de `remote_sha` lokaal onbekend is (force over niet-gehaalde commits): scan loopt door, zonder `^sha`, en blokkeert niet op een `cat-file`-fout.
- Ref-regel met verwijdering (`local_sha` allemaal nullen) én een andere ref die te scannen is: verwijdering telt niet mee, de rest wel.
- `pre-push` bestaat al met entire-regel, CRLF, of zonder shebang: blok bovenaan, rest onaangeroerd, tweede run identiek.
- Pad met spaties in de toplevel of binary-pad: het blok quote alles.
- Worktree met alleen een gelinkte `.git`-file: blok gaat naar de common git-dir, niet naar `<worktree>/.git/hooks`.

## Bestandsstructuur

- Create `internal/secretscan/pin.go` — `GitleaksVersion`, `CheckVersion`.
- Create `internal/secretscan/refs.go` — ref-regels lezen en routeren.
- Create `internal/secretscan/block.go` — hookblok maken, invoegen, weghalen, herkennen.
- Create `internal/secretscan/config.go` — `DefaultConfig`, `ConfigPath`.
- Create `internal/cli/secret_scan.go` — subcommando `secret-scan pre-push`.
- Create `pack/core/scripts/secret-scan-block.sh` — sjabloon van het blok (unit van component `secret-scan`).
- Create `internal/initcmd/prepushhook.go` — blok afstemmen, `.gitleaks.toml` zaaien.
- Modify `internal/hooks/levelcheck.go`, `internal/initcmd/initcmd.go`, `internal/initcmd/uninstall.go`, `pack/core/levels.toml`, `.github/workflows/ci.yml`, `docs/levels.md`, `docs/secret-scan.md`.
- Rewrite `e2e/prepushscan_test.go`; delete `tools/hooks/`.
- Create `changelog.d/<fragment>` (naam volgens `docs/releasing.md`).

---

### Taak 1: De pin

**Bestanden:**
- Create: `internal/secretscan/pin.go`, `internal/secretscan/pin_test.go`
- Modify: `internal/repopins/workflows_test.go`

**Interfaces:**
- Produces: `const GitleaksVersion = "8.30.1"`; `func NormalizeVersion(out string) string`; `func CheckVersion(out string) error` (nil bij gelijke versie, anders foutmelding met pin en `https://github.com/gitleaks/gitleaks#installing`).

- [ ] **Stap 1: tests schrijven.** `TestNormalizeVersion`: `"8.30.1\n"`, `"v8.30.1"`, `" 8.30.1 "` → `"8.30.1"`. `TestCheckVersion`: `"8.30.1"` nil; `"8.30.0"` en `""` geven een fout die `8.30.1` bevat. In `repopins/workflows_test.go`: `TestGitleaksPinMatchesCI` leest `VERSION:` van de stap `install gitleaks` in `.github/workflows/ci.yml` (vorm van `TestGolangciPinMatchesCI`) en vergelijkt met `secretscan.GitleaksVersion`.
- [ ] **Stap 2: rood.** `go test ./internal/secretscan/ ./internal/repopins/ -run 'Version|GitleaksPin'` → FAIL (pakket ontbreekt).
- [ ] **Stap 3: implementeer** de drie symbolen in `pin.go`.
- [ ] **Stap 4: groen.** Zelfde commando → PASS.
- [ ] **Stap 5: commit** `feat(secret-scan): gitleaks-pin in de binary, gelijkgetrokken met ci.yml (#618)`.

### Taak 2: Ref-regels en routering

**Bestanden:**
- Create: `internal/secretscan/refs.go`, `internal/secretscan/refs_test.go`

**Interfaces:**
- Produces:
  - `type RefLine struct{ LocalRef, LocalSHA, RemoteRef, RemoteSHA string }`
  - `func ParseRefLines(r io.Reader) ([]RefLine, error)`
  - `type Route struct{ Checkpoints map[string]string; Tips, Excludes, Labels []string }` (`Checkpoints`: `<ref>` → sha; `Excludes` bevat `^<sha>` )
  - `type Blocked struct{ Msg string }` met `Error() string`
  - `func Classify(lines []RefLine, checkpointRemote bool, remote, url string, hasCommit func(sha string) bool) (Route, error)` — foutwaarde `*Blocked` bij entire-ref naar niet-checkpoint-remote, met de meldingen van het shellscript.

- [ ] **Stap 1: tests schrijven** (tabel): verwijdering (`0000…`) overgeslagen; `refs/entire/checkpoints/v1/ab` → `Checkpoints`, niet `Tips`; `refs/heads/entire/x` → `Tips` maar wel `Blocked` als `checkpointRemote == false`; entire-ref alleen aan de remote-kant (`remote_ref`) idem; dubbele `local_sha` één keer in `Tips`; `RemoteSHA` onbekend (`hasCommit` false) → geen `Excludes`; `RemoteSHA` nullen → geen `Excludes`; lege regel genegeerd. Review-Focus: verwijdering naast een gewone ref → alleen de gewone ref in `Route`.
- [ ] **Stap 2: rood.** `go test ./internal/secretscan/ -run 'Refs|Classify'` → FAIL.
- [ ] **Stap 3: implementeer** conform het gedrag van de `while read`-lus in het shellscript.
- [ ] **Stap 4: groen.** PASS.
- [ ] **Stap 5: commit** `feat(secret-scan): ref-regels lezen en routeren (#618)`.

### Taak 3: Config-terugval

**Bestanden:**
- Create: `internal/secretscan/config.go`, `internal/secretscan/config_test.go`

**Interfaces:**
- Produces: `const DefaultConfig = "[extend]\nuseDefault = true\n"`; `func ConfigPath(toplevel string) (path string, cleanup func(), err error)` — bestaat `<toplevel>/.gitleaks.toml`, dan dat pad en een no-op `cleanup`; anders een tijdelijk bestand met `DefaultConfig`, dat `cleanup` verwijdert.

- [ ] **Stap 1: tests.** Aanwezig bestand → eigen pad, `cleanup` laat het staan. Afwezig → tijdelijk bestand met inhoud `DefaultConfig`, na `cleanup()` weg. Een map `.gitleaks.toml` (geen bestand) → fout.
- [ ] **Stap 2: rood.** `go test ./internal/secretscan/ -run Config` → FAIL.
- [ ] **Stap 3: implementeer.**
- [ ] **Stap 4: groen.**
- [ ] **Stap 5: commit** `feat(secret-scan): terugval op de standaardconfig als .gitleaks.toml ontbreekt (#618)`.

### Taak 4: Subcommando `secret-scan pre-push`

**Bestanden:**
- Create: `internal/cli/secret_scan.go`, `internal/cli/secret_scan_test.go`
- Modify: `internal/cli/root.go:120` (registreren, verborgen zoals `checkpoint-scan`)

**Interfaces:**
- Consumes: Taken 1–3; `checkpointscan.ReadEntireSettings`, `IsCheckpointRemote`, `RemoteExclusion`, `RunBounded`, `LoadLimits`; `runScan` uit `internal/cli/checkpoint_scan.go`.
- Produces: `lighthouse secret-scan pre-push <remote> <url>`, ref-regels op stdin. Exit `0` of `10`. Hergebruik `ckRun`-stijl, maar elke fout wordt `COULD NOT CHECK — …` met exit **10** (niet 2).
- Orkestratie in de volgorde van de spec: toplevel (`git rev-parse --show-toplevel`; zonder werkboom `COULD NOT CHECK`) → entire-instellingen; `SelfPush` → blokkeren met de bestaande uitleg → `Classify` → niets te sturen: exit 0 vóór de gitleaks-check → `exec.LookPath("gitleaks")` + `gitleaks version` + `CheckVersion` → `ConfigPath` → blobscan (`runScan`) → bereikscan via `RunBounded(gitleaks git <toplevel> --log-opts=<tips> <excludes> [--not <exclusion>] --config … --no-banner --redact --exit-code 1)` → meldingen (rc 1 vondst, anders "scan did not complete", `pre-push: BLOCKED`-meldingen van het bulkvolume ongewijzigd doorgeven, `secret-scan: no memory ceiling`-regels naar stderr).
- Testbaarheid: `type prePushDeps struct{ lookGitleaks func() (string, error); runGitleaksVersion func() (string, error) }`; tests geven fakes.

- [ ] **Stap 1: tests (unit, zonder echte gitleaks).** `TestSecretScanPrePushNothingToSendSkipsGitleaks` (alleen verwijdering, geen gitleaks op PATH → exit 0). `TestSecretScanPrePushWithoutGitleaksIsCouldNotCheck` (ook met `url` = lokaal pad → exit 10, stderr bevat `COULD NOT CHECK` en `8.30.1`). `TestSecretScanPrePushOtherVersionIsCouldNotCheck`. `TestSecretScanPrePushEntireSelfPushBlocks`. `TestSecretScanPrePushEntireRefToOtherRemoteBlocks`, `TestSecretScanPrePushCeilingHitIsCouldNotCheck` (gefakete `Run` met `CeilingHit`; melding `ABORTED at memory ceiling` zoals in `internal/cli/checkpoint_scan.go:337-352`, exit 10).
- [ ] **Stap 2: rood.** `go test ./internal/cli/ -run SecretScanPrePush` → FAIL.
- [ ] **Stap 3: implementeer** `newSecretScanCommand()` met subcommando `pre-push` (`cobra.ExactArgs(2)`; een usage-fout ook exit 10 met `COULD NOT CHECK`).
- [ ] **Stap 4: groen.** PASS.
- [ ] **Stap 5: commit** `feat(secret-scan): subcommando pre-push (#618)`.

### Taak 5: Het hookblok

**Bestanden:**
- Create: `pack/core/scripts/secret-scan-block.sh`, `internal/secretscan/block.go`, `internal/secretscan/block_test.go`
- Modify: `pack/core/levels.toml`, `internal/packs/component_test.go` (alleen als nodig)

**Interfaces:**
- Produces: `const BlockBegin = "# >>> lighthouse secret-scan >>>"`, `const BlockEnd = "# <<< lighthouse secret-scan <<<"`; `func Upsert(current, block string) string` (zet `block` direct onder de shebang, vervangt een bestaand blok met nieuwe of oude markers (`# >>> lighthouse secret scan (tools/hooks/install.sh) >>>` … `# <<< lighthouse secret scan <<<`), shebang `#!/bin/sh` bij een leeg/nieuw bestand, idempotent); `func Remove(current string) string` (haalt het blok met nieuwe én oude markers weg); `func Has(current string) bool` (alleen nieuwe markers); `func HasLegacy(current string) bool` (alleen de oude markers).
- `secret-scan-block.sh` is het blok zelf (met de markers, POSIX sh, geen bashismen; direct onder de beginmarker `# shellcheck shell=sh`, want het bestand heeft geen shebang en `internal/packcontract` draait `shellcheck` op elke `pack/**/*.sh`): stdin naar tempbestand bewaren; binary kiezen: `"$(git rev-parse --show-toplevel)/.lighthouse/bin/lighthouse"` indien uitvoerbaar, anders `command -v lighthouse`; geen binary → `COULD NOT CHECK` met remedie, `exit 1`; `"$bin" secret-scan pre-push "$@" < tmp`; rc `0` → `exec < tmp`; rc `10` → `exit 1`; andere rc → `COULD NOT CHECK` met remedie (`git merge origin/<default>` en opnieuw bouwen, of `lighthouse self-update`), `exit 1`; tempbestand altijd opruimen. Alle paden gequote.
- Eigenaar in `levels.toml`: onder `[owners]` `"scripts/secret-scan-block.sh" = "secret-scan"`; onder `[light.components]` `secret-scan = "off"`.

- [ ] **Stap 1: tests.** `TestUpsertIsIdempotent`; `TestUpsertPutsBlockAboveEntireLine` (bestaande hook met `# Entire CLI hooks`-regel); `TestUpsertReplacesLegacyInstallShBlock`; `TestUpsertWithoutShebangAddsOne`; `TestUpsertKeepsCRLFRestUntouched` (Review Focus); `TestRemoveKeepsRestAndShebang`; `TestHasIgnoresLegacyBlock`, `TestRemoveStripsLegacyBlock`. Pas ook aan voor de nieuwe unit: de scripttabel in `internal/packs/component_test.go`, de `want`-lijst in `internal/packs/core_test.go` en `internal/initcmd/testdata/places.golden` (met `-update`, daarna het diff nalopen). Pakkettest: `TestLevelsNameOnlyRealComponents` en `TestEveryUnitHasExactlyOnePlace` blijven groen met de nieuwe unit.
- [ ] **Stap 2: rood.** `go test ./internal/secretscan/ -run 'Upsert|Remove|Has'` → FAIL.
- [ ] **Stap 3: implementeer** `block.go`; het sjabloon wordt via `pack.Files` gelezen (zie `internal/initcmd` voor hoe `init` packbestanden leest) — geen tweede kopie van de tekst in Go.
- [ ] **Stap 4: groen.** `go test ./internal/secretscan/ ./internal/packs/` → PASS; `go test ./internal/packcontract/ -run TestPackageShellIsCleanAtStyleSeverity` → PASS (dit is de shellcheck van het sjabloon; `e2e/shellcheck_test.go` dekt alleen fixtures).
- [ ] **Stap 5: commit** `feat(secret-scan): hookblok en component secret-scan (#618)`.

### Taak 6: `init` en `uninstall`

**Bestanden:**
- Create: `internal/initcmd/prepushhook.go`, `internal/initcmd/prepushhook_test.go`
- Modify: `internal/initcmd/initcmd.go` (na `applyAll` én in de `No changes.`-tak, vóór `warnSyncFolder`; `seeding` krijgt `secretScanStand levels.Stand`), `internal/initcmd/uninstall.go`

**Interfaces:**
- Consumes: `secretscan.Upsert/Remove/Has/DefaultConfig`, de stand via `resolved.Stand("secret-scan")`.
- Produces: `func reconcilePrePush(root string, stand levels.Stand, block string, o Options)`. Gedrag: stand `on` → `Upsert`; `off` → `Remove` (als `Has` of `HasLegacy`, zodat ook een oud `install.sh`-blok verdwijnt dat anders naar het te verwijderen `tools/hooks/` wijst); common git-dir via `git rev-parse --path-format=absolute --git-common-dir`; bestand `0755`. Niet-git of geen common git-dir: één regel op stderr, door. `core.hooksPath` gezet (`git config --get core.hooksPath`): geen schrijven, stderr `COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed`. Weigering of niet-interactief zonder bevestiging: niet aanroepen. Melding `secret-scan block installed|removed|unchanged` op `o.Err`.
- Zaaien: bij stand `on` en ontbrekend `.gitleaks.toml` een bestand in het plan, inhoud `DefaultConfig` plus een commentaarregel met verwijzing naar `docs/secret-scan.md`; bestaand bestand nooit aanraken (patroon `dependabotPlan`).
- `uninstall`: `Remove` op het blok, rest van `pre-push` blijft.

- [ ] **Stap 1: tests.** `TestInitInstallsSecretScanBlock` (stand `standard`), `TestInitLightWritesNoBlock`, `TestInitRemovesBlockWhenStandOff`, `TestInitRemovesLegacyBlockWhenStandOff`, `TestInitBlockIsIdempotentAndSilentOnStdout` (stdout blijft exact `No changes.`), `TestInitDeclinedWritesNoBlock`, `TestInitHooksPathSetWritesNoBlock` (stderr bevat de `COULD NOT CHECK`-regel), `TestInitInWorktreeWritesToCommonGitDir`, `TestInitSeedsGitleaksTomlOnlyWhenMissing`, `TestUninstallRemovesOnlyTheBlock`.
- [ ] **Stap 2: rood.** `go test ./internal/initcmd/ -run 'SecretScan|PrePush|Gitleaks'` → FAIL.
- [ ] **Stap 3: implementeer** conform Interfaces.
- [ ] **Stap 4: groen.** `go test ./internal/initcmd/` → PASS.
- [ ] **Stap 5: commit** `feat(init): schrijf het secret-scan-blok en zaai .gitleaks.toml (#618)`.

### Taak 7: `level-check`

**Bestanden:**
- Modify: `internal/hooks/levelcheck.go`, `internal/hooks/levelcheck_test.go`

**Interfaces:**
- Produces: extra regel in de bestaande `systemMessage` als `installed.Stand("secret-scan") == StandOn` en het blok ontbreekt: `lighthouse: secret-scan is on but .git/hooks/pre-push has no secret-scan block — run lighthouse init --upgrade`. `core.hooksPath` gezet: `COULD NOT CHECK — core.hooksPath is set; the secret scan is not installed`. Hook onleesbaar (anders dan niet bestaand): `COULD NOT CHECK`. Blokkeert nooit (exit 0). De hook wordt gezocht in de common git-dir (`git rev-parse --path-format=absolute --git-common-dir`, vanuit de projectmap; in een gelinkte worktree is `.git` een bestand). Geen git-repo of geen common git-dir: stil (de bestaande tests met `t.TempDir()` zonder git blijven stil; die fixtures veranderen niet).

- [ ] **Stap 1: tests.** Blok aanwezig → geen regel; blok ontbreekt, bestand ontbreekt → regel; stand `off` → geen regel; `components.toml` zonder `secret-scan` telt als `on`; `core.hooksPath` gezet → `COULD NOT CHECK`-regel ook al staat er een blok; onleesbare hook (`chmod 000`, sla over als root) → `COULD NOT CHECK`; gelinkte worktree met een blok in de gedeelde hook → geen regel; zonder git-repo → stil.
- [ ] **Stap 2: rood.** `go test ./internal/hooks/ -run LevelCheck` → FAIL.
- [ ] **Stap 3: implementeer.**
- [ ] **Stap 4: groen.**
- [ ] **Stap 5: commit** `feat(level-check): waarschuw als het secret-scan-blok ontbreekt (#618)`.

### Taak 8: Lighthouse zelf: e2e, CI, docs, opruimen

**Bestanden:**
- Rewrite: `e2e/prepushscan_test.go`
- Modify: `internal/canary/core_cases_test.go` (`addOrigin`), `internal/cli/checkpoint_scan.go` (alleen het verouderde commentaar op regel 77)
- Delete: `tools/hooks/` (beide bestanden)
- Modify: `.github/workflows/ci.yml` (commentaar bij job `secret-scan`; selectors `./internal/checkpointscan/... ./internal/cli/ ./internal/secretscan/...`), `internal/repopins/workflows_test.go` (gate-stappen alleen als het aantal verandert), `docs/levels.md`, `docs/secret-scan.md`
- Create: `changelog.d/<fragment>`
- Dogfood: `go run ./cmd/lighthouse init --upgrade --yes`, commit het resultaat.

**Interfaces:**
- Consumes: alles hierboven. `install` in de e2e-helpers draait `lighthouse init --yes --level standard` (een eerste init kiest `light`, waar `secret-scan` uit staat: `internal/initcmd/levels.go:20-25`) in plaats van `install.sh`, en controleert daarna dat het blok in `.git/hooks/pre-push` staat.

- [ ] **Stap 1: e2e herschrijven.** Behoud alle bestaande `TestPrePushScan*`-gevallen en de `.gitleaks.toml`-allowlisttests; ze draaien nu tegen het door `init` geïnstalleerde blok. Het geval "zonder `tools/hooks/`" wordt `TestPrePushScanWithoutLighthouseRefuses` (geen `lighthouse` op `PATH` en geen `.lighthouse/bin`). `TestPrePushScanWithoutGitleaksRefusesARealRemoteAndAllowsALocalPath` wordt `TestPrePushScanWithoutGitleaksRefusesEveryRemote` (ook een lokaal pad: `COULD NOT CHECK`). Nieuw: `TestPrePushScanOtherGitleaksVersionRefuses`; `TestPrePushScanOldBinaryWithoutSubcommandRefuses` (binary die `unknown command` met exit 1 geeft → `COULD NOT CHECK` met remedie, push geblokkeerd); `TestSecretScanInstallPutsTheScanBeforeEntireAndIsIdempotent` en `…WithoutAHookWritesOne` blijven, nu tegen `init`. Namen beginnen met `TestPrePushScan` of `TestSecretScan` zodat de CI-selector ze vangt. Zonder `LIGHTHOUSE_REQUIRE_GITLEAKS` overslaan bij ontbrekende of afwijkende gitleaks; mét de variabele rood. De fake gitleaks (`version` → `fake 1`) print nu `8.30.1`. Nieuw: `TestPrePushScanWorksFromPathsWithSpaces` (checkout én gekozen lighthouse-binary onder een pad met spaties).
  Canaries: `installRepo` (`internal/canary/harness_canary_test.go`) draait `init --level strict` en `addOrigin` pusht daarna door het blok; de CI-job `canary` heeft geen gitleaks. Laat `addOrigin` pushen met `git -c core.hooksPath=/dev/null push` (geen `--no-verify`; het blok is daar niet het onderwerp).
- [ ] **Stap 2: rood.** `go test -tags e2e -run 'TestPrePushScan|TestSecretScan' ./e2e/` → FAIL tot de helpers omgezet zijn; daarna PASS (met gitleaks 8.30.1 op PATH en `LIGHTHOUSE_REQUIRE_GITLEAKS=1` voor de echte canaries).
- [ ] **Stap 3: opruimen.** `git rm -r tools/hooks`; `grep -rn "tools/hooks" --exclude-dir=.git --exclude-dir=planning --exclude-dir=changelog.d .` mag alleen nog treffen: de legacy-markerconstante en bijbehorende tests in `internal/secretscan/` en de migratiezin in `docs/secret-scan.md`. Elke andere treffer (zoals het commentaar in `.github/workflows/ci.yml:100` en `internal/cli/checkpoint_scan.go:77`) werk je bij; verander de legacy-marker nooit.
- [ ] **Stap 4: CI, docs, changelog.** Selectors en commentaar in `ci.yml`; `docs/levels.md` rij `secret-scan` (light uit, standard/strict aan); `docs/secret-scan.md` beschrijft subcommando, blok, stand, pin, `level-check`-waarschuwing en hoe de pin op te hogen (één PR: constante plus `VERSION` en sha256 in `ci.yml`); fragment in `changelog.d/`.
- [ ] **Stap 5: dogfood.** `go run ./cmd/lighthouse init --upgrade --yes` → commit `.lighthouse/scripts/secret-scan-block.sh`, `components.toml`/manifest en wat het plan verder schrijft; een tweede run print `No changes.`.
- [ ] **Stap 6: volledige verificatie.** `go build ./... && go vet ./... && go test -race ./...`; `go test -tags e2e ./e2e/`; `go test -tags canary ./internal/canary/` met een `PATH` zonder gitleaks; `lighthouse imports check`; `[test_gate] command`.
- [ ] **Stap 7: commits** (atomair): `test(e2e): pre-push-scan tegen het geïnstalleerde blok (#618)`, `chore(secret-scan): verwijder tools/hooks (#618)`, `docs(secret-scan): pack-versie, standtabel en changelog (#618)`, `chore(dogfood): installeer secret-scan-component (#618)`.

---

## Zelfreview

- **Dekking spec:** subcommando en volgorde (T4), ref-routing (T2), pin plus CI-test (T1), config-terugval (T3), blok, markers, legacy-vervanging (T5), plan-verhouding, `hooksPath`, `uninstall`, zaaien (T6), component en levels (T5), `level-check` (T7), canaries, e2e, CI-selectors, docs, dogfood, changelog (T8).
- **Typeconsistentie:** `Upsert/Remove/Has`, `DefaultConfig`, `ConfigPath`, `Classify`, `CheckVersion` worden in latere taken met dezelfde namen gebruikt.
- **Open voor de bouwer (spec, *Aan de bouwer*):** pin woont in `internal/secretscan`; subcommando in `internal/cli` met pure delen in `internal/secretscan`; markers zoals in T5.
