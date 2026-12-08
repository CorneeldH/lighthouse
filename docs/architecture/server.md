---
area: server
summary: "lighthouse serve: the HTTP API over SQLite and the forge, and the embedded SPA that shows questions, runs and usage."
packages:
  - internal/forgecache
  - internal/overview
  - internal/priorities
  - internal/prioweight
  - internal/report
  - internal/server
  - internal/store
  - internal/telemetry/report/...
  - internal/web
paths:
  - path: web/
    summary: The single-page app (React, Vite) that the binary embeds once it is built.
---

# Server

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/forgecache](../../internal/forgecache) | Package forgecache is the persistent store behind the forge's ETag cache: one SQLite file next to the state database, shared by every lighthouse process. |
| [internal/overview](../../internal/overview) | Package overview builds the lists of open questions and returned issues from the forge. |
| [internal/priorities](../../internal/priorities) | Package priorities builds the data of the prioritisation view: per repository the open issues with milestone, open blockers and board Status, and the open milestones with counts. |
| [internal/prioweight](../../internal/prioweight) | Package prioweight computes the priority weight of an issue (rule of #445): its own milestone factor plus, for every issue waiting on it, directly or transitively, the factor of that issue times 2^(k-1), with k the longest distance in steps. |
| [internal/report](../../internal/report) | Package report builds the periodic report of a repository. |
| [internal/server](../../internal/server) | Package server builds the HTTP handler of lighthouse serve. |
| [internal/store](../../internal/store) | Package store opens the SQLite database that serve, tick and run share. |
| [internal/telemetry/report](../../internal/telemetry/report) | Package report holds the classification and labelling rules of the telemetry UI and loads its dataset. |
| [internal/telemetry/report/e2efixture](../../internal/telemetry/report/e2efixture) | Command e2efixture seeds a lighthouse.db for the Playwright tests of the Telemetry tab (web/e2e): it migrates the database at the given path and writes one closed trajectory with a run, its setup and usage, a plan review with one adopted finding, a question and a recovered PR. |
| [internal/web](../../internal/web) | Package web embeds the built single-page app, or a placeholder when it is not built. |
| [web/](../../web) | The single-page app (React, Vite) that the binary embeds once it is built. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [product](product.md), [usage](usage.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

`lighthouse serve` shows what the chain does: open questions, returned issues, runs, the usage
windows, the priorities and the telemetry of trajectories. It is an HTTP handler over the shared
SQLite database and the forge, with the built single-page app embedded in the binary. Speed comes
from a refresher and an ETag cache, but never at the cost of the truth: a failure wins over older
data, and an empty list or an error is never an empty pane. The server derives no status of its
own; it shows what the tick, triage and the board decide. The periodic report of a repository
(`lighthouse report`) is built from the same forge reads.

## Main flows

- **Serving.** `internal/server` builds the handler (`server.go`): the API endpoints, the host
  and same-origin checks (`host.go`, `origin.go`), and the SPA (`spa.go`) that `internal/web`
  embeds, or a placeholder when the app is not built.
- **Forge blocks.** `internal/overview` builds the lists of open questions and returned issues
  and `internal/priorities` the prioritisation view, ordered by the weight of
  `internal/prioweight`. `refresher.go` in `internal/server` rebuilds them on an interval and
  serves the stored result; `internal/forgecache` is the persistent store behind the ETag cache
  of the forge client.
- **The database.** `internal/store` opens the SQLite database that serve, tick and run share,
  with numbered migrations that run atomically.
- **Telemetry.** `internal/telemetry/report` loads the dataset of the Telemetry tab and holds its
  classification and labelling rules; `internal/telemetry/report/e2efixture` seeds a database for
  the Playwright tests in `web/e2e`.
- **Writing.** The only write to the forge from the UI is the rank of a milestone
  (`milestone_ranks.go`), refused when the ranks moved in between.
- **Writing, second path.** `POST /api/scheduled/seen` (`scheduled.go`) writes to `lighthouse.db`,
  not to the forge: it marks the failed runs of a scheduled job as seen (`runs.MarkSeen`).
  `GET /api/scheduled/failures` reads the unseen ones over the same repositories as `/api/runs`.
- **Writing, third path.** `POST /api/brake/seen` writes to `lighthouse.db` too: it marks a brake
  fault (a brake closed by a missing measurement, `internal/brakefaults`) as seen.
  `GET /api/brake/faults` reads the ones past `dispatch.fault_alert_after`, read once at startup.
- **The report.** `internal/report` builds the day, week or month report of a repository from the
  forge.

## Invariants

- A failed build wins over an older overview: the server shows the error, not stale data,
  `internal/server/refresher_test.go:TestRefresherFailureWinsOverOlderOverview`.
- An empty list is an array, never null,
  `internal/server/forge_test.go:TestEmptyListIsArray` and
  `internal/server/priorities_test.go:TestPrioritiesEmptyListsAreArrays`.
- One failing build does not take the other endpoints down,
  `internal/server/priorities_test.go:TestPrioritiesBuildFailureIs502AndOthersStillServe`.
- Only allowed hosts reach the API,
  `internal/server/host_test.go:TestHostRefused`.
- A milestone rank write on stale ranks is refused,
  `internal/server/milestone_ranks_test.go:TestMilestoneRanksStale409`.
- The seen-write refuses a body that is not `application/json` (415), an `Origin` that differs from
  `Host` (403), and a `through` that is no failure of that schedule or a `repo` that is not served
  (422), without writing: `internal/server/scheduled_test.go:TestScheduledSeenNotJSON`,
  `internal/server/scheduled_test.go:TestScheduledSeenWrongOrigin`,
  `internal/server/scheduled_test.go:TestScheduledSeenInvalidThrough` and
  `internal/server/scheduled_test.go:TestScheduledSeenUnknownRepo`.
- A migration applies completely or not at all, and a schema that is too new is refused,
  `internal/store/migrate_test.go:TestMigrationFailsAtomically` and
  `internal/store/migrate_test.go:TestSchemaTooNew`.
- The binary serves a placeholder when the SPA is not built,
  `internal/web/web_test.go:TestChoosePlaceholder`.
- The API matches its OpenAPI snapshot, `internal/server/openapi_snapshot_test.go:TestOpenAPISnapshot`.
- Every operation of the OpenAPI description has a CLI command or an exception with a reason (temporary ones name the issue that closes them), `internal/cli/api_parity_test.go:TestAPIParity`.

## Where to start reading

- `internal/server/server.go`: the routes and how the handler is put together.
- `internal/server/refresher.go`: how forge data is rebuilt and served.
- `internal/store/store.go`: the database every process shares.

## Rejected approaches

- A second database or Postgres next to SQLite (direction doc, N1).
- Authentication: the tailnet is the access boundary, never `tailscale funnel` (N2).

## Known pitfalls

None recorded yet.
