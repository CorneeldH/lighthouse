# Start-issue legt de route vast met een triagemarker — implementatieplan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Doel:** `/lighthouse-start-issue` schrijft na de routeregel één triagecomment met een marker die
`protocol.ParseTriageMarker` leest, via een nieuw Go-commando `lighthouse route-mark`.

**Architectuur:** Een nieuw pakket `internal/routemark` (naar het model van `internal/boardstart`)
leest de comments van het issue, slaat over als de nieuwste marker van de tokenlogin dezelfde gate
zonder stop draagt, en schrijft anders één comment: marker op regel 1, gemaakt met
`protocol.RenderTriageMarker`. De skill roept het commando aan; `lighthouse-route-issue` blijft
read-only. De marker draagt nooit een stop, dus `MarkerHolds` houdt het issue blijvend uit triage.

**Tech stack:** Go, cobra, `internal/forge` (`Login`, `Comments`, `CreateComment`), `internal/protocol`.

**Spec:** issue [#820](https://github.com/CorneeldH/lighthouse/issues/820) (geen aparte spec; poort 4b).

## Global Constraints

- `[project] language = nl`: docs, changelog en commentbody in het Nederlands; code, namen,
  Go-commentaar en skilltekst onder `pack/` in het Engels (`code_language = en`).
- Dogfood: na de skillwijziging
  `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`
  en de geïnstalleerde kopieën meecommitten; een tweede run zegt `No changes.`
- Nieuw pakket: `go run ./cmd/lighthouse architecture generate` en de gewijzigde
  `docs/architecture/`-bestanden meecommitten.
- Vóór elke commit `lighthouse imports check` naast `[test_gate] command` (`lighthouse.toml:48`).
- Eén fragment in `changelog.d/`.
- Marker exact uit `protocol.RenderTriageMarker(protocol.TriageMarker{Gate: g})`; nooit JSON met de hand.

## Beslissingen

1. **Commando:** `lighthouse route-mark <nr> <gate>`, `<gate>` ∈ `1`, `2`, `4a`, `4b`, `4c`.
   Gate `0`, `invariant` en elke andere waarde: usage-regel, exit 1. Een stop (gate 0, route
   `stop`, een blok bij 1/2/4a/4b) wordt niet gemarkeerd: de skill voert dan niets uit.
2. **Uitvoer, één regel:**
   - `route-mark: #<nr> <gate> written` — exit 0
   - `route-mark: #<nr> <gate> skipped — already marked` — exit 0
   - `route-mark: ERROR — <fout op één regel>` — exit 2 bij config/token, exit 1 bij een forgefout.
   De skill meldt de regel en gaat in alle gevallen door met de route: de marker is telemetrie, geen poort.
3. **Geen dubbel comment:** nieuwste comment (op `CreatedAt`, dan volgorde) waarvan de auteur
   gelijk is aan `forge.Login` en dat een marker draagt. Gate gelijk en `!Stop` → overslaan. Een
   andere gate of een stopmarker → nieuw comment (de route is veranderd).
4. **Body:**
   ```
   <marker>
   **Triage** · #<nr> <Poort> <gate> — <route_mark_source>
   ```
   met `protocol.Heading("triage_title", lang)`, `protocol.Heading("gate_line", lang)` en de nieuwe
   heading `route_mark_source` (`nl = "vastgelegd door /lighthouse-start-issue"`,
   `en = "recorded by /lighthouse-start-issue"`) in `pack/core/headings.toml`. `lang` uit
   `repoconfig.Repo.Language`.
5. **Triage en Controller:** een marker zonder stop laat `triage.Candidate` `SkipMarker` geven
   (los van status of werk); alleen triage zet een issue op `Controller`, dus het issue komt daar
   niet. Geen codewijziging in `internal/triage` nodig, wel een test die dat vastpint.
6. **Plaats in de skill:** stap 4, direct na het kopiëren van de routeregel en vóór de volgende
   `Skill`-aanroep, alleen als de route wordt uitgevoerd (ook 4c met blok). Niet bij route `stop`,
   gate 0, of een niet-uitgevoerde route bij een blok.

## Review Focus

- Herstart van start-issue met dezelfde route → geen tweede comment (Task 1-test).
- Herstart met een andere route (eerst 4b, later 4c) → een nieuw comment, en `RouteFromComments` leest 4c.
- Een marker van een andere auteur met dezelfde gate telt niet als "al gemarkeerd" → wel schrijven.
- Een forgefout bij het lezen van comments → geen comment geschreven, `ERROR`-regel, exit 1.
- Een issue op `To do` (board-start overgeslagen) met de handmatige marker → triage `SkipMarker`.

---

### Task 1: pakket `internal/routemark` en commando `lighthouse route-mark`

**Files:**
- Create: `internal/routemark/routemark.go`, `internal/routemark/routemark_test.go`
- Create: `internal/cli/routemark.go`
- Modify: `internal/cli/root.go` (registratie naast `newBoardStartCommand`, regel ~119)
- Modify: `pack/core/headings.toml` (key `route_mark_source`)

**Interfaces:**
- Produces:
  - `type Env struct { Forge func(context.Context) (forge.Forge, error); Language func() (string, error) }`
  - `func Run(ctx context.Context, env Env, args []string, out io.Writer) int`
  - `func Body(nr int, gate, language string) string` — de volledige commentbody (beslissing 4)
  - `func Marked(cs []protocol.Comment, login, gate string) bool` — beslissing 3
  - CLI: `newRouteMarkCommand()` / `newRouteMarkCommandWith(o *forgeOpener)`, `DisableFlagParsing`
    zoals `board-start`, `Forge: forgeOpenWith(o, loadRepoAtConfigPath)`, `Language` via
    `loadRepoAtConfigPath`.

- [ ] **Stap 1: Schrijf de falende tests** in `internal/routemark/routemark_test.go` met een fake
  `forge.Forge` (embed de interface, implementeer `Login`, `Comments`, `CreateComment`):
  - `TestBodyParsesAsMarker`: `protocol.ParseTriageMarker(Body(820, "4b", "nl"))` geeft
    `ok == true`, `Gate == "4b"`, `Stop == false`; regel 2 bevat `Poort 4b`.
  - `TestRouteFromCommentsReadsBody`: `telemetry.RouteFromComments([]protocol.Comment{{Body: Body(820,"4b","nl"), CreatedAt: "2026-12-10T10:00:00Z"}}, time.Time{})` geeft `"4b", true`.
  - `TestRunWritesOnce`: lege comments → één `CreateComment`, uitvoer `route-mark: #820 4b written`, exit 0.
  - `TestRunSkipsSameGate`: comment van login `bot` met `Body(820,"4b","nl")` → geen `CreateComment`, uitvoer `route-mark: #820 4b skipped — already marked`.
  - `TestRunWritesOnOtherGate`: bestaande marker `4b`, aanroep met `4c` → één `CreateComment`.
  - `TestRunIgnoresOtherAuthor`: marker `4b` van auteur `someone` (login is `bot`) → één `CreateComment`.
  - `TestRunWritesAfterStopMarker`: bestaande `RenderTriageMarker({Gate:"0", Stop:true, Blockers:[]int{5}})` van `bot`, aanroep `4b` → schrijft.
  - `TestRunRejectsGate`: args `{"820","0"}`, `{"820","invariant"}`, `{"820","5"}`, `{"x","4b"}`, `{"820"}` → usage-regel, exit 1, geen forge-aanroep.
  - `TestRunCommentsError`: `Comments` geeft een fout → uitvoer begint met `route-mark: ERROR — `, exit 1, geen `CreateComment`.
  - `TestRunConfigError`: `Env.Forge` of `Env.Language` geeft een fout → uitvoer begint met
    `route-mark: ERROR — `, exit 2, geen `CreateComment`.

- [ ] **Stap 2: Draai** `go test -race ./internal/routemark/...` — verwacht FAIL (pakket bestaat niet).

- [ ] **Stap 3: Implementeer** `internal/routemark/routemark.go` (pakketdoc: "Package routemark is
  `lighthouse route-mark`: it records the route start-issue chose as a triage marker comment.")
  en `internal/cli/routemark.go`; voeg `route_mark_source` toe aan `pack/core/headings.toml`;
  registreer in `root.go`.

- [ ] **Stap 4: Draai** `go test -race ./internal/routemark/... ./internal/cli/... ./internal/protocol/...` — verwacht PASS.
  Controleer handmatig: `go run ./cmd/lighthouse route-mark --help` toont de usage.

- [ ] **Stap 5:** `go run ./cmd/lighthouse architecture generate`, `lighthouse imports check`,
  `[test_gate] command`; commit:
  `feat(routemark): lighthouse route-mark schrijft de gekozen route als triagemarker (#820)`.

### Task 2: triage laat een handmatige marker met rust

**Files:**
- Test: `internal/triage/facts_test.go` (naast de bestaande `Candidate`-tests, regel ~109-155)

**Interfaces:**
- Consumes: `routemark.Body` uit Task 1.

- [ ] **Stap 1: Schrijf de test** `TestCandidateSkipsRouteMark`: `Facts{State: "open", Status: "To do",
  Milestone: open, Comments: []Comment{{Body: routemark.Body(820, "4b", "nl"), Trusted: true}}}` →
  `Candidate(...) == SkipMarker`. Tweede geval: dezelfde facts met een gesloten blokkeerder en
  zonder labels → nog steeds `SkipMarker` (marker zonder stop vervalt niet).
  Mutatiecheck: vervang in de test tijdelijk `Body(..., "4b", ...)` door een
  stopmarker met `Blockers: []int{5}` en zonder open blokkeerder → `SkipNone`; dat bewijst dat de
  test op de stopsemantiek leunt. Draai terug.
- [ ] **Stap 2: Draai** `go test -race ./internal/triage/...` — verwacht PASS (geen productiecode
  nodig). Faalt hij: stop en meld het; dan klopt beslissing 5 niet.
- [ ] **Stap 3: Commit** `test(triage): een routemarker van start-issue houdt het issue uit triage (#820)`.

### Task 3: skill, docs, changelog en dogfood

**Files:**
- Modify: `pack/core/skills/start-issue/claude/SKILL.md` en `pack/core/skills/start-issue/agents/SKILL.md`
  (stap 4, na "Copy that line **literally** …"; Non-negotiable; Known pitfalls "exactly one transition")
- Modify: `docs/triage.md` (*Kandidaten*), `docs/telemetry-ui.md` (rond regel 98-101)
- Create: `changelog.d/start-issue-routemarker.md`
- Regenerated: `.claude/skills/lighthouse-start-issue/SKILL.md`, `.agents/skills/lighthouse-start-issue/SKILL.md`, `.lighthouse/headings.toml`

- [ ] **Stap 1: Skilltekst** (Engels, beide varianten gelijk). Na de alinea over het letterlijk
  kopiëren van de routeregel, een alinea **Mark the route.**:
  - "When the route is executed — gate 1, 2, 4a, 4b, or 4c (also 4c with a block) — run, with
    `dangerouslyDisableSandbox: true`, `lighthouse route-mark <nr> <gate>` with the gate of the
    line (`4b`, not `Poort 4b`), and report the one `route-mark:` line it prints. Not on route
    `stop`, gate 0, or a route a block keeps from executing."
  - "`skipped — already marked` is a restart with the same route: nothing to do. An `ERROR` line
    is reported and the route goes on: the marker is telemetry, not a gate."
  - "Never build the marker yourself: `measure-recovery` and triage read it with `ParseTriageMarker`."
  - Non-negotiable: `✅ lighthouse route-mark after the route line, when the route runs · ❌ a hand-built marker, or a marker on a stop`.
  - Known pitfalls: de zin "exactly one transition" uitbreiden met: plus one comment by `route-mark`.
- [ ] **Stap 2: Controleer** dat `lighthouse-route-issue` (`pack/core/skills/route-issue/`) niet
  wijzigt: `git diff --stat origin/main -- pack/core/skills/route-issue` is leeg.
- [ ] **Stap 3: Docs** (Nederlands):
  - `docs/triage.md` *Kandidaten*, na "Een marker zonder vaste stop vervalt nooit vanzelf.": ook
    `/lighthouse-start-issue` schrijft met `lighthouse route-mark` zo'n marker (zonder stop) zodra
    het een route uitvoert; triage slaat zo'n issue daarna over.
  - `docs/telemetry-ui.md`: de route komt uit het triagecomment van `lighthouse triage` of van
    `/lighthouse-start-issue` (`lighthouse route-mark`); handwerk heeft dus ook een route.
- [ ] **Stap 4: Changelog** `changelog.d/start-issue-routemarker.md`:
  ```
  ---
  type: added
  ---
  `/lighthouse-start-issue` legt de gekozen route vast met `lighthouse route-mark`: een triagecomment met marker, zodat `measure-recovery` en het tabblad Telemetry ook voor handwerk de route kennen.
  ```
  Controleer het formaat tegen een bestaand fragment (`changelog.d/architecture-docs.md`).
- [ ] **Stap 5: Dogfood:** `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade </dev/null`;
  daarna nogmaals → `No changes.` `grep -n "route-mark" .claude/skills/lighthouse-start-issue/SKILL.md .agents/skills/lighthouse-start-issue/SKILL.md` vindt de alinea in beide.
- [ ] **Stap 6:** `[test_gate] command` en `lighthouse imports check` groen; commit:
  `feat(start-issue): leg de gekozen route vast met lighthouse route-mark (#820)`.

### Task 4: bewijs op een echt traject (na de merge)

Geen code; hoort in de PR-evidence en bij `/lighthouse-close-issue`.

- [ ] Na `init --upgrade` in dit repo: bij de volgende handmatige pickup staat op het issue één
  comment met de marker; een herstart geeft `skipped — already marked`.
- [ ] Na de merge van dat traject: `lighthouse measure-recovery --repo-dir <repo>` print geen
  `traits #<issue>: no triage marker` voor dat issue, en de route staat in het tabblad Telemetry.
