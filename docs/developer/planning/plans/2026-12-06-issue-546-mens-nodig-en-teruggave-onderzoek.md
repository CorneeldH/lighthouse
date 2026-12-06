# Mens nodig als Vraag en onderzoek van een teruggave — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntaxis (`- [ ]`).

**Doel:** Een open mens-nodig-vraag krijgt een soort (*mind*/*hands*) en houdt het issue op `Controller` (deel A); na een Teruggegeven start de tick één read-only onderzoeksrun die hervat of het issue met precies de nodige handeling aan een mens geeft (deel B).

**Architectuur:** Deel A voegt de header-velden `need`, `reason` en `restart` toe aan de 🤖 Vraag en één nieuwe actie-Kind (`KindHandsQuestion`) die de controller post waar hij nu een Teruggegeven post; `answer()` leest `reason` om te hervatten of terug te geven. Deel B voegt de regel `investigate` toe aan `next()`, een run met trigger `investigate` die instructies uit de binary meekrijgt, een meting voor/na in de runrij en een eigen afsluiting in `settle`.

**Tech Stack:** Go (`internal/dispatch`, `internal/protocol`, `internal/issuestate`, `internal/workplace`, `internal/cli`, `internal/priorities`, `internal/store`), SQLite-migratie, web (`web/src/lib/priorities`), pack (`pack/core`).

**Spec:** [2026-12-06-issue-546-mens-nodig-en-teruggave-onderzoek-design.md](../specs/2026-12-06-issue-546-mens-nodig-en-teruggave-onderzoek-design.md). Lees ook `lighthouse-go-standard` en `lighthouse-test-standard` vóór je Go of tests schrijft.

## Globale beperkingen

- Protocol-sleutels zijn Engels: `need` (`mind`|`hands`; ontbreekt = `mind`), `reason`, `restart`, `cause`, `label`.
- Artefacten (comments, docs, changelog) in het Nederlands; code, namen en commentaar in het Engels.
- Eén regel voor de status: `issuestate.Of`, `issueState()` in `web/src/lib/priorities/derive.ts` en `tests/pack/fixtures/issue-state/cases.json` blijven samen.
- Een commando komt alleen door `Judge` (`internal/dispatch/judge.go`); `restart` draagt nooit een vrij commando. Geen slash-commando voor het onderzoek, dus geen allowlist-wijziging.
- Antwoord "geef terug" = `b` of de letterlijke tekst van optie b in de taal van de repo (hoofdletters en witruimte tellen niet); elk ander antwoord = "gedaan".
- Onderzoek: sleutel `investigate:<comment-id van de Teruggegeven>`, één keer bruikbaar; geen onderzoek voor `reason_needs_brainstorm`, `reason_interactive`, regel 13 met actieve blokkade, teruggaven die `apply` zelf post (`returnFixPR`, `recoverReturn`, `returnStartFailed` bij de tweede poging, `reason_own_work` buiten §A2).
- Bij elke commit: `lighthouse imports check` naast het `[test_gate] command` uit `lighthouse.toml`; nooit `--no-verify`. Wijziging onder `pack/` of aan wat `init` schrijft: ook `go run ./cmd/lighthouse init --upgrade` en de installatiekopie committen.
- Een run mag geen achtergrondwerk starten; geen wachten op CI.

## Review Focus

Randgevallen die de spec impliceert en die geen taak vanzelf afdekt (elk met een test in de genoemde taak):

1. Een antwoord op een controller-Vraag met alleen witruimte/hoofdletters rond "geef terug" (` B `, `GEEF TERUG`) telt als terugvragen, niet als "gedaan" — taak 4.
2. Een bestaande Vraag zonder `need` (alle Vragen van vóór de uitrol) blijft `mind` en wordt niet *needs hands* — taak 1 en 2.
3. Een node die niet antwoordt op de meting na afloop: de uitkomst telt niet (`reason_investigate_wrote`), ook niet bij een geldige Handoff — taak 8.
4. Een issue met open *hands*-Vraag én een blokkade: status *needs hands* (de blokkade hoort de mens niet te verbergen) — taak 2.
5. Een Teruggegeven met een open usage-rem: het issue blijft op `Controller` zonder label en het onderzoek start na het openen van de rem, niet twee keer — taak 6.

---

## Deel A — mens nodig als Vraag

### Taak 1: `need`, `reason` en `restart` op de Vraag, en `lighthouse ask --need`

**Bestanden:**
- Wijzig: `internal/protocol/question.go` (`QuestionMeta`/`QuestionFields`, `RenderQuestion`, `ParseQuestion`), `internal/cli/ask.go`
- Test: `internal/protocol/question_test.go`, `internal/cli/ask_test.go`

**Interfaces:**
- Produceert: `QuestionMeta` krijgt `Need string` (`"mind"`|`"hands"`), `Reason string`, `Restart string`; `QuestionFields` geeft dezelfde drie velden terug uit `ParseQuestion`; `func NeedOf(f QuestionFields) string` geeft `"mind"` bij leeg of onbekend. Constanten `NeedMind`, `NeedHands`.

- [ ] **Stap 1: tests schrijven** — `TestQuestionNeedRoundTrip` (render met `Need: "hands", Reason: "reason_permission", Restart: "handoff:42"`, parse geeft dezelfde waarden terug); `TestQuestionWithoutNeedIsMind` (een body zonder `need:`-regel → `NeedOf == "mind"`, ook een bestaande fixture-body); `TestAskNeedFlag` in `ask_test.go`: `--need hands` zet `need: hands` in de body, zonder vlag `mind`, `--need foo` geeft een foutmelding.
- [ ] **Stap 2: rood bevestigen** — `go test ./internal/protocol ./internal/cli -run 'Need' -v` → FAIL (veld/vlag bestaat niet).
- [ ] **Stap 3: implementeren** in de bestanden hierboven: header-regels `need:`, `reason:`, `restart:` alleen renderen als gezet (`need` ook bij `mind` weglaten, zodat oude parse-fixtures gelijk blijven); de terugleescheck in `ask` neemt `need` mee; `--need` standaard `mind`.
- [ ] **Stap 4: groen bevestigen** — zelfde commando → PASS; draai daarna `go test ./internal/protocol ./internal/cli`.
- [ ] **Stap 5: commit** — `feat(protocol): need, reason en restart op de Vraag en --need bij ask (#546)`

### Taak 2: status *needs mind*/*needs hands* uit de soort van de open Vraag, in Go en web

**Bestanden:**
- Wijzig: `internal/issuestate/state.go`, `internal/issuestate/cmd.go`, `internal/overview/overview.go`, `internal/priorities/priorities.go`, `web/openapi.json`, `web/src/api/lighthouse.ts`, `web/src/lib/priorities/derive.ts`, de Questions-weergave onder `web/src/` (zoek `open_question`/Questions), `tests/pack/fixtures/issue-state/cases.json`
- Test: `internal/issuestate/state_test.go`, `internal/overview/overview_test.go`, `internal/priorities/priorities_test.go`, `internal/server/priorities_test.go`, `web/src/lib/priorities/derive.test.ts`

**Interfaces:**
- Consumeert: `NeedOf` (taak 1).
- Produceert: `issuestate.Input.QuestionNeed string` (naast `OpenQuestion bool`; `""` = geen vraag, anders `mind`/`hands`); in de overview en gegenereerde API het veld `question_need` naast `open_question`.

- [ ] **Stap 1: tests** — nieuwe `cases.json`-gevallen: open *hands*-Vraag → `needs_hands`; open *hands*-Vraag met blokkade → `needs_hands` met `blocked: true`; open *mind*-Vraag → `needs_mind`; open Vraag zonder soort → `needs_mind`. Beide suites lezen dezelfde file: `TestOf` (Go) en `derive.test.ts` (web). Plus `overview_test.go` (een *hands*-Vraag geeft `Need: "hands"`, een Vraag zonder `need:` geeft `mind`), `priorities_test.go` (een issue met *hands*-Vraag geeft `question_need: "hands"` in `Build`) en een test van de Questions-weergave (`QuestionList`) die de soort toont.
- [ ] **Stap 2: rood** — `go test ./internal/issuestate ./internal/priorities -v` en `cd web && npm test -- derive` → FAIL.
- [ ] **Stap 3: implementeren** — `Of`: rij 2 = `needs_mind`-label óf (`OpenQuestion` met `QuestionNeed != "hands"`); rij 3 = `needs_hands`-label zonder blokkade óf `QuestionNeed == "hands"` (óók met blokkade, vóór de blokkadecheck); `Blocked` blijft de vlag. `overview.Question` krijgt `Need string`, gevuld waar `overview.Build` de Vraag leest (`ParseQuestion` + `NeedOf`; de Questions-API en de priorities-API geven hem door); `priorities.Build` leest `QuestionNeed` uit `ov.Questions[].Need` (Build krijgt geen comments en roept `Classify` niet aan); regenereer `openapi.json`/`lighthouse.ts` met de bestaande generator-opdracht (zoek die in `package.json`/`Makefile`). Dezelfde regel in `derive.ts`. De web toont de soort bij elke vraag onder *Questions* (tekst *mind*/*hands*; kopjes uit de bestaande i18n-bestanden van de web).
- [ ] **Stap 4: groen** — zelfde commando's; `go test ./internal/server`.
- [ ] **Stap 5: commit** — `feat(status): soort van de open Vraag bepaalt needs mind of needs hands (#546)`

### Taak 3: de controller post een hands-Vraag in plaats van een Teruggegeven

**Bestanden:**
- Wijzig: `internal/dispatch/decide.go` (`Kind`-lijst, `Action`, `runCtx.permission`, `runCtx.prDraft`, `handoff()`, `pushAgain`/`pushAnswer`, een nieuwe `func (c issueCtx) handsQuestion(reason, arg string, restart string) planned` en `func (c runCtx) handsQuestion(...) Action`), `internal/dispatch/apply.go` (apply van `KindHandsQuestion`; `returnOwnWork`), `internal/pusher/outcome.go` (`renderQuestion`: schrijf `need: hands` in de header van de pusher-Vraag; ook `internal/protocol/pushreply.go` als die dezelfde Vraag rendert), `internal/dispatch/judge.go` (alleen lezen: hergebruik)
- Wijzig: `pack/core/headings.toml` (tekst per reden in `nl` en `en`: de optie-teksten `choice_done`/`choice_give_back` en de vraagzin per reden)
- Test: `internal/dispatch/decide_test.go`, `apply_test.go`, `internal/pusher/outcome_test.go` (de gerenderde pusher-Vraag bevat `need: hands`), fixtures `internal/dispatch/testdata/decide/hands-question-*.json`; bestaande `*return*.json`-fixtures die `reason_permission`, `reason_pr_draft`, `reason_skill_missing`, `reason_pusher_off` pinnen gaan mee

**Interfaces:**
- Consumeert: `QuestionMeta{Need, Reason, Restart}` (taak 1).
- Produceert: `KindHandsQuestion Kind = "hands_question"`; `Action.Restart string` (json `restart`); apply post een 🤖 Vraag met `need: hands`, `reason: <sleutel>`, één vraag met opties a "gedaan"/b "geef terug" (aanbevolen `a`), de sessie in de voetregel als die te hervatten is, anders `restart: <triggersleutel>`. Het issue blijft `Controller` zonder label. Een open run (`permission`, `pr_draft`) sluit met uitkomst `runs.Question`; bij `reason_permission` heeft de Action `Stop: true`.

- [ ] **Stap 1: tests** — per rij van de tabel in §A2 één fixture (`reason_permission`, `reason_pr_draft`, `reason_own_work`, `reason_skill_missing`, `reason_pusher_off` via `handoff()`, en de pusher-Vraag zelf `need: hands`, getest in `internal/pusher`) die verwacht: Action `KindHandsQuestion` met juiste `Reason`, `Restart` (`handoff:<id>`, `merge:<pr>:<head>`, …) of `SessionID`, en `Stop` alleen bij permission. Plus `apply_test.go`: de geposte body bevat `need: hands`, `reason:`, de twee opties; geen label op het issue, status blijft `Controller`; `restart` wordt nooit een vrij commando.
- [ ] **Stap 2: rood** — `go test ./internal/dispatch -run 'HandsQuestion|Decide' -v` → FAIL.
- [ ] **Stap 3: implementeren** — de vijf plekken geven `KindHandsQuestion` waar ze nu `returned(reason, …)` geven; het criterium uit de spec (§A2) beslist, twijfel blijft Teruggegeven. `reason_own_work` valt alleen onder A2 als `apply` de werkplek claimt (`restart` = de sleutel van de geclaimde actie). `pusherQuestion` is alleen een predicaat in `decide.go` en post niets: de pusher-Vraag zelf krijgt `need: hands` in `internal/pusher/outcome.go`. Pas `ReturnLabelKey` niet aan.
- [ ] **Stap 4: groen** — `go test ./internal/dispatch`
- [ ] **Stap 5: commit** — `feat(dispatch): hands-Vraag in plaats van Teruggegeven voor een handeling van een mens (#546)`

### Taak 4: het antwoord op een Vraag van de controller

**Bestanden:**
- Wijzig: `internal/dispatch/decide.go` (`answer()`, nieuwe `func (c issueCtx) answerToController(q parsed, ans Comment) (planned, bool)` en `func isGiveBack(answer, optionB string) bool`)
- Test: `internal/dispatch/decide_test.go` + fixtures `testdata/decide/answer-controller-*.json`

**Interfaces:**
- Consumeert: `Action.Restart`, `Header.Fields["reason"]` en `["restart"]` (taak 1, 3).
- Produceert: `answer()` geeft voor een Vraag met `reason`: bij give-back een `KindReturn` met de oorspronkelijke reden (label `needs_hands` via `ReturnLabelKey`), zonder onderzoek (de `Returned` krijgt geen wacht-op-onderzoek, zie taak 6); anders resume van de sessie, of zonder sessie de actie van `restart` opnieuw gebouwd met sleutel `answer:<antwoord-id>`, via `Judge`. Een Vraag van een agent zonder `reason` houdt het gedrag van nu, ook met `need: hands`; zonder sessie en zonder `reason` blijft `reason_answer_no_session` bestaan voor oude Vragen.

- [ ] **Stap 1: tests** — fixtures: `b` → Returned; ` B ` → Returned (Review Focus 1); `GEEF TERUG` (nl-tekst) → Returned; `gedaan, secret staat` → resume met `AnswerPrompt`; Vraag met `restart: handoff:<id>` en geen sessie → Handoff opnieuw beoordeeld, sleutel `answer:<id>`; `restart` naar een comment die niet meer bestaat → Returned `reason_answer_no_run`; Vraag van agent met `need: hands` zonder `reason` → ongewijzigd gedrag.
- [ ] **Stap 2: rood** — `go test ./internal/dispatch -run 'Answer' -v` → FAIL.
- [ ] **Stap 3: implementeren** — `isGiveBack` vergelijkt na `strings.ToLower`/`Fields` met `"b"` en met de optie-b-tekst uit `protocol.Heading("choice_give_back", language)`.
- [ ] **Stap 4: groen** — `go test ./internal/dispatch`
- [ ] **Stap 5: commit** — `feat(dispatch): antwoord op een hands-Vraag hervat of geeft terug (#546)`

### Taak 5: skills die om een handeling vragen geven `--need hands`

**Bestanden:**
- Wijzig: de skills onder `pack/core/skills/` die `lighthouse ask` gebruiken voor een handeling van een mens (zelf pushen, met de hand testen, een secret zetten): vind ze met `grep -rn "lighthouse ask" pack/core/skills/`; plus de installatiekopie via `go run ./cmd/lighthouse init --upgrade`
- Test: een nieuwe Go-test `internal/packcontract/needhands_test.go` (naar het voorbeeld van `closeissue_test.go`, dat `pack/core/skills` leest); `tests/pack/` heeft geen Go-package

- [ ] **Stap 1: test** — een pack-test die voor elke genoemde skill eist dat het `ask`-voorbeeld `--need hands` bevat (en dat een mind-vraag het niet heeft).
- [ ] **Stap 2: rood** — `go test ./internal/packcontract -run Need -v` → FAIL.
- [ ] **Stap 3: aanpassen** — voeg `--need hands` toe waar de vraag een handeling is; twijfel = `mind`.
- [ ] **Stap 4: groen** — zelfde commando, daarna `go run ./cmd/lighthouse init --upgrade` en `git diff --stat` (alleen de verwachte kopieën).
- [ ] **Stap 5: commit** — `feat(pack): skills vragen een handeling met --need hands (#546)`

---

## Deel B — de controller onderzoekt een teruggave

### Taak 6: protocol-soort 🤖 Onderzocht, nieuwe redenen, migratie voor trigger en meting

**Bestanden:**
- Maak: `internal/store/migrations/0020_runs_investigate.sql` (trigger-CHECK uitbreiden met `'investigate'`, kolommen `measure_dirty`, `measure_unpushed`, `measure_remote_sha`, alle nullable. Volg NIET het patroon van `0008`: `foreign_keys` staat aan en `setups`, `usage`, `trajectory_events` en de 0013-tabellen verwijzen naar `runs(id)`; `runs` heeft ook `pushed_sha`, `trajectory_id`, `assignment` (met CHECK) en vier indexen. Volg het geteste herbouwrecept in `internal/store/migrate_test.go:790-869`: `PRAGMA defer_foreign_keys = ON`, stage-kopie van alle huidige kolommen, de volledige huidige `CREATE TABLE` met de verruimde CHECK plus de drie nieuwe kolommen, en alle indexen opnieuw aanmaken)
- Wijzig: `internal/store/migrate_test.go`, `internal/runs/history.go` (`Row.EndedAt` + `rowColumns` + `scanRow`, nodig voor de B4-detectie in taak 7), `internal/runs/runs.go` (`Claim`/`Row`: `MeasureDirty, MeasureUnpushed *bool`, `MeasureRemoteSHA string`; nieuwe `func SetMeasure(ctx, db, runID, dirty, unpushed bool, remoteSHA string) error`), `internal/protocol/header.go` (`KindInvestigated Kind = "investigated"` in `kinds`), `internal/protocol/render.go` (`RenderInvestigated(label, cause, body, session, language string) string`), `pack/core/headings.toml` (`kind_investigated`, `reason_investigate_wrote`, en een regel voor de nieuwe reden in `nl` en `en`; `reason_no_handoff` bestaat al)
- Test: `internal/store/migrate_test.go`, `internal/runs/runs_test.go`, `internal/protocol/render_test.go`

**Interfaces:**
- Produceert: `protocol.KindInvestigated`, `RenderInvestigated`, velden `label` (`needs_hands`|`needs_mind`) en `cause`; `runs.SetMeasure`; trigger `investigate` aanvaard door `runs.Take`.

- [ ] **Stap 1: tests** — `TestMigrate0020` (een bestaande rij overleeft met `pushed_sha`, `trajectory_id` en `assignment` intact, kindrijen in `setups`/`usage` blijven staan, `PRAGMA foreign_key_check` is leeg, de indexen bestaan, een `investigate`-rij kan erin); `TestSetMeasureRoundTrip`; `TestRowEndedAt` (een gesloten rij geeft `EndedAt`, een open rij nul); `TestRenderInvestigatedParses` (parse geeft `Kind == KindInvestigated` en `label`/`cause`); `TestClassifyInvestigatedIsOther` (Classify telt Onderzocht niet als vraag).
- [ ] **Stap 2: rood** — `go test ./internal/store ./internal/runs ./internal/protocol -v` → FAIL.
- [ ] **Stap 3: implementeren** — zoals genoemd; `Classify` geeft `StateOther` voor `KindInvestigated`.
- [ ] **Stap 4: groen** — zelfde commando.
- [ ] **Stap 5: commit** — `feat(protocol): Onderzocht, reden investigate_wrote en meetkolommen in runs (#546)`

### Taak 7: de regel `investigate`, wachten op het onderzoek en de B4-grenzen

**Bestanden:**
- Wijzig: `internal/dispatch/decide.go` (`next()`: `retry, investigate, finishReturn, …`; nieuwe `func (c issueCtx) investigate() (planned, bool)`; `finishReturn` slaat een Teruggegeven over die aan §B1 voldoet; `ReturnLabelKey` blijft; `triggerComment` kent het voorvoegsel `investigate:`), `internal/dispatch/apply.go` (apply van `KindReturn`: bij `Action.AwaitInvestigation` geen label, geen status; `apply` kent geen `issueCtx` en beslist dit dus niet zelf), `internal/dispatch/decide_idle.go` (eigen Onderzocht telt niet), `internal/cli/run.go` (`runKinds`: `KindStart` met trigger `investigate` gaat al door; controleer, voeg niets toe tenzij nodig)
- Test: `internal/dispatch/decide_test.go`, `apply_test.go`, fixtures `testdata/decide/investigate-*.json`

**Interfaces:**
- Produceert: `const triggerInvestigate = "investigate"`; `func (c issueCtx) investigable(last *parsed) bool` (§B1 + §B4 in één plek, hergebruikt door `finishReturn` en door `decide` bij het bouwen van de `KindReturn`); `Action.AwaitInvestigation bool` (json `await_investigation`): `decide` zet hem als de Teruggegeven die deze Action post aan `investigable` voldoet, `apply` slaat dan label en status over; bij `false` geldt de weg van nu; `investigate()` geeft een `KindStart` met `Trigger: triggerInvestigate`, `TriggerKey: "investigate:<comment-id>"`, `Command: ""`, de teruggave- en transcriptgegevens in `Prompt`; `Branch`, profiel en node uit de runrij die teruggaf (`rowPlacement`), en bij een Teruggegeven zonder runrij of sessie (`reason_bad_handoff`, `reason_not_allowed`, `reason_repeat_handoff`, `reason_answer_no_session`, `reason_state_lost`, parkeermarkering) uit de laatste runrij van het issue, anders `issueBranch()`; is er geen bruikbare branch (leeg), dan voldoet de Teruggegeven niet aan §B1 en blijft `finishReturn` (`Native` en `Skip` zoals een resume). `Action.AcceptOwnWork bool` (json `accept_own_work`) is niet nodig: apply en `workplace.Launch` herkennen de trigger zelf (taak 8).

- [ ] **Stap 1: tests (fixtures)** — één per voorwaarde: Teruggegeven na `reason_no_handoff` → start `investigate`; `reason_needs_brainstorm` en `reason_interactive` → `finishReturn` (label `needs_mind`, geen onderzoek); regel 13 met actieve blokkade → idem; open run → niets; sleutel al gebruikt (`spent`) → `finishReturn`; Teruggegeven met een run van trigger `investigate` als laatste → geen onderzoek; Teruggegeven direct na een eigen Onderzocht → geen onderzoek; Teruggegeven na een Handoff van een onderzoeksrun zonder tussenliggende andere Handoff → geen onderzoek, mét een andere Handoff ertussen → wél (AC5); teruggaven van `returnFixPR`/`recoverReturn`/`returnStartFailed` tweede poging → label en `To do`; een sessieloze Teruggegeven (`reason_bad_handoff`) zonder runrij → start met `issueBranch()` of `finishReturn`, nooit een start met lege `Branch`; `apply_test.go` voor `KindReturn` met én zonder `AwaitInvestigation`; rem dicht (pauze, usage, slots) → `KindDefer`, issue blijft zonder label, en de volgende tick met open rem start precies één keer (Review Focus 5).
- [ ] **Stap 2: rood** — `go test ./internal/dispatch -run 'Investigate|Return' -v` → FAIL.
- [ ] **Stap 3: implementeren** — `investigable` leest de laatste protocol-comment (token-login), de redenen en `c.repo.History`; een Handoff "is van een onderzoeksrun" als zijn tijd valt tussen `StartedAt` en `EndedAt` (taak 6) van een runrij met trigger `investigate` van dit issue; test beide kanten van het venster. Mislukt de start na `retry`, dan de weg van nu (label, `To do`). Bestaande fixtures `*return*.json` en `apply_test.go` die gedrag pinnen dat nu vervalt: lees ze, pas aan alleen waar §B1 het nieuwe gedrag voorschrijft, en zeg in de commit welke.
- [ ] **Stap 4: groen** — `go test ./internal/dispatch ./internal/cli`
- [ ] **Stap 5: commit** — `feat(dispatch): regel investigate na een Teruggegeven (#546)`

### Taak 8: de onderzoeksrun starten — instructies uit de binary, eigen werk aannemen, meting bij de start

**Bestanden:**
- Maak: `internal/dispatch/investigate.go` (`const investigateInstructions` of `embed`-bestand `investigate_instructions_nl.md`/`_en.md` + `func InvestigateInstructions(language string) string`; `func InvestigatePrompt(a Action, last Comment, transcript string) string`)
- Wijzig: `internal/dispatch/apply.go` (`start()` en de `OwnWorkError`-tak: nu `if a.Kind == KindResume { own = nil }` → ook `a.Trigger == triggerInvestigate`; schrijf de binary-instructies voor deze trigger in plaats van `instructions/run.md` en zeg in de commit of de generieke regels daaruit (hoe een run post en eindigt) erin zijn opgenomen; zet `Tools` zonder Edit/Write/NotebookEdit; leg de meting vast met `runs.SetMeasure` na de claim), `internal/workplace/workplace.go` (`LaunchSpec.AcceptOwnWork bool`), `internal/workplace/lifecycle.go` (`Launch`: `l.Mode == "resume" || l.AcceptOwnWork`), `internal/workplace/carrier.go` (weigerlijst `git commit` en `git push` voor deze run; kies PreToolUse-regel of permissieregel en zeg welke in de commit), `internal/dispatch/instructions.go` (alleen lezen)
- Test: `internal/dispatch/apply_test.go`, `internal/workplace/lifecycle_test.go`, `carrier_test.go`, `internal/dispatch/investigate_test.go`

**Interfaces:**
- Consumeert: `triggerInvestigate`, `runs.SetMeasure` (taak 6, 7).
- Produceert: `LaunchSpec.AcceptOwnWork`; een verse sessie (`--session-id`, nooit `--resume`) voor de onderzoeksrun; `InvestigateInstructions(language)` die zegt: lees transcript, SDD-grootboek `.superpowers/sdd/`, `git log origin/<branch>..HEAD`, `git status`, issue-comments; draai de testopdracht niet; schrijf niets; post óf een 🤖 Handoff (zelfde kop als de vorige Handoff, of de kop van de runrij die teruggaf met `anchor: #<nr>`), óf een 🤖 Onderzocht met `label` en `cause`. De agent kan `RenderInvestigated` niet aanroepen: de instructies bevatten daarom een exact sjabloon van de comment, inclusief de voetregel `<sub>session <uuid></sub>` met het sessie-id uit `LIGHTHOUSE_CONTROLLER_RUN` (controleer in de code dat dit het `--session-id` van de run is), want `settle` rekent een Onderzocht alleen aan de rij toe via die voetregel.

- [ ] **Stap 1: tests** — `TestStartInvestigateAcceptsOwnWork` (werkplek met eigen werk start, geen `returnOwnWork`; een `KindStart` met andere trigger geeft het nog wel); `TestLaunchAcceptOwnWork` (Prepare geeft `OwnWorkError`, Launch gaat door als `AcceptOwnWork`, faalt zonder); `TestInvestigateArgs` (`--tools=` bevat geen `Edit`, `Write`, `NotebookEdit`; `--session-id` en geen `--resume`; `--append-system-prompt-file` wijst naar een bestand met `InvestigateInstructions`); `TestInvestigateMeasuredAtStart` (de runrij heeft `MeasureDirty`, `MeasureUnpushed` en `MeasureRemoteSHA` na de claim; een nepper in de test, óók een test voor een run op `self` zonder ingespoten `GitMeter`); `TestInvestigateTemplateParses` (het sjabloon uit `InvestigateInstructions`, ingevuld, parst als `KindInvestigated` met `label`, `cause` en de sessie); geen worktree meer → `Prepare` maakt er een vanaf `origin/<branch>`.
- [ ] **Stap 2: rood** — `go test ./internal/dispatch ./internal/workplace -run 'Investigate|AcceptOwnWork' -v` → FAIL.
- [ ] **Stap 3: implementeren** — zoals genoemd. De meting volgt `gitOf`/`localGit` in `internal/workplace/lifecycle.go`: op `self` (node `""`) `workplace.Dirty`/`Unpushed` met een `Runner` op het pad van de werkplek (de `GitMeter` geeft daar `ErrNotMeasurable`, `workplace.go:124-127`), op een node de `GitMeter`; de remote-sha via `git ls-remote` vanuit de checkout van de controller (`Repo.Dir`) tegen `origin`, niet vanuit het worktreepad (dat bestaat niet op de controllerhost voor een node-run). Antwoordt de meting niet, dan blijft de kolom NULL (= onbekend, zie taak 9). Voeg het voorvoegsel `investigate:` toe aan `triggerComment` (taak 7).
- [ ] **Stap 4: groen** — `go test ./internal/dispatch ./internal/workplace`
- [ ] **Stap 5: commit** — `feat(dispatch): start van de onderzoeksrun met instructies uit de binary (#546)`

### Taak 9: afsluiting in settle, meting na afloop, `finishInvestigated`

**Bestanden:**
- Wijzig: `internal/cli/tick.go` (`measure`/`runProbe.measure`: hier worden alle `RunState`'s van open runs gebouwd, `dispatch.Input.Runs` is "set by the caller"; meet voor een open rij met trigger `investigate` Dirty, Unpushed en `git ls-remote`, ook voor `self`, met een test voor een node die niet antwoordt), `internal/dispatch/runstate.go` (`RunState.After *Measure`; `Measure{Dirty, Unpushed bool; RemoteSHA string; OK bool}`), `internal/dispatch/gather.go` (alleen het type van `Input.Runs`, indien nodig), `internal/dispatch/decide.go` (`settle()`: eigen tak voor `row.Trigger == triggerInvestigate` direct na de comment-scan en vóór de `done`/`handoff`/`question`-switch (anders sluit een Handoff de rij zonder meting); nieuwe `func (c runCtx) investigateOutcome() (Action, bool)`; nieuwe regel `finishInvestigated` in `next()` na `finishReturn`; `KindFinishReturn` hergebruiken of nieuw `KindFinishInvestigated`), `internal/dispatch/apply.go` (apply van Onderzocht: label uit `label`-veld, `To do`; geen label bij mislukken → `finishInvestigated`), `internal/dispatch/decide_idle.go`
- Test: `internal/dispatch/decide_test.go`, `apply_test.go`, `internal/cli/tick_test.go` (de meting na afloop vult `RunState.After` voor een onderzoeksrij; zonder dit blijft `After` nil en sluit elk onderzoek als `reason_investigate_wrote`), fixtures `testdata/decide/investigate-settle-*.json`

**Interfaces:**
- Consumeert: `runs.Row.Measure*` (taak 6), `protocol.KindInvestigated` (taak 6).
- Produceert: `investigateOutcome` sluit de run op: Handoff → `closed(runs.Handoff)` en de tick start de volgende fase; Onderzocht → `closed(runs.Returned)` met label uit het veld (`needs_hands`/`needs_mind`) naar `To do`; anders (klaar zonder beide, stilte, time-out) → `returned("reason_no_handoff", …)`, ook met een PR. Is `Dirty`, `Unpushed` of `RemoteSHA` anders dan bij de start, of is de meting niet `OK`, dan altijd `returned("reason_investigate_wrote", …)` met `needs_hands` en telt de uitkomst niet (AC2). Geen `mergeReady`, `prDraft`, fix-pr-start of groen voor deze rij (AC7).

- [ ] **Stap 1: tests (fixtures)** — onderzoeksrij met Handoff + gelijke meting → close `Handoff`; met Onderzocht `needs_hands` → label en `To do`, één label (AC4); zonder beide → `reason_no_handoff`; Handoff maar `Dirty` verschilt → `reason_investigate_wrote` (AC2); Handoff maar remote-sha verschilt → idem; Handoff maar node antwoordt niet (`OK: false`) → idem (Review Focus 3); onderzoeksrij met groene eigen PR → geen merge; met draft-PR → niet gestopt; Onderzocht zonder label op het issue → `finishInvestigated` zet label en `To do` opnieuw; `idle` telt een eigen Onderzocht niet.
- [ ] **Stap 2: rood** — `go test ./internal/dispatch -run 'InvestigateSettle|FinishInvestigated|Idle' -v` → FAIL.
- [ ] **Stap 3: implementeren** — de meting na afloop hoort bij de tick-kant (`internal/cli/tick.go`, vóór `decide`), omdat een Handoff de run sluit én de volgende fase in dezelfde tick start. `Handoff` mag alleen de kop hebben die de run zelf post; de tick start de fase met bestaande regels.
- [ ] **Stap 4: groen** — `go test ./internal/dispatch ./internal/cli`
- [ ] **Stap 5: commit** — `feat(dispatch): eigen afsluiting, meting en finishInvestigated voor het onderzoek (#546)`

### Taak 10: docs, changelog, dogfood

**Bestanden:**
- Wijzig: `docs/tick.md` (regels `investigate` en `finishInvestigated`, eigen afsluiting bij de settle-regels, §B1–B4 onder *Teruggegeven en het statusmodel*, nieuwe redenen in de redentabel, "post een Handoff om te hervatten" aangepast, de hands-Vraag bij regel 12 en 16 en bij de andere redenen uit §A2), de protocol-docs (zoek `docs/` op `kind_returned` of `🤖 Vraag`: velden `need`, `reason`, `restart`, soort 🤖 Onderzocht met `label` en `cause`), `pack/core/headings.toml` (alle talen van het pack compleet)
- Maak: `changelog.d/issue-546-mens-nodig-en-onderzoek.md` (frontmatter `type: added`, Nederlandse tekst)
- Test: `docs`-lint en `md-link-check`, `go test ./internal/packcontract`

- [ ] **Stap 1: schrijven** — docs en fragment zoals genoemd; relatieve links naar bestaande doelen.
- [ ] **Stap 2: dogfood** — `go run ./cmd/lighthouse init --upgrade`, daarna nogmaals: uitvoer moet `No changes.` zijn.
- [ ] **Stap 3: volledige check** — `lighthouse imports check` en het `[test_gate] command`; `cd web && npm test`.
- [ ] **Stap 4: commit** — `docs(tick): onderzoek van een teruggave en mens nodig als Vraag (#546)`

---

## Zelfreview

- **Dekking van de spec:** A1→taak 1+5, A2→3, A3→4, A4→2, B1/B2/B4→7, B3→8+9, B5→10; AC1–7→7/9, AC8→1, AC9→3+4, AC10→2, AC11→7.
- **Open voor de bouwer (spec, *Wat de bouwer beslist*):** de exacte redenlijst van §A2, de vorm van prompt en instructies, PreToolUse- of permissieregel voor de weigering, de fixture-namen. Dit plan is één plan met twee delen: deel A is op zichzelf shipbaar (taak 1–5) en mag eerst in een PR als de bouwer dat wil.
