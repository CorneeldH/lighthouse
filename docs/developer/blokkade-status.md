# Blokkade en bordstatus

Wie zet een issue op `Controller`, `In progress` of `To do`, en welke schrijver controleert
daarbij het blokkadelabel `blocked_issue`? Dit document is de controle van issue #1135: een
issue met `blocked_issue` hoort niet op `Controller` of `In progress` te staan. Termen als stand
en run staan in de [woordenlijst](../woordenlijst.md).

Alle `bestand:regel`-verwijzingen zijn nagelopen in de code op het moment van schrijven. Een
regelnummer schuift mee met een wijziging; zoek dan op de functienaam.

## Diagram

Elke pijl heeft het label `actor - bestand:regel`. Een pijl met `[TEGENSTRIJDIG]` zet een
status zonder blockercheck, zodat `Controller` of `In progress` samen met `blocked_issue` kan
ontstaan.

```mermaid
stateDiagram-v2
    ToDo --> Controller: triage - internal/cli/triage.go:632 [TEGENSTRIJDIG]
    ToDo --> Controller: dependabot-repair putOnBoard - dependabotrepair.go:161-165 [TEGENSTRIJDIG]
    ToDo --> InProgress: board-start pickUp - boardstart.go:114 [TEGENSTRIJDIG]
    Done --> InProgress: board-start reopen - boardstart.go:173 [TEGENSTRIJDIG]
    ToDo --> Controller: forge issue status - forgecmd_write.go:372 [TEGENSTRIJDIG]
    ToDo --> InProgress: forge issue status - forgecmd_write.go:372 [TEGENSTRIJDIG]
    Controller --> Controller: tick start newIssue zonder Handoff - decide.go:2788-2795 [TEGENSTRIJDIG]
    Controller --> ToDo: tick park/hold - apply.go:407-415,465-472 (verwacht na #1156: blijft op Controller)
    Controller --> ToDo: tick KindToDo (needs_*) - decide.go:590-597, apply.go:269-270
    ToDo --> Controller: tick unpark - apply.go:478-491, decide.go:646-651
    ToDo --> ToDo: tick unpark bij hersteld needs_action - apply.go:487-489
    Controller --> ToDo: state return - giveback.go:24-43
    Controller --> ToDo: pack-behind - tick_packbehind.go:293
    ToDo --> Controller: mens op GitHub (niet te weigeren) [TEGENSTRIJDIG]
    ToDo --> InProgress: mens op GitHub (niet te weigeren) [TEGENSTRIJDIG]
    Controller --> Done: issue gesloten
    InProgress --> Done: issue gesloten
```

## Schrijvers

Alle schrijvers van `Controller`, `In progress` en `To do`, nagelopen met Grep op `SetStatus`,
`statusController`, `KindToDo`, `KindUnpark`, `KindHold` en `KindPark`.

| Actor | Overgang | Blockercheck | Plek |
|---|---|---|---|
| triage | naar `Controller` | nee | `internal/cli/triage.go:632` |
| `forge issue status` | naar elke status | ja voor `Controller` en `In progress`: `blockGate` weigert met exit 1 | `internal/cli/forgecmd_write.go:378-406` |
| `board-start` pickUp | `To do` of `On hold` naar `In progress` | ja: `heldByBlocker`, status blijft, exit 0 | `internal/boardstart/boardstart.go:186-193,209-212` |
| `board-start` reopen | `Done` naar `In progress` (`To do`/`On hold` blijven toegestaan) | ja: `heldByBlocker`, status blijft op `Done`, exit 0 | `internal/boardstart/boardstart.go:124-131` |
| tick park/hold | naar `To do` plus label `blocked_issue` | n.v.t. (zet de blokkade) | `internal/dispatch/apply.go:407-415`, `internal/dispatch/apply.go:465-472` |
| tick unpark | naar `Controller`, of `To do` bij hersteld `needs_action` | ja, `unparkToDo` eist `!c.active()` | `internal/dispatch/apply.go:478-491`, `internal/dispatch/decide.go:646-651` |
| tick `KindToDo` | `Controller` met `needs_*` naar `To do` | n.v.t. (gaat van `Controller` af) | `internal/dispatch/decide.go:590-597`, `internal/dispatch/apply.go:269-270` |
| tick start zonder Handoff | een `Controller`-issue zonder protocolcomment start `/lighthouse-start-issue`, ook bij actieve blocker | nee: `newIssue` kent geen `active()`-check; `handoffGuards` geldt alleen voor een Handoff | `internal/dispatch/decide.go:2788-2795`, `internal/dispatch/decide.go:2881-2899` |
| `state return` | label plus `To do` | n.v.t. (zet een label) | `internal/issuestate/giveback.go:24-43` |
| `state label` en `forge issue edit --add-label` | alleen label, status blijft | n.v.t. | `internal/issuestate/cmd.go:225-244`, `internal/cli/forgecmd_write.go:182-190` |
| pack-behind | naar `To do` | n.v.t. | `internal/cli/tick_packbehind.go:293` |
| dependabot-repair `putOnBoard` | naar `Controller` | ja: item blijft zonder status, fout in het log van de tick | `internal/scheduled/dependabotrepair/dependabotrepair.go:165-177` |
| unblock-dependents | haalt `blocked_issue` weg, schrijft geen status | n.v.t. | `internal/cli/unblockdependents.go` |
| UI (`lighthouse serve`) | leest alleen: Grep op `SetStatus` in `internal/server/` vindt niets | n.v.t. | `internal/server/` |
| mens op GitHub | alles, niet te weigeren | niet af te dwingen | n.v.t. |

Overige `SetStatus`-plekken die geen overgang naar deze drie statussen maken: de statusopruiming
van een gesloten issue (`cleanStatus`, `internal/dispatch/statuscleanup.go:59-62`, naar `Done`) en de labeledit
`SetStatusEdit` (`internal/issuestate/status.go:56`, de schrijver van de statuslabels in
labelmodus).

## Statusgate buiten de tick

`forge issue status`, `board-start` en dependabot-repair `putOnBoard` vragen vóór
`Controller` of `In progress` aan `issuestate.MayMoveTo` (`internal/issuestate/boardgate.go`) of
het issue mag. Andere statussen, `To do` voorop, weigert de gate nooit.

- **Bron.** De blockers komen uit één board-read (`BoardItems`): de `BlockedBy` van het item
  van het issue, waarin het board `MergedPR` vult uit de gelinkte gemergde PR's, ook voor een
  blocker in een andere repo. Elke blocker krijgt de bordstatus van zijn eigen item, gezocht op
  repo en nummer. De REST-read `BlockedBy` geeft altijd `MergedPR=false` en geen status, en
  wordt hier dus niet gebruikt.
- **Uitzondering van #1004.** Eén actieve blocker laat het issue door als die blocker op het
  board op `Controller` staat. Het deel "of met een open run" geldt hier niet: deze schrijvers
  lezen geen rundatabase.
- **Fail-open.** Staat het issue niet in de board-read, dan zijn er geen blockers bekend en mag
  het. Een mislukte board-read laat `forge issue status` door met een waarschuwing op stderr,
  `board-start` zonder `--reopen` en `putOnBoard` stil; `board-start --reopen` faalt dan
  (exit 1), want die modus is fail-closed.
- **Weigering.** `forge issue status` eindigt met exit 1 en noemt de blockers. `board-start`
  laat de status staan en print `board: #<nr> stays <status> (waits on #<x>)`, exit 0, ook bij
  `--reopen`. `putOnBoard` laat het item zonder status op het board en geeft een fout met de
  blockers, die de tick logt.

## Gemarkeerde overgangen

Elke overgang met `[TEGENSTRIJDIG]` kan `Controller` of `In progress` samen met `blocked_issue`
geven. Taak 3 tot en met 6 van het plan sluiten ze. Taak 7 zet de kolom daarna om in
"gesloten door <functie>" met `bestand:regel`.

| Gemarkeerde overgang | Route naar tegenstrijdigheid | Gesloten door taak |
|---|---|---|
| triage naar `Controller` | `internal/cli/triage.go:632` zonder blockercheck | taak 3 |
| `forge issue status` | `internal/cli/forgecmd_write.go:372` naar elke status | taak 4 |
| `board-start` pickUp en reopen | `internal/boardstart/boardstart.go:114,173` | taak 4 |
| dependabot-repair `putOnBoard` | `internal/scheduled/dependabotrepair/dependabotrepair.go:161-165` | taak 4 |
| tick start `newIssue` (`Controller` zonder Handoff) | `internal/dispatch/decide.go:2788-2795` zonder `active()` | taak 5 |
| `blocked_issue` op een `In progress`-issue (label erbij, status blijft) | `internal/issuestate/cmd.go:225-244`, `internal/cli/forgecmd_write.go:182-190` | taak 6 |
| mens op GitHub | niet te weigeren | bekende rest, opgevangen door de tick (taak 5) |
| park blijft op `Controller` | verwacht na #1156: park zet dan geen `To do` meer (`apply.go:465-472`) | volgt #1156 |
