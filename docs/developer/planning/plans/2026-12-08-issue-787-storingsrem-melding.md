# Een rem die door een storing dicht blijft valt op — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Een rem die langer dan `fault_alert_after` dicht staat door een ontbrekende meting verschijnt als melding in het blok *Controller* van `lighthouse serve` en in `lighthouse brake faults`; na herstel blijft één herstelmelding staan tot een mens haar markeert.

**Architecture:** Nieuw pakket `internal/brakefaults` over een nieuwe tabel `brake_faults` (`Record`, `Visible`, `MarkSeen`). De tick detecteert storingen uit `dispatch.Brake` en roept `Record` aan; CLI, server-endpoints en pagina zijn dunne lagen over `Visible` en `MarkSeen`, naar het voorbeeld van #579 (`runs.Unseen`/`MarkSeen`, `ScheduledFailures.tsx`).

**Tech Stack:** Go (cobra, huma, SQLite via `internal/store`), React + TanStack Query (`web/`), orval-gegenereerde client uit `web/openapi.json`.

**Spec:** [`../specs/2026-12-08-issue-787-storingsrem-melding-design.md`](../specs/2026-12-08-issue-787-storingsrem-melding-design.md)

## Global Constraints

- `internal/**` is Engels (`code_language = en`): vaste teksten, fouten, CLI-uitvoer, UI-tekst. Docs, plan, commits en changelog in het Nederlands.
- Storingen alleen: `usage` (`!UsageMeasured`, reden `b.UsageClosed()`), `memory` (`MemAvailableGiB == nil`, reden `memory: MemAvailable not measured`), `markers` per node-id (`Nodes[id].Unmeasured`, reden `markers not readable: <fout>`). Echte grenzen geven niets.
- Tijden in `time.RFC3339`, UTC (zelfde als `stamp` in `internal/runs`), zodat tekstvergelijking klopt.
- Stilvalvenster: vaste constante `StaleAfter = 15 * time.Minute`, los van de drempel.
- `host.toml` `[dispatch] fault_alert_after`: duur, standaard `"30m"`, geparsed met `setDuration`; nul of negatief geeft een fout die `dispatch.fault_alert_after` noemt. Serve leest hem bij opstarten, `lighthouse brake faults` bij elke aanroep.
- `Visible`: open en `now - started_at >= threshold`, of hersteld met `ended_at - started_at >= threshold` en `seen_at IS NULL`. Open rijen eerst, dan nieuwste `ended_at`. Lege lijst is een lege slice, nooit `nil`/`null`.
- `MarkSeen`: hersteld → alleen `seen_at`; open én `Stale` → `seen_at = now`, `ended_at = checked_at`, in één statement met de voorwaarde in de `WHERE`; open niet-`Stale` → `ErrStillOpen`; onbekend of al gemarkeerd → `ErrUnknown`. Bij een fout niets geschreven.
- Opruimen in `Record`: herstelde rijen met `ended_at` ouder dan 30 dagen die gemarkeerd zijn óf korter duurden dan de drempel. Een ongemarkeerde herstelde periode boven de drempel blijft.
- `lighthouse run` roept `Record` niet aan. Schrijffout in `Record`: één regel op errOut, tick rood (`errSilent`), rest van de tick gaat door.
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` én `lighthouse imports check`. Dit plan raakt `pack/` niet; `init --upgrade` is niet nodig.

## Review Focus

- Storing verdwijnt en komt binnen dezelfde tick-reeks terug na `MarkSeen` van een `Stale` rij: nieuwe periode, geen unieke-index-fout.
- Twee storingen tegelijk (usage én memory dicht): beide krijgen een rij, geen van beide wordt overgeslagen (Task 3).
- Node uit `host.toml` weggehaald terwijl zijn `markers`-rij open staat: gesloten mét `seen_at`, geen herstelmelding (Task 2).
- Drempel verlaagd na het schrijven: bestaande korte rij wordt bij lezen alsnog zichtbaar, `Record` ruimt niet te vroeg op (Task 2).
- Exact op de grens: `now - started_at == threshold` is zichtbaar; `now - checked_at == 15m` is `Stale` (Task 2).
- `POST /api/brake/seen` zonder body-`id`, met `id` 0 of met een id van een gewone open rij: 422/400, niets geschreven (Task 5).

---

### Task 1: De drempel in `host.toml`

**Files:**
- Modify: `internal/hostconfig/hostconfig.go` (struct `Dispatch` ~r.50, `DefaultDispatch` ~r.165, `rawDispatch` ~r.186, `loadDurations` ~r.321)
- Test: `internal/hostconfig/hostconfig_test.go` (of het bestaande testbestand met de `max_wait`-tests)
- Modify: bestaande verwachte `Dispatch`-literals die met de 30m-default rood worden: `TestLoadDispatchDefaults` en `TestLoadDispatchEverySection` (`hostconfig_test.go` ~r.48-67) en `internal/hostconfig/order_test.go` (~r.128-150: literal plus `loadOrder()` ~r.32 met `fault_alert_after`)

**Interfaces:**
- Produces: `Dispatch.FaultAlertAfter time.Duration`; `DefaultDispatch().FaultAlertAfter == 30*time.Minute`.

- [ ] **Step 1: Schrijf de falende tests** naast de bestaande `max_wait`-tests: `TestFaultAlertAfterDefault` (standaard `30m`), `TestFaultAlertAfterOwnValue` (`fault_alert_after = "10m"` → `10*time.Minute`), `TestFaultAlertAfterInvalid` (`"0s"`, `"-5m"` en `"soon"` geven elk een fout waarvan de tekst `dispatch.fault_alert_after` bevat).
- [ ] **Step 2: Run** `go test ./internal/hostconfig -run FaultAlertAfter` — verwacht FAIL (veld bestaat niet).
- [ ] **Step 3: Implementeer** het veld, de default, `FaultAlertAfter *string \`toml:"fault_alert_after"\`` in `rawDispatch` en de regel in `loadDurations`. Controleer of `setDuration` nul/negatief al weigert; zo niet, voeg die controle toe voor deze sleutel zonder het gedrag van `max_runtime`/`max_wait` te wijzigen.
- [ ] **Step 4: Run** `go test ./internal/hostconfig` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(hostconfig): fault_alert_after voor de storingsmelding van de rem (#787)`.

---

### Task 2: Opslag en kern in `internal/brakefaults`

**Files:**
- Create: `internal/store/migrations/0023_brake_faults.sql` (SQL uit spec §5.3, letterlijk)
- Create: `internal/brakefaults/brakefaults.go`
- Test: `internal/brakefaults/brakefaults_test.go`
- Modify: `internal/store/migrate_test.go` (versie 23, `brake_faults` in de tabellijst) en `internal/cli/tick_test.go` ~r.246 (`user_version` 22 → 23)
- `internal/brakefaults/brakefaults.go` begint met een `// Package brakefaults …`-pakketcommentaar (`architecture check` eist het)

**Interfaces:**
- Produces (package `brakefaults`):
  ```go
  const StaleAfter = 15 * time.Minute
  var ErrStillOpen = errors.New("brakefaults: fault is still open and the tick is running")
  var ErrUnknown = errors.New("brakefaults: unknown or already seen fault")

  type Detected struct{ Brake, Node, Reason string } // Brake: usage|memory|markers; Node alleen bij markers

  type Fault struct {
      ID        int64  `json:"id"`
      Brake     string `json:"brake"`
      Node      string `json:"node"`      // node-id, "" buiten markers
      NodeName  string `json:"node_name"` // naam uit host.toml, id als terugval, "" buiten markers
      Reason    string `json:"reason"`
      StartedAt string `json:"started_at"`
      CheckedAt string `json:"checked_at"`
      EndedAt   string `json:"ended_at"`  // "" als open
      Stale     bool   `json:"stale"`
  }

  func Record(ctx context.Context, db *sql.DB, found []Detected, nodes []string, threshold time.Duration, now time.Time) error
  func Visible(ctx context.Context, db *sql.DB, threshold time.Duration, names map[string]string, now time.Time) ([]Fault, error)
  func MarkSeen(ctx context.Context, db *sql.DB, id int64, now time.Time) error
  ```
  `nodes` = node-id's die nu in `Brake.Nodes` staan.

- [ ] **Step 1: Schrijf de falende tests** (tempdatabase via `store`, zoals `internal/runs` doet) met vaste `now`-waarden:
  - `TestRecordThreeTicksOneRow`: drie `Record` met dezelfde `Detected{usage}` → één rij, `started_at` van tick 1, `checked_at` van tick 3, `reason` van tick 3.
  - `TestRecordClosesOnRecovery`: tweede `Record` zonder storing → dezelfde rij heeft `ended_at = now`.
  - `TestRecordTwoBrakesAtOnce`: `usage` én `memory` in één aanroep → twee rijen.
  - `TestRecordPerNode`: `markers` met `Node:"n1"` en `Node:"n2"` → twee rijen; één weg → alleen die sluit.
  - `TestRecordRemovedNode`: open `markers`-rij voor `n1`, `nodes` zonder `n1` → `ended_at` en `seen_at` gezet, `Visible` toont niets.
  - `TestRecordCleanup`: gemarkeerde herstelde rij van 31 dagen oud en korte (< drempel) herstelde rij van 31 dagen oud verdwijnen; ongemarkeerde herstelde rij boven de drempel van 31 dagen oud blijft; herstelde rij van 29 dagen blijft.
  - `TestVisibleThreshold`: open rij van 29m59s → leeg; van 30m00s (grens) → één rij met `started_at` en `reason`.
  - `TestVisibleRecovered`: hersteld boven drempel → zichtbaar tot `MarkSeen`; hersteld onder drempel → nooit zichtbaar; lege uitkomst is `[]Fault{}` (niet `nil`).
  - `TestVisibleOrderAndNames`: open vóór hersteld, hersteld nieuwste `ended_at` eerst; `NodeName` uit `names`, met id als terugval.
  - `TestVisibleStale`: `now - checked_at` = 15m → `Stale`; 14m59s → niet.
  - `TestVisibleThresholdChange`: open rij van 10 min oud, geschreven bij drempel 30m (dus nog onzichtbaar), gelezen met drempel 5m → zichtbaar; 4 min oude rij met drempel 5m → niet zichtbaar (grens `>=`).
  - `TestMarkSeenRecovered`: zet `seen_at`, rij verdwijnt uit `Visible`; tweede aanroep → `ErrUnknown`.
  - `TestMarkSeenOpenNotStale`: `ErrStillOpen`, rij ongewijzigd. `TestMarkSeenUnknown`: id 999 → `ErrUnknown`.
  - `TestMarkSeenStaleThenReopen`: open `Stale` rij → `ended_at == checked_at`, `seen_at == now`; daarna `Record` met dezelfde storing → nieuwe rij met nieuwe `started_at`, geen fout van de unieke index.
- [ ] **Step 2: Run** `go test ./internal/brakefaults` — verwacht FAIL (pakket bestaat niet).
- [ ] **Step 3: Implementeer** migratie en pakket. `Record` in één transactie, per regel van spec §5.4; opruimen als laatste stap met de `threshold`. `MarkSeen` als één `UPDATE … WHERE id = ? AND seen_at IS NULL AND (ended_at IS NOT NULL OR checked_at <= <now-15m>)` met `ended_at = COALESCE(ended_at, checked_at)`; bij 0 geraakte rijen een tweede `SELECT` om `ErrStillOpen` van `ErrUnknown` te scheiden. Tijden als `now.UTC().Format(time.RFC3339)`.
- [ ] **Step 4: Run** `go test ./internal/brakefaults ./internal/store ./internal/cli -run 'TestTick|TestMigrate|Brake'` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(brakefaults): storingsperiodes van de rem vastleggen en tonen (#787)`.

---

### Task 3: De tick detecteert en schrijft

**Files:**
- Modify: `internal/cli/brake.go` (`hostFacts`, `readHostFacts`, `nodeSlots`)
- Modify: `internal/cli/tick.go` (direct na `readHostFacts`, ~r.243)
- Create: `internal/brakefaults/detect.go`
- Test: `internal/brakefaults/detect_test.go`, `internal/cli/tick_brakefaults_test.go`

**Interfaces:**
- Consumes: Task 2 `Detected`, `Record`; Task 1 `cfg.FaultAlertAfter`.
- Produces:
  ```go
  // in brakefaults
  func Detect(b dispatch.Brake, nodeReasons map[string]string) []Detected
  // in cli
  hostFacts.NodeFaults map[string]string // node-id → oneLine(fout), alleen nodes waarvan de markers niet lazen
  ```
  `Detect` leest elk veld apart (usage-storing sluit memory niet uit); de markers-reden is `"markers not readable: " + nodeReasons[id]`, de usage-reden is `b.UsageClosed()`.

- [ ] **Step 1: Schrijf de falende tests.** `detect_test.go`: `TestDetectUsage` (reden gelijk aan `b.UsageClosed()`, niet aan een vaste string), `TestDetectMemory`, `TestDetectMemoryWhileUsageClosed` (beide aanwezig), `TestDetectMarkersPerNode` (twee nodes `Unmeasured`, één niet), `TestDetectRealLimitsNothing` (sessie-pct boven grens, `MemAvailableGiB` onder minimum, volle slots → leeg). `TestReadHostFactsNodeFaults` (`brake_test.go`-opzet voor een onleesbare node: `facts.NodeFaults[id]` is de exacte `oneLine(fout)`), en `TestTickRecordsMarkersReason` (onleesbare node → opgeslagen `reason` is `markers not readable: <fout>` in `brake_faults`). `tick_brakefaults_test.go` (opzet van `tick_scheduled_test.go`): `TestTickRecordsUsageFault` (meter faalt → rij `usage` in `lighthouse.db`), `TestTickRecoveryClosesRow` (tweede tick met werkende meter → `ended_at`), `TestTickRecordErrorIsRed` (database-schrijffout of vooraf verwijderde tabel → één regel op errOut, `errSilent`, de rest van de tick draait nog), `TestRunDoesNotRecord` (`lighthouse run` laat `brake_faults` leeg bij een storing).
- [ ] **Step 2: Run** `go test ./internal/brakefaults ./internal/cli -run 'Detect|TickRecords|TickRecovery|TickRecordError|RunDoesNotRecord'` — verwacht FAIL.
- [ ] **Step 3: Implementeer** `Detect`; vul `hostFacts.NodeFaults` in `readHostFacts` uit `unread` (waar nu de errOut-regel staat); roep na `readHostFacts` in `tick()` `brakefaults.Record(ctx, st.DB, brakefaults.Detect(facts.Brake, facts.NodeFaults), nodeIDs, cfg.FaultAlertAfter, env.now())` aan, met `nodeIDs` uit `facts.Brake.Nodes`. Bij een fout: één regel op errOut, een `failed`-vlag die aan het eind `errSilent` geeft zoals `planFailed`, geen vroege return.
- [ ] **Step 4: Run** `go test ./internal/brakefaults ./internal/cli` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(tick): leg een storingsrem vast per tick (#787)`.

---

### Task 4: `lighthouse brake faults|seen`

**Files:**
- Create: `internal/cli/brakecmd.go` (`brake.go` bestaat al en bevat `readHostFacts`)
- Modify: `internal/cli/root.go` (~r.104, `AddCommand`)
- Modify: `internal/cli/brake.go`: hulpfunctie `nodeNames(cfg hostconfig.Dispatch) map[string]string` (node-id → naam), naast `nodeSlots`
- Test: `internal/cli/brakecmd_test.go`

**Interfaces:**
- Consumes: Task 2 `Visible`, `MarkSeen`, `Fault`, `ErrStillOpen`, `ErrUnknown`; Task 1 `FaultAlertAfter`.
- Produces: `func newBrakeCommand(env scheduledEnv-achtig) *cobra.Command` met subcommando's `faults [--db <pad>] [--json]` en `seen [--db <pad>] <id>`; `--db` standaard `store.DefaultPath`. Volg `newScheduledCommand` (`internal/cli/scheduled.go`) voor env-injectie, `usageErr` en `exitError`.

Uitvoer (Engels, letterlijk uit spec §5.7):
- open: `<id> <brake>[ <node-naam>]: closed since <started_at>, last checked <checked_at>: <reason>`; met `Stale` achtervoegsel `; tick stalled`
- hersteld: `<id> <brake>[ <node-naam>]: recovered at <ended_at> after <duur>: <reason>`
- leeg: `no brake faults`; exit 0.

- [ ] **Step 1: Schrijf de falende tests**: `TestBrakeFaultsLines` (open, open-stale met `; tick stalled`, hersteld, met en zonder node), `TestBrakeFaultsEmpty` (`no brake faults`, exit 0), `TestBrakeFaultsJSON` (`--json` geeft een array, `[]` als leeg), `TestBrakeFaultsUsesConfigThreshold` (host.toml met `fault_alert_after = "1h"`: rij van 40m niet zichtbaar), `TestBrakeSeenRecovered` (exit 0, daarna weg uit `faults`), `TestBrakeSeenStillOpen` (exit 1, stderr noemt de reden, `seen_at` blijft NULL), `TestBrakeSeenUnknownAndBadArgs` (onbekend id exit 1; geen of niet-numeriek argument is een gebruiksfout).
- [ ] **Step 2: Run** `go test ./internal/cli -run 'BrakeFaults|BrakeSeen'` — verwacht FAIL.
- [ ] **Step 3: Implementeer** het commando en registreer het in `root.go`.
- [ ] **Step 4: Run** `go test ./internal/cli` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(cli): lighthouse brake faults en seen (#787)`.

---

### Task 5: API en serve-bedrading

**Files:**
- Create: `internal/server/brake.go`
- Modify: `internal/server/server.go` (`Deps` naast r.50-54; registratie naast r.88)
- Modify: `internal/cli/serve.go` (`Deps`-invulling naast r.259-263)
- Modify: `web/openapi.json` (via `-update`), `web/src/api/**` (via `npm run gen`)
- Test: `internal/server/brake_test.go`, `internal/cli/serve_test.go`

**Interfaces:**
- Consumes: Task 2 `Fault`, `ErrStillOpen`, `ErrUnknown`; Task 4 `nodeNames`.
- Produces:
  ```go
  // server.Deps
  BrakeFaults    func(context.Context) ([]brakefaults.Fault, error)
  MarkBrakeFault func(ctx context.Context, id int64) ([]brakefaults.Fault, error)
  // JSON: {"faults": [...]}, nooit null
  // GET /api/brake/faults        operation get-brake-faults
  // POST /api/brake/seen {"id":n} operation post-brake-seen, Errors 403,415,422,500
  ```
  `registerBrake` volgt `registerScheduled` (`internal/server/scheduled.go`); de POST gebruikt dezelfde `Resolve` met `jsonSameOrigin`. `nil` in beide Deps-velden laat de endpoints weg.

- [ ] **Step 1: Schrijf de falende tests** (stijl `internal/server/scheduled_test.go`): `TestBrakeFaultsGet` (lijst, `[]` bij leeg), `TestBrakeSeenOK` (antwoord is de nieuwe lijst), `TestBrakeSeenRefusals` (415 bij niet-JSON, 403 bij vreemde `Origin`, 422 bij `ErrStillOpen` en `ErrUnknown`, 4xx bij ontbrekende `id`/`id: 0`, 500 bij een andere fout; de mark-functie wordt bij de weringen niet aangeroepen), `TestBrakeEndpointsAbsentWithoutDeps`. In `serve_test.go`: `TestServeBrakeFaultsUsesConfigThreshold` (via `newServeCommand` met een `host.toml` met eigen `fault_alert_after`; de drempel komt als extra parameter van `serve(...)` of veld van `RunsMeta`, kies één en noem het in de commit) en `TestServeBrakeSeenMarksRow` (zoals `serve_test.go` ~r.1275-1297: echte rij in SQLite, POST `/api/brake/seen`, antwoord is de lege lijst, `seen_at` gezet in de database).
- [ ] **Step 2: Run** `go test ./internal/server ./internal/cli -run 'Brake'` — verwacht FAIL.
- [ ] **Step 3: Implementeer** server en serve-bedrading; serve geeft de drempel (opstart-waarde) en `nodeNames(cfg)` mee.
- [ ] **Step 4: Regenereer** `go test ./internal/server -run TestOpenAPISnapshot -update`, dan `cd web && npm ci && npm run gen` (`web/node_modules` ontbreekt in een verse worktree; `orval` komt uit de gelockte dependencies). Draai daarna `go test ./internal/server` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(server): GET/POST brake faults (#787)`.

---

### Task 6: De pagina

**Files:**
- Create: `web/src/components/BrakeFaults.tsx`
- Modify: `web/src/lib/api.ts` (`fetchBrakeFaults`, `markBrakeFaultSeen`, naast r.93-103), `web/src/lib/queries.ts` (`useBrakeFaults`, `useMarkBrakeFaultSeen`, naast r.70-85), `web/src/components/ControllerSection.tsx` (het blok rendert `{children}`; de kinderen staan in `web/src/App.tsx` r.24-34 met `ScheduledFailures` als laatste: zet `<BrakeFaults />` als eerste kind in `App.tsx` vóór `<Summary />`, spec §5.8 *bovenaan het blok*; neem `App.tsx` mee in Files)
- Test: `web/src/components/BrakeFaults.test.tsx`

**Interfaces:**
- Consumes: gegenereerde `getBrakeFaults`/`postBrakeSeen` en het `Fault`-type uit Task 5.
- Produces: `export function BrakeFaults(): JSX.Element | null`; gebouwd zoals `ScheduledFailures.tsx` (`Panel`, titel `Brake faults`, `id="brake-faults"`, rendert `null` bij laden/leeg zonder fout).

Rijen (Engels): open: `<brake>[ on <node_name>] closed since <started_at> (<duur>)`, reden, `last checked <checked_at>`, géén knop; open én `stale`: `tick stalled` plus knop *Mark seen*. Hersteld: `<brake> recovered at <ended_at> after <duur>`, reden, knop *Mark seen*. De duurweergave kiest de bouwer; houd hem in een kleine pure functie die los getest wordt.

- [ ] **Step 1: Schrijf de falende vitest** (stijl van de `ScheduledFailures`-tests in `lists.test.tsx`): `open row has no button`, `stale open row shows "tick stalled" and a Mark seen button`, `recovered row shows "recovered at" and a Mark seen button`, `empty list renders nothing`, `Mark seen posts the id of the row`, `mark error is shown in an alert`, plus de duurfunctie op 59 s, 5 min, 2 u 3 min en > 1 dag.
- [ ] **Step 2: Run** `cd web && npx vitest run src/components/BrakeFaults.test.tsx` — verwacht FAIL.
- [ ] **Step 3: Implementeer** component, api-functies en queries (de mutatie vervangt de querycache door het antwoord, zoals `useMarkScheduledSeen`); zet hem bovenaan in `ControllerSection`. Pas `ControllerSection.test.tsx` aan als die de volgorde of een mock van de queries vastlegt.
- [ ] **Step 4: Run** `cd web && npm run lint && npm run typecheck && npm test` — verwacht PASS.
- [ ] **Step 5: Commit** `feat(web): Brake faults in het blok Controller (#787)`.

---

### Task 7: Documentatie en changelog

**Files:**
- Modify: `docs/tick.md` (alinea bij de rem; `[dispatch]`-blok bij r.1405 met `fault_alert_after = "30m"`)
- Modify: `docs/architecture/dispatcher.md` (`packages:` r.4-16 + gegenereerde tabel), `docs/architecture/server.md` (*Writing*)
- Create: `changelog.d/<naam>.md` (formaat: front matter `type: added`, daarna één Engelse zin zoals de bestaande fragmenten)

- [ ] **Step 1: Schrijf `docs/tick.md`**: welke storingen een melding geven (§5.1-tabel), de drempel en dat serve na een wijziging herstart, open versus hersteld, dat alleen markeren een melding weghaalt (`lighthouse brake seen <id>` en de knop *Mark seen*), dat een open periode alleen te markeren is als de tick stilviel (15 minuten), en de waarschuwing dat een oudere binary `dispatch.fault_alert_after: unknown key` geeft (zoals bij `transcript_url`).
- [ ] **Step 2: Architectuurdocs**: voeg `internal/brakefaults` toe aan `packages:` van `dispatcher.md`, regenereer de tabel met `go run ./cmd/lighthouse architecture generate` en pas `server.md` aan.
- [ ] **Step 3: Changelog-fragment** `type: added`.
- [ ] **Step 4: Verifieer** `go run ./cmd/lighthouse architecture check`, de md-link-check en `go test ./... ` voor de docs-/architectuurtests — verwacht PASS.
- [ ] **Step 5: Commit** `docs(tick): melding bij een storingsrem die lang dicht blijft (#787)`.

---

## Self-review

- **Spec-dekking:** §5.1 → T3 (Detect), §5.2 → T3 (`UsageClosed`-test), §5.3/5.4/5.6 → T2, §5.5 → T1, §5.7 → T4, §5.8 → T5+T6, §5.9 → T7; AC2-4 en besluit 5 → T2/T1; per-storing- en POST-/exitcodetests → T3/T4/T5; vitest → T6.
- **Typeconsistentie:** `Detected`, `Fault`, `Record`, `Visible`, `MarkSeen`, `ErrStillOpen`, `ErrUnknown`, `StaleAfter`, `nodeNames`, `FaultAlertAfter` worden overal met dezelfde naam gebruikt.
- **Open voor de bouwer (spec §7):** volgorde t.o.v. #786 (raken beide `brake.go`: wie laatst merget voegt `main` in), de vorm van de duurweergave.
