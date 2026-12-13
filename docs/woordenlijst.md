# Woordenlijst

Deze lijst is de ene bron voor de domeintaal van lighthouse: de Nederlandse term, de naam in de code en wat de term betekent. Ze bevat alleen termen die uiteenlopen of die tot verwarring leiden; de structuur van de code staat in [architecture/README.md](architecture/README.md).

Een rij met "afwijkend" heeft twee namen of twee betekenissen voor één term; de paden staan erbij. Dat is een vaststelling, geen voorstel tot hernoemen.

| Term (nl) | Naam in code (en) | Definitie | Zie |
| --- | --- | --- | --- |
| run | `RunState` (`internal/dispatch/runstate.go`), `RunView` (`internal/dispatch/view.go`) | Eén agentsessie die de dispatcher voor een issue of een geplande taak start. `RunState` is wat een tick van een open run mat, `RunView` de rij die de UI leest. | [architecture/dispatcher.md](architecture/dispatcher.md) |
| controller-run | geen eigen type; de omgevingsvariabele `LIGHTHOUSE_CONTROLLER_RUN` (`internal/cli/ask.go`, `askSessionEnv`) | Een run die de dispatcher zelf start, in tegenstelling tot een sessie die een mens opent. De variabele draagt het sessie-id en maakt hooks als `workflow-push-gate` actief. | [architecture/dispatcher.md](architecture/dispatcher.md) |
| traject | afwijkend: `Trajectory` in `internal/review/record.go:711` en `Trajectory` in `internal/telemetry/report/load.go:27` | Een issue in een repo, gevolgd van routering tot merge. In `review` is het alleen de sleutel `Repo` + `Issue` waar een record bij hoort; in `telemetry/report` is het de rij met wat de UI ervan meet (`PlanTasks`, `Route`, ...). | [architecture/dispatcher.md](architecture/dispatcher.md) |
| werkplek | `Workplace` (`internal/workplace/workplace.go:104`), de ruimte zelf is `Workspace` (`internal/workplace/workplace.go:21`) | De kant van de dispatcher die een run een plek geeft: klaarzetten, starten, sessies lezen, stoppen, opruimen. De `Workspace` is wat `Prepare` teruggeeft (ID, pad, branch). | [workplace.md](workplace.md) |
| worktree | geen eigen type; `WorktreeRoot` (`internal/workplace/kennforge/adapter.go:504`), het pad in `Workspace.Path` | De git-worktree waarin een run werkt. De adapter `local` maakt er een, `kenn-forge` laat kenn-forge dat doen. | [workplace.md](workplace.md) |
| stand | afwijkend: `levels.Stand` (`internal/levels/levels.go:15`, `off`/`log`/`on`) en `workplace.Stand` (`internal/workplace/workplace.go:30`, `Working`/`Waiting`/`Done`) | Twee ongerelateerde betekenissen. Bij niveaus is het de stand van één component (uit, loggend, aan); bij de werkplek de grove toestand van een sessie (bezig, wachtend, klaar). | [levels.md](levels.md), [workplace.md](workplace.md) |
| niveau | geen eigen type; de naam (`light`, `standard`, `strict`) die `levels.Resolve` (`internal/levels/levels.go:108`) als string krijgt | Een instapniveau dat de stand van elke component van de pack vastlegt. Let op: `history.Level` (`internal/history/report.go:21`) is iets anders, een aanbevolen niveau met reden. | [levels.md](levels.md) |
| rem | afwijkend: `dispatch.Brake` (`internal/dispatch/brake.go:15`) en `commitgate.Brake` (`internal/commitgate/brake.go:15`) | Twee remmen. De dispatch-rem is de hostbrede toestand die een tick leest (gepauzeerd, usage-venster, slots, vrij hostgeheugen). De commitgate-rem meldt of de geheugenrem (een systemd-slice met `MemoryHigh`/`MemoryMax`) aanwezig is. | [architecture/dispatcher.md](architecture/dispatcher.md) |
| teruggave | afwijkend: `issuestate.Returned` (`internal/issuestate/giveback.go:15`) en `overview.Returned` (`internal/overview/overview.go:36`) | Een issue dat naar een mens teruggaat. `issuestate.Returned` is het resultaat van `Return` (labelwijziging, bordstatus ervoor); `overview.Returned` is een teruggegeven issue met de reden uit de header, voor het overzicht. | [architecture/dispatcher.md](architecture/dispatcher.md) |
| handoff | `Handoff` (`internal/protocol/handoff.go:16`), parser `ParseHandoff` | De velden van een `🤖 Handoff`-kop in een issuecommentaar, waarmee een run de volgende stap en de baan (`Lane`) doorgeeft. | [architecture/core.md](architecture/core.md) |

## Consequent gebruik

Er is bewust geen check op consequent termgebruik (uitgangspunt D): synoniemen automatisch vinden geeft vooral vals alarm, en een check heeft pas zin als de lijst een paar weken stabiel is. Heroverweeg het dan.
