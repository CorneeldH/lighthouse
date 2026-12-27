# Blokkade en bordstatus

Wie zet een issue op `Controller`, `In progress` of `To do`, en welke schrijver controleert
daarbij het blokkadelabel `blocked_issue`? Dit document is de controle van issue #1135: een
issue met `blocked_issue` hoort niet op `Controller` of `In progress` te staan. Termen als stand
en run staan in de [woordenlijst](../woordenlijst.md).

Alle `bestand:regel`-verwijzingen zijn nagelopen in de code op het moment van schrijven. Een
regelnummer schuift mee met een wijziging; zoek dan op de functienaam.

## Diagram

Elke pijl heeft het label `actor - bestand:regel`. Een pijl met `gesloten door <functie>` zette
vóór #1135 een status zonder blockercheck, zodat `Controller` of `In progress` samen met
`blocked_issue` kon ontstaan; die functie sluit de overgang nu. Een pijl met `[TEGENSTRIJDIG]`
is nog open: de mens op GitHub is niet te weigeren, de tick vangt hem op.

```mermaid
stateDiagram-v2
    state "elke status" as Elke
    ToDo --> Controller: triage - internal/cli/triage.go:641, gesloten door forwardGate (triage.go:649)
    ToDo --> Controller: dependabot-repair putOnBoard - dependabotrepair.go:170, gesloten door issuestate.MayMoveTo
    ToDo --> InProgress: board-start pickUp - boardstart.go:212, gesloten door heldByBlocker (boardstart.go:186)
    Controller --> InProgress: board-start pickUp van een geparkeerd issue - boardstart.go:242, gesloten door heldOnController (boardstart.go:203)
    Done --> InProgress: board-start reopen - boardstart.go:131, gesloten door heldByBlocker (boardstart.go:186)
    ToDo --> Controller: forge issue status - forgecmd_write.go:412, gesloten door blockGate (forgecmd_write.go:417)
    ToDo --> InProgress: forge issue status - forgecmd_write.go:412, gesloten door blockGate (forgecmd_write.go:417)
    Controller --> ToDo: tick start newIssue zonder Handoff - decide.go:2797, gesloten door parkOrHold (decide.go:3125)
    InProgress --> ToDo: blocked_issue op In progress - giveback.go:54-62, gesloten door DemoteIfInProgress
    Controller --> ToDo: tick KindToDo (needs_*) - decide.go:599, apply.go:272-273
    ToDo --> Controller: tick unpark - apply.go:483-500, decide.go:656-667
    ToDo --> ToDo: tick unpark bij hersteld needs_action - apply.go:489-495
    Controller --> ToDo: state return - giveback.go:25-43
    Controller --> ToDo: pack-behind - tick_packbehind.go:293
    Elke --> Controller: mens op GitHub (niet te weigeren, tick vangt op) [TEGENSTRIJDIG]
    Elke --> InProgress: mens op GitHub (niet te weigeren) [TEGENSTRIJDIG]
    Controller --> Done: issue gesloten
    InProgress --> Done: issue gesloten
```

## Schrijvers

Alle schrijvers van `Controller`, `In progress` en `To do`, nagelopen met Grep op `SetStatus`,
`statusController`, `KindToDo`, `KindUnpark`, `KindHold` en `KindPark`.

| Actor | Overgang | Blockercheck | Plek |
|---|---|---|---|
| triage | naar `Controller` | ja: `forwardGate` vóór comment, handoff en label, `errBlocked` | `internal/cli/triage.go:609,641,649` |
| `forge issue status` | naar elke status | ja voor `Controller` en `In progress`: `blockGate` weigert met exit 1 | `internal/cli/forgecmd_write.go:399-426` |
| `board-start` pickUp | `To do` of `On hold` naar `In progress` | ja: `heldByBlocker` (To do/On hold, met de uitzondering van #1004) of `heldOnController` (geparkeerd op Controller: geen enkele actieve blocker, mislukte lezing houdt vast), status blijft, exit 0 | `internal/boardstart/boardstart.go:186-193,209-260` |
| `board-start` reopen | `Done` naar `In progress` (`To do`/`On hold` blijven toegestaan) | ja: `heldByBlocker`, status blijft op `Done`, exit 0 | `internal/boardstart/boardstart.go:124-131` |
| tick park/hold | label `blocked_issue`, de status blijft `Controller` (#1156) | n.v.t. (zet de blokkade) | `internal/dispatch/apply.go:410-418`, `internal/dispatch/apply.go:469-476` |
| tick unpark | legacy: `To do` naar `Controller`; op `Controller` alleen het label weg (`Action.Kept`); `To do` bij hersteld `needs_action` | ja, `unparkToDo` eist `!c.active()` | `internal/dispatch/apply.go:483-500`, `internal/dispatch/decide.go:656-667` |
| tick `KindToDo` | `Controller` met `needs_*` naar `To do` | n.v.t. (gaat van `Controller` af) | `internal/dispatch/decide.go:596-601`, `internal/dispatch/apply.go:272-273` |
| tick start zonder Handoff | een `Controller`-issue zonder protocolcomment (alleen Parked of Rebased telt niet) | ja: `newIssue` kijkt naar `active()` en kiest dan `parkOrHold` in plaats van `/lighthouse-start-issue`; `handoffGuards` doet hetzelfde voor een Handoff | `internal/dispatch/decide.go:2791-2799`, `internal/dispatch/decide.go:2897-2899`, `internal/dispatch/decide.go:3125-3133` |
| `state return` | label plus `To do` | n.v.t. (zet een label) | `internal/issuestate/giveback.go:25-43` |
| `state label` en `forge issue edit --add-label` | label `blocked_issue`; staat het issue op `In progress`, dan naar `To do` (`DemoteIfInProgress`) | n.v.t. (zet de blokkade) | `internal/issuestate/cmd.go:243`, `internal/cli/forgecmd_write.go:197-206,248`, `internal/issuestate/giveback.go:54-62` |
| pack-behind | naar `To do` | n.v.t. | `internal/cli/tick_packbehind.go:293` |
| dependabot-repair `putOnBoard` | naar `Controller` | ja: item blijft zonder status, `putOnBoard` geeft een fout; die komt via `create` en `errors.Join` terug uit `Run`, dus de jobrun telt als mislukt | `internal/scheduled/dependabotrepair/dependabotrepair.go:97,165-177` |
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
  `board-start` zonder `--reopen` en `putOnBoard` stil (`pickUp` negeert de fout van `heldByBlocker` en blijft stil, exit 0, `boardstart.go:237`; voor een geparkeerd Controller-issue is het fail-closed: `heldOnController` houdt het vast); `board-start --reopen` faalt dan
  (exit 1), want die modus is fail-closed.
- **Weigering.** `forge issue status` eindigt met exit 1 en noemt de blockers. `board-start`
  laat de status staan en print `board: #<nr> stays <status> (waits on #<x>)`, exit 0, ook bij
  `--reopen`. `putOnBoard` laat het item zonder status op het board en geeft een fout met de
  blockers; `Run` voegt die samen met `errors.Join`, dus de jobrun sluit als mislukt
  (`scheduled.Direct`) en de tick logt hem.

## Gemarkeerde overgangen

Elke overgang met `[TEGENSTRIJDIG]` kon `Controller` of `In progress` samen met `blocked_issue`
geven. Taak 3 tot en met 6 van het plan sluiten alle routes behalve twee: de mens op GitHub is
niet te weigeren en blijft een bekende rest die de tick opvangt, en het park dat op `To do`
uitkomt is met #1156 vervallen: park blijft op `Controller`. De kolom noemt de functie die de route sluit.

| Gemarkeerde overgang | Route naar tegenstrijdigheid | Gesloten door |
|---|---|---|
| triage naar `Controller` | `internal/cli/triage.go:641` zonder blockercheck | `forwardGate`, `internal/cli/triage.go:649` (aangeroepen op `:609`) |
| `forge issue status` | `internal/cli/forgecmd_write.go:412` naar elke status | `blockGate`, `internal/cli/forgecmd_write.go:417` (aangeroepen op `:409`) |
| `board-start` pickUp en reopen | `internal/boardstart/boardstart.go:131,212` | `heldByBlocker`, `internal/boardstart/boardstart.go:186` (aangeroepen op `:124` en `:209`) |
| dependabot-repair `putOnBoard` | `internal/scheduled/dependabotrepair/dependabotrepair.go:165-177` | `issuestate.MayMoveTo` in `putOnBoard`, `internal/scheduled/dependabotrepair/dependabotrepair.go:170` |
| tick start `newIssue` (`Controller` zonder Handoff) | `internal/dispatch/decide.go:2791` zonder `active()` | `parkOrHold`, `internal/dispatch/decide.go:3125` (aangeroepen op `:2797`) |
| `blocked_issue` op een `In progress`-issue (label erbij, status blijft) | `internal/issuestate/cmd.go:243`, `internal/cli/forgecmd_write.go:205` | `DemoteIfInProgress`, `internal/issuestate/giveback.go:54` |
| mens op GitHub, vanuit elke status | niet te weigeren | bekende rest: de tick vangt `Controller` met een actieve blocker op via `parkOrHold` (`decide.go:2797`); een mens die `In progress` zet blijft staan tot het label via `state label` of `forge issue edit` komt |
| park blijft op `Controller` | park zette `To do` (`apply.go:469-476`) | #1156: `hold` zet alleen het label `blocked_issue`; `unpark` met `Action.Kept` haalt het weg |
