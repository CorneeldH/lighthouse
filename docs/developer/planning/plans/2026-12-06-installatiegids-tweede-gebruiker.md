# Installatiegids tweede gebruiker — implementatieplan (#252)

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Beide installatiegidsen beschrijven drie opzetten (Linux-server, Windows-laptop, zonder
Tailscale/kenn-forge/dispatcher) en de binary woont overal in `~/.local/bin`.

**Architecture:** Alleen docs, units en Go-doc-pins. Geen wijziging in `internal/` buiten
`internal/repopins/` (een testpakket), geen wijziging in `pack/`: geen dogfood-upgrade. Eén PR,
vier atomaire commits.

**Tech Stack:** Markdown, systemd-units, launchd-plist, HTML, Go-tests in `internal/repopins`.

**Spec:** [2026-12-06-installatiegids-tweede-gebruiker-design.md](../specs/2026-12-06-installatiegids-tweede-gebruiker-design.md)
(bouwt op [M3-spec §5 en §7](../specs/2026-11-07-m3-tweede-omgeving-design.md)).

## Global Constraints

- De gidsen zijn Engels; commitberichten en PR zijn Nederlands. Het changelog-fragment is Engels
  (`docs/releasing.md`: "in English").
- `e2e/` heeft overal `//go:build e2e`: elke e2e-run is `go test -tags e2e …`. `go test ./...` slaat
  het pakket stil over.
- `TestAgentGuideInitFlagsExist` (`internal/repopins/docs_test.go`) leest elke `--vlag` in de
  agentgids buiten `## Install the binary` en `## History` als `init`-vlag. Zet in de agentgids
  daarom geen commando's met `--`-opties (`winget install --id`, `dpkg --print-architecture`);
  verwijs naar `getting-started.md#install-the-core-tools`.
- De map voor een gedownloade binary is `~/.local/bin` (in units `%h/.local/bin`).
- `go install` landt in `$(go env GOPATH)/bin`; `docs/install.md` noemt `GOBIN=~/.local/bin`
  voor wie één map wil.
- Lighthouse zelf heeft geen Python nodig. Python ≥ 3.11 en `uv` staan er alleen voor het pakket
  `python`, minimaal: één regel.
- Deze kopanchors blijven bestaan, want er wordt van buiten naar gelinkt: `#requirements`,
  `#install`, `#windows`, `#run-lighthouse-init`, `#a-hosttoml-without-tailscale`,
  `#configure-lighthousetoml`, `#where-the-worktrees-live`, `#your-first-issue` in
  `docs/getting-started.md`; `#install-the-binary` in de agentgids. De kop
  `A host.toml without Tailscale` staat letterlijk in `internal/initcmd/host.go:84`: de tekst
  blijft gelijk, alleen het niveau mag veranderen.
- `.md`-links relatief en naar een bestaand doel (`md-link-check`).
- Raak `ci/changelog/testdata/**` niet aan.
- Een PATH-regel die zowel `.local/bin` als `go/bin` noemt (crontab in `docs/install.md:698`,
  `docs/tick.md:1184`, `Environment=PATH` in units) blijft zoals hij is: die vindt de binary
  op beide plekken.

## Review Focus

1. **Een gebruiker die al met `~/go/bin/lighthouse` draait** en de nieuwe unit ophaalt: de unit
   vindt niets meer. `docs/install.md` zegt bij de unit wat je dan doet (binary verplaatsen of
   `ExecStart` aanpassen). Pin: Task 1, `TestInstallSaysWhatAnOldGoBinUserDoes`.
2. **`self-update` onder `ProtectHome=read-only`**: `ReadWritePaths` en `ExecStart` in
   `lighthouse-upgrade.service` moeten dezelfde map noemen. Pin: Task 1,
   `TestUpgradeUnitWritesWhereItRuns`.
3. **Een gebroken anker** na het verplaatsen van `### Windows` of de host.toml-sectie. Pin:
   Task 2, `TestGettingStartedKeepsLinkedAnchors`.
4. **Een Windows-gebruiker zonder Git for Windows** die de native route kiest: de Windows-sectie
   blijft zeggen dat de hooks dan niets tegenhouden. Bestaande tekst; Task 2 houdt hem.
5. **Een tweede gebruiker die `host.toml` schrijft vóór de upgrade** van een repo met een oude
   pack. De waarschuwing blijft staan, maar zonder `config.py`. Task 2, stap 4.

---

### Task 1: één map voor de binary — `~/.local/bin`

**Files:**
- Modify: `deploy/systemd/lighthouse.service` (commentaar :26, :35; `ExecStart` :43)
- Modify: `deploy/systemd/lighthouse-upgrade.service` (commentaar :10, :29; `ExecStart` :38; `ReadWritePaths` :41)
- Modify: `deploy/systemd/lighthouse-tick.service` (commentaar :27, :31, :37; `ExecStart` :47; PATH :46 blijft)
- Modify: `deploy/launchd/com.lighthouse.serve.plist:21` → `/Users/USERNAME/.local/bin/lighthouse`
- Modify: `docs/install.md` (:30, :38, :54, :73, :125, :166-167)
- Modify: `docs/getting-started.md:72-73` (de `go install`-zin)
- Modify: `docs/site/install.html:115-117` (niet blind vervangen: `go install` schrijft echt naar `~/go/bin`; geef dezelfde formulering als `install.md` :54: `$(go env GOPATH)/bin`, meestal `~/go/bin`, en `GOBIN=~/.local/bin` voor één map)
- Modify: `docs/triage.md:205-206, :229`; `docs/secret-scan.md:188-190, :217, :222` (`ExecStart` en de tekst "zoals install.md"; PATH-regels blijven)
- Test: `internal/repopins/binarydir_test.go` (nieuw)

**Interfaces:**
- Consumes: `read(t, parts ...string) string` uit `internal/repopins` (bestaande helper).
- Produces: niets voor latere taken.

- [ ] **Step 1: Schrijf de falende tests** in `internal/repopins/binarydir_test.go`, package
  gelijk aan `docs_test.go`. Elke test krijgt het commentaar "A production change that fails
  this test: …", zoals de buren.
  - `TestNoGoBinBinaryInDocsOrUnits`: voor elk bestand in deze lijst, `strings.Contains(text,
    "go/bin/lighthouse")` is false: `deploy/systemd/lighthouse.service`,
    `deploy/systemd/lighthouse-upgrade.service`, `deploy/systemd/lighthouse-tick.service`,
    `deploy/launchd/com.lighthouse.serve.plist`, `docs/install.md`, `docs/triage.md`,
    `docs/secret-scan.md`, `docs/site/install.html`, `docs/getting-started.md`.
  - `TestUpgradeUnitWritesWhereItRuns`: `lighthouse-upgrade.service` bevat
    `ExecStart=%h/.local/bin/lighthouse self-update` en `ReadWritePaths=%h/.local/bin`.
  - `TestInstallNamesGoInstallDirSeparately`: `section(t, read(t,"docs","install.md"), "Install
    with Go")` bevat `$(go env GOPATH)/bin` en `GOBIN=~/.local/bin`.
  - `TestInstallSaysWhatAnOldGoBinUserDoes`: `section(…, "Run it as a user service")` bevat
    `~/go/bin` en `~/.local/bin` (de overstapzin uit stap 3).

- [ ] **Step 2: Draai ze en zie ze falen**

  Run: `go test ./internal/repopins/ -run 'NoGoBin|UpgradeUnit|GoInstallDir|OldGoBin' -v`
  Expected: FAIL op alle vier.

- [ ] **Step 3: Pas de bestanden aan.** Vervang `~/go/bin` en `%h/go/bin` door `~/.local/bin` en
  `%h/.local/bin` op de regels hierboven. In `docs/install.md`:
  - :54 "Install with Go": `go install` zet de binary in `$(go env GOPATH)/bin` (meestal
    `~/go/bin`); wie één map wil, zet `GOBIN=~/.local/bin` voor het commando.
  - Bij "Build from a clone" (:62-67): `GOBIN=~/.local/bin go install ./cmd/lighthouse`.
  - :73: "All routes write `~/.local/bin/lighthouse` (with `GOBIN` set for `go install`)".
  - Bij "Run it as a user service" (:125) één zin: "Installed into `~/go/bin` before, or fetching
    a unit from an older release tag (those still say `~/go/bin`)? Move the binary to
    `~/.local/bin`, or edit `ExecStart` (and `ReadWritePaths` in the upgrade unit)."
  - :166-167: de symlinkregel noemt `~/.local/bin`.
  - `docs/getting-started.md:72-73`: dezelfde `go install`-zin als in `install.md`, kort.

- [ ] **Step 4: Draai de tests**

  Run: `go test ./internal/repopins/ ./ci/domains/ -v -run 'NoGoBin|UpgradeUnit|GoInstallDir|OldGoBin|Domain|GettingStarted' && go test -tags e2e -run TestConfigExampleLoads ./e2e/ && node --test "docs/site/test/*.test.mjs"`
  Expected: PASS.

- [ ] **Step 5: Commit**

  ```bash
  git add deploy/ docs/install.md docs/getting-started.md docs/site/install.html docs/triage.md docs/secret-scan.md internal/repopins/binarydir_test.go
  git commit -m "fix(docs): één map voor de binary, ~/.local/bin (#252)"
  ```

### Task 2: getting-started — vereisten per OS en "Your setup"

**Files:**
- Modify: `docs/getting-started.md` (Requirements :9-36, `### Windows` :78-92, `## A host.toml without Tailscale` :200-222)
- Test: `internal/repopins/docs_test.go` (twee nieuwe tests)

**Interfaces:**
- Consumes: `section(t, doc, title string) string`, `gettingStarted(t)`.
- Produces: de kop `## Your setup` met de subkoppen `### Linux server`, `### Windows`,
  `### Without Tailscale, kenn-forge or dispatcher`; Task 3 linkt ernaar als
  `getting-started.md#your-setup`.

- [ ] **Step 1: Schrijf de falende tests** in `docs_test.go`:
  - `TestGettingStartedHasYourSetup`: `section(t, gettingStarted(t), "Your setup")` bevat de
    drie subkoppen hierboven, `SSH`, `VS Code Remote`, `WSL`, `Git Bash`,
    `host-assumptions.md`, `works without a `host.toml`` (met backticks, zoals de bestaande zin; hoofdletterongevoelig mag), en
    `gate_slots`.
  - `TestGettingStartedKeepsLinkedAnchors`: de kopteksten `Requirements`, `Install`, `Windows`,
    `Run lighthouse init`, `A host.toml without Tailscale`, `Configure lighthouse.toml`,
    `Where the worktrees live` en `Your first issue` staan elk als kop (`^#{2,4} <tekst>$`,
    multiline regex).
  - `TestGettingStartedInstallCommandsPerOS`: `section(…, "Requirements")` bevat `apt`, `brew`
    en `winget`, en `uv python install 3.11`.

- [ ] **Step 2: Draai ze en zie ze falen**

  Run: `go test ./internal/repopins/ -run 'YourSetup|LinkedAnchors|PerOS' -v`
  Expected: `YourSetup` en `PerOS` FAIL; `LinkedAnchors` PASS (die pint wat er al staat).

- [ ] **Step 3: Requirements.** Onder de tabel een blok `### Install the core tools` met één
  codeblok per OS voor `git`, `gh` en `jq`:
  - Debian/Ubuntu: `apt`, met `gh` uit de officiële apt-bron van GitHub CLI (de versie van de
    distributie is vaak te oud);
  - Fedora: `dnf install git gh jq`;
  - macOS: `brew install git gh jq`;
  - Windows: `winget install --id Git.Git`, `GitHub.cli`, `jqlang.jq`.

  Daarna één regel: "Only for the `python` package: install `uv`, then `uv python install
  3.11`." Met de link naar de install-pagina van `uv`. Andere pakketten: "see the table".
  Haal de exacte apt-bronregels van `gh` uit de officiële installatiedocs van GitHub CLI; verzin
  ze niet.

- [ ] **Step 4: Your setup.** Nieuwe `## Your setup` direct na `## Run lighthouse init` (vóór
  `## Remove lighthouse`). Eén zin vooraf: het pad hierboven geldt overal, hieronder staat alleen
  wat afwijkt. Daarna drie subsecties:
  - `### Linux server`: Claude Code draait op de server; installeer daar binary, tools en Claude
    Code; werk via SSH of VS Code Remote (Remote - SSH); de hooks draaien op de server. Link naar
    `host-assumptions.md` (relatief vanuit `docs/`).
  - `### Windows`: verplaats de bestaande sectie (:78-92) hierheen, kop ongewijzigd. Drie routes
    in deze volgorde, elk één alinea: native in Git Bash (bestaande tekst), WSL (bestaande
    tekst), en "Claude Code on your Linux server": open de server via SSH of VS Code Remote en
    volg `### Linux server`; op de laptop is dan niets van lighthouse nodig.
  - `### Without Tailscale, kenn-forge or dispatcher`: de keten werkt zonder Tailscale,
    kenn-forge, dispatcher en zonder `host.toml`; `init` meldt `host.toml not proposed` en gaat
    door. Geen `lighthouse serve` of `tick` nodig voor de handmatige keten. Daarna de bestaande
    `## A host.toml without Tailscale` als `#### A host.toml without Tailscale` (tekst van de kop
    gelijk). Pas de compatibiliteitsalinea aan: zonder `config.py`. Lees eerst
    `internal/config/host.go:89-94`: de Go-lezer accepteert een ontbrekende `tailscale_ip`. De
    waarschuwing wordt: "Run `lighthouse init --upgrade` in every repository on this host first;
    a repository on an older pack may still reject a `host.toml` without `tailscale_ip`, and then
    its test gate blocks every commit." Het voorbeeld houdt `gate_slots` en
    `gate_min_mem_available_gb`; de zin over `gate_slice` en de link naar `test-gate.md` blijven.

- [ ] **Step 5: Draai de tests**

  Run: `go test ./internal/repopins/ && go test -tags e2e -run TestConfigExampleLoads ./e2e/ && node --test "docs/site/test/*.test.mjs"`
  Expected: PASS.

- [ ] **Step 6: Commit**

  ```bash
  git add docs/getting-started.md internal/repopins/docs_test.go
  git commit -m "docs(getting-started): vereisten per OS en een sectie per opzet (#252)"
  ```

### Task 3: agentgids — opzet herkennen en `docs/install.md:233`

**Files:**
- Modify: `docs/site/agents/install.md` (Look first :37-56, Choices :73-93, na Install the binary :104-182)
- Modify: `docs/install.md:233-235`
- Test: `internal/repopins/docs_test.go`

**Interfaces:**
- Consumes: `agentSection(t, title string) string`; het anker `getting-started.md#your-setup`
  uit Task 2.
- Produces: de kop `## Your setup` in de agentgids.

- [ ] **Step 1: Schrijf de falende tests:**
  - `TestAgentGuideHasYourSetup`: `agentSection(t, "Your setup")` bevat `Linux server`,
    `Windows`, `SSH`, `VS Code Remote`, `WSL`, `Tailscale`, `host.toml`, `host-assumptions.md`
    en `apt`, `brew`, `winget`.
  - `TestInstallNoLongerCallsWindowsUnproven`: `read(t,"docs","install.md")` bevat niet
    `not proven yet`.
  - `TestAgentGuideLabelsRoute`: `agentSection(t, "Choices")` bevat `--labels` en
    `--create-labels`, en `agentSection(t, "Run lighthouse init")` bevat `printf 'y\n'`. (Pint
    het AC van #95; `TestAgentGuideInitFlagsExist` toetst al dat de vlaggen bestaan.)

- [ ] **Step 2: Draai ze en zie ze falen**

  Run: `go test ./internal/repopins/ -run 'AgentGuideHasYourSetup|WindowsUnproven|LabelsRoute' -v`
  Expected: de eerste twee FAIL; `LabelsRoute` PASS.

- [ ] **Step 3: Agentgids.** Nieuwe `## Your setup` direct na `## Install the binary`, vóór
  `## History`, in de imperatieve agenttoon van de gids:
  - Herken de opzet uit "Look first" stap 1: `Linux` via SSH (`$SSH_CONNECTION` gezet) is een
    server; `MINGW64_NT` is native Windows; `Linux` met `microsoft` in `/proc/version` is WSL.
  - Linux server: installeer daar; de hooks draaien op de server.
  - Windows: native, WSL, of verwijs de gebruiker naar SSH/VS Code Remote naar de server; dan
    installeer je op de server, niet op de laptop.
  - Zonder Tailscale, kenn-forge of dispatcher: niets extra's; `init` meldt
    `host.toml not proposed` en gaat door; schrijf geen `host.toml` zelf, verwijs naar
    `getting-started.md#a-hosttoml-without-tailscale` (volledige GitHub-URL, zoals de andere
    links in deze gids).
  - Ontbrekende tools: noem per OS alleen de pakketbeheerder (`apt`, `brew`, `winget`) en verwijs
    voor de commando's naar `getting-started.md#install-the-core-tools` (volledige URL); kopieer
    geen commando met `--`-opties (zie Global Constraints); in "Choices" rij 2 verwijs je daarnaar in plaats van "name the install
    command". Installeer niets zonder akkoord (bestaande grondregel).
  - Link naar `host-assumptions.md` als volledige GitHub-URL.
  - Volgorde: de bestaande volgorde-alinea in `## Choices` (:75-79) zegt dat de binary voor de
    andere keuzes komt. Voeg daar toe dat de agent eerst `Your setup` leest om te bepalen of deze
    machine de machine is waar lighthouse hoort (de Windows-laptop met Claude Code op de server:
    niet), en pas dan de binary installeert.

  Loop de labelroute (keuze 9/9a, stap 4) na tegen `go run ./cmd/lighthouse init --help`: de
  vlagnamen en de ene `y` moeten kloppen. Wijkt er iets af, pas de gids aan.

- [ ] **Step 4: `docs/install.md:233-235`.** Vervang de twee zinnen over "not proven yet" door:
  "Git Bash matters only on Windows; see `[getting-started.md](getting-started.md#windows)` for
  the three Windows routes." (de link zonder backticks in `install.md`).

- [ ] **Step 5: Draai de tests**

  Run: `go test ./internal/repopins/ && node --test "docs/site/test/*.test.mjs"`
  Expected: PASS.

- [ ] **Step 6: Commit**

  ```bash
  git add docs/site/agents/install.md docs/install.md internal/repopins/docs_test.go
  git commit -m "docs(agents): opzet herkennen in de agentgids, Windows-route bewezen (#252)"
  ```

### Task 4: changelog en eindcontrole

**Files:**
- Create: `changelog.d/issue-252-installatiegids.md`

- [ ] **Step 1: Fragment.** Front matter `type: changed` (geldig volgens
  `ci/changelog/changelog.go:19`). Inhoud in het Engels,
  twee zinnen: de gidsen beschrijven drie opzetten en de binary staat overal in `~/.local/bin`;
  wie de systemd-units al gebruikt met `~/go/bin`, verplaatst de binary of past `ExecStart` aan.
  Plus de compatibiliteitszin: eerst `lighthouse init --upgrade` in elke repo op de host, pas
  daarna een `host.toml` zonder `tailscale_ip`. Eindig met `(#252)`.

- [ ] **Step 2: Volledige gate**

  Run: `lighthouse imports check && go test -race ./... && go test -tags e2e ./e2e/ && node --test "docs/site/test/*.test.mjs"`
  Expected: PASS, en `lighthouse imports check` zonder bevinding.

- [ ] **Step 3: Restcontrole map**

  Run: `git grep -n 'go/bin' -- docs deploy ':!docs/developer/planning' ':!ci/changelog/testdata'`
  Expected: alleen PATH-regels die beide mappen noemen, de `go install`-uitleg met
  `$(go env GOPATH)/bin`, de migratiezin met `~/go/bin` uit Task 1, en `/usr/local/go/bin` in
  `docs/install.md` (waar de Go-distributie `go` zet). Geen `go/bin/lighthouse`.

- [ ] **Step 4: Commit**

  ```bash
  git add changelog.d/issue-252-installatiegids.md
  git commit -m "docs(changelog): fragment voor de installatiegids (#252)"
  ```
