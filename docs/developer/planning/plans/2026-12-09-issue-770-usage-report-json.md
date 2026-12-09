# Het usage-rapport als JSON (`lighthouse usage report`) — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntaxis (`- [ ]`).

**Doel:** `lighthouse usage report` print hetzelfde `usage.Report` als `GET /api/usage`, zonder draaiende `serve`, en `get-usage` verdwijnt uit de tijdelijke uitzonderingen van de pariteitscheck.

**Architectuur:** `usage.Reporter.Report` is al de ene Go-functie achter het endpoint. Een nieuwe constructor `usage.DefaultReporter()` bouwt de Reporter uit `usage.DefaultPaths()`; `serve` en het nieuwe commando gebruiken allebei die constructor. Het commando is een dunne schil (`printReport`) die het rapport als JSON schrijft, naar het voorbeeld van `printCodex`.

**Tech Stack:** Go, cobra, huma (server), `go test`.

**Spec:** [`docs/developer/planning/specs/2026-12-08-cli-eerst-design.md`](../specs/2026-12-08-cli-eerst-design.md), issue 6.

## Keuzes (met onderbouwing)

- **Naam: `lighthouse usage report`.** Een subcommando van de bestaande groep `usage` (naast `refresh`, `tick`, `codex`, `alarm`), genoemd naar het type `usage.Report`. De milestone laat namen open; `usage codex` is het precedent voor "print een bron als JSON".
- **Altijd JSON, geen `--json`-vlag.** Net als `usage codex` print dit commando alleen JSON; een tweede uitvoervorm heeft geen lezer. De JSON komt uit `marshalNoEscape(report, "  ")` (ingesprongen, zonder HTML-escaping).
- **"Vers lezen" betekent: geen cache van `serve`, geen meting door het commando.** Het commando bouwt een eigen `Reporter` en leest de Claude-cache en het failure-bestand van schijf; Codex wordt per aanroep gemeten (een nieuwe Reporter heeft geen eerdere meting om te hergebruiken, `internal/usage/report.go` `codexReport`). Het commando start `claude -p /usage` **niet**: dat doen `refresh` en `tick`, het kost een Claude-aanroep, en `Reporter` "writes nothing". Zonder Claude-cache zegt het rapport zelf `not_measurable`, zoals het endpoint. Dit past bij de No-Gos van de milestone (geen gedeelde cache, niet via HTTP).
- **Exitcode 0 bij elk rapport.** De toestand (`not_measurable`, `stale`) staat in de JSON, zoals bij het endpoint dat dan ook 200 geeft. Anders dan `usage codex`, dat zonder rapport geen uitvoer heeft en daarom `errSilent` (exit 1) geeft. Een schrijffout op stdout is wel een fout.
- **Vergelijking na decoderen, niet byte voor byte.** huma en `marshalNoEscape` verschillen in inspringing en escaping. De pariteitstest decodeert beide uitvoeren naar `usage.Report` en vergelijkt met `reflect.DeepEqual`; dat bewijst "hetzelfde type, dezelfde functie".

## Globale randvoorwaarden

- Artefacten (docs, changelog, commitberichten) in het Nederlands; code, namen en commentaar in het Engels (`[project] code_language`).
- Atomaire Conventional Commits; elke PR een fragment in `changelog.d/`.
- Voor elke commit: `[test_gate] command` uit `lighthouse.toml` en `lighthouse imports check`. Nooit `--no-verify`.
- Niets onder `pack/` verandert, dus geen `init --upgrade` nodig; controleer dat met `git diff --stat` voor de laatste commit.

## Review focus

- Geen `~/.cache/lighthouse` (geen cache, `DefaultPaths` faalt of leeg): rapport met `not_measurable`, exit 0, geen paniek (Taak 1 en 2).
- Codex niet meetbaar: `claude`-deel blijft gevuld, `codex` toont `not_measurable`, exit 0 (Taak 2).
- Het commando schrijft niets (geen alarm, cache of bestand) (Taak 2).

## Bestanden

- Wijzig `internal/usage/report.go`: constructor `DefaultReporter`.
- Wijzig `internal/cli/serve.go:229-233`: gebruik `usage.DefaultReporter()`.
- Wijzig `internal/cli/usage.go`: subcommando `report`, functie `printReport`, `Long` van de groep.
- Wijzig `internal/cli/api_parity_test.go`: `get-usage` van `parityExceptions` naar `parityCommands`.
- Test: `internal/usage/report_test.go` (of het bestaande testbestand van `Reporter`), `internal/cli/usage_test.go`.
- Docs: `docs/usage-venster.md`, `docs/architecture/usage.md`, `changelog.d/usage-report-json.md`.

### Taak 1: één constructor voor de Reporter

**Bestanden:**
- Wijzig: `internal/usage/report.go`, `internal/cli/serve.go:229-233`
- Test: het bestaande testbestand van `Reporter` in `internal/usage/`

**Interfaces:**
- Produceert: `func DefaultReporter() *Reporter` — `ReadCodex: ReadCodex`, `Now: time.Now`; zijn `DefaultPaths()` een fout, dan blijven `Cache` en `Failure` leeg (zoals nu in `serve.go`).

- [ ] **Stap 1: faalende test** `TestDefaultReporterUsesDefaultPaths`: zet `XDG_CACHE_HOME` (of de variabele die `DefaultPaths` leest; lees de functie) op `t.TempDir()`, roep `DefaultReporter()` aan en verwacht `r.Cache == paths.Cache()`, `r.Failure == paths.Failure()`, `r.ReadCodex != nil`, `r.Now != nil`. Tweede geval `TestDefaultReporterWithoutPaths`: omgeving waarin `DefaultPaths` een fout geeft (zonder `HOME` en `XDG_CACHE_HOME`): `Cache == ""` en `Failure == ""`.
- [ ] **Stap 2:** `go test ./internal/usage/ -run DefaultReporter` — verwacht: FAIL (`DefaultReporter` bestaat niet).
- [ ] **Stap 3:** implementeer `DefaultReporter` in `internal/usage/report.go` en vervang in `serve.go` de drie regels `rep := &usage.Reporter{…}` plus het `if paths…`-blok door `rep := usage.DefaultReporter()`.
- [ ] **Stap 4:** `go test ./internal/usage/... ./internal/cli/...` — verwacht: PASS.
- [ ] **Stap 5: commit** `refactor(usage): DefaultReporter bouwt de Reporter voor serve en CLI (#770)`.

### Taak 2: `lighthouse usage report`

**Bestanden:**
- Wijzig: `internal/cli/usage.go`
- Test: `internal/cli/usage_test.go`

**Interfaces:**
- Consumeert: `usage.DefaultReporter()` (Taak 1), `marshalNoEscape(v any, indent string) ([]byte, error)`.
- Produceert: `func printReport(ctx context.Context, out io.Writer, report func(context.Context) usage.Report) error` — schrijft `marshalNoEscape(report(ctx), "  ")` naar `out`; geeft een marshal- of schrijffout terug, nooit `errSilent`.

- [ ] **Stap 1: faalende tests.**
  - `TestPrintReportWritesJSON`: een `report`-functie die een vast `usage.Report` geeft (Claude `not_measurable`, Codex gevuld); decodeer de uitvoer naar `usage.Report` en verwacht gelijkheid met de invoer; fout is `nil`.
  - `TestPrintReportNotMeasurableExitsZero`: rapport met beide bronnen `not_measurable` geeft `nil`, niet `errSilent`.
  - `TestUsageReportCommandHasNoArgs`: root met alleen `newUsageCommand()`, `SetArgs("report", "extra")` geeft een fout met exit 1: een kale `cobra.NoArgs` geeft in `execute` (`internal/cli/root.go`) code 1, net als `usage codex` en `usage alarm` (exit 2 komt alleen van een `usageErr`-wrapper en krijgt `report` bewust niet).
- [ ] **Stap 2:** `go test ./internal/cli/ -run 'PrintReport|UsageReport'` — verwacht: FAIL.
- [ ] **Stap 3:** implementeer `printReport` en voeg het subcommando `report` toe (`Use: "report"`, `Short: "Print the Claude and Codex usage report as JSON"`, `Args: cobra.NoArgs`, `RunE` roept `printReport(cmd.Context(), cmd.OutOrStdout(), usage.DefaultReporter().Report)` aan; registreer het in `cmd.AddCommand`). Breid de `Long` van de groep uit met één zin: `report` prints what `GET /api/usage` returns, writes nothing and exits 0.
- [ ] **Stap 4:** dezelfde `go test`-regel — verwacht: PASS; daarna `go test ./internal/cli/...`.
- [ ] **Stap 5: commit** `feat(usage): usage report print het rapport van /api/usage als JSON (#770)`.

### Taak 3: pariteit met het endpoint en de pariteitscheck

**Bestanden:**
- Wijzig: `internal/cli/api_parity_test.go`
- Test: `internal/cli/usage_test.go`

**Interfaces:**
- Consumeert: `printReport` (Taak 2); `server.New(web.FS(), server.Deps{Report: rep.Report, …})` zoals in `serve.go`; `Deps` heeft meer velden, kijk wat `server.New` minimaal nodig heeft (zie `internal/server/server_test.go` voor een minimale `Deps`).

- [ ] **Stap 1: faalende test** `TestUsageReportEqualsAPIUsage`: bouw één `usage.Reporter` met vaste `Now`, een `Cache`-bestand in `t.TempDir()` (schrijf met `usage` het formaat dat `ReadState` leest; zie de bestaande tests van `Reporter`) en een vaste fake `ReadCodex`. Haal via `httptest` `GET /api/usage` op (zet `req.Host = "127.0.0.1"`: `server.New` weigert elke andere Host met 403, zie de `get`-helper in `internal/server/server_test.go`) uit `server.New(…, Deps{Report: rep.Report})` en schrijf `printReport(ctx, &buf, rep.Report)`. Decodeer beide naar `usage.Report` en vergelijk met `reflect.DeepEqual`. Voeg een tweede paar toe met lege `Cache` (`not_measurable`).
- [ ] **Stap 2:** `go test ./internal/cli/ -run UsageReportEqualsAPIUsage` — verwacht: PASS als Taak 2 af is (de test legt de gelijkheid vast). Om de test te laten kloppen, breek tijdelijk `printReport` (bijvoorbeeld door `Codex` leeg te laten) en zie hem FAILen; herstel daarna.
- [ ] **Stap 3:** verplaats in `api_parity_test.go` de regel `get-usage` uit `parityExceptions` naar `parityCommands` met het pad van het commando (kijk hoe de bestaande paden daar geschreven zijn, bijvoorbeeld `"usage report"`).
- [ ] **Stap 4:** `go test ./internal/cli/ -run Parity` — verwacht: PASS. Controleer dat de uitzonderingenlijst `#770` niet meer noemt: `git grep -n '#770' internal/cli/api_parity_test.go` geeft geen treffer.
- [ ] **Stap 5: commit** `test(cli): usage report is gelijk aan /api/usage; get-usage uit de tijdelijke uitzonderingen (#770)`.

### Taak 4: documentatie en changelog

**Bestanden:**
- Wijzig: `docs/usage-venster.md` (nieuwe sectie `## Rapport`, de lijst onder `## Commando's` en de sectie `## API`), `docs/architecture/usage.md:35`
- Maak: `changelog.d/usage-report-json.md`

- [ ] **Stap 1:** beschrijf in `docs/usage-venster.md` een sectie `## Rapport` (Nederlands): `lighthouse usage report` print het rapport van `GET /api/usage` als JSON (velden `claude` en `codex`, toestanden uit de bestaande sectie van het endpoint), leest vers van schijf zonder `serve`, meet Claude niet zelf (dat doen `refresh` en `tick`; zonder cache `not_measurable`), meet Codex bij elke aanroep, schrijft niets en geeft exit 0. Voeg het commando toe aan de lijst onder `## Commando's` en verwijs in `## API` naar het commando. Formuleer "schrijft niets" als: schrijft geen lighthouse-cache, alarm of bestand; Codex wordt gemeten via `codex app-server`, zoals bij `usage codex` (die bewaart zijn eigen staat in de Codex-home).
- [ ] **Stap 2:** noem het commando in `docs/architecture/usage.md` bij de beschrijving van `lighthouse usage`, en controleer `docs/developer/areas/usage.md` op een lijst van commando's.
- [ ] **Stap 3:** schrijf `changelog.d/usage-report-json.md` met front matter `type: added` en één regel (naar het voorbeeld van de andere fragmenten) over het nieuwe commando.
- [ ] **Stap 4:** `.claude/hooks/lighthouse/run.sh md-link-check` is groen (de hook draait bij het schrijven); voer `[test_gate] command` en `lighthouse imports check` uit — verwacht: groen.
- [ ] **Stap 5: commit** `docs(usage): usage report en changelog (#770)`.

## Zelfreview

- Dekking: AC1 (Taak 1–3), AC2 (keuze "vers" + Taak 2), AC3 (Taak 3), AC4 (Taak 4).
- Open punt voor de uitvoerder: `web/openapi.json` hoeft niet te veranderen (het endpoint blijft gelijk); bevestig dat `go test ./...` groen blijft.
