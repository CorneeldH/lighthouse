# Mislukte usage-meting zichtbaar — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Doel:** een mislukte Claude-usage-meting is te zien in `GET /api/usage`, op het dashboard en in de defer-reden van tick en triage: met de fout en sinds wanneer.

**Architectuur:** `Meter.Refresh` schrijft bij `Failed` een foutbestand naast de cache (`usage-window.failure.json`) en wist het bij `Refreshed`. Bij een parse-fout bewaart hij ook de ruwe envelope. De cache zelf (`usage-window.json`, schema 1) blijft ongewijzigd. Eén functie, `Failure.Describe`, maakt de tekst `since 16:05: <fout>`. `Reporter` (API) en `dispatch.Brake.UsageClosed` (tick en triage) gebruiken allebei die tekst, zodat UI en tick dezelfde woorden tonen.

**Tech Stack:** Go (`internal/usage`, `internal/dispatch`, `internal/cli`), React/TypeScript (`web/`), vitest.

**Spec:** issue [#786](https://github.com/CorneeldH/lighthouse/issues/786). Er is geen apart spec-document, want de AC leggen het HOE vast.

## Global Constraints

- Code, namen en commentaar in het Engels. Docs en dit plan in het Nederlands.
- De cache `usage-window.json` en haar schema (`schemaVersion = 1`) blijven ongewijzigd. Het foutbestand staat er los naast.
- Elke write gaat via het bestaande `writeAtomic` (temp + rename).
- Faalt het vastleggen van de fout of de envelope, dan verandert de uitkomst van `Refresh` niet. Die fout wordt weggegooid, op dezelfde manier als `PruneAlarm` in `Tick`.
- De defer-tekst zonder bekende fout blijft precies `usage: not measured`. De golden `internal/dispatch/testdata/decide/brake-usage-not-measured.json` blijft ongewijzigd.
- Het Go-type `WindowReport` wijzigt niet. `reason` bestaat al (`omitempty`), dus de gegenereerde TS-types in `web/src/api/` hoeven niet opnieuw gegenereerd te worden.
- Voor elke commit: `lighthouse imports check`. De commit-test-gate draait `[test_gate] command`.

## Review Focus

1. **Twee keer achter elkaar mislukt:** `since` blijft op de eerste mislukking staan; alleen `at` en `error` schuiven op. Test: `TestRefreshFailureKeepsSince` (taak 1).
2. **Een panic in `RunUsage`:** die wordt ook als fout vastgelegd. De vastleg-defer vangt de panic zelf op, zet `Failed` en legt daarna vast. Test: geval `run panics` in `TestRefreshRecordsFailure` (taak 1).
3. **Een lange of meerregelige fout** maakt de defer-regel of de badge kapot. Daarom kapt `writeFailure` af op de eerste regel en maximaal 300 bytes. Test: `TestWriteFailureTrimsError` (taak 1).
4. **Een mislukking van gisteren:** `since 16:05` zegt dan niet welke dag. `Describe` zet de weekdag ervoor als de lokale datum verschilt (`do 16:05`). Test: `TestFailureDescribe` (taak 1).
5. **Vastlegging onder de lock:** de defer staat direct na `defer unlock()`, zodat een concurrent geslaagde meting niet door een late schrijf wordt overschreven (code-structuur; de race is niet deterministisch te testen).
6. **Een `Busy`, `Fresh` of `Idle` uitkomst** raakt het foutbestand niet: die wist niets en legt niets vast. Test: `TestRefreshBusyKeepsFailure` (taak 1).

---

### Taak 1: foutbestand en ruwe envelope in de meter

**Bestanden:**
- Nieuw: `internal/usage/failure.go`
- Wijzigen: `internal/usage/meter.go` (`Refresh`, nieuwe methode `Failure`)
- Test nieuw: `internal/usage/failure_test.go`
- Test wijzigen: `internal/usage/state_test.go` (`TestPathsFiles`), `internal/usage/meter_test.go`

**Interfaces:**
- Produceert:
  - `func (p Paths) Failure() string` → `filepath.Join(p.Dir, "usage-window.failure.json")`
  - `func (p Paths) FailedEnvelope() string` → `filepath.Join(p.Dir, "usage-window.failed-envelope.json")`
  - `type Failure struct { Since string \`json:"since"\`; At string \`json:"at"\`; Error string \`json:"error"\` }`. `Since` is de eerste mislukking van de huidige reeks en `At` de laatste, allebei UTC in `timeLayout`.
  - `func ReadFailure(path string) (Failure, bool)`: een afwezig of onleesbaar bestand, of een lege `Error`, telt als geen fout.
  - `func writeFailure(path string, now time.Time, err error) error`: neemt `Since` over uit een leesbaar bestaand record, anders `now`. `Error` is de eerste regel van `err.Error()`, getrimd en afgekapt op 300 bytes (const `maxFailureError = 300`).
  - `func (f Failure) Describe(now time.Time, loc *time.Location) string` → `"since 16:05: <error>"`. Is de lokale datum van `Since` anders dan die van `now`, dan wordt het `"since do 16:05: <error>"` (de array `weekdays` uit `state.go`). Is `Since` niet te parsen, dan alleen `"<error>"`.
  - `func (m Meter) Failure() (Failure, bool)` = `ReadFailure(m.Paths.Failure())`

- [ ] **Stap 1: schrijf de falende tests**

`internal/usage/state_test.go`, `TestPathsFiles`: voeg twee pins toe:
```go
p.Failure():        filepath.Join(d, "usage-window.failure.json"),
p.FailedEnvelope(): filepath.Join(d, "usage-window.failed-envelope.json"),
```

`internal/usage/failure_test.go`:
- `TestFailureDescribe`: tabel met `loc = amsterdam(t)` en `now = 2026-09-05T12:00Z`:
  - `Since "2026-09-05T10:05:00Z"`, `Error "x"` → `"since 12:05: x"`
  - `Since "2026-09-04T14:05:00Z"` (vorige dag) → `"since vr 16:05: x"`
  - `Since "garbage"` → `"x"`
- `TestWriteFailureTrimsError`: `err = errors.New("line one\nline two")` → `Error == "line one"`. Een fout van 400 bytes `"a"` → `len(Error) == 300`.
- `TestReadFailureAbsentOrBroken`: afwezig pad, `{nope` en `{"error":""}` geven allemaal `ok == false`.

`internal/usage/meter_test.go`:
- `TestRefreshRecordsFailure`: dezelfde gevallen als `TestRefreshKeepsOldCache` (run error, missing week, not json, run panics, alarm write fails). Na `Refresh(false)` geeft `m.Failure()` `ok == true`, `Since == At == meterNow.UTC().Format(timeLayout)` en een `Error` gelijk aan de eerste regel van de geretourneerde `err.Error()`.
- `TestRefreshFailureKeepsSince`: eerste `Refresh` faalt op `meterNow`, `m.Now` gaat 10 min vooruit, de tweede faalt ook. `Since` blijft op `meterNow`, `At` is `meterNow+10m`.
- `TestRefreshSuccessClearsFailure`: een mislukte refresh, daarna `f.out = fixture(t, "usage_full.json")`, `f.err = nil` en `Refresh(true)` → `Refreshed`. `assertAbsent(t, p.Failure())`.
- `TestRefreshBusyKeepsFailure`: met een bestaand foutbestand en een vastgehouden lock (`flock.TryLock(p.Lock())`) geeft `Refresh(false)` `Busy`, en het foutbestand is byte-gelijk aan ervoor.
- `TestRefreshKeepsFailedEnvelope`: `out = []byte("not json")` → `readFile(t, p.FailedEnvelope()) == "not json"`. Het geval `run error` (geen envelope geparst) schrijft geen envelope: `assertAbsent`.

- [ ] **Stap 2: draai de tests en zie ze falen**

Run: `go test -race ./internal/usage/ -run 'TestPathsFiles|TestFailure|TestWriteFailure|TestReadFailure|TestRefreshRecordsFailure|TestRefreshFailureKeepsSince|TestRefreshSuccessClearsFailure|TestRefreshBusyKeepsFailure|TestRefreshKeepsFailedEnvelope'`
Verwacht: build failure (`p.Failure undefined`).

- [ ] **Stap 3: implementeer `failure.go` en de haken in `Refresh`**

In `Refresh`: registreer **direct na** `defer unlock()` een tweede defer (defers lopen LIFO, dus hij draait vóór `unlock` en de vastlegging blijft onder de lock; een defer vóór de recover-defer draait pas na `unlock` en kan een geslaagde meting van een concurrent proces overschrijven). Die defer roept zelf `recover()` aan en zet dan `out, err = Failed, fmt.Errorf("usage refresh panicked: %v", r)` (de bestaande recover-defer bovenaan blijft voor panics vóór de lock), en doet daarna: bij `out == Failed` `_ = writeFailure(m.Paths.Failure(), m.Now(), err)`, bij `out == Refreshed` doet hij `_ = os.Remove(m.Paths.Failure())`, en bij andere uitkomsten niets. Een mislukking vóór de lock (`MkdirAll` of `tryLock` faalt) wordt niet vastgelegd: dan is er geen betrouwbare plek om te schrijven. Faalt `Parse`, dan eerst `_ = writeAtomic(m.Paths.FailedEnvelope(), envelope)` en daarna `return Failed, err`. Een geslaagde meting laat de envelope staan: dat bestand is bewijs, geen toestand. De volgende parse-fout overschrijft het.

- [ ] **Stap 4: draai de tests en zie ze slagen**

Run: `go test -race ./internal/usage/`
Verwacht: `ok`.

- [ ] **Stap 5: commit**

```bash
git add internal/usage/failure.go internal/usage/failure_test.go internal/usage/meter.go internal/usage/meter_test.go internal/usage/state_test.go
git commit -m "feat(usage): leg een mislukte meting en haar envelope vast naast de cache (#786)"
```

### Taak 2: reden bij een verouderd Claude-venster in `GET /api/usage`

**Bestanden:**
- Wijzigen: `internal/usage/report.go` (`Reporter`, `claude()`)
- Wijzigen: `internal/cli/serve.go:228-231`
- Test: `internal/usage/report_test.go`

**Interfaces:**
- Gebruikt: `ReadFailure`, `Failure.Describe` (taak 1).
- Produceert: de velden `Reporter.Failure string` (pad naar het foutbestand; `""` betekent geen) en `Reporter.Loc *time.Location` (`nil` betekent `time.Local`).

- [ ] **Stap 1: schrijf de falende tests**

In `report_test.go`, met een helper `writeFailureFile(t, dir, since, msg)` die `Failure` als JSON schrijft:
- `TestReportClaudeStaleReason`: cache van 901 s oud, foutbestand met `Since "2026-09-06T09:40:00Z"` en `Error "no session window in /usage output"`, en `Loc: time.UTC`. Verwacht: `Session.State == StateStale`, `Session.Reason == "since 09:40: no session window in /usage output"`, en voor `Week` hetzelfde.
- `TestReportClaudeNilLoc`: dezelfde opzet als `TestReportClaudeStaleReason`, maar met `Loc` weggelaten: geen panic en `Reason` eindigt op `: no session window in /usage output` (de klokuren hangen van `time.Local` af, dus niet het hele bericht vergelijken).
- `TestReportClaudeOkIgnoresFailure`: cache van 60 s oud met een foutbestand → `State == StateOK` en `Reason == ""`.
- `TestReportClaudeNoCacheReason`: geen cache plus een foutbestand → `Reason == "no Claude usage cache (since 09:40: no session window in /usage output)"`. Zonder foutbestand blijft het `"no Claude usage cache"`.

- [ ] **Stap 2: draai de tests en zie ze falen**

Run: `go test -race ./internal/usage/ -run 'TestReportClaude'`
Verwacht: build failure (`unknown field Failure`).

- [ ] **Stap 3: implementeer**

`claude()` normaliseert eerst `loc := r.Loc; if loc == nil { loc = time.Local }` (de productie-`Reporter` in `serve.go` zet `Loc` niet; `time.Time.In(nil)` paniekt) en geeft `loc` aan `Describe`. Het leest het foutbestand alleen als `r.Failure != ""`. Bij `stale` zet hij `Reason` op beide vensters. Bij geen cache hangt hij ` (<describe>)` aan de vaste reden. `ok` krijgt nooit een reden. In `serve.go` komt naast `rep.Cache = paths.Cache()` ook `rep.Failure = paths.Failure()`.

- [ ] **Stap 4: draai de tests en zie ze slagen**

Run: `go test -race ./internal/usage/ ./internal/cli/ -run 'TestReport|TestServe'`
Verwacht: `ok`.

- [ ] **Stap 5: commit**

```bash
git add internal/usage/report.go internal/usage/report_test.go internal/cli/serve.go
git commit -m "feat(usage): GET /api/usage noemt de fout van een verouderd Claude-venster (#786)"
```

### Taak 3: de fout in de defer-reden van tick en triage

**Bestanden:**
- Wijzigen: `internal/dispatch/brake.go` (`Brake`, `UsageClosed`)
- Wijzigen: `internal/cli/brake.go:95-97`, `internal/cli/triage_brake.go:29-31`
- Test: `internal/dispatch/brake_test.go`, `internal/cli/brake_test.go`, `internal/cli/triage_brake_test.go`

**Interfaces:**
- Gebruikt: `Meter.Failure`, `Failure.Describe` (taak 1).
- Produceert:
  - het veld `dispatch.Brake.UsageError string \`json:"usage_error,omitempty"\`` (de `Describe`-tekst, alleen bij `!UsageMeasured`)
  - `func measureUsage(m usage.Meter, b *dispatch.Brake)` in `internal/cli/brake.go`: roept `m.Measure()` aan en zet `UsageMeasured`, `SessionPct` en `WeekPct`. Is de meting niet gelukt en geeft `m.Failure()` `ok`, dan zet hij `UsageError = f.Describe(m.Now(), m.Loc)`. Zowel `readHostFacts` als `usageBrake.Check` gebruiken hem, in plaats van hun eigen twee regels.

- [ ] **Stap 1: schrijf de falende tests**

- `internal/dispatch/brake_test.go`, `TestUsageClosedNamesError`:
  - `(&Brake{UsageError: "since 16:05: no session window in /usage output"}).UsageClosed()` → `"usage: not measured (since 16:05: no session window in /usage output)"`
  - `(&Brake{}).UsageClosed()` → `"usage: not measured"`
  - `(&Brake{UsageMeasured: true, UsageError: "x", HaltPctSession: 90, HaltPctWeek: 95}).UsageClosed()` → `""`
- `internal/cli/triage_brake_test.go`, `TestUsageBrake`: het geval `eleven minutes old` gaat van `want: "usage: not measured"` naar `want: "usage: not measured (since " + t0.In(time.Local).Format("15:04") + ": claude /usage: claude gone)"`. De meter van `brakeMeter` gebruikt `time.Local` via `NewMeter`.
- `internal/cli/brake_test.go`, `TestReadHostFactsUsageNotMeasured`: daarnaast `strings.HasSuffix(f.Brake.UsageError, ": claude /usage: claude is down")`.

- [ ] **Stap 2: draai de tests en zie ze falen**

Run: `go test -race ./internal/dispatch/ ./internal/cli/ -run 'TestUsageClosedNamesError|TestUsageBrake|TestReadHostFactsUsageNotMeasured'`
Verwacht: build failure (`unknown field UsageError`).

- [ ] **Stap 3: implementeer `UsageClosed` en `measureUsage`**

`UsageClosed`: bij `!UsageMeasured` met een niet-lege `UsageError` geeft hij `"usage: not measured (" + b.UsageError + ")"`. Anders blijft het gedrag zoals het is.

- [ ] **Stap 4: draai de hele dispatch- en cli-suite**

Run: `go test -race ./internal/dispatch/ ./internal/cli/`
Verwacht: `ok`. De goldens onder `internal/dispatch/testdata/decide/` blijven ongewijzigd (`git status --short internal/dispatch/testdata` is leeg).

- [ ] **Stap 5: commit**

```bash
git add internal/dispatch/brake.go internal/dispatch/brake_test.go internal/cli/brake.go internal/cli/brake_test.go internal/cli/triage_brake.go internal/cli/triage_brake_test.go
git commit -m "feat(dispatch): defer-reden van de usage-rem noemt de meetfout (#786)"
```

### Taak 4: het dashboard toont de reden bij `stale`

**Bestanden:**
- Wijzigen: `web/src/components/UsageWindow.tsx`
- Test: `web/src/components/UsageWindow.test.tsx`

- [ ] **Stap 1: schrijf de falende test**

`it('shows the reason of a stale window')`: render `win({ state: 'stale', pct: 80, age_s: 3600, reason: 'since 16:05: no session window in /usage output' })`. Verwacht: `screen.getByText('since 16:05: no session window in /usage output')` bestaat, en `stale · 1 h` blijft staan. De bestaande test `shows a stale badge with the age` (zonder `reason`) blijft groen.

- [ ] **Stap 2: installeer de dependencies, draai de test en zie hem falen**

`web/node_modules` ontbreekt in een verse worktree en de commit-test-gate weigert zonder. Run eerst `cd web && npm ci`.

Run: `cd web && npx vitest run src/components/UsageWindow.test.tsx`
Verwacht: FAIL, `Unable to find an element with the text`.

- [ ] **Stap 3: implementeer**

De reden-paragraaf verschijnt bij `w.reason !== undefined && w.state !== 'ok'`. Bij `stale` staat hij onder de reset-regel, zonder `dim`: de fout is de boodschap en mag niet gedimd worden.

- [ ] **Stap 4: draai de webchecks**

Run: `cd web && npm run lint && npm run typecheck && npm test`
Verwacht: alles groen.

- [ ] **Stap 5: commit**

```bash
git add web/src/components/UsageWindow.tsx web/src/components/UsageWindow.test.tsx
git commit -m "feat(web): usage-venster toont de reden van een verouderde meting (#786)"
```

### Taak 5: docs en changelog

**Bestanden:**
- Wijzigen: `docs/usage-venster.md`
  - de bestandentabel (r. 30-32): rijen voor `usage-window.failure.json` (de laatste mislukte meting: `since`, `at`, `error`; een geslaagde meting wist hem) en `usage-window.failed-envelope.json` (de ruwe `/usage`-uitvoer van de laatste parse-fout, bruikbaar als fixture; blijft staan)
  - de API-sectie (r. 158-160): `stale` en `not_measurable` bij Claude dragen in `reason` de vastgelegde fout, in de vorm `since 16:05: <fout>`
- Wijzigen: `docs/tick.md:1286`: de uitsteltekst wordt `usage: not measured`, of met een bekende fout `usage: not measured (since 16:05: no session window in /usage output)`. Triage gebruikt dezelfde tekst.
- Wijzigen: `docs/usage-gate.md`: één zin na de eerste alinea. Faalt de meting, dan komt er geen nieuw alarm en ziet de gate niets. De fout staat in `usage-window.failure.json`, met een relatieve link `[usage-venster.md](usage-venster.md)` (beide bestanden staan in `docs/`).
- Nieuw: `changelog.d/usage-meetfout-zichtbaar.md` met `type: added`. In het Engels: één zin dat een mislukte usage-meting haar fout en starttijd toont in `GET /api/usage`, op het dashboard en in de defer-reden, en dat een parse-fout de ruwe envelope bewaart.

- [ ] **Stap 1: werk de vier bestanden bij zoals hierboven**
- [ ] **Stap 2: controleer de links**

De hook `md-link-check` draait vanzelf na elke Write/Edit van een `.md`-bestand. Verwacht: geen blokkade.

- [ ] **Stap 3: draai de volledige gate**

Run: `lighthouse imports check && go test -race ./internal/usage/ ./internal/dispatch/ ./internal/cli/`
Verwacht: groen.

- [ ] **Stap 4: commit**

```bash
git add docs/usage-venster.md docs/tick.md docs/usage-gate.md changelog.d/usage-meetfout-zichtbaar.md
git commit -m "docs(usage): mislukte meting, foutbestand en defer-reden (#786)"
```
