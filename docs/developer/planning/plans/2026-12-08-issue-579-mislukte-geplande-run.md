# Een mislukte geplande run valt op — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Een `failed` geplande run (en een achtergelaten `retry`) blijft zichtbaar in `lighthouse scheduled failures`, in het blok *Controller* van `lighthouse serve` en in het procesverslag, tot een mens hem markeert als bekeken.

**Architecture:** Eén Go-API in `internal/runs` (`Unseen`, `MarkSeen`) over de bestaande `runs`-rijen plus een nieuwe tabel `scheduled_seen`; de tick verandert niet. CLI, server-endpoints en verslagsectie zijn dunne lagen erboven.

**Tech Stack:** Go (cobra, huma, SQLite via `internal/store`), React + TanStack Query (`web/`), orval-gegenereerde client uit `web/openapi.json`.

**Spec:** [`../specs/2026-12-08-issue-579-mislukte-geplande-run-design.md`](../specs/2026-12-08-issue-579-mislukte-geplande-run-design.md)

## Global Constraints

- Exitcode van de tick verandert niet; geen hook bij sessiestart; geen forge-issue of -comment per mislukking.
- "Job" is de schemanaam (`runs.schedule`), niet het `job`-type.
- Tijden in het formaat van `stamp` (`time.RFC3339`, UTC) in `internal/runs`, zodat tekstvergelijking klopt.
- `internal/**` is Engels (`code_language = en`): vaste teksten, foutmeldingen, het voorvoegsel `slot abandoned after retry: `. Docs, specs, plannen, commits en changelog in het Nederlands.
- Een achtergelaten `retry` telt mee zodra het slot zelf `skipped` is in `schedule_slots`, of hetzelfde schema in een later slot een run of een `skipped` rij heeft.
- `MarkSeen`: eerst geldigheid (`through` is de `ended_at` van een mislukking van dit schema), dan monotoniciteit (`seen_through` gaat nooit terug, geen fout); één statement `INSERT … ON CONFLICT DO UPDATE … WHERE excluded.seen_through > scheduled_seen.seen_through`, validatie in dezelfde transactie.
- `Unseen(ctx, db, repos)`: `nil` = alle repo's, lege niet-`nil` slice = geen enkele. De server geeft nooit `nil`. Volgorde: `EndedAt` van de laatste mislukking, nieuwste eerst.
- Lege lijst is `[]`, nooit `null` (API).
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` én `lighthouse imports check`. Wijziging onder `pack/` of init-output: ook `init --upgrade` (hier niet verwacht).

## Review Focus

- Twee mislukkingen met dezelfde `ended_at` (zelfde seconde): `MarkSeen(through)` moet beide wegmarkeren, niet er één laten staan (`>` op tekst, `Count` klopt).
- `trigger_key` zonder het verwachte `scheduled:<schedule>:<slot>`-formaat of een schema met `:` in het slot: `Slot` mag niet panieken en niet leeg uitvallen waar het slot wel af te leiden is.
- `MarkSeen` voor een schema zonder eerdere rij én met een `through` van een andere repo/job: fout, geen rij geschreven.
- `lighthouse scheduled seen` met een job zonder onbekeken mislukking, en `--repo` buiten een repo met meerdere repo's in de database: stderr-melding, exit 0, niets geschreven.
- Verslagperiode met lokale datumgrenzen (`UTC+13`-fixture): mislukking om 23:30 UTC op de grens valt aan de juiste kant; `Until` exclusief.

---

### Task 1: Opslag en kern in `internal/runs`

**Files:**
- Create: `internal/store/migrations/0022_scheduled_seen.sql`
- Create: `internal/runs/scheduled.go`
- Test: `internal/runs/scheduled_unseen_test.go`
- Check: `internal/store/migrate_test.go` (verwacht aantal migraties/versie; pas aan als die een hard getal bevat)

**Interfaces:**
- Produces (in package `runs`):
  ```go
  type Failure struct {
      Repo     string `json:"repo"`
      Schedule string `json:"schedule"`
      Slot     string `json:"slot"`
      Reason   string `json:"reason"`
      EndedAt  string `json:"ended_at"`
      RunID    int64  `json:"run_id"`
      Count    int    `json:"count"`
      SeenAt   string `json:"seen_at"` // "" zonder eerdere markering
  }
  var ErrNotAFailure = errors.New("runs: through is not the end of a failure of this schedule")
  func Unseen(ctx context.Context, db *sql.DB, repos []string) ([]Failure, error)
  func MarkSeen(ctx context.Context, db *sql.DB, repo, schedule string, through, now time.Time) error
  ```
- `Unseen` en `MarkSeen` delen één interne bron: de lijst mislukkingen (`failed`-rijen met trigger `scheduled`, plus achtergelaten `retry`-rijen) per (repo, schedule); schrijf die als één hulpfunctie zodat Task 5 (verslag) hem ook kan gebruiken: `Failures(ctx, db, repo string, since, until string) ([]Failure, error)` — elke mislukking apart (`Count` 1), `ended_at` in `[since, until)`, oudste eerst.

- [ ] **Step 1: Schrijf de falende tests** in `internal/runs/scheduled_unseen_test.go` (gebruik `openDB`, `Take`, `Release`-functies zoals in `scheduled_test.go`; zie `runs.go:224` voor het sluiten van een run). Namen en asserties:
  - `TestUnseenTwoJobsTwoRepos`: `failed` runs van `reflect` en `map-refresh` in `o/a` en van `reflect` in `o/b` → `Unseen(nil)` geeft drie `Failure`s, nieuwste eerst, met juiste `Slot`, `Reason`, `Count: 1`, `SeenAt: ""`; `Unseen([]string{"o/a"})` geeft twee; `Unseen([]string{})` geeft nul.
  - `TestUnseenFailedThenDoneStays`: `failed` in slot 1, `done` in slot 2 → mislukking staat er nog, `Count: 1`; twee `failed` → `Count: 2`, `Slot` van de laatste.
  - `TestMarkSeenKeepsLaterFailure`: twee mislukkingen, `MarkSeen` tot de eerste → `Unseen` toont de tweede met `Count: 1` en `SeenAt == stamp(now)`.
  - `TestMarkSeenSameSecondBoth`: twee mislukkingen met dezelfde `ended_at`, `MarkSeen` tot die waarde → `Unseen` is leeg.
  - `TestMarkSeenValidityBeforeMonotonic`: `through` die geen `ended_at` van een mislukking van dit schema is (ander schema, andere repo, nooit gebeurd) → `errors.Is(err, ErrNotAFailure)`, ook als hij ouder is dan de bestaande `seen_through`; `through` ouder maar geldig → `nil` en `seen_through` blijft ongewijzigd (lees via `Unseen`/directe SELECT).
  - `TestUnseenAbandonedRetry`, met subtests `slot skipped`, `later slot has run`, `later slot skipped`: een `retry`-rij zonder tweede poging telt mee met `Reason` die begint met `slot abandoned after retry: ` gevolgd door de reden van de `retry`-rij; een `retry` met nog een open slot (geen van de drie voorwaarden) telt niet; een `retry` waarvan het slot een tweede run heeft telt niet.
  - `TestUnseenSlotWithColon`: een run met `trigger_key` `scheduled:reflect:part:two` (door `Take` geaccepteerd) → `Slot == "part:two"`: de volledige suffix na de bekende `scheduled:<schedule>:`-prefix, niet afgekapt met `Split` of `LastIndex`.
  - `TestUnseenOddTriggerKey`: een `failed` run waarvan `trigger_key` niet `scheduled:<schedule>:<slot>` is, geeft geen panic; `Slot` is `""`.

- [ ] **Step 2: Draai ze, verwacht FAIL**
  Run: `go test ./internal/runs -run 'Unseen|MarkSeen' -v` — verwacht: compileerfout `undefined: Unseen`.

- [ ] **Step 3: Migratie** `0022_scheduled_seen.sql` met precies de tabel uit §5.1 van de spec. Pas de hardgecodeerde schemaversie 21 → 22 aan in `internal/store/migrate_test.go:81-82` én `internal/cli/tick_test.go:246-247` (`want 21`); zoek met `grep -rn 'want 21' internal` of er meer zijn.

- [ ] **Step 4: Implementeer `scheduled.go`** met de signaturen hierboven. Eén SQL-pad per functie; `Unseen` groepeert in SQL of Go per (repo, schedule), vergelijkt `ended_at > seen_through` als tekst, sorteert op `EndedAt` aflopend. `MarkSeen` valideert en schrijft in één transactie (`db.BeginTx`); de upsert heeft de `WHERE excluded.seen_through > scheduled_seen.seen_through`-guard.

- [ ] **Step 5: Draai de tests, verwacht PASS**
  Run: `go test ./internal/runs ./internal/store -v -run 'Unseen|MarkSeen|Migrat'`; daarna `go test ./internal/runs ./internal/store` en `go test ./internal/cli -run Tick` (de gate selecteert importers niet; zo blijft deze commit groen).

- [ ] **Step 6: Commit**
  ```bash
  git add internal/store/migrations/0022_scheduled_seen.sql internal/runs/scheduled.go internal/runs/scheduled_unseen_test.go internal/store
  git commit -m "feat(runs): Unseen en MarkSeen voor mislukte geplande runs (#579)"
  ```

### Task 2: CLI `lighthouse scheduled`

**Files:**
- Create: `internal/cli/scheduled.go`
- Test: `internal/cli/scheduled_test.go`
- Modify: `internal/cli/root.go:103-122` (voeg `root.AddCommand(newScheduledCommand())` toe naast `newPauseCommand`)

**Interfaces:**
- Consumes: `runs.Unseen`, `runs.MarkSeen`, `runs.Failure`, `runs.ErrNotAFailure`; `store.DefaultPath` en `store.OpenShared` (zoals `tick.go:225`; nooit `store.Open`: dat neemt de single-server-lock van `lighthouse serve`, en de CLI draait juist naast een lopende serve); `config.RepoRoot` + `repoconfig.Load(root).Slug` voor de repo-afleiding.
- Produces: `func newScheduledCommand() *cobra.Command` met subcommando's `failures [--repo <owner/name>] [--json]` en `seen <job> [--repo] [--through <ended_at>]`. Test-injectie: een `scheduledEnv`-struct (database-pad, `Now`, `RepoSlug func() (string, error)`) zoals `reportEnv`; `newScheduledCommand` neemt hem als parameter (`defaultScheduledEnv()` in root).

- [ ] **Step 1: Schrijf de falende tests** (fixture-database met `runs`-rijen via `internal/runs`, `scheduledEnv` wijst ernaar):
  - `TestScheduledFailuresText`: een mislukking → exact `o/a reflect: 2 failed since start; last slot 20261116T0300: <reason>; through 2026-11-16T03:10:00Z\n` (pas waarden aan op de fixture; na een markering `since <seen_at>`); lege lijst → `no unseen failed scheduled runs`; beide exit 0.
  - `TestScheduledOpensWhileServeLockHeld`: houd de server-lock vast (`store.Open` op hetzelfde pad) → `failures` en `seen` slagen toch.
  - `TestScheduledFailuresJSON`: `--json` geeft een array van `Failure`; leeg is `[]`.
  - `TestScheduledFailuresRepoScope`: zonder `--repo` en met `RepoSlug` → alleen die repo; `RepoSlug` geeft een fout (buiten een repo) → alle repo's; `--repo` wint.
  - `TestScheduledSeenDefaultThrough`: zonder `--through` markeert tot de laatste mislukking en drukt `marked through <slot> (<ended_at>)` af; daarna is `failures` leeg.
  - `TestScheduledSeenNothing`: job zonder onbekeken mislukking → melding op stderr, exit 0, `scheduled_seen` blijft leeg.
  - `TestScheduledSeenInvalidThrough`: exit 1 (`*exitError` met `code: 1`), niets geschreven.

- [ ] **Step 2: Draai, verwacht FAIL** — `go test ./internal/cli -run Scheduled -v`: `undefined: newScheduledCommand`.

- [ ] **Step 3: Implementeer** `newScheduledCommand(env scheduledEnv)` volgens de opbouw van `newReportCommand` (`SetFlagErrorFunc` met `usageErr`, `exitError` voor exit 1). Teksten Engels; tekstvorm exact zoals §5.3 van de spec.

- [ ] **Step 4: Draai, verwacht PASS** — `go test ./internal/cli -run Scheduled`, daarna `go test ./internal/cli` (er kan een test zijn die alle commando's in help of docs controleert; werk die bij).

- [ ] **Step 5: Commit**
  ```bash
  git add internal/cli/scheduled.go internal/cli/scheduled_test.go internal/cli/root.go
  git commit -m "feat(cli): lighthouse scheduled failures en seen (#579)"
  ```

### Task 3: API-endpoints en serve-bedrading

**Files:**
- Create: `internal/server/scheduled.go`
- Test: `internal/server/scheduled_test.go`
- Modify: `internal/server/server.go` (`Deps` + registratie), `internal/cli/serve.go:248-256` (vul de nieuwe `Deps`-velden met de `slugs` van serve), `web/openapi.json` (regenereren)

**Interfaces:**
- Consumes: `runs.Failure`, `runs.ErrNotAFailure`; het patroon van `ranksInput.Resolve` in `internal/server/milestone_ranks.go` (415 + 403).
- Produces:
  ```go
  // in Deps:
  ScheduledFailures func(context.Context) ([]runs.Failure, error)
  MarkScheduledSeen func(ctx context.Context, repo, schedule, through string) ([]runs.Failure, error)
  // errors die MarkScheduledSeen teruggeeft en de handler op 422 afbeeldt:
  var ErrUnknownRepo = errors.New("server: repo is not served")
  ```
  `GET /api/scheduled/failures` (`get-scheduled-failures`) → `{"failures": [...]}`; `POST /api/scheduled/seen` (`post-scheduled-seen`), body `{"repo","schedule","through"}` → zelfde vorm als de GET. Beide endpoints worden alleen geregistreerd als hun `Deps`-functie niet nil is.
- In `serve.go`: `ScheduledFailures` roept `runs.Unseen(ctx, st.DB, nonNil(slugs))`; `MarkScheduledSeen` weigert een `repo` buiten `slugs` met `ErrUnknownRepo`, parseert `through` met `time.RFC3339` (een parsefout geeft `runs.ErrNotAFailure`, dus 422, nooit 500), roept `runs.MarkSeen(…, time.Now())` en geeft daarna `Unseen` over dezelfde `slugs`. `nonNil` maakt van `nil` een lege slice (serve zonder `[dispatch]`-repos geeft `[]`).

- [ ] **Step 1: Schrijf de falende tests** (`testDeps(...)` uit `forge_test.go:30`; bekijk `milestone_ranks_test.go` voor `post`-helpers met Origin/Content-Type):
  - `TestScheduledFailuresList`: twee jobs in twee repo's via een fake `ScheduledFailures` → JSON bevat ze met `slot`, `reason`, `count`.
  - `TestScheduledFailuresEmptyIsArray`: fake geeft `nil` → body `{"failures":[]}`.
  - `TestScheduledSeenPost`: geldige POST → 200, body is de nieuwe lijst, fake kreeg `repo/schedule/through`.
  - `TestScheduledSeenNotJSON` (415), `TestScheduledSeenWrongOrigin` (403), `TestScheduledSeenInvalidThrough` (fake geeft `runs.ErrNotAFailure` → 422), `TestScheduledSeenMalformedThrough` (`"through":"yesterday"` en `""` → 422, fake niet aangeroepen), `TestScheduledSeenUnknownRepo` (fake geeft `ErrUnknownRepo` → 422); bij 415/403 is de fake niet aangeroepen.
  - In `internal/cli/serve_test.go` (of waar `serve` wordt getest): `TestServeScheduledNilSlugs` — met `slugs == nil` geeft `GET` `[]` ook als de database mislukkingen heeft; en een POST voor een repo buiten `slugs` geeft 422 en schrijft niets.

- [ ] **Step 2: Draai, verwacht FAIL** — `go test ./internal/server -run Scheduled -v`.

- [ ] **Step 3: Implementeer** `registerScheduled(api, deps)` in `scheduled.go` (hergebruik `Resolve`-logica van `ranksInput`: factoreer die naar een gedeelde helper zodat beide inputs hem gebruiken, geen kopie), zet de registratie in `New`, en vul `serve.go`.

- [ ] **Step 4: Regenereer het OpenAPI-snapshot** — zet eerst beide velden (`ScheduledFailures`, `MarkScheduledSeen`) in `testDeps` in `internal/server/forge_test.go` (zoals `Telemetry`, met commentaar "Set so the OpenAPI snapshot includes the scheduled endpoints"); anders ontbreken de endpoints in het snapshot. Dan `go test ./internal/server -run TestOpenAPISnapshot -update`, dan `cd web && npm run gen` (werkt `web/src/api/lighthouse.ts` bij; draai eerst `cd web && npm ci` als `web/node_modules` ontbreekt). Controleer dat `web/openapi.json` `get-scheduled-failures` en `post-scheduled-seen` bevat en de gegenereerde client `getScheduledFailures` en `postScheduledSeen` exporteert. Draai `go test ./internal/server ./internal/cli`: PASS.

- [ ] **Step 5: Commit**
  ```bash
  git add internal/server internal/cli/serve.go internal/cli/serve_test.go web/openapi.json web/src/api
  git commit -m "feat(server): endpoints voor mislukte geplande runs (#579)"
  ```

### Task 4: Pagina — lijst *Failed scheduled runs*

**Files:**
- Create: `web/src/components/ScheduledFailures.tsx`
- Modify: `web/src/lib/api.ts` (`fetchScheduledFailures`, `markScheduledSeen`), `web/src/lib/queries.ts` (`queryKeys.scheduledFailures`, `useScheduledFailures`, `useMarkScheduledSeen`), `web/src/App.tsx:23-32` (na `<CleanupList />`)
- Test: `web/src/components/lists.test.tsx` (nieuwe `describe('ScheduledFailures')`)

**Interfaces:**
- Consumes: gegenereerde `getScheduledFailures`/`postScheduledSeen` uit `web/src/api/lighthouse.ts`; `call`, `ApiError`, `Panel`, het patroon van `CleanupList.tsx` en van de mutatie rond `postMilestoneRanks` (`queries.ts` ~regel 166-200).
- Produces: `export function ScheduledFailures(): JSX.Element`; `fetchScheduledFailures(signal?: AbortSignal): Promise<ScheduledFailure[]>`; `markScheduledSeen(f: {repo: string; schedule: string; through: string}): Promise<ScheduledFailure[]>`; de mutatie zet het antwoord direct in de query-cache.

- [ ] **Step 1: Schrijf de falende tests** in `lists.test.tsx` (gebruik `stubFetch`, `renderWithClient`):
  - rendert per job een rij met `repo`, job, slot, reden, `3× since 2026-11-16T03:10:00Z` (of `since start` zonder `seen_at`) en een knop *Mark seen*;
  - tijdens `pending` en bij een lege, geslaagde response rendert niets (geen `<section>`, geen "No …"-tekst; zo blijft de regio-lijst in `web/src/App.test.tsx:28-38` ongewijzigd);
  - klik op *Mark seen* → `fetch` ontvangt `POST /api/scheduled/seen` met body `{repo, schedule, through: <ended_at>}`, en de rij verdwijnt als het antwoord de lijst zonder die job geeft;
  - een fout van het GET-endpoint toont een foutregel zoals `cleanupErrorText` (`Failed scheduled runs unavailable: …`).

- [ ] **Step 2: Draai, verwacht FAIL** — `cd web && npx vitest run src/components/lists.test.tsx`.

- [ ] **Step 3: Implementeer** de API-functies, hooks (refetch-interval als `useCleanup`) en de component; plaats hem in `App.tsx` in `ControllerSection` na `CleanupList`. UI-tekst Engels.

- [ ] **Step 4: Draai, verwacht PASS** — `cd web && npx vitest run`; daarna `npm run lint` en `npm run typecheck` (of wat `web/package.json` voor die controles kent).

- [ ] **Step 5: Commit**
  ```bash
  git add web/src
  git commit -m "feat(web): lijst Failed scheduled runs met Mark seen (#579)"
  ```

### Task 5: Procesverslag

**Files:**
- Modify: `internal/report/build.go` (`Report` krijgt `Scheduled ScheduledSection`), `internal/report/render.go` (sectie *Mislukte geplande runs* en Engelse tegenhanger in `reportText`), `internal/cli/report.go` (`reportEnv.DBPath func() (string, error)`, default `store.DefaultPath`; openen en lezen)
- Test: `internal/report/render_test.go`, `internal/cli/report_test.go`; golden-bestanden in `internal/report/testdata` waar bestaand

**Interfaces:**
- Consumes: `runs.Failures(ctx, db, repo, since, until string)` uit Task 1; `store.OpenReadOnly(ctx, path)` (schrijft en migreert niet).
- Produces:
  ```go
  // package report
  type ScheduledSection struct {
      Failures []ScheduledFailure // oudste eerst
      Note     string             // "" of één regel: databasebestand ontbreekt, of de fout van een onleesbare database
  }
  type ScheduledFailure struct{ Schedule, Slot, Reason, EndedAt string }
  ```
  `Build` blijft ongewijzigd van signatuur; de CLI vult `r.Scheduled` na `Build` (de forge-`Source` kent de database niet). `Render` toont: de lijst (job, slot, reden), anders één regel *geen* (NL) / *none* (EN), bij `Note != ""` die ene regel.

- [ ] **Step 1: Schrijf de falende tests**:
  - `report`: `TestRenderScheduledSection` (NL en EN, lijst met twee mislukkingen; leeg → *geen*/*none*; `Note` → die regel).
  - `cli`: `TestReportScheduledFromDB` met fixture-database (`reportEnv.DBPath` wijst ernaar; zet `DBPath` ook in `newReportRig` in `internal/cli/report_test.go:68-81`, wijzend naar een niet-bestaand tempfile, anders paniekt elke bestaande verslagtest op een nil-func): mislukking binnen de periode staat in het verslag, één erbuiten niet, ook niet als hij al als bekeken gemarkeerd is (los van "bekeken"); periodegrenzen in `reportZone` (UTC+13) worden naar UTC omgezet (mislukking om 23:30 UTC aan de grens, `Until` exclusief); `TestReportScheduledNoDBFile` (pad bestaat niet → één regel, geen bestand aangemaakt, exit 0); `TestReportScheduledUnreadableDB` (pad is een tekstbestand → regel met de fout, verslag verder compleet).

- [ ] **Step 2: Draai, verwacht FAIL** — `go test ./internal/report ./internal/cli -run 'Scheduled' -v`.

- [ ] **Step 3: Implementeer** de types, de render in beide talen (volg `reportText`), en in `runReportCmd` het lezen na `Build`: bestaat het bestand niet → `Note`; open alleen-lezen; fout → `Note` met de fout op één regel; anders `runs.Failures` met `since`/`until` als `UTC`-stempels van `period.Since`/`period.Until`. Zet `Repo` op `repo.Slug`.

- [ ] **Step 4: Draai, verwacht PASS** — `go test ./internal/report ./internal/cli`; de goldens (`internal/report/testdata/en.golden`, `nl.golden`) krijgen de nieuwe sectie en worden met de hand bijgewerkt: er is geen `-update`-vlag.

- [ ] **Step 5: Commit**
  ```bash
  git add internal/report internal/cli/report.go internal/cli/report_test.go
  git commit -m "feat(report): sectie Mislukte geplande runs (#579)"
  ```

### Task 6: Documentatie en changelog

**Files:**
- Modify: `docs/tick.md` (alinea bij *Geplande runs*, rond regel 748-832: waar een `failed` run opvalt, wat de telling betekent, dat alleen markeren hem weghaalt, met `lighthouse scheduled failures`, `lighthouse scheduled seen <job>` en de knop; ook de achtergelaten `retry`), `docs/report.md` (nieuwe sectie, de databron en de drie gevallen), `docs/architecture/server.md` (in het Engels: `docs/architecture/**` valt onder `code_language_paths`; *Writing*: tweede schrijfpad naar `lighthouse.db`; invariant van de weringen 415/403/422)
- Create: `changelog.d/mislukte-geplande-run.md` (formaat `type: added` + één zin, zoals `changelog.d/architecture-docs.md`)
- Check: `lighthouse architecture check` en `lighthouse architecture generate` als docs onder `docs/architecture/` gegenereerde delen hebben.

**Interfaces:** Consumes de commandonamen en teksten uit Task 2 en het gedrag uit Task 1/3/5; geen code.

- [ ] **Step 1: Schrijf de docs** volgens §5.6 van de spec, in het Nederlands, met relatieve links naar bestaande doelen.
- [ ] **Step 2: Verifieer** — `go run ./cmd/lighthouse architecture check` (verwacht: geen afwijking; anders `generate` en commit het resultaat) en `go run ./cmd/lighthouse lint` of de md-link-check die `[test_gate]` al dekt.
- [ ] **Step 3: Volledige run** — `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`: groen.
- [ ] **Step 4: Commit**
  ```bash
  git add docs changelog.d
  git commit -m "docs(tick): mislukte geplande run valt op (#579)"
  ```

## Self-review

- **Spec-dekking:** §5.1 → Task 1; §5.2 → Task 1; §5.3 → Task 2; §5.4 → Task 3 (API) en 4 (pagina); §5.5 → Task 5; §5.6 → Task 6; AC1 spec zelf, AC2 Task 1/3, AC3 Task 1, AC4 Task 6, AC5 Task 5, AC6 Task 1/2/3.
- **Typeconsistentie:** `Failure`, `ErrNotAFailure`, `Unseen`, `MarkSeen`, `Failures` worden in Task 1 gedefinieerd en in 2, 3 en 5 met dezelfde namen gebruikt; `ErrUnknownRepo` alleen in Task 3.
- **Open keuzes voor de bouwer** (spec §7): bestandsnaam binnen `internal/runs` (hier `scheduled.go`), cobra-opbouw, opmaak van de lijst, alleen-lezen openen in het verslag (hier `store.OpenReadOnly`).
