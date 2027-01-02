---
area: server
summary: "lighthouse serve: the HTTP API over SQLite and the forge, and the embedded SPA that shows the Inbox, runs and usage."
packages:
  - internal/backlogjudge
  - internal/forgecache
  - internal/hubsync
  - internal/inbox
  - internal/inboxact
  - internal/overview
  - internal/priorities
  - internal/prioweight
  - internal/report
  - internal/server
  - internal/steer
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
| [internal/backlogjudge](../../internal/backlogjudge) | Package backlogjudge holds the backlog milestone suggestions of #439: the stored last valid judgment and the slot that lets one judgment run per repo at a time. |
| [internal/forgecache](../../internal/forgecache) | Package forgecache is the persistent store behind the forge's ETag cache: one SQLite file next to the state database, shared by every lighthouse process. |
| [internal/hubsync](../../internal/hubsync) | Package hubsync is the wire protocol between a work machine and the hub: what a record looks like on the line, which columns travel, and how paths and log lines are made safe to send. |
| [internal/inbox](../../internal/inbox) | Package inbox is the landing view of what waits on the human: the issues in the state needs_action and needs_session, one list each, and a third group of open milestones without an open issue. |
| [internal/inboxact](../../internal/inboxact) | Package inboxact carries out what a human does with an item of the inbox outside the forge: answer a 🤖 Vraag, or report it or a needs_action label done. |
| [internal/overview](../../internal/overview) | Package overview builds the lists of open questions and returned issues from the forge. |
| [internal/priorities](../../internal/priorities) | Package priorities builds the data of the prioritisation view: per repository the open issues with milestone, open blockers and board Status, and the open milestones with counts. |
| [internal/prioweight](../../internal/prioweight) | Package prioweight computes the priority weight of an issue (rule of #445, refined in #1153): its own milestone factor plus, for every issue waiting on it, directly or transitively, the factor of that issue times 2^(k-1), with k the longest distance in steps, times the share of this issue in the waiting one. |
| [internal/report](../../internal/report) | Package report builds the periodic report of a repository. |
| [internal/server](../../internal/server) | Package server builds the HTTP handler of lighthouse serve. |
| [internal/steer](../../internal/steer) | Package steer builds the Steer report: per component the stand, the log of every machine and what it prevents. |
| [internal/store](../../internal/store) | Package store opens the SQLite database that serve, tick and run share. |
| [internal/telemetry/report](../../internal/telemetry/report) | Package report holds the classification and labelling rules of the telemetry UI and loads its dataset. |
| [internal/telemetry/report/e2efixture](../../internal/telemetry/report/e2efixture) | Command e2efixture seeds a lighthouse.db for the Playwright tests of the Telemetry and Controller tabs (web/e2e): it migrates the database at the given path and writes one closed trajectory with a run, its setup and usage, a plan review with one adopted finding and its adopted_realized verdict, a question and a recovered PR. |
| [internal/web](../../internal/web) | Package web embeds the built single-page app, or a placeholder when it is not built. |
| [web/](../../web) | The single-page app (React, Vite) that the binary embeds once it is built. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [product](product.md), [settings](settings.md), [usage](usage.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [meta](meta.md), [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

`lighthouse serve` shows what the chain does: the Inbox (what waits on the human, plus a Machine strip
of runs), the usage windows, the priorities and the telemetry of trajectories. It is an HTTP handler over the shared SQLite database and the forge, with the built single-page app embedded in the binary. Speed comes from a refresher and an ETag cache, but never at the cost of the truth: a
failure wins over older data (Priorities and Inbox may keep the last good data next to a visible error and its time, #1137), and an empty list or an error is never an empty pane. The server derives
no status of its own; it shows what the tick, triage and the board decide. The periodic report of a repository
(`lighthouse report`) is built from the same forge reads.

### Inbox: decided, not built yet

Design decisions of #1145; `sunk`, `stale` and `[inbox]` are not built. Lessons from other inboxes: [research note](../developer/research/2027-01-02-inbox-lessen.md).

- **Model.** Triaged, not unread: an item is there because it needs the user now and leaves when the cause is gone. No seen or snooze state.
- **Surface.** A closed blocker, a *Returned* and a reached `check_on` date as today. New, reason `stale`: an issue that would otherwise sink as `in_progress`, with no change for `stale_days` days, no open PR and no open or parked run, joins *Needs session now*. What could not be checked is reported, never dropped; in the first version only `stale` is a surface reason of its own (a sunk item does show its reason), and there is no filter on reason.
- **Sink.** A listed `sunk` item has exactly one `reason`, first match: `blocked`; `in_progress` (`needs_session`, `In progress`, not blocked, no `needs_action`, not stalled); `no_priority` (weight 0, only with `sink_without_priority`). An open 🤖 Vraag, `needs_action` or a reached `check_on` never sinks as `in_progress` or `no_priority`, nor does an issue known only from the overview as `no_priority`. `lighthouse inbox --sunk` and a UI toggle show them.
- **Settings.** `[inbox]` in `lighthouse.toml`: `stale_days` (default 3, 0 is off) and `sink_without_priority` (default false); not editable in the UI.
- **Build.** `sunk` with reason (#1425) goes first; then `In progress` wins over `needs_session` (#1147) and `no_priority` with `[inbox]` (#1426); then `stale` (#1427).

## Main flows

- **Serving.** `internal/server` builds the handler (`server.go`): the API endpoints, the host
  and same-origin checks (`host.go`, `origin.go`), and the SPA (`spa.go`) that `internal/web`
  embeds, or a placeholder when the app is not built.
- **UI stamp.** The UI build records where it came from; the binary says when that no longer matches.
  - The Vite plugin `lighthouse-ui-stamp` (`web/vite.stamp.ts`) writes the build output
    `ui-build.json` after the build: the last commit that touched `web/` (`webCommit`), `HEAD`
    (`head`), the checkout (`root`) and whether `web/` was `dirty`. With `CI` truthy it writes
    nothing, so a release build has no stamp.
  - `web.Inspect` (`internal/web/stamp.go`) picks a status: `release` for a CI build; `unknown`
    without a stamp or `webCommit`, for a `dirty` UI, a modified Go build (`vcs.modified`), no VCS
    revision, an empty `root`, a git error, or a build from a `git worktree` (Go stamps no `vcs.*`
    there); `ok` when `head` equals the revision; else `git -C <root> log -1 <revision> -- web/`
    equal to `webCommit` is `ok`, different is `stale`.
  - The result is in `/api/health` (`ui_commit`, `ui_status`), `lighthouse version` (`ui: <commit>
    (<status>)`, only with a `webCommit`), a serve-log warning and the banner `StaleUiBanner`
    (`web/src/components/Header.tsx`), all only on `stale`. Repair: [Build from a clone](../install.md#build-from-a-clone).
  - `/ui-build.json` exposes the checkout path to whoever can reach the server. Accepted: the tailnet is the boundary.
- **Starting and stopping.** `lighthouse serve` binds loopback (`127.0.0.1:8127` by default), locks
  its database and runs the migrations (numbered, atomic). On SIGINT or SIGTERM it shuts down within
  10 s, closes the database and exits 0, also when the deadline cut connections.
- **Forge blocks.** `internal/overview` builds the open questions and returned issues (an untrusted `🤖 Afgehandeld` does not settle a Returned), `internal/priorities` the prioritisation view, ordered by `internal/prioweight`; `repocache.go` keeps one `RepoCache` entry per repo with three `Refresher`s (overview, planning, contradictions) on an `OnDemand` wake window of 10 min, `internal/forgecache` backs the ETag cache. `internal/inbox` joins the per-repo results into the stacks *Needs action* and *Needs session* (`GET /api/inbox`, `lighthouse inbox`), split by `issuestate.Of` alone.
   - The Inbox shows only what can be done now (#1298), so the stacks are *Needs action now* and *Needs session now*. The display rule is per stack: a blocked *needs_action* issue (a `needs_action` next to `blocked_issue` or `blocked_external`) stays out, unless it has an open 🤖 Question or a reached `check_on` wait date, which break the block; a *needs_session* issue is hidden on a block label or an open blocker, unless it has a reached `check_on` wait date. A reached `check_on` date breaks the block in both stacks; the `until` form never does. An open `blocked_by` relation alone does not hide a *needs_action* issue. What a block keeps off is counted per stack in `needs_action_blocked` and `needs_session_blocked`.
   - The filters `milestone=yes|no` and `priority=yes|no` (CLI `--milestone` and `--priority`; another value is a 400 or a usage error) are applied in Go, and the counts follow the filter; the web page sends the query and only labels the choices All, Yes and No. Both stacks are sorted by priority weight (`internal/prioweight`) descending, then repo, then number. The milestone focus is gone: no issue is hidden for its milestone, and `needs_session_hidden` no longer exists, `internal/inbox/inbox_test.go`, `internal/server/inbox_test.go`.
   - The body also carries the stack *Contradictions* (`contradictions`, `contradictions_unchecked`), read from the third refresher through `RepoCache.contradictions` without waiting: a repo whose snapshot is not built or failed gives one `Unchecked` (`nog niet gelezen`, `lezing mislukt`), never an empty stack (`internal/server/contradictions_test.go:TestInboxContradictionsUncheckedWithoutSnapshot`); `lighthouse inbox` loads it fresh with `contradiction.Load`. A third group comes from the planning of the repo: open milestones with `Open == 0 && Done >= 1`, so none closed as completed (also all `not_planned`) stays out (`internal/inbox/milestones_test.go:TestOfEmptyMilestones`).
- **The database.** `internal/store` opens the SQLite database that serve, tick and run share; a test package with many fresh databases sets `store.FreshFromTemplate` in its `TestMain` (`internal/cli` does), so it migrates once instead of per database, which costs about 0.3 s under `-race` (#1031); a seeded database has the schema and `user_version` of a migrated one and never overwrites a file (`internal/store/template_test.go`).
- **Levels and Steer.** `/api/levels/repos`, `/api/levels` and `/api/levels/log` read `Deps.Levels`
  (`server.LevelReader`); `newLevelReader` (`internal/cli/serve_levels.go`) maps each slug of
  `[dispatch] repos` to its checkout. No path or git repo: `available: false` plus `reason`, 200; unknown slug 404, bad moment 422. Tab *Steer* (`#levels` redirects): `GET /api/steer`, `internal/steer`.
- **Local tables.** `skill_usage` (#1265, [server-telemetry](server-telemetry.md)) stays on the machine: it has no sync triggers and `hub send` never sends it.
- **Machine sync.** A work machine sends its records to the hub: *source → `collect` → local `lighthouse.db` → `hub send` → hub* and *hook → level log → `hub send` → hub*; route, tables, protocol and quarantine in [hub-sync](../hub-sync.md).
- **Writing.** The UI writes to the forge for the rank of a milestone (`milestone_ranks.go`, refused when the ranks moved in between), an answer to a 🤖 Question and a done report. Two writes go to `lighthouse.db`, not to the forge: `POST /api/scheduled/seen` (`scheduled.go`) marks the failed runs of a scheduled job as seen (`runs.MarkSeen`; `GET /api/scheduled/failures` reads the unseen ones over the same repositories as `/api/runs`), and `POST /api/brake/seen` marks a brake fault (`internal/brakefaults`) as seen (`GET /api/brake/faults` reads the ones past `dispatch.fault_alert_after`, read once at startup).
  Settings round: see [settings](settings.md).
  Answering a Question and reporting done (#871): see [inbox-acties](../inbox-acties.md).
- **Design system.** One source of values, one rulebook. The tokens live in [`web/src/styles/tokens.css`](../../web/src/styles/tokens.css) (surfaces, state roles `act`, `think`, `done`, `wait`, `error` and the data colours, each a `light-dark()` pair, except the neutral container pair, which aliases surface tokens; no other palette); the rules UI-01 to UI-31 are in [`web/DESIGN.md`](../../web/DESIGN.md), with one pattern per task under [`web/design/patterns/`](../../web/design/patterns/). The skill `ui-standard` loads before work under `web/src`. The page is the warm ground, a panel a lighter sheet on it (`surface-raised`) set off by surface, not border; a link is ink and always underlined, in a panel with a meaning it takes that meaning's `-mark` (not in `error`). A component picks a state colour through a role: [`roleClass`](../../web/src/components/role.ts) is the one place that maps a `Role` to Tailwind classes.
  - Enforcement: vitest on the tokens and on DESIGN.md; the ESLint rule `ui/no-loose-style` at severity error (UI-01, UI-08, UI-09); and the Playwright checks in [`web/e2e/design.e2e.ts`](../../web/e2e/design.e2e.ts) (axe contrast, font, target size, clipped text per tab, theme and viewport at 1280, 1366, 1440 and 1920 px, no exceptions) and [`web/e2e/width.e2e.ts`](../../web/e2e/width.e2e.ts) (all tabs share one content width, `max-w-[1280px]` on `<main>`; Status does not scroll sideways). The accessibility gate (WCAG 2.2 AA, UI-23 to UI-30) rides on the same checks: `eslint-plugin-jsx-a11y` in the lint run (UI-24); in `design.e2e.ts` axe with the five WCAG tags, a keyboard round, a 320 px reflow check and a text-spacing CSS check per tab and theme (axe and the keyboard round also at 320 px), proven by a fault-injection self-test; and a vitest check that the live regions announce ([`liveRegions.test.tsx`](../../web/src/components/liveRegions.test.tsx), UI-27).
  - The lint run is cached; [`cache-key.js`](../../web/eslint/cache-key.js) puts a hash of the local plugin and the lockfile in the ESLint `settings`, because ESLint itself keeps stale results when only a plugin changes. 1.3.1 beyond what axe sees, 2.5.7 and 3.2.6 stay review-only (UI-30). Playwright runs chromium with `--hide-scrollbars`, so a shift from a classic scrollbar is not seen. UI work is shown in screenshots of both themes, `docs/images/ui-*-light.png` and `-dark.png` (the landing is `ui-inbox-*`), made with `web/e2e/screenshot.mjs --theme` at 1440 (`--width` sets the viewport). They come from the e2e seed, which holds a run in every state and, in the Priorities fixtures, issues 21 to 29 and 31 (31 is `active` and carries telemetry): no state of a run or an issue is unreachable.
- **Intent tab (#874).** Tab *Intent* (`#priorities` redirects) shows one repo, picked in the *Repo* list and saved as `repo` in `lighthouse.priorities`; without a known saved choice it is the first repo not hidden in the Inbox filter, else the first (`initialRepo`, `web/src/lib/repoFilter.ts`). It holds the panel *Course* (strategy and areas) above the panel *Priorities*, which asks the server to hide every other repo.
- **Direction (#874).** `GET /api/direction?repo=` (`get-direction`, `internal/server/direction.go`) reads `Deps.Direction`; `directionReader` (`internal/cli/serve_direction.go`) finds the checkout of the slug with `repoconfig.LoadAll` over `[dispatch] repos`, without that list the working directory for the `--repo` slug, and calls `direction.Read` ([product](product.md)). There is no 404: an unavailable repo is 200 with `available: false` and one of two reasons, *no checkout of the repo on this machine* or *checkout is another repo*. A read that fails is a 500.
- **Priorities search (#1214).** One *Search* field in the toolbar serves all three views (`web/src/components/priorities/useSearch.ts`); the matcher is `web/src/lib/searchMatch.ts`. The term lives in the address as `pq` (`web/src/lib/priorities/searchParam.ts`), never in `Prefs` or localStorage; other parameters and the hash stay, and an empty term drops `pq`. `iq` is reserved for the Inbox search, a second issue (planned, not built). It is a case-insensitive substring over number, title, milestone title and labels (`label_names`, not the `labels` of the `[labels]` keys); never the body, and never a `RegExp`. A closed block or card is found by number (also as `repo#nr`), title and milestone only, it has no labels.
  - `123` or `#123` finds that number in every repo in view, `owner/repo#123` exactly one issue; a short `repo#123` matches every repo of that name, so under two owners both, and `owner/repo#123` tells them apart. The repo part is case-insensitive like the rest of the term. A term of only spaces is no term. *Status* and the Backlog drop what does not match (*Status* puts number hits first per column); *Dependencies* and *Milestones* dim it. A match in the Backlog or in Blocked external opens that part and disables its button; its own state returns when the term is cleared, and the term never touches `backlogOpen`.
  - The count line (`role="status"`) reads `n of m found`. *Status* counts open cards only, so one closed hit in done can read `0 of N` while it is visible. The view buttons keep their counts without a term. A term that finds nothing shows an empty state with a link per repo to the forge search: `search_url` in the Priorities response comes from the optional interface `forge.SearchLinker` (`internal/forge/searchlink.go`, implemented by `GitHub` and `GitLab`), read in `priorities.Plan`; `guarded` delegates it, so `sensitive-refs` repos keep their link. The SPA fills `{q}` with `encodeURIComponent(term)`; a forge without it shows text only.
  - Decision: `Block` carries `doc: SearchDoc`, filled by `toBlock` and `doneBlocksOf` (`web/src/lib/priorities/derive.ts`), not a graph lookup by `repo#nr`: closed issues are not in the graph, and the Milestones blocks need no graph lookup to dim.
- **The report.** `internal/report` builds the day, week or month report of a repository from the forge, and returns it as a `Doc` (`Report.Doc()`) for `report --json`.
- **Telemetry.** The dataset of the Telemetry tab, its sources (#793) and the rules of the telemetry endpoints are in [server-telemetry](server-telemetry.md), with their invariants. The gate-run tables (`gate_runs`, `gate_run_days`, #1261) are described there too.
- **Question scores (#877).** Migration 0045 adds the subject kind `question` and the scores `question.recommendation` and `question.answer` (categorical, dimension the question kind); it rebuilds `scores` and `score_config_subjects` to widen the `subject_kind` CHECK, as 0038 did ([scores.md](../scores.md#de-scores-questionrecommendation-en-questionanswer-877)).
- **Backlog suggestions (#439).** `internal/backlogjudge` judges per repo which backlog issues fit an open milestone (`Run`, `View`, `Filter`); the table `backlog_suggestions` holds the last valid judgment and `backlog_judgment` the slot (one judgment per repo, `TakeSlot`, a run older than `StaleAfter` counts as abandoned) and the `last_error`; both are local, not synced (migration 0050), and are the evidence for `strategie/S3` (the tables live in `lighthouse.db`, no second database).
  - `GET /api/backlog/suggestions?repo=` reads the stored judgment and filters it against the planning of the `RepoCache`, so it names no issue that left the backlog and no closed milestone; it answers 503 (`server.ErrNoPlanning`) while the cache has no planning of the repo yet, and the UI reads that as pending. `lighthouse backlog suggestions` filters against a fresh forge Planning instead.
  - `lighthouse backlog judge` runs the judgment in its own process and waits for it; only `POST /api/backlog/judge` starts one inside `serve` (202; 409 while the slot is taken), which waits for it at shutdown (`internal/cli/serve_backlog.go`). Nothing is written to the forge: the panel under the backlog row of the Milestones view only shows the suggestions and the button *Judge now* (`web/src/components/priorities/BacklogSuggestions.tsx`). The daily run is the Direct job `backlog-suggest` ([dispatcher](dispatcher.md)).

## Invariants

- `/api/questions` and `/api/returned` stay strict (`RepoCache.Strict`): a failed build wins over an older overview and the API answers with the error, `internal/server/forge_test.go:TestQuestionsReturnsBadGatewayAfterGoodThenFailedBuild` and `internal/server/repocache_test.go:TestRepoCacheStrictIgnoresOldDataAfterError`; Priorities and Inbox keep the last good value of a repo with a visible error and `built_at` in `sources`, `internal/server/repocache_test.go:TestRepoCacheFailureKeepsLastGoodWithBuiltAt`.
- The Priorities search term is in the URL (`pq`) only, never in `Prefs`. Searching triggers no extra read: closed issues and disabled repos are not fetched for it, only the data already in view takes part. `web/src/lib/priorities/searchParam.test.ts`.
- An empty list is an array, never null, `internal/server/forge_test.go:TestEmptyListIsArray` and `internal/server/priorities_test.go:TestPrioritiesEmptyListsAreArrays`.
- A failing repo is a `failed` source, never a 502 for the others; a hanging repo delays no other, `internal/server/priorities_test.go:TestPrioritiesFailedRepoIsNot502AndOtherRepoShows` and `internal/server/repocache_test.go:TestRepoCacheHangingRepoDoesNotDelayOther`.
- Only allowed hosts reach the API,
  `internal/server/host_test.go:TestHostRefused`.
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
- Only one `serve` holds a database, also on another `--addr`; `tick` and `run` open it shared,
  without the lock, `internal/store/store_test.go:TestOpenTwiceIsLocked`,
  `internal/store/store_test.go:TestOpenSharedTakesNoLock` and
  `e2e/serve_test.go:TestServeSecondInstanceRefused`.
- Every connection of the pool has WAL, `busy_timeout` and foreign keys, also for a database path
  with a space, `internal/store/store_test.go:TestOpenSetsPragmas`.
- Migration numbers run from 0001 without a gap or a duplicate, or the runner refuses to start,
  `internal/store/migrate_test.go:TestMigrationNumbering`.
- After migration 0025 no trajectory is without an assignment: one without gets `standard`, one that
  has an arm keeps it, `internal/store/migrate_test.go:TestMigration0025BackfillsAssignment`.
- A path under `/api/` that does not exist is a 404, never `index.html`; any other unknown path is
  `index.html`, and a path with `..` never leaves the embedded folder,
  `internal/server/server_test.go:TestRoutes` and `internal/server/server_test.go:TestSPAEscapes`.
- `/api/questions` and `/api/returned` apply `overview.QuestionsOf` and `overview.ReturnedOf` to the
  cached overview; `lighthouse questions` and `lighthouse returned` read fresh through the same functions
  and print the same body, `internal/cli/overview_parity_test.go:TestOverviewCLIMatchesEndpoint`.
- `/api/priorities?repos=` (`none` means no repo, an empty list all; `hidden=` leaves repos out) and `/api/inbox?hidden=` read only memory, never wait on the forge and answer `sources` per repo (`off`, `failed`, `loading`, `ready`, `refreshing`, `built_at`, `error`); `lighthouse inbox` and `priorities` read fresh, parallel with 60 s per repo, and print the same body, `internal/cli/inbox_parity_test.go:TestInboxCLIMatchesEndpoint`, `internal/server/priorities_test.go:TestEndpointsNeverWaitForTheForge`, `internal/server/priorities_test.go:TestEmptyRepoListIsEveryRepo`.
- The questions and the returned list come from one forge build; a request makes no forge call, `internal/server/forge_test.go:TestEndpointsShareOneBuild`.
- `/api/questions` and `/api/returned`: no served repo or no token at all is a 503, a forge that fails is a 502, and neither carries a list; Priorities and Inbox answer 503 only without any configured repo and show an unopenable repo (no token, load error, duplicate slug) as a `failed` source,
  `internal/server/forge_test.go:TestEndpointNotConfigured`, `internal/server/forge_test.go:TestEndpointForgeDown`
  and `internal/cli/serve_test.go:TestServeRepoWithoutTokenIsFailedSource`.
- One failed issue read fails the whole build: never a list of 49 out of 50,
  `internal/overview/overview_test.go:TestBuildFailsWhole` and
  `internal/overview/overview_test.go:TestBuildAllFailsWhole`.
- A refresher times its interval from the start of a build, retries a failed build sooner, and a
  request before the first build waits for it,
  `internal/server/refresher_test.go:TestRefresherRunMeasuresIntervalFromBuildStart`,
  `internal/server/refresher_test.go:TestRefresherRunRetriesSoonerAfterFailure` and
  `internal/server/refresher_test.go:TestRefresherOverviewWaitsForFirstBuild`.
- A `--forge-url` override applies to GitHub repos only; a GitLab repo gets its own host and its
  own token, `internal/cli/forges_test.go:TestOpenerOverrideOnlyForGitHub`.
- The read commands `inbox`, `questions`, `returned` and `priorities` (not `tick`, `serve`) fall back on `gh auth token` (glab on GitLab) when the token variable is empty, `internal/cli/ghfallback_test.go:TestInboxFallsBackToGhAuthToken` and `internal/cli/ghfallback_test.go:TestOverviewTokenEnvWinsOverGh`.
- A served repo without a token or with a duplicate slug is skipped with one line; the others keep
  serving, `internal/cli/serve_test.go:TestServeSkipsRepoWithoutToken` and
  `internal/repoconfig/repoconfig_test.go:TestLoadAllRefusesDuplicateSlug`.
- The GitLab token fallback (`glab`, then `git credential fill`) opens no prompt, gets only the
  host as input, and shares one 5 s deadline over both,
  `internal/forge/credential_test.go:TestGitLabCredentialTokenInputAndEnv` and
  `internal/forge/credential_test.go:TestGitLabCredentialTokenSharesOneDeadline`.
- The page shows a window that is not measurable without a percentage, and a measured 0 as `0%`,
  `web/src/components/UsageWindow.test.tsx`.
- On the page, a failed read is an error, never an empty pane; an Inbox stack hides its older list behind the
  error, `web/src/components/inbox/Stack.test.tsx`.
- The rank of a milestone is one `Priority: N` line of its description (`N` from 1, any case,
  trimmed): `Priority: high` or `Priority: 0` is plain pitch text, the first valid line counts, and
  a write replaces only that line or appends `\n\nPriority: N`, every other byte intact. The Go and
  the TypeScript reader share one case table,
  `internal/priorities/rank_test.go:TestParseRank`, `internal/priorities/rank_test.go:TestSetRank`
  and `web/src/lib/priorities/rank.test.ts`.
- The rank write needs an `Origin` whose host and port equal `Host` (the scheme is ignored, because
  `tailscale serve` turns https into http) and a JSON body; otherwise it is a 403 or 415 and the
  forge is not touched, `internal/server/milestone_ranks_test.go:TestMilestoneRanksNoOrigin`,
  `internal/server/milestone_ranks_test.go:TestMilestoneRanksWrongOrigin` and
  `internal/server/milestone_ranks_test.go:TestMilestoneRanksNotJSON`.
- A rank write patches the planning of its own repo in place (`PatchPlanning`) and never rebuilds: a build that started
  before the patch is discarded, a patch after a failed build still lands on the last good value, a 409 stores the fresh
  descriptions so the retry succeeds, and a write that fails halfway names what was written, without
  rollback, `internal/server/refresher_test.go:TestRefresherModifyDuringBuildKeepsModified`,
  `internal/server/refresher_test.go:TestRefresherModifyWorksAfterFailedBuild`,
  `internal/server/milestone_ranks_test.go:TestMilestoneRanksStale409` and
  `internal/server/milestone_ranks_test.go:TestMilestoneRanksPartialFailure`.
- The first click on a milestone list with ties or gaps in its ranks renumbers them to `1..k` and
  then swaps, so it writes more than two milestones; the server computes no order, it executes the
  changes of the page, `web/src/lib/priorities/moves.test.ts`.
- The priority weight of an issue is its own milestone factor plus, for each issue waiting on it
  (directly or not), that factor times 2^(k-1) with k the longest distance, times the share of this
  issue in the waiting one: a waiting issue splits its value over its blockers and stuck work
  (`blocked_external`) counts only its stuck blockers (#1153); a cycle is one group, a blocker
  outside the repo is ignored. The page reads `prio_weight` and `factor` from the API, no recompute,
  `internal/prioweight/prioweight_test.go:TestComputeExamplesFrom445`, `web/src/lib/priorities/derive.test.ts`.
- A `blocked_external` issue with a valid wait marker carries `Issue.wait` (form and date; `fillWaits` in `internal/priorities`, trusted comments only; read serially, one Comments call per such issue plus one Role call per author not seen before in the build, and a failed read leaves that issue without a date, never a failed build). The web derives a `dated` wait kind from it: the card says `waits until <date>` or `check on <date>`, and the Waits filter and legend have a `dated` chip; an undated `blocked_external` stays `waits on external`. A saved Waits filter from before has no `dated`, so it hides dated cards until the chip is turned on, `web/src/lib/priorities/derive.test.ts`.
- The priorities build never reads a board: the board Status and the open questions come from the
  overview snapshot, joined in memory. In the CLI (`priorities.Build`) a repo that fails fails the
  whole build with its slug; in `serve` it is only a `failed` source (see above),
  `internal/priorities/priorities_test.go:TestBuildNeverCallsBoardItems` and
  `internal/priorities/priorities_test.go:TestBuildFailsNamingTheRepoWhenOneRepoFails`.
- An issue carries every blocking and human label it has, per axis (`needs_session` stays next to
  `blocked_external`), and a closed issue carries none,
  `internal/priorities/priorities_test.go:TestBuildLabelsNeedsSessionBesideBlockedExternal` and
  `internal/priorities/priorities_test.go:TestBuildClosedIssueCarriesNoLabels`.
- The page derives the state of an issue (`done`, `needs_session`, `needs_action`, `active`, `ready`, plus the blocked flag, which `needs_action` from an open question or the label never carries, and the flag `controller`, see below) by the rule of `issuestate.Of`, both tested against one file, `internal/issuestate/state_test.go:TestOfCases` and `web/src/lib/priorities/derive.test.ts`. The state rows of `issuestate.Of` for the controller (#1156): `Controller` without a run is *to do* (`ready`), `Controller` with only an open PR (`Input.OpenPR`) and no blockade is `active`, `In progress` without a blockade is `active`, and an open or parked run is `active`. `Result.Controller` marks a ready or active issue that lies with the controller (status Controller, a live run or `Input.Waiting`), never another state.
  - `/api/priorities` and `lighthouse priorities --json` carry `open_pr` per issue (`priorities.Issue.OpenPR`, set from the open PRs of the issue's repo, matched by branch name alone (`issuestate.OnIssueBranch`: `issue-<nr>` or `issue-<nr>-…`); the head repo of a PR is not known, so a fork PR on such a branch counts too) and `waiting` (`priorities.Result.Waiting`, the list of the tick), `internal/priorities/priorities_test.go:TestJoinSetsOpenPROfOwnRepoOnly` and `internal/priorities/load_test.go:TestWithRunsKeepsWaiting`. The page draws the controller as a 2px border on a *to do* or *active* block, a legend item *controller* that only exists while an issue lies with the controller (and lights those issues), and a tooltip line; `web/src/components/priorities/Block.test.tsx`, `web/src/components/priorities/Toolbar.test.tsx` and `web/src/lib/priorities/derive.test.ts` (rules in [web/DESIGN.md](../../web/DESIGN.md)). The Inbox machine strip lists the same `waiting` rows as the queue *Waiting* between *Queue* and *Night*, `web/src/components/inbox/MachineStrip.test.tsx`; `on` is always `issue` for now, the kind `pr` is not written.
- Blocked blocks on Priorities draw their kind (#1259): stripes left of the number for *blocked by issue* (`blocked_issue` label or an open blocker), right for *blocked external*, both sides for both, and a clock left of the number when the wait is *dated*; a *needs action* block shows no sign. The page derives `blockedIssue` and `blockedExternal` (`blockKinds`), the legend has the items *blocked by issue*, *blocked external* and *dated* (clicking *blocked external* also lights the dated issues) and puts *with controller* last behind its own divider, and a blocked block on Milestones is 20 px wider when the row has room, `web/src/lib/priorities/derive.test.ts`, `web/src/lib/priorities/highlight.test.ts`, `web/src/components/priorities/Block.test.tsx` and `web/src/components/priorities/MilestonesView.test.tsx`.
- The Dependencies tab shows two graphs split by *blocked external* (#1154): the upper one holds every open issue in view that is not stuck, first column *Ready to go*, loose issues included; the lower, collapsed one (*Blocked external (n)*) holds every stuck issue (carrying `blocked_external`, or waiting on one that does, directly or through a chain). The page derives the split; a blocker outside the repo or milestone filter is a grey card and counts nowhere, and the filter never changes whether an issue is stuck. The milestone filter is shared with Status and saved in `lighthouse.priorities`, field `milestones`, `web/src/lib/priorities/derive.test.ts` and `web/src/components/priorities/DepsView.test.tsx`.
- The status board has five columns (needs session, to do, active, needs action, done); blocked is a cross on the card, never a column, `web/src/components/priorities/StatusView.test.tsx`.
- The report fails whole when one source fails: an error and a non-zero exit, never a quiet empty
  section, `internal/report/build_test.go:TestBuildErrorFromAnySourceFailsBuild`.
- A render error in one tab shows a message in that tab; the tab bar and the other tabs stay usable,
  and switching away and back retries, `web/src/App.test.tsx`.
- The API matches its OpenAPI snapshot, `internal/server/openapi_snapshot_test.go:TestOpenAPISnapshot`.
- Every operation of the OpenAPI description has a CLI command or an exception with a reason (temporary ones name the issue that closes them), `internal/cli/api_parity_test.go:TestAPIParity`.
- `lighthouse priorities` and `lighthouse priorities set-rank` close the two exceptions of #768: they call the same Go functions as the endpoints, `priorities.Load` and `priorities.Rank`, and `internal/cli/priorities_parity_test.go:TestPrioritiesCommandMatchesEndpoint` and `internal/cli/priorities_parity_test.go:TestSetRankCommandMatchesEndpoint` test each pair.
- `get-runs` and `get-cleanup` have the commands `lighthouse runs [--repo <owner/name>] [--json]` and `lighthouse cleanup [--json]`. Endpoint and command build the same document, `dispatch.RunsDoc` and `workplace.CleanupDoc`, so `--json` prints what the endpoint serves; exit 0 also for an empty list, 1 for a database error (for `runs` also a `host.toml` that does not load), 2 for wrong usage, `internal/cli/runscmd_test.go:TestRunsAndCleanupMatchEndpoint`. A `Leftover` of `/api/cleanup` carries an optional `recovery` string (a command to free the workspace) that the UI and `lighthouse cleanup` show next to the reason, `internal/cli/runscmd_test.go:TestCleanupHumanNamesRecovery`.

## Where to start reading

- `internal/server/server.go`: the routes and how the handler is put together.
- `internal/server/refresher.go`: how forge data is rebuilt and served.
- `internal/store/store.go`: the database every process shares.

## Rejected approaches

- A second database or Postgres next to SQLite (direction doc, N1).
- Authentication: the tailnet is the access boundary, never `tailscale funnel` (N2).
- Serve reading the questions and returned issues from `tick_state`, written by the tick: the tick reads comments only when its precheck says due, so it would need a full build per tick, a migration and its own freshness mark, and serve without a tick would show nothing (N3).
- A combined endpoint with a TTL cache that refreshes on a request: the first reload after the TTL takes a live build again (N4).
- Pausing the refresher while nobody looks: the first reload after that costs a live build again (N5).
- The CLI as a subprocess of `serve`, or `serve` as the base the CLI calls: a process per request that shares no cache, and a CLI that needs a running server (N6).
- A built frontend in git, or a `go build` that needs Node: hashed bundles in every diff and a second drift check, and a fresh worktree must build without `npm` (N7).
- The rank of a milestone in SQLite or in `lighthouse.toml`: the first exists on one machine and the dispatcher on another does not see it, the second turns a click into a commit and a PR (N8).
- Rebuilding after a rank write: a build reads every repo, on GitLab one call per open issue, so a click waits seconds, and a failed build would turn the whole tab into an error (N9).
- A status model that the page alone splits into more statuses than Go and the CLI know: board, CLI and bar must say the same, so there is one rule and one case file (N10).
- Your own layout or React Flow for the dependency graph: the first leaves crossings to us, the second is heavy with its own look; `@dagrejs/dagre` only orders the columns and our SVG draws (N11).
- Raw rows to the browser with the telemetry aggregation in React: the core logic would be in TypeScript, hard to test against schema edge cases, and the payload grows with every trajectory; Go aggregates on a fixture database and the page only draws and filters (N12).
- The telemetry UI on `store.OpenReadOnly` (`immutable=1`) or on `store.Open`: the first shows old data until a restart while `collect` keeps writing, the second migrates and takes the server lock (N13).
- One generic `Activity(since, until)` stream or a direct `gh` call for the report: the meaning would sit in a per-forge event mapping that differs strongly, and `gh` is not forge-neutral; typed period queries on `Forge` stay testable with a fake (N14).

## Known pitfalls

- `emptyOutDir` of the Vite build removes the tracked `internal/web/dist/.gitkeep`; `web/public/.gitkeep`
  puts it back. Without it `go:embed` fails on an empty folder (`all:dist`), and `git status`
  is dirty after a build. It also empties `internal/web/dist` each build: the plugin writes the stamp in `closeBundle`, never committed.
- A GitHub issue list contains pull requests; `internal/forge/github.go` skips them, so a PR with a
  question header is no question.
- The e2e fixture builds serve's environment itself: a `GH_TOKEN` in the CI process would turn the
  503 scenario into a working forge (`web/e2e/fixtures.ts`).
- The Vite dev proxy keeps `changeOrigin: false`: with `true` it rewrites `Host`, the browser
  `Origin` no longer equals it, and every write answers 403 (`web/vite.config.ts`).
- The serve unit keeps `~/.claude` and `~/.claude.json` read-only, so the judge of the backlog panel fails with a `last_error` until the operator opens them ([install.md](../install.md#the-judge-of-the-backlog-panel)).
