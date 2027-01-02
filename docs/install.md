# Installing the server

`lighthouse serve` runs the API and web UI of the development chain. One server per machine
serves all your repositories from one SQLite database.

## Requirements

- Linux with systemd (user units) for `lighthouse serve`; macOS is not supported there. The CLI
  runs on macOS, but the hooks are untested there.
  On Windows, `lighthouse serve` does not run natively; the CLI and the hooks do (see
  [getting-started.md](getting-started.md#windows)).
- Go, only to install with `go install` or to build from a clone.
- Node 22 with npm, only to build from a clone (the web UI). `web/.nvmrc` holds the exact version.
  A release binary needs neither Node nor a clone.
- Optional: Tailscale, to reach the server from other devices on your tailnet.

Every assumption about the host, with what another host does: [host-assumptions.md](host-assumptions.md).

## Download a release binary

Each release carries a binary per platform, plus `SHA256SUMS`: `lighthouse_linux_amd64`,
`lighthouse_linux_arm64`, `lighthouse_darwin_amd64`, `lighthouse_darwin_arm64` and
`lighthouse_windows_amd64.exe`. This example takes Linux on amd64:

```bash
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_linux_amd64
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS
sha256sum --check --ignore-missing SHA256SUMS
chmod +x lighthouse_linux_amd64
mkdir -p ~/.local/bin && mv lighthouse_linux_amd64 ~/.local/bin/lighthouse
```

On macOS, download `lighthouse_darwin_arm64` (Apple silicon) or `lighthouse_darwin_amd64`, verify
with `shasum -a 256 -c --ignore-missing SHA256SUMS`, then `chmod +x` the file. On Windows,
download `lighthouse_windows_amd64.exe`, run `Get-FileHash -Algorithm SHA256
lighthouse_windows_amd64.exe` in PowerShell and compare the hash with its line in `SHA256SUMS`.

`~/.local/bin/lighthouse` is where the systemd unit below looks for the binary; any directory on
your `PATH` works for the CLI. The release binary reports its tag (`lighthouse version` or `lighthouse --version`) and
carries the built web UI: `lighthouse serve` serves it at once, with no Node and no clone. To
upgrade, download the new binary the same way and follow the steps in
[Releasing](releasing.md#upgrading). Restart the service afterwards.

## Install with Go

`go install` builds a tagged version from source. Every release tag from the next release on
carries the built web UI, so `@<tag>` and `@latest` serve it. Older tags still serve the
placeholder page:

```bash
go install github.com/CorneeldH/lighthouse/cmd/lighthouse@latest
```

`go install` puts the binary in `$(go env GOPATH)/bin` (usually `~/go/bin`); to keep one
directory for the binary, set `GOBIN=~/.local/bin` before the command. `@main` is not a tag and carries no UI: it serves
a placeholder page. Install a tag, or use the release binary above, for the UI without a clone.

## Build from a clone

This route is for developers. To build the web UI yourself, clone the repository and build it.
The build writes the UI into `internal/web/dist`, and `go install` embeds it.

```bash
git clone https://github.com/CorneeldH/lighthouse.git
cd lighthouse
cd web && npm ci && npm run build && cd ..
GOBIN=~/.local/bin go install ./cmd/lighthouse
```

If the UI embedded in a clone-built binary does not match `web/` of that build (you pulled or
committed changes under `web/` and did not rebuild), `lighthouse serve` logs a warning and the
UI shows a banner "Oude web-UI". Rebuild: `cd web && npm run build`, then
`go install ./cmd/lighthouse`, then restart the service.

A build from a clone reports version `dev`, and `lighthouse init` writes that version into
`.lighthouse/manifest.toml`. For a repository you run `init` in, use a release binary or a
tag instead.

All routes write `~/.local/bin/lighthouse` (with `GOBIN` set for `go install`), so the last one wins: a release
binary or a `go install` of a tag (from the next release on) replaces a build from a clone and
still serves the UI. Only a `go install …@main`, an older tag, or a build from a clone without
`npm run build`, replaces it with the placeholder page, and the systemd unit then serves that.

## Start small

A repository does not have to take the whole chain at once. The levels are `light`, `standard`
and `strict`. A first `lighthouse init` without `--level` chooses `light`; the
[agent guide](site/agents/install.md) always asks for the level, with the level of
`lighthouse history` as the recommendation (`light` when there is no history).

```bash
lighthouse init --level light   # new repository: pick the level in the first init
lighthouse level         # the level, the stand per component, what the components on log counted
lighthouse init --upgrade --level standard
```

`lighthouse level` only reads. Scale up with `lighthouse init --upgrade --level standard`, later
`--level strict`. `--level` records the choice in `lighthouse.toml` and in
`.lighthouse/components.toml`. An existing repository without `level` in `lighthouse.toml`
behaves as `strict`. See [Setup levels](levels.md#what-each-level-skips-and-why) for what each
level skips and why.

- **Which level fits.** `lighthouse history` reads the Claude Code transcripts of the repository
  on this machine and prints one JSON report with a recommended level and a few proposals: where
  pushes go, whether work runs through issues and PRs, where worktrees live. It reads only,
  writes nothing, uses no network and prints no prompt, tool output or file content. Its level is
  a recommendation, not the choice: run it in the root of the repository before `init` if you want
  one, then pass the level you pick as `--level`. `--sources` adds the files and line numbers
  behind each finding. An agent that installs lighthouse for you runs it as the History step of
  [the agent guide](site/agents/install.md) and then asks for the level.
- **Existing auto-memory.** After `init`, run `/lighthouse-migrate-memory`: it sorts the Claude
  Code memory files of this repo into instructions, issues, docs and `host.toml`, one group at a
  time, and leaves the deleting to you.
- **When to scale up.** Move to `standard` once your first PRs hurt without tracking issues or
  reviews, or once you want `commit-test-gate` to run after each commit; first check that
  `lighthouse level` shows few reports for `md-link-check` and `code-language-check`, which
  `standard` turns on. Move to `strict` once you want the second-model-family reviews of spec
  and plan, which need Codex. `standard` and `strict` also scan each push with `gitleaks`, which
  must then be on the `PATH`. Want one component of a higher level without the rest? Turn it on
  in `[components]` (below) and run `lighthouse init --upgrade`.
- **Overrides.** `[components]` in `lighthouse.toml` sets one component to `off`, `log` or `on`,
  whatever the level says. `log` exists only for the Go hooks of core: the hook runs, never blocks
  and never speaks, and writes what it would have reported to a logbook outside the repository,
  which `lighthouse level` counts and `lighthouse level log` lists. The logbook is per machine:
  `lighthouse serve` sees only what hooks on that machine wrote. The base components (`run.sh`, `blocking`, `usage-gate`,
  `permission-check`, `workflow-push-gate`, `level-check`, `telemetry-collect-check`, `session-chain-check`, `no-verify-check`) cannot be overridden.
  A skill that is on cannot hand over to a skill that is off; `init` refuses that.
- **Core gates.** `main-commit-gate`, `worktree-check` and `pr-create-gate` keep the repository
  in the chain. When one of them is not `on`, `init` warns, the session start (`level-check`)
  warns, and so does the managed block in `AGENTS.md`.

## Run it as a user service

Fetch the unit, [lighthouse.service](../deploy/systemd/lighthouse.service), into your user
unit directory. Use the tag of the binary you downloaded (`lighthouse version`) for `<tag>`. If
the binary is not at `~/.local/bin/lighthouse`, edit the `ExecStart` path.
Installed into `~/go/bin` before, or fetching a unit from an older release tag (those still say
`~/go/bin`)? Move the binary to `~/.local/bin`, or edit `ExecStart` (and `ReadWritePaths` in the
upgrade unit).

```bash
mkdir -p ~/.config/systemd/user
curl -fsSLo ~/.config/systemd/user/lighthouse.service https://raw.githubusercontent.com/CorneeldH/lighthouse/<tag>/deploy/systemd/lighthouse.service
systemctl --user daemon-reload
systemctl --user enable --now lighthouse.service
loginctl enable-linger "$USER"
```

With a clone, copy the unit instead of the `curl` line:
`cp deploy/systemd/lighthouse.service ~/.config/systemd/user/`.

`enable-linger` keeps the service running when you are not logged in.

### Let serve write the settings round

The unit has `ProtectHome=read-only`. The settings tab (`Steer`) writes outside the state
directory, so `serve` must be able to write these paths:

- `~/.config/lighthouse`, where the UI edits `host.toml`. The unit opens it already.
- per repository, the `.git` of the main checkout (`git fetch`, `git worktree add`) and its
  `worktree.root` (default `.claude/worktrees`: the lock `settings-serve.lock` and the worktree
  `settings-serve`). `.git/hooks` of those repositories becomes writable for `serve` too.

The unit cannot list your checkouts, so add them in a drop-in, one `ReadWritePaths=` entry per
repository. The same drop-in adds a repository later:

```bash
systemctl --user edit lighthouse.service
```

```ini
[Service]
ReadWritePaths=%h/src/my-repo %h/src/other-repo
```

List the checkout itself (or its `.git` and `worktree.root` when you want less open). A path
outside the home directory needs no entry when it is writable already; a `worktree.root` outside
the checkout needs its own entry. Restart with `systemctl --user restart lighthouse.service`.
A path that does not exist fails the start with `226/NAMESPACE`; write `-` before it
(`-%h/src/my-repo`) to skip a missing one.

A checkout `serve` cannot write is not an error of the service: the settings API answers `409`
with the directory and this fix, the tab shows it, and the journal holds one line per repository
per start instead of one every five minutes.

The server listens on `127.0.0.1:8127` and stores its database in
`${XDG_STATE_HOME:-$HOME/.local/state}/lighthouse/lighthouse.db`.

### The judge of the backlog panel

The *Judge now* button of the backlog panel (Milestones view) makes `serve` start one read-only
`claude -p` that places the backlog issues in the open milestones. The unit gives it what it needs
to find and run `claude`: `~/.local/bin` on the `PATH` and a private `/tmp` (`PrivateTmp=true`). It does not make `~/.claude` and `~/.claude.json` writable, and claude may need
to write its credentials and state there. Without that access the judgment fails and the panel shows
the error as `last_error`. Opening those two paths for the unit (for example with a drop-in
`systemctl --user edit lighthouse.service` that adds `ReadWritePaths=-%h/.claude -%h/.claude.json`)
is your hardening trade-off: `serve` listens on the network, and a writable home for claude widens
what a compromise of the process can reach. The daily job `backlog-suggest` of the tick
([Scheduled runs](#scheduled-runs)) is not affected: the tick unit is not hardened.

## Upgrade automatically

A timer can keep the binary current. [lighthouse-upgrade.service](../deploy/systemd/lighthouse-upgrade.service)
runs `lighthouse self-update --restart lighthouse.service`, and
[lighthouse-upgrade.timer](../deploy/systemd/lighthouse-upgrade.timer) starts it daily. The
binary is replaced only when the newest release on the channel is newer and its checksum matches, and the
server restarts only after a replacement. A local build without a tag (`dev`) is skipped.

The timer follows the channel stored in `~/.config/lighthouse/channel`; without that file it is
`release`. Choose once, by hand: `lighthouse self-update --channel dev` stores `dev` and
updates at once, `--channel release` goes back, and `lighthouse channel` prints the current
one.

```bash
cp deploy/systemd/lighthouse-upgrade.{service,timer} ~/.config/systemd/user/
systemctl --user daemon-reload && systemctl --user enable --now lighthouse-upgrade.timer
```

Without a clone, fetch both files with `curl` as for `lighthouse.service` above. The unit
reuses the forge token in `~/.config/lighthouse/forge.env` (`GH_TOKEN`) when present, and sends
it to `api.github.com` for the release lookup only; keep that file mode 0600.

The installed binary must already be a release that has `self-update`: upgrade once by hand
first. Under the unit's hardening `~/.local/bin/lighthouse` must not be a symlink to a path outside
`~/.local/bin`, because that directory is the only one the unit may write.

A new release can be stricter about `lighthouse.toml` than the one it replaces. A repo in
`[dispatch] repos` that no longer loads under the new binary is skipped by the tick. After
replacing the binary, `self-update` therefore prints `self-update: repo <dir> does not load:
<error>` for each such repo, and still exits 0. Repair that repo's `lighthouse.toml` (remove or
rename the key the error names). The check reads `host.toml` from the environment of the
upgrade job, so a non-default `host.toml` needs `LIGHTHOUSE_HOST_TOML` set there too.
`go install` does not run this check.

Every release on the channel goes live without a review. On `release` that is the newest
release; on `dev` it is the newest `dev` or `rc` prerelease of the next version too, never a
`-test` tag. To stop:
`systemctl --user disable --now lighthouse-upgrade.timer`.

Which version runs, and what the last run did:

```bash
lighthouse version
curl -s 127.0.0.1:8127/api/health
journalctl --user -u lighthouse-upgrade.service -n 5
```

## Check it

```bash
curl -s http://127.0.0.1:8127/api/health
curl -s http://127.0.0.1:8127/ | grep lighthouse-ui
journalctl --user -u lighthouse
```

The health endpoint answers `{"version":"…","ui_commit":"…","ui_status":"…"}`. The page answers with
`<meta name="lighthouse-ui" content="spa" />`: the binary carries the built web UI.
`content="placeholder"` means the binary was built without the UI (`go install …@main`, or a
clone without `npm run build`). The log shows
`lighthouse: listening on 127.0.0.1:8127`.

To see whether the embedded UI is current, run `lighthouse version` (a clone build prints a line
`ui: <commit> (<status>)`) or `curl -s http://127.0.0.1:8127/api/health | grep ui_status`. The
status is `ok` (the UI matches the build commit), `stale` (`web/` changed after the UI was built:
rebuild as above), `unknown` (it cannot be told, for example a build with uncommitted changes, without git, or from a
`git worktree`, where Go records no VCS information) or `release` (a release build; CI builds its UI).

The API is read-only. Its routes:

| Route | What it reads |
|---|---|
| `GET /api/health` | the version of the binary and the commit and status of its embedded UI |
| `GET /api/usage` | the Claude and Codex usage windows |
| `GET /api/runs` | the open and parked runs and the deferred starts, from the tick state |
| `GET /api/inbox` | the stacks *Needs action now* and *Needs session now* (only what can be done now; filters `milestone` and `priority`, each `yes` or `no`) and the group *Milestones without open issues* (`empty_milestones`) of the Inbox tab, from the overview and the priorities `serve` keeps in memory; CLI: `lighthouse inbox` |
| `GET /api/questions` | the open questions, from the overview `serve` keeps in memory (see below); CLI: `lighthouse questions` |
| `GET /api/returned` | the returned issues, from the same overview; CLI: `lighthouse returned` |
| `GET /api/cleanup` | the leftover workspaces, from the database |
| `GET /api/latest-comment?repo=owner/name&issue=N` | the comments of one issue, from the forge; redirects (302) to the newest comment, or to the issue page when it has none or the read fails. A repo `serve` does not serve gets 404 |
| `GET /api/telemetry/components` | the comparison block per component, filtered by `repo`, `route`, `size`, `pr_size`, `area`, `model`, `harness`; from the database (see [`telemetry-ui.md`](telemetry-ui.md)) |
| `GET /api/telemetry/timeline?repo=owner/name` | cost, questions, closed and recovered trajectories per week, from the database |
| `GET /api/telemetry/trajectories` | the trajectories, with the filters of `components` plus `component`, from the database |
| `GET /api/telemetry/trajectories/{id}` | the detail of one trajectory, from the database; 404 when it does not exist |
| `GET /api/telemetry/coverage?repo=owner/name` | every gap in the measurement with its count or reason, from the database |

## Check the hooks

```bash
lighthouse check-hooks
```

Run it after `lighthouse init` (which runs it for you and prints the result on stderr), on a new
machine, and whenever a hook seems to do nothing. It reads `.claude/settings.json` and starts each
registered hook once in a smoketest. Every line is `ok` or `FAIL` with its remedy; the exit code is
0 when every hook can run, 1 on a `FAIL`, 2 on wrong usage, 3 when it could not check. The common `FAIL` lines:

| `FAIL` | Meaning | Fix |
|---|---|---|
| `no sh on the PATH` | Claude Code runs every hook with `sh -c`, so none runs | Put a POSIX `sh` on the `PATH` |
| `Git Bash not found` | Windows only: without Git Bash, Claude Code runs the hooks under PowerShell and they block nothing | Install Git for Windows, or set `CLAUDE_CODE_GIT_BASH_PATH` to its `bash.exe`, and start a new session |
| `has CRLF line endings` | The shell does not run the hook, or lets everything through | `lighthouse init --upgrade`: it writes the hook with LF and sets `.gitattributes` |
| `hook not registered` | A hook of the pack is missing from `.claude/settings.json` | `lighthouse init --upgrade` |
| `disableAllHooks is true` | No hook runs | Remove that line from the settings file it names |
| a hook line with a verdict | The hook failed its smoketest | Fix what the line says; `lighthouse init --upgrade` reinstalls the hooks |
| `timed out after …` | The hook did not finish in its timeout (default 600 s) | Run it again: a busy machine or slow disk can cause this, a reinstall does not help. A gate that is too late blocks from Claude Code 2.1.295 when its entry has `onFailure: "block"`; an older version lets the call through |

Git Bash matters only on Windows; see [getting-started.md](getting-started.md#windows) for
the three Windows routes.

## Connect the forge

`GET /api/questions` and `GET /api/returned` read the open questions and returned issues of
the served GitHub repositories. Every item carries its `repo` (`owner/name`), and the UI shows
it as `owner/name#number`. Every `owner/name#number` in the UI links to
`/api/latest-comment`, so a click lands on the newest comment of the issue. Which repositories `serve` reads:

- With `[dispatch] repos` in `host.toml`: every repository listed there, in that order. A repo
  whose `lighthouse.toml` does not load is skipped with a line on stderr. `--repo` is then
  ignored, with `lighthouse: --repo <owner/name> ignored: serving the repos of [dispatch]` when
  it is not among them.
- Without `[dispatch] repos`: the one repository of `--repo owner/name` on `lighthouse serve`, or
  `LIGHTHOUSE_FORGE_REPO=owner/name`.

`/api/questions` and `/api/returned` do not call GitHub per request: `serve` keeps an overview per
repository and builds it only on demand. A request wakes every repository it reads for 10 minutes;
a repository nobody asked for in those 10 minutes sleeps and `serve` does not read it. An awake
repository is rebuilt every 90 s (start to start, never two builds of one repository at once, a
time-out of 60 s per build, each repository with its own deadline); a build that fails is retried
after 20 s. Both endpoints are strict: a repository without an overview, or with one older than
150 s (the interval plus the time-out), makes the request wait for a new build, also when it was
asleep; a repository whose last build failed makes both answer 502 with its name (503 without
repositories or without a token), never older data. So the first request after a start, or after a
repository slept, waits for a build. While the page is open its poll of every 15 s keeps the
repositories awake and mostly reads memory. Its Refresh button re-reads the same way: it starts a
build only for a repository whose overview is older than 150 s.

Without `serve`, `lighthouse questions` and `lighthouse returned` print the same two lists in the
terminal (`--json` prints the body of the endpoint). They read the forge fresh on every call: a
build of 16–20 s, no overview cache and no running `serve` (the HTTP requests still revalidate against the forge). They read the same repositories as `serve`
(`[dispatch] repos` in `host.toml`, else `--repo owner/name` or `LIGHTHOUSE_FORGE_REPO`), and
`--forge-url` (or `LIGHTHOUSE_FORGE_URL`) points them at another GitHub API. Exit code 0 when done,
also for an empty list; 1 when the forge is not configured or a forge call fails; 2 for wrong usage.
A repo of `[dispatch] repos` that cannot be opened (for example without a token) is skipped with a
line on stderr, and the command still exits 0 with the remaining repos, as `serve` does. Without
`GH_TOKEN`/`GITHUB_TOKEN`, these commands (and `inbox` and `priorities`) first fall back on the token
of `gh auth token` (glab for a GitLab repo), so a logged-in `gh` is enough.

`GET /api/inbox` and `GET /api/priorities` read per repository (see [priorities](priorities.md#laden-per-repo)): `serve` builds
the overview and the priorities of a repository only while someone asks for it (a request keeps it awake for 10 minutes), and a request
makes no forge call and never waits. A repository whose build fails keeps its last good data and shows the error and the time of that
data on the page (`sources` in the body); the other repositories are not affected. 503 only without any configured repository.
The forge calls of `serve` are capped at 8 at once per repository and 16 in total, each at most 10 s.
`lighthouse inbox` prints the same three groups (`--json`: the body of the endpoint, with `sources`); like
`lighthouse questions` it reads the forge fresh, repositories in parallel (60 s per repository), with the same flags and exit codes.

A new question or return is on the page within one tick interval (3 minutes) of its comment. The
worst case is 90 s until the next build starts, 60 s for that build and 15 s until the page polls:
165 s. `TestNewCommentOnPageWithinTickInterval` in `internal/server` runs that case and fails
when the sum passes the `OnUnitActiveSec` of `lighthouse-tick.timer`.

A build costs, per repository, 1 REST call for the open issues (more when they span several pages
of 100) and 1 REST call per Controller issue that has comments (more for over 100 comments). The
board items (only with the Controller filter) are 1 GraphQL call, more for a large board, which
counts against GitHub's separate GraphQL limit of 5000 points an hour, not against the 5000 REST
requests an hour. One page of 100 board items costs 14 points (measured 2026-11-14 with
`rateLimit(dryRun: true)`), so two repositories on boards under 100 items cost 28 points a build
and 1120 an hour. At 40
builds an hour (the steady state; during an outage the 20 s retry can raise that to 180 an hour)
the REST calls must fit, together with the tick, in the 5000 requests an hour of one token. A repository without the Controller filter reads the comments of every open issue that
has comments, so it weighs most and reaches the budget first. That is a deliberately accepted
risk, with no code to guard it; when the budget runs out both endpoints answer 502 through the
existing `forgeError`.

Wait dates (#1136) add calls on both sides. Every tick sweeps every repository: 1 REST call
that lists the open `blocked_external` issues, 1 Comments call per such issue and 1 Role call
per comment author not seen before in that sweep. A Priorities build makes the same Comments
call per `blocked_external` issue of each repository, plus 1 Role call per author not seen before
in that build.

A GitLab repository costs more REST calls per build and per tick. Reading the comments of an
issue is one call for its notes (more for over 100) plus one `award_emoji` call per note that is
not a system note, because the notes list carries no award emoji. `BlockedBy` costs one call for
the links plus one per closed blocker, to read whether a merge request that closes it is merged.
`BranchPRs` costs one call for the list plus one per open merge request on the branch, because
only a single merge request carries its pipeline. The board is two GraphQL queries of 100 work
items per page: all open issues, and the closed issues updated in the last 14 days. GitLab.com
allows about 2000 authenticated requests a minute per user; a self-hosted instance sets its own
limit.

Give it a token: `GH_TOKEN` (else `GITHUB_TOKEN`) in the environment, or `GITLAB_TOKEN` for a
GitLab repository. `[forge] token_env` in a repository's `lighthouse.toml` names another variable
instead. A repository without a token is skipped for questions and returned issues, with a line on
stderr, but `serve` still shows its runs. `--forge-url` (`LIGHTHOUSE_FORGE_URL`) sets the API base
URL for GitHub repositories only; the GitHub token is never sent to a GitLab host. Create a fine-grained
personal access token for those repositories with only the *Issues: read* permission. The
server only reads. With the Controller filter described below it also needs the `project` scope.

### A GitLab repository

Set `kind = "gitlab"` under `[forge]` in the repository's `lighthouse.toml`, with `repo` as
`group/name` or `group/subgroup/name`. A self-hosted GitLab adds `host = "gitlab.example.com"`
(host name only; without `host` it is `gitlab.com`). The client speaks the REST API v4 and
GraphQL. It is written for GitLab 19.4 and tested against a fake server only; the first run
against a real GitLab is part of the definition of done of the GitLab milestone (#260). The token (`GITLAB_TOKEN`, or the `token_env` variable) needs the
`api` scope to write, `read_api` to only read. Without `GITLAB_TOKEN` (or the `token_env` variable), the interactive commands (`inbox`, `questions`, `returned` and `priorities` among them) and hooks try `glab auth git-credential get` and then `git credential fill` for `[forge] host` (gitlab.com when empty). `tick`, `serve` and the workflow pusher do not. The agent of a scheduled run gets no token variable, but on a local workplace its own `lighthouse` calls can still find one this way, as with `gh auth token` ([workplace.md](workplace.md#lokaal)).

GitLab keeps the status of an issue in its built-in issue status (a work item widget), not in a
label. Add the status *Controller* to the top group of the lifecycle, under
*Settings → Work items → Statuses*. A status the lifecycle lacks stops the write with an error
that names the status and this place. Names are matched case-insensitively.

The `[forge.board]` of a GitLab repository has two tables only. `status_options` needs *To do*,
*In progress* and *Done*, and *Controller* as well once the file has a `[controller]`
table. Each lighthouse name needs a GitLab status of its own, and each priority a label of its
own: two names on one status or label are refused.

```toml
[forge]
kind = "gitlab"
repo = "group/sub/project"
host = "gitlab.example.com"

[forge.board.status_options]   # lighthouse name = GitLab status name
"To do" = "To do"
"In progress" = "In progress"
"Done" = "Done"
"Controller" = "Controller"

[forge.board.priority_options]  # lighthouse name = scoped label
"P1" = "priority::P1"
"P2" = "priority::P2"
```

`project_number`, `project_id`, `status_field_id`, `priority_field_id` and `project_owner` are
GitHub Projects keys and are refused for GitLab. `project_owner` is optional: set it when the
user or organisation that owns the project board differs from the repository owner. Limits of this first GitLab version:

- No script of `pack/core` is Python any more, so the old Python config reader, which
  required the GitHub board keys for every `[forge.board]`, is gone, and a host needs no `python3` for the core.
- The client refuses a redirect to another scheme or host, also a same-host `http` to `https`
  one, so the token is never sent anywhere else. Give `host` the address that answers directly.
- roborev notes on a GitLab merge request are only read once #260 lands.
- The status write (`workItemUpdate` with `statusWidget: {name}`) is not yet checked against a
  live GitLab. A real server may want the status ID, read from the lifecycle, instead of the
  name. How GitLab's GraphQL complexity limit and time-out treat the nested board query is not
  known either.
- `BranchPRs` reads each open merge request on the branch once more for its pipeline status:
  one extra call per open merge request.
- `--forge-url` does not apply to GitLab; use `host`.

Under systemd, put both in `~/.config/lighthouse/forge.env`, which the unit loads through
`EnvironmentFile=`. The token is a secret, so keep the file private:

```bash
mkdir -p ~/.config/lighthouse
install -m 0600 /dev/null ~/.config/lighthouse/forge.env
cat > ~/.config/lighthouse/forge.env <<'EOF'
LIGHTHOUSE_FORGE_REPO=owner/name
GH_TOKEN=<your fine-grained token>
EOF
systemctl --user restart lighthouse.service
```

A unit you copied before this change lacks the `EnvironmentFile=` line. Copy the unit again,
run `systemctl --user daemon-reload`, then restart the service.

Check it:

```bash
curl -s http://127.0.0.1:8127/api/questions
```

For a repository in `[dispatch] repos` whose `lighthouse.toml` has a `[forge.board]` with a
`Controller` option, the overview shows only the issues in Controller. Issues the dispatcher
parked (they stay on Controller with the `blocked_issue` label, see [tick.md](tick.md)) show up there too. Otherwise it shows every open issue of
that repository. With the filter `serve` reads the project board, so the token needs the
`project` scope as well. A `host.toml` that does not load (an invalid value or an unknown key under
`[dispatch]`) stops `serve`; a missing one counts as no `[dispatch]`.

A `503` means no repository or no token is set. A `502` means GitHub could not be reached or
answered with an error for one of the repositories; the response body names it.

## Opt-in: roborev

`/lighthouse-write-pr` can run a local review of your diff with
[roborev](https://github.com/roborev-dev/roborev) and put the result in the PR body. It is off
until you set it up.

1. In `lighthouse.toml`:

   ```toml
   [review]
   roborev = "local"
   ```

2. Put `roborev` and `codex` on `PATH`. If your `lighthouse.toml` has a `[pins.roborev]` section, that is the roborev version to install (see [pins.md](pins.md#wat-een-pin-is)).
3. Add a `.roborev.toml` in the repository root. This is the smallest useful one:

   ```toml
   agent = "codex"
   model = "<model>"

   [ci]
   review_types = ["default"]
   ```

   Without `review_types`, roborev runs only the `security` review.

### Security review

Besides the default review, `/lighthouse-write-pr` runs the roborev review with type `security`
when the range touches a sensitive path. The paths are globs in `review.security_paths` (a list
of strings, advanced level). The default is:

```toml
[review]
security_paths = [".claude/hooks/**", ".github/workflows/**", "**/*auth*", "**/*token*", "**/*secret*", "**/*credential*"]
```

Set your own list to match your repository; an empty list means the security review never runs.

- A hit counts for any file type, documentation and `.md` files included.
- The security review runs only with agent `codex`. When the budget fallback turned the review to
  `claude-code`, only the default review runs, with the reason `Codex-budget: fallback`.
- The size threshold still applies. A small change to a sensitive path (under the threshold of
  code lines) gets no review at all, security included.
- The PR body gets a second line, `Roborev security-review: <text>`, that says whether the
  security review ran and why (up to three matched paths, then `+N meer`, or the reason it did
  not run). After a restart (the `classify` verdict) it reads `onbekend: herstart na de review`.
- A failed security run does not block the PR: the review runs again with the default type only,
  and the body line says the security run failed.

`.roborev.toml` keeps its own `review_types`; `/lighthouse-write-pr` passes the types of the run.

How to see that it works: `/lighthouse-write-pr` reports the review instead of a skip line, and
`lighthouse roborev-gate gate` is the direct check. Two skip reasons mean the setup is
incomplete: `geen .roborev.toml` and `geen roborev of codex op PATH`. Other skips are normal: a
small diff gives `<n> coderegels (drempel X)`, and a skip for budget reasons is expected too.

## Opt-in: the unblock lane

When an issue closes, the unblock lane removes the blocked label from the issues that waited on
it and comments on both. It runs as a GitHub Actions workflow with a GitHub App token. GitHub
only; GitLab has its own route (see the `lighthouse-forge` skill).
A `needs_action` stands next to a block label and no marker is written any more. Only an old
open `pending_action` marker (a legacy) is still converted: it comes back once no block label is
left; a failed restore makes the run red, and a rerun or `lighthouse state restore <nr>` puts it back.

1. Create a GitHub App with one permission, `Issues: Read and write` (the workflow asks for
   `permission-issues: write`). Install it on the repository.
2. Store the App's Client ID as a repository variable and its private key as a repository
   secret.
3. Name them in `lighthouse.toml`, with your own names:

   ```toml
   [ci]
   bot_client_id_var = "MY_BOT_CLIENT_ID"
   bot_private_key_secret = "MY_BOT_PRIVATE_KEY"
   bot_login = "my-bot[bot]"
   ```

What each key does:

- `bot_client_id_var` and `bot_private_key_secret` fill the placeholders in the workflow, and
  `lighthouse init` installs the workflow only when they are set. Otherwise it prints
  `workflow … not installed`.
- `bot_login` is not a placeholder. `close-issue` treats the lane as present when
  `lighthouse config ci.bot_login` gives rc 0 and the workflow file exists. It is also the
  author the pins lane recognises.

Set all three. A missing client-id variable or private-key secret means `init` does not install the workflow at all. With the workflow installed, a missing `bot_login` makes the lane run twice (the workflow and `close-issue`).

How to see that it works: `lighthouse init --upgrade` installs
`.github/workflows/lighthouse-unblock-dependents.yml` and prints no `not installed` line, and
`lighthouse config ci.bot_login` exits 0. The pins lane can use the same App with more
permissions: see [pins.md](pins.md#eenmalig-de-rechten-van-de-github-app).

## Opt-in: watching the duration of the CI test jobs

The scheduled job `ci-test-duration` opens one issue per CI test job whose median duration is over a
limit (see [tick.md](tick.md#job-ci-test-duration)). Two keys in `[ci]` steer it, both advanced:

```toml
[ci]
test_duration_warn_minutes = 4      # default 4; "inf" switches the check off
test_job_names = ["go", "node"]     # default empty: every job that runs tests
```

Add a `[[schedule]]` block with `job = "ci-test-duration"` to run it, for example
`cron = "0 6 * * *"`. GitHub only; on GitLab the job skips.

## Opt-in: the board

No board and none wanted? Use [labelstatus](getting-started.md#labelstatus-instead-of-a-board) instead: `[forge] status = "labels"`, and none of the values below.

A `[forge.board]` table lets `lighthouse board-start` move an issue on the GitHub project
board when you pick it up. GitHub only; GitLab uses status labels and needs no IDs. Without the
table, `board-start` prints `board: skipped` and changes nothing.

Look up the values with `gh`:

```sh
gh project list --owner <owner>                                    # project_number
gh project view <n> --owner <owner> --format json --jq .id         # project_id
gh project field-list <n> --owner <owner> --format json            # field and option IDs
```

The field list gives the ID of the `Status` field (`status_field_id`) and one ID per option. An
optional `Priority` field gives `priority_field_id` and its options. The JSON shape of
`field-list` (an `id` per field and per option) is not verified here against a real project;
read the output and copy the IDs from it.

`project_owner` is optional: set it when the project belongs to another account than the
repository owner (it defaults to the repo owner).

The status options `To do`, `In progress` and `Done` are required. A repository with a
`[controller]` table also needs `Controller`.

```toml
[forge.board]
project_number = 1
project_id = "PVT_..."
status_field_id = "PVTSSF_..."
priority_field_id = "PVTSSF_..."   # optional
project_owner = "<owner>"         # optional

[forge.board.status_options]
"To do" = "<option id>"
"In progress" = "<option id>"
"Done" = "<option id>"

[forge.board.priority_options]
P0 = "<option id>"
P1 = "<option id>"
```

The token needs project rights: a classic PAT with the `project` scope, or an App with project
permission. Without them you get a 403. If your `gh` token lacks the scope, run
`gh auth refresh -s project`.

How to see that it works: `lighthouse board-start <nr>` prints `board: #<nr> To do → In
progress` and no `skipped` or `ERROR`. This moves the issue for real, so use a throwaway issue
that is already on the board at `To do`, and put it back afterwards by hand. Otherwise
`board-start` prints `board: #<nr> is not on the board` or `board: #<nr> stays …` and moves
nothing.

## Running runs

`GET /api/runs` and the page blocks *Running runs*, *Parked runs*, *Queue* and *Night* show the open
and parked runs and the deferred starts of the served repositories. A row of summary tiles above the
blocks counts each block and links to it; a tile shows `–` while its data is loading or has never
loaded (a failed refresh keeps the last number, like the panels). A deferred start with reason
`night` goes to *Night*, every other one to *Queue*. `serve` reads them from the tick state in its
database, the one `lighthouse tick` writes (see [tick.md](tick.md)): no forge call and no token, so
the blocks refresh every 30 seconds. Per run: `repo`, `issue`, `title`, `state` (`open` or
`parked`), `command`, `phase` (the skill the command starts, empty for an empty command), `task`,
`tasks` and `step` (the current plan task, the number of tasks and `build`, `review` or
`final-review` for a subagent-driven run; `0`, `0` and empty without progress), `trigger`,
`profile`, `workspace_id`, `started_at`, `stand` (`working`, `waiting` or `done`; empty when the
tick could not measure the session, shown as *not measured*) and `at`, the tick that wrote it. A
scheduled run (see *Scheduled runs*) also has `schedule`, its schedule name, with `issue` 0 and an
empty `title`, and `pr_at` once its pull request is open; the page shows it as
`<repo> · scheduled <name>`, without an issue link. Per deferred start: `repo`, `issue`, `title`,
`reason` and `at`, and `schedule` for a scheduled run. The rows do not show `at`; the Controller
section heading shows the age of the newest tick as *tick … ago*, so a row is at most one tick behind.
Without a tick both lists are empty. Next to `runs` and `deferred` the body carries two settings
of host.toml: `workspace_url`, the kenn-forge address a browser opens, without a trailing slash.
It is `[dispatch.forge] web_url`, else `[dispatch.forge] url` (`http://127.0.0.1:8091` without a
host.toml). Set `web_url` to the tailscale serve address when you open the page from another
machine; lighthouse itself keeps talking to the forge API on `url`. The page links the workspace id in
a run row and in *Leftover workspaces* to `<workspace_url>/terminal/<id>`, in a new tab. The other setting is `night`,
the night window from `[dispatch] night` as `HH:MM-HH:MM`. A `500` means the database could not be read.

## Telemetry data model

The same `lighthouse.db` holds the telemetry of the work, migration `0010`, recovery after merge `0011`. A *trajectory* is one
issue of one repository (`trajectories`, unique on `repo` and `issue`, `repo` the configured slug
exactly as in `runs.repo`). Four more tables and two columns carry the rest: `sessions` (interactive
sessions only, never dispatcher runs), `setups` (the deployment of one run or session: model, effort,
harness and tool versions, skills hash), `usage` (tokens and cost per model, with `cost_kind`
`estimate`, `quota` or `actual`; an unknown cost is `NULL`) and `findings` (review findings with their
`decision`: `adopted`, `rejected` or `left_open`; the record files stay the source), plus
`runs.trajectory_id` and `runs.assignment` (`standard`, `shadow:<x>` or `variant:<k>=<v>`). `Take`
links every issue run to its trajectory when it claims the run.

Every telemetry row has the provenance columns `source`, `source_id` and `recorded_at`, unique on
`(source, source_id)`. The writers in `internal/telemetry` are idempotent: offering the same record
again never adds a row. A session and a finding update their derived fields (a session that grows can be
offered again, a finding gets its decision later); a setup and a usage row keep the first row.

An interactive session is linked to a trajectory in four steps, from the lines of its transcript
with their branch:

1. Lines on the default branch or with an empty branch do not count.
2. Of the other lines, the issue number comes from the branch name (`issue-<N>` or `issue-<N>-<slug>`);
   the issue with the most lines wins, ties go to the last one seen (basis `branch`).
3. Without an issue branch, the issue number the transcript names most often wins, here every line
   counts, also on the default branch (basis `transcript`).
4. Otherwise the session has no trajectory and one reason, each when the transcript also gave no issue
   number: `main_only` (all lines on the default branch), `no_issue_branch` (other branches, none an
   issue branch) or `no_issue_number` (no usable branch at all).

Scheduled runs (see *Scheduled runs*) have no issue and so no trajectory: `runs.trajectory_id` stays
empty for them.

### Herstel na merge

`lighthouse measure-recovery --repo-dir <pad> [--days N] [--db <pad>]` meet per gemergde PR of het
werk na de merge hersteld moest worden, en schrijft dat in `recoveries` (een rij per PR, uniek op
traject en PR: `merged_at`, `window_end`, `status`, `fixpr_rounds`) en `recovery_items` (een rij per
herstel: `kind` `fix`, `revert`, `bug_issue` of `reopen`, met `ref` en `at`). De opdracht draait niet vanzelf;
start haar met de hand, vanuit een eigen cron, of als geplande job `measure-recovery` (zie
[tick.md](tick.md#job-measure-recovery)). `--days` is standaard 14, `--db` standaard de
`lighthouse.db` van de statusmap. Repo en default branch komen uit de `lighthouse.toml` in
`--repo-dir`; de opdracht haalt eerst `origin/<default branch>` op (mislukt dat, dan is het exit 1 en
wordt niets geschreven) en meet op die ref.

- **Herstel** is een van vier dingen binnen het venster `(merged_at, merged_at + 7 dagen]`: een
  commit op de default branch waarvan het onderwerp met `fix:` of `fix(` begint en die minstens een
  bestand raakt dat ook de merge-commit raakte (`fix`), zo'n commit met `Revert "`, `revert:` of
  `revert(` (`revert`), of een issue met het label `bug` dat `#<pr>` in titel of body noemt en
  binnen het venster is aangemaakt (`bug_issue`). De merge-commit is de commit met `(#<pr>)` aan
  het eind van het onderwerp (squash-merge); een PR zonder zo'n commit wordt overgeslagen
  (`no_merge_commit`).
  Het vierde is een heropening (`reopen`): een issue dat de PR met `Closes` sloot en dat binnen
  hetzelfde venster heropend wordt, bijvoorbeeld door ingang C van `lighthouse-close-issue`. Een
  heropening buiten het venster, of van een issue dat de PR alleen met `Refs` noemt, telt niet.
  Alleen het issue van de branch (`issue-<n>-…`) wordt gecontroleerd, niet elk ander issue dat de
  PR met `Closes` sluit.
- **Status.** Zolang het venster loopt is de status `open`, ook als er al herstel is. Daarna is hij
  `recovered` (minstens een item) of `none`. Een rij die `recovered` of `none` is blijft zo; een
  `open`-rij wordt bij elke run vervangen, ook buiten `--days`, zodat hij sluit zodra zijn venster
  voorbij is.
- **Traject.** Het issuenummer komt uit de branchnaam `issue-<nr>-...` van de PR (een PR met een
  bestaande `open`-rij houdt het issue van die rij); een PR zonder
  zo'n branch wordt overgeslagen met reden `no_issue_branch`. Elke overgeslagen PR staat met reden in
  de uitvoer; de exitcode blijft 0. De uitvoer is `#<pr> <status> <n> items, <m> fix-pr rounds` per
  gemeten PR en `#<pr> skipped: <reason>` per overgeslagen PR.
- **`fixpr_rounds`** telt de `fix-pr`-runs van de dispatcher die voor de merge begonnen (`runs`,
  trigger `fixpr`, zonder `start_failed`). Alleen die tellen: een ronde in een interactieve sessie
  laat geen PR-record achter en blijft buiten de telling.
- **Forge.** Per run is er een zoekopdracht (`label:bug created:>=<oudste merge>`) vanwege de
  limiet van de zoek-API; een forgefout, ook een limiet, geeft exit 1 voordat er iets wordt
  geschreven. Alleen GitHub: GitLab kan gemergde PR's nog niet opsommen, dus daar is de opdracht een
  fout (exit 1).
- **Kenmerken.** Na het herstel legt een tweede ronde per traject de kenmerken vast die het
  tabblad Telemetry gebruikt ([`telemetry-ui.md`](telemetry-ui.md)): de route uit het laatste
  triagecomment vóór de eerste review, het gebied uit het enige label met `[labels] area_prefix`
  en de PR-grootte in coderegels. Die ronde raakt elk traject met een `recoveries`-rij dat nog
  een route, gebied of PR-grootte mist, of een PR binnen `--days` heeft; zonder `area_prefix`
  telt een leeg gebied niet als gat. Wat niet lukt (een forgefout, geen triagemarker, geen of
  meer dan één gebiedslabel) laat de oude waarde staan en geeft één regel
  `traits #<issue>: <reden>`; de exitcode blijft 0. Een traject zonder triagemarker blijft een
  doel: elke run leest zijn issue en comments opnieuw (twee forge-lezingen) en print de regel
  opnieuw.

### Ontwerpmetingen

`lighthouse design-metrics measure [--axis <naam>] [--repo-dir <pad>] [--db <pad>]` doet één meetronde op
de repo (nu de assen `duplication`, `imports`, `change_amp` en `hotspots`), schrijft de kengetallen als score-records `design.*`
([scores.md](scores.md)) onder een run-id `cli-<repo>-<tijd>` en print de detailregels. Een handmatige
ronde telt niet mee voor *opvallend* en *stabiel*. `lighthouse design-metrics report` toont per as de
kopwaarde, de vorige geplande ronde en het verschil. De geplande job `design-metrics` (zie
[tick.md](tick.md#job-design-metrics)) draait dezelfde meting en opent zo nodig een beslisissue.

De instellingen staan in `[design_metrics]` in `lighthouse.toml`; elke sleutel heeft een standaard, een
repo zonder die tabel meet dus gewoon. Een onbekende sleutel of ongeldige waarde laat alleen die ene
meting falen (CLI-exit 2), nooit het laden van de repo.

```toml
[design_metrics]
threshold     = 0.20   # relatieve verschuiving die opvalt
stable_rounds = 4      # rondes (change_amp: maanden) binnen de drempel voor een ratelvoorstel

[design_metrics.min_delta]   # absolute ondergrens per as, naast de drempel
duplication = 0.005
imports     = 2
change_amp  = 2
hotspots    = 500

[design_metrics.duplication]
window    = 6
min_chars = 40

[design_metrics.hotspots]
window_days = 90
min_shared  = 5
```

De standaarden van `min_delta` zijn een eerste schatting, bij te stellen na de eerste rondes.

De as `imports` (importlagen) meet alleen wat de repo als contract vastlegt, in
`[[design_metrics.contracts]]`; alle paden zijn repo-relatieve mappen:

```toml
[[design_metrics.contracts]]
name   = "cli boven de kern"
kind   = "layers"          # een laag importeert alleen lagen eronder
layers = ["internal/cli", "internal/dispatch", "internal/store"]

[[design_metrics.contracts]]
name = "store kent de forge niet"
kind = "forbidden"         # niets onder from importeert iets onder to
from = ["internal/store"]
to   = ["internal/forge"]
```

De richting van `layers` is van boven naar onder: een laag mag alleen lagen importeren die **onder**
haar staan (later in de lijst). Met bovenstaande lijst is `internal/store` dat `internal/cli`
importeert een overtreding, `internal/cli` dat `internal/store` importeert niet; binnen dezelfde laag
mag alles. Een bestand hoort bij de diepste laag of map die een padvoorvoegsel van zijn pad is.
`forbidden` telt elke import van iets onder `to` door iets onder `from`. Een onbekende sleutel of
`kind`, een lege lijst, een dubbele `name`, een pad dat `.`, absoluut of buiten de repo is (`..`) of
een map die bij `forbidden` zowel in `from` als in `to` staat laat alleen de meting falen. Een pad dat in
de boom niet bestaat meet altijd 0; het detail meldt het als `<naam>: pad <p> bestaat niet`. Zonder contracten is de status
*geen contracten*: geen record, geen kopwaarde, nooit opvallend.

Imports worden gelezen voor Go (via het modulepad uit `go.mod`), JS/TS (relatieve specifiers; `.js`,
`.jsx`, `.mjs`, `.cjs`, `.ts`, `.tsx`; een niet-bestaand `./x.js` wordt `./x.ts` of `./x.tsx`) en Python
(`.py`; absolute modules zoeken vanaf de repowortel en `src/`; `from m import a` telt als import van
submodule `m/a` als die bestaat, anders van `m`). De lexer is eenvoudig: een gemiste dynamische import wordt aanvaard.

### Inzet, kosten en tokens

`lighthouse telemetry collect [--repo-dir <pad>] [--db <pad>] [--since-last] [--dry-run]` leest de
Claude Code-transcripten van een repo en schrijft per transcript, in een transactie, de inzet
(`setups`: model, effort, harness- en toolversies, skillshash, `lane` `sdd` of `native`) en de
tokens met kosten (`usage`) in `lighthouse.db` (migratie `0013`: `setups.model` en de andere
velden mogen `NULL` zijn, plus `setups.lane`, `trajectories.plan_tasks` en
`trajectories.plan_path`). `--repo-dir` is standaard `.`, `--db` standaard de `lighthouse.db` van
de statusmap. Repo, default branch en `paths.plans` komen uit de `lighthouse.toml` in `--repo-dir`.

- **Vinden.** Onder `~/.claude/projects` hoort een projectmap bij de repo als haar eerste `cwd`
  in `--repo-dir` ligt, in `[worktree] root`, in een git-worktree van de repo of in een pad dat
  `<owner>/<repo>` bevat (in elke hoofdletterstand; dat vindt ook een al verwijderde worktree).
  `[worktree] root` telt alleen als zoekmap wanneer hij binnen de hoofdcheckout ligt (de
  standaard); een absolute root daarbuiten kan met andere repo's gedeeld zijn, en dan vinden de
  git-worktrees en het `<owner>/<repo>`-pad de worktrees van deze repo.
  De subagent-transcripten van een sessie horen bij haar hoofdtranscript.
- **Uitvoer en exitcodes.** Een regel per transcript: `<soort> <pad>`, of `skip <pad>: <reden>`
  voor een transcript dat blijft liggen (geen regels, geen leesrechten, de sessie houdt haar
  traject). Exit 0 is verzameld, ook als er transcripten zijn overgeslagen; 1 een fout in
  verwerking, config, git of database, ook een pas die deels mislukte (`fail <pad>: <reden>`);
  2 een verkeerd gebruik.
- **`--since-last`** laat een transcript staan dat sinds de vorige pas niet veranderde. Zonder de
  vlag wordt alles opnieuw verwerkt: zo herstel je na een nieuwe prijs of een nieuwe versie. Dat is
  veilig, want de schrijvers zijn idempotent (zie *Telemetry data model*).
- **`--dry-run`** opent de database alleen-lezen zonder te migreren, schrijft niets (ook geen
  zijbestand) en meldt wat er zou gebeuren (`would collect <pad> as <soort>`). Bestaat de
  database niet, of staat hij op een oudere schemaversie, dan meldt hij dat en toont alleen de
  gevonden transcripten.
- **Wat wordt gemeten.** Tokens per model en de inzet per run of sessie. De kosten zijn altijd een
  raming (`cost_kind` `estimate`), berekend uit `internal/telemetry/prices.toml`: per model de
  prijs per miljoen tokens met een `as_of` (geldig vanaf; de rij met de grootste `as_of` op of
  voor het berichtmoment telt). Alleen de letterlijke model-id uit het transcript past; een
  model zonder prijs, zoals de aliassen `sonnet`, `opus` en `haiku`, geeft `NULL` kosten, nooit
  een gok. Voor `claude-haiku-5-5` staat alleen de prijs voor een prompt tot 100.000 tokens in
  de tabel; boven die grens rekent Anthropic meer, dus daar is de raming te laag. Zijvragen komen niet altijd in het transcript terecht en worden dus
  ondergeteld. Er is geen quotum: `quota` blijft leeg. Krijgt een model later een prijs, dan
  prijst elke niet-droge `telemetry collect` de rijen met `NULL` kosten alsnog uit de opgeslagen
  tokens (`repriced <n> usage rows`), ook als hun transcript weg is. Zo'n rij bewaart geen
  splitsing van de cache-writes; die tellen tegen het 1h-tarief, een bovengrens.
- **Inzet van een run uit de reviewrecords** (migratie `0018`). Een run krijgt in
  `setups.controller_settings` de `[controller]` van de repo bij het verzamelen (JSON met
  `profile`, `spec_review`, `plan_review`, `at_round_limit`) en in `setups.prompt_hashes` de
  hashes van de plan- en specreviews die tijdens de run liepen (JSON, sleutel `review-plan` of
  `review-spec` voor `prompt_sha256`, met `:verifier_prompt`, `:schema` of
  `:verification_schema` voor de andere hashes). Een record hoort bij de run van zijn traject
  waarvan `[started_at, ended_at]` zijn `written_at` bevat; het traject komt uit `trajectory` of
  wordt herleid zoals `review-index` dat doet. Een record met `review_mode: fallback` geeft een
  rij in `setup_switches` (`reviewer`, `codex` naar `opus`, op `written_at`), uniek op
  `(setup_id, at, field)`, behalve onder `assignment: variant:<kind>_review=opus`: daar is de
  Opus-only ronde de indeling en geen uitval van Codex, dus geen wissel. Een record zonder run schrijft niets; een pas zonder records of zonder
  `[controller]` laat de bestaande waarden staan.
- **Lezen met de CLI.** `lighthouse telemetry components|coverage|timeline|trajectories [id]` print
  dezelfde JSON als het endpoint met dezelfde naam (zie de API-tabel), uit dezelfde functies in
  `internal/telemetry/report`. Ze lezen `lighthouse.db` live, alleen-lezen en zonder te migreren,
  bij elke aanroep opnieuw: er hoeft geen `lighthouse serve` te draaien en de uitvoer is dus vers.
  - `components` `[--route] [--size] [--pr-size] [--area] [--model] [--harness] [--repo]`: de
    vergelijkingsblokken per component.
  - `coverage [--repo owner/name]`: elk gat in de meting met zijn aantal of reden.
  - `timeline [--repo owner/name]`: kosten, vragen en afgesloten en herstelde trajecten per week.
  - `trajectories [id]` met dezelfde filtervlaggen als `components` plus `--component`: zonder `id`
    de lijst, met `id` het detail van dat ene traject.
  - Elk commando kent `--db <pad>` (standaard de `lighthouse.db` van de statusmap). Voorbeeld:
    `lighthouse telemetry trajectories --route standard --area server | jq '.trajectories[0]'`.
  - Exit 0 is geprint; 1 een databasefout, ook een database die ontbreekt (de melding verwijst naar
    `lighthouse telemetry collect`), of een `id` zonder traject; 2 een verkeerd gebruik (een
    argument bij `components`, `coverage` of `timeline`, een `id` die geen getal is, meer dan één
    `id`, een filtervlag naast een `id`, een onbekende vlag).
- **Vragen en antwoorden.** Van een afgesloten sessie (`ended_at` gezet) die aan een traject hangt,
  schrijft de collector per `AskUserQuestion` een `question`-gebeurtenis en, zodra het antwoord er
  is, een `answer`-gebeurtenis in `trajectory_events`, met alleen soort, `ref`
  (`<sessie-id>:<tool-use-id>`) en tijdstip, nooit de tekst. Een open sessie en een run schrijven
  er geen. Heeft een sessie al gebeurtenissen, dan blijft zij bij haar traject, ook als een latere
  pas een andere branch ziet (`skip <pad>: <reden>`).
- **De hook `telemetry-collect-check`** (SessionStart, een basishook zonder stand en zonder
  override) schrijft een waarneming (tijdstip, lighthouse- en packversie) in een zijbestand,
  `<state>/<sessie-id>.observations.json`, en start daarna `lighthouse telemetry collect
  --since-last` losgekoppeld. `<state>` is `LIGHTHOUSE_STATE_DIR`, anders dezelfde terugval als
  `tick` (`XDG_STATE_HOME` of `~/.local/state`, plus `lighthouse/dispatch`). De collector kiest per
  run de eerste waarneming binnen zijn venster. De hook blokkeert nooit en opent geen database;
  een fout is een regel in `<state>/telemetry/hook.log`. In een controller-run
  (`LIGHTHOUSE_CONTROLLER_RUN`) schrijft hij beide in de eigen runmap, als
  `<state>/runs/<sessie-id>/observations.json` en `<state>/runs/<sessie-id>/telemetry-hook.log`:
  de devcontainer mount de rest van `<state>` alleen-lezen. De collector leest beide zijbestanden.
  In een controller-run en met `LIGHTHOUSE_TELEMETRY_COLLECT=off` schrijft hij het zijbestand wel
  maar start hij geen collector.
- **De hook `session-chain-check`** (SessionStart en PreToolUse op `Skill`, een basishook zonder
  stand en zonder override) schrijft de ketenskill en de branch van een sessie als venster in een
  zijbestand in `<state>`, zodat de telemetrie interactieve reviews en lanes kan onderscheiden
  (zie [telemetry-bronnen](telemetry-bronnen.md)). In een controller-run schrijft hij in de eigen
  runmap. De hook blokkeert nooit; een fout is een regel `COULD NOT CHECK` in de hooklog.
- **`tick`** verzamelt de runs zelf, uit de ruwe transcriptbytes van de werkplek van de run
  (`workplace.RawTranscripts`): een open run hooguit eens per uur (het moment staat in
  `<state>/telemetry/last-collect`), een gesloten run elke tick tot zijn `setups`-rij na zijn
  einde is vastgelegd; een gesloten run waarvan een slag geen rij opleverde (geen regel in zijn
  venster, of geen transcript) hooguit eens per uur (`<state>/telemetry/closed-tried/<run-id>`).
  Dat gebeurt vóór het opruimen van werkplekken en mirrors, zodat een
  transcript niet verdwijnt voordat het is gelezen. Een transcript dat de werkplek niet kan tonen
  (weg, niet op deze host) geeft `unreachable, not processed` en is geen fout; een andere fout
  geeft een regel met het run-id en zet de tick op mislukt, waarna hij doorgaat.

### Menswerk en wachttijd per traject

`lighthouse trajectory <issue> [--repo-dir <pad>] [--db <pad>]` toont van het traject van een issue
wanneer elke vraag, elk antwoord en elke overname was, en hoe de tijd van het traject over de
oorzaken verdeeld is. Repo komt uit de `lighthouse.toml` in `--repo-dir` (standaard `.`), `--db`
is standaard de `lighthouse.db` van de statusmap. De opdracht leest het issue van de forge voor
het sluitmoment.

De uitvoer is eerst een regel per moment, `<moment> <tijdstip> [estimate] [unanswered] [reden]`:
`question`, `answer` of `takeover` met het tijdstip (UTC, RFC 3339). `estimate` staat achter een
moment dat niet is opgeslagen maar uit een run is afgeleid (een vraag uit het einde van haar run,
een antwoord uit de start van de run die het oppakte), `unanswered` achter een vraag zonder
antwoord, en een overname eindigt waar bekend op de reden. Daarna volgt een regel per oorzaak in
vaste volgorde: `active`, `human`, `usage`, `ci_review`, `pickup` en, als die er is,
`unexplained`. Elke oorzaakregel heeft de vorm `<oorzaak> <duur> <soort>`, met als soort
`measured`, `estimate` of `running` (het traject loopt nog). Een `active`-regel die CI- en
reviewtijd kan bevatten eindigt op `incl. ci_review`.

Na de oorzaken staat een sectie `Clocks`: de acht klokken van het issue (menselijke vormgeving,
menselijke ingrepen, menselijke verificatie, agenttijd, agentkosten en drie doorlooptijden), elk met
waarde, status en reden. De klokken worden nooit opgeteld. Een klok zonder waarde is
`not_measurable` of `not_applicable` met een reden, nooit 0. De opdracht slaat de klokken ook op in
de lokale `lighthouse.db` (tabellen `trajectory_clocks` en `triage_estimates`); die tabellen worden niet gesynchroniseerd. Zie
[de architectuur van de server](architecture/server.md).

Exit: 0 uitvoer geprint | 1 een config-, forge- of databasefout, of `no trajectory for issue <N>`
| 2 verkeerd gebruik (geen of geen geldig issuenummer, onbekende vlag).

### Indeling in een experiment (`[[experiment]]`)

Een experiment deelt een aandeel van de trajecten in een variant in: voor één onderdeel krijgen die
trajecten een andere keuze dan de standaard (#572, spec
explore/exploit). Een mens
zet het aan en uit met een PR op de `lighthouse.toml` van elke meedoende repo:

```toml
[[experiment]]
id        = "plan-review-codex-2026-12"   # verplicht; uniek binnen de repo
component = "plan_review"                 # verplicht; plan_review of spec_review
choice    = "codex"                       # verplicht; codex of opus
share     = 0.10                          # verplicht; boven 0 en hooguit 0.20
sample    = 20                            # verplicht; geheel getal vanaf 1: variant-trajecten
start     = "2026-12-01"                  # verplicht; YYYY-MM-DD, middernacht lokale tijd
```

Een fout veld, een onbekende sleutel of een dubbel `id` maakt de config van de repo ongeldig, zoals
elke andere configfout. Er is geen `end`: een experiment stopt door zijn blok te verwijderen of door
de steekproef.

- **Wanneer een traject een variant krijgt.** De dispatcher deelt een traject in bij de eerste
  claim van zijn issue. Het wordt een variant (`variant:<component>=<choice>`) als de start is
  bereikt, het aantal variant-trajecten van het experiment onder de `sample` ligt en de hash van
  `repo` en `issue` onder `share` valt (een vaste waarde: dezelfde keuze bij elke herhaling).
  Anders blijft het `standard`. Alleen trajecten met een reviewrun van het onderdeel tellen mee voor
  de steekproef, ook bij nul bevindingen; een traject dat zijn variant nog niet gebruikte telt niet.
  Telling en analyse nemen alleen runs vanaf `start`.
- **Het traject houdt zijn indeling.** Elke latere run van het traject krijgt dezelfde indeling,
  ook als het experiment ondertussen stopt of verandert. Trajecten van vóór deze functie worden bij de
  migratie (`0025`) `standard`, zodat geen traject leeg blijft. De collector zet `standard` zodra hij
  een traject maakt of koppelt, ook vóór de eerste claim; die indeling is voorlopig. De eerste claim
  legt de indeling vast en overschrijft die `standard` zolang het traject geen run heeft; een traject
  met een run houdt zijn indeling. Een run krijgt zijn
  indeling als regel `assignment: <indeling>` in de prompt; bij `standard` ontbreekt de regel.
  Interactieve sessies delen niet in.
- **Reikwijdte over repo's.** De dispatcher bedient meerdere repo's. Hetzelfde `id` in meer repo's is
  één experiment en moet in elke repo in alle velden gelijk zijn, anders deelt hij niets in. Aandeel
  en steekproef tellen over die repo's samen. Alleen een repo die het experiment declareert doet mee:
  de trajecten van een bediende repo zonder het blok blijven `standard`. Hooguit één experiment tegelijk geldt over alle
  bediende repo's: declareren ze experimenten met verschillende `id`'s (op verschillende of op
  hetzelfde onderdeel), dan deelt hij niets in en logt hij
  `<repo>#<issue>: <reden>`. Alles blijft dan `standard`.
- **Toepassen en vastleggen.** De skills `lighthouse-review-plan` en `lighthouse-review-spec`
  lezen de indeling en passen de keuze toe: onder `variant:plan_review=codex` draait ronde 1 zonder de
  Opus-kant. Het reviewrecord legt de indeling vast en of die is toegepast (`assignment_applied`).
  Een variant van een ander onderdeel geldt voor die review als `standard`; `write` weigert hem.
  Een interactieve review zonder `assignment:`-regel schrijft `standard` met een lege
  `assignment_applied`; dat de indeling niet is toegepast blijkt pas uit de join van
  `review_runs.assignment` met `trajectories.assignment`, voor een reviewrun waarvan
  `review_runs.component` het onderdeel van de variant van het traject is.
  Valt een `codex`-variant door de budgetcheck terug op Opus, dan blijft het traject in zijn groep
  (intention to treat); de fallback staat in `review_mode` en in `setup_switches`.

**Nieuwe kolommen in `lighthouse.db`** (migraties `0015` tot en met `0018`):

| Tabel | Kolom | Inhoud |
| --- | --- | --- |
| `trajectories` | `assignment` | `standard`, `shadow:<x>` of `variant:<onderdeel>=<keuze>`; voorlopig `standard` door collect; de eerste claim legt hem vast, vast zodra het traject een run heeft |
| `trajectories` | `experiment_id` | het `id` van het experiment bij een variant, anders leeg |
| `review_runs` | `review_mode` | hoe de review draaide, bijvoorbeeld `fallback` |
| `review_runs` | `reviewers` | JSON-array van de reviewers, bijvoorbeeld `["codex","opus"]` |
| `review_runs` | `assignment` | de indeling uit het record, standaard `standard` |
| `review_runs` | `assignment_applied` | 1 toegepast, 0 niet toegepast, leeg zonder veld in het record |
| `findings` | `reviewer_source` | `codex`, `fallback` of `both` |
| `findings` | `severity_codex`, `severity_fallback` | de ernst per reviewer |
| `setups` | `prompt_hashes` | JSON met de hashes van de reviewprompts van de run |
| `setups` | `controller_settings` | JSON met de `[controller]` van de repo bij het verzamelen |
| `setup_switches` | (nieuwe tabel) | een wissel binnen een run: `setup_id`, `at`, `field` (`model` of `reviewer`), `from_value`, `to_value` |

Hoe de collector `setups.prompt_hashes`, `setups.controller_settings` en `setup_switches` vult staat
bij *Inzet, kosten en tokens*, de herleiding van het traject van een reviewrecord in
[`review-index.md`](review-index.md). De indeling van trajecten die nog geen experiment kennen blijft
`standard`; `runs.assignment` volgt het traject.

## OTel-collector en fan-out

Claude Code en Codex sturen hun eigen telemetrie (tokens, kosten) als OTLP naar een endpoint. De
bron `otel` van [telemetry collect](telemetry-bronnen.md#stap-3-otel-821) leest die telemetrie uit
bestanden; de lokale OTel-collector (`otelcol-contrib`) schrijft ze. Hij heeft niets te maken met
de `telemetry collect`-pas zelf. `lighthouse init` stelt hem voor, na de vraag over agentsview, en
de vraag komt alleen als `host.toml` nog geen `[otel_collector]`-tabel heeft.

**Wat hij doet.** De collector luistert op `127.0.0.1:4317` (gRPC) en `127.0.0.1:4318` (HTTP) en
schrijft één bestand, `lighthouse-logs.jsonl` in `[telemetry] otel_dir` (bij het ja ontbreekt die
sleutel? dan stelt init `<state>/otel` voor en zet hem in `host.toml`). Daarin komen alleen de
logrecords die de ingest leest: `api_request` van Claude Code en `codex.sse_event` met
`response.completed` van Codex. De ruis van Codex gaat eruit. Van elk record blijven alleen de
attributen over die de ingest leest; metrics en spans bereiken het bestand nooit. `user.*` en
`organization.id` verdwijnen dus uit het bestand van lighthouse. Faalt een filter- of
stripstatement, dan valt de batch weg in plaats van ongestript door te gaan.

**Fan-out.** Voor wie al een endpoint gebruikt (een eigen collector, een observability-dienst)
verandert er niets in wat daar aankomt. De collector heeft naast de lighthouse-pijplijn een tweede
pijplijn per signaal (logs, traces, metrics) die de stroom ongewijzigd doorstuurt, met alle
attributen. Eén uitzondering: de logrecords van een Codex-review die `lighthouse review-run` start
(herkenbaar aan `lighthouse.review_id` op de resource) gaan niet mee. Die verlieten de machine nooit,
en ze bevatten onder meer je e-mailadres en de invoer en uitvoer van tools; alleen het lokale bestand
krijgt ze, gestript. Traces en metrics stuurt zo'n review niet. Een `otelcol.yaml` van vóór #824 stuurt
ze wel door: draai `lighthouse init` en herstart de unit. Init leest het huidige `OTEL_EXPORTER_OTLP_ENDPOINT` uit `settings.json` en vraagt of
het als `forward` moet dienen; met `--yes` wordt nooit doorgestuurd. Het staat dan in `host.toml`:

```toml
[otel_collector]
enabled = true            # zonder deze sleutel telt een lege tabel als ja
forward = "https://otel.example.invalid:4318"
forward_protocol = "http" # of "grpc"; standaard http
headers = ["Authorization"]   # alleen namen
max_size_mb = 50          # standaard 50
max_age_days = 7          # standaard 7
```

Een `forward` dat naar de eigen ontvanger van de collector wijst (lus), geen http(s)-URL is of
gegevens (`user:wachtwoord@`), een query of een fragment bevat, wordt geweigerd; de foutmelding noemt de
waarde niet. Zet een token in `headers`, niet in de URL. Een `enabled = false` legt het nee vast, zodat init niet opnieuw vraagt.

**Headers.** `OTEL_EXPORTER_OTLP_HEADERS` bevat waarden die geheim kunnen zijn. Init neemt daarvan
alleen de namen over in `headers`; de config verwijst per header naar de omgevingsvariabele
`LIGHTHOUSE_OTEL_FORWARD_<NAAM>` (hoofdletters, `-` wordt `_`). Init toont per header welke
variabele je zelf in `~/.config/lighthouse/otelcol.env` zet; het schrijft nooit een waarde. De unit
laadt dat bestand (optioneel), want een systemd-dienst erft de omgeving van je shell niet.

**Bestanden.** Naast `host.toml` schrijft init `~/.config/lighthouse/otelcol.yaml` (0600) en maakt
het `otel_dir` aan (0700); de collector schrijft zijn bestanden met `UMask=0077`. Het bestand
roteert alleen op `max_size_mb`; `max_age_days` is de bewaartijd van de hooguit drie oude bestanden en
geen rotatietrigger. Elke `lighthouse init` (zonder `--upgrade`) genereert `otelcol.yaml` opnieuw uit
`[otel_collector]` en `[telemetry] otel_dir`, zodat een aanpassing in `host.toml` (forward,
`max_size_mb`, headers) de collector bereikt; herstart de unit daarna. Een ongewijzigde config blijft
onaangeroerd.

**Starten.** Met een draaiende `systemctl --user` schrijft init de unit
`~/.config/systemd/user/lighthouse-otelcol.service` en toont het commando; het start niets zelf:

```bash
systemctl --user enable --now lighthouse-otelcol.service
```

Zonder systemd schrijft init geen unit en toont het `otelcol-contrib --config=<pad naar otelcol.yaml>`
om zelf te starten. De binary moet op het `PATH` staan; `otelcol-contrib` is in `lighthouse.toml`
gepind (`[pins.otelcol-contrib]`) en de unit verwijst naar het pad dat init vond. Init toont bij
het inschakelen van de collector de regel die je zelf onder `env` zet,
`OTEL_EXPORTER_OTLP_ENDPOINT=http://127.0.0.1:4318` (4317 bij gRPC); ook als het blok uit
*Omgeving voor interactieve sessies* hieronder aan staat. Zet bij een bestaand endpoint
eerst `forward` en daarna pas die regel, anders ontvangt het oude endpoint niets meer.

### Omgeving voor interactieve sessies

Zonder omgeving stuurt een interactieve Claude Code-sessie niets naar de collector. Staat
`[otel_collector]` aan (en niet `enabled = false`), dan stelt `lighthouse init` voor die omgeving te
zetten. Zonder collector komt er niets. Init stelt één vraag, vlak na die over de collector; het
antwoord komt in `host.toml`:

```toml
[otel_collector]
claude_env = true   # false legt het nee vast; zonder sleutel vraagt init
```

**Waarom drie bestanden.** Claude Code negeert in project- en lokale instellingen de telemetriesleutels
(zie *beperkingen van de harnassen* hieronder). Init verdeelt de sleutels daarom:

| Sleutels | Bestand |
| --- | --- |
| de zes telemetriesleutels (`CLAUDE_CODE_ENABLE_TELEMETRY`, `OTEL_METRICS_EXPORTER`, `OTEL_LOGS_EXPORTER`, `OTEL_EXPORTER_OTLP_PROTOCOL`, `OTEL_EXPORTER_OTLP_ENDPOINT`, `OTEL_LOG_TOOL_DETAILS`) | je gebruikersinstellingen: `settings.json` in `CLAUDE_CONFIG_DIR`, anders `~/.claude/settings.json` |
| `OTEL_RESOURCE_ATTRIBUTES` met `lighthouse.repo=<owner>/<repo>` | `.claude/settings.json` van de repo, voor iedereen gelijk; alleen als de repo in `[forge]` bekend is |
| jouw eigen `OTEL_RESOURCE_ATTRIBUTES`, samengevoegd met `lighthouse.repo` | `.claude/settings.local.json`, alleen als git dat bestand negeert |

De zes waarden zijn `1`, `otlp`, `otlp`, `http/protobuf`, `http://127.0.0.1:4318` en `1`.

**Toestemming.** Het schrijven naar je gebruikersinstellingen vraagt een expliciet, interactief `y`. De
vraag zegt dat de instellingen voor al je repos gelden, niet alleen deze. Een Enter beslist niets; een
`n` legt `claude_env = false` vast.

- `--yes` schrijft je gebruikersinstellingen nooit en telt niet als antwoord: zonder `claude_env` vraagt
  en schrijft init niets en drukt het een regel af dat je `lighthouse init` zonder `--yes` draait. Met
  `claude_env = true` schrijft `--yes` wel het attribuut in de projectinstellingen, en noteert het wat
  er in je gebruikersinstellingen ontbreekt.
- `claude_env = true` in `host.toml` geldt als die toestemming: een interactieve init vraagt dan niet
  opnieuw en vult aan wat ontbreekt.
- `init --upgrade` vraagt niets en voegt geen sleutel toe. Hij onderhoudt je gebruikersinstellingen
  alleen met `claude_env = true`, en dan alleen wat init er schreef. Een gewone `init` met
  `claude_env = true` zet een sleutel die je zelf uit je gebruikersinstellingen haalde wel terug; alleen
  `--upgrade` respecteert dat. Wil je een sleutel kwijt, geef hem dan een eigen waarde (bijvoorbeeld `0`):
  een eigen waarde blijft staan. Of zet `claude_env = false`.

**Een bestaande waarde blijft staan.** Heeft een sleutel in je gebruikersinstellingen al een andere
waarde, dan overschrijft init hem nooit: het toont de huidige en de gewenste waarde (het deel van een
URL met gebruikersnaam en wachtwoord wordt onleesbaar gemaakt, en een waarde van een header
drukt init nooit af) en noteert `kept:`. Zet je liever een andere waarde, pas hem dan zelf aan. De
bestaande inhoud, de volgorde van de sleutels en de bestandsrechten blijven gelijk; een ontbrekend
bestand maakt init aan, een bestand dat je had laat hij bestaan.

**Een eigen endpoint.** Heb je al een eigen `OTEL_EXPORTER_OTLP_ENDPOINT` in je gebruikersinstellingen,
dan ontvangt dat endpoint niets meer zodra de omgeving Claude Code naar de collector laat sturen, tenzij
de collector het doorstuurt. Init gaat daarom alleen door als het endpoint de collector zelf is, of al
als `forward` in `host.toml` staat. Anders moet het eerst `forward` worden: interactief vraagt init dat,
en bij een nee, bij een `forward` die al iets anders is, en bij `--upgrade` of `--yes` gebeurt er niets en
noteert init waarom. `--yes` neemt dat voorstel nooit aan. Ook na een `forward` overschrijft init je eigen
endpoint niet (zie hierboven): wil je de collector als endpoint, dan zet je dat zelf.

**Eigen resource-attributen.** Heb je zelf `OTEL_RESOURCE_ATTRIBUTES` in je gebruikersinstellingen, dan
voegt init `lighthouse.repo=<repo>` in jouw waarde samen (de paren blijven byte voor byte staan, een
eigen `lighthouse.repo` wordt vervangen) en schrijft het resultaat in `.claude/settings.local.json`. Dat
gebeurt alleen als git dat bestand negeert; anders schrijft init het attribuut nergens en noteert het
welke regel je aan `.gitignore` toevoegt. Een waarde van jou komt nooit in een bestand dat git volgt.
Volgens de [documentatie van Claude Code](https://code.claude.com/docs/en/settings#settings-precedence)
staat `.claude/settings.local.json` boven `.claude/settings.json`: jouw samengevoegde waarde hoort dus te
winnen.

**Wat init bijhoudt.** Elke sleutel die init schreef staat met een hash van de geschreven waarde in
`[otel_blocks]` van `.lighthouse/created.toml`: voor je gebruikersinstellingen als
`user:settings.json#NAAM` (geen pad naar je home in een bestand dat git volgt), voor de projectbestanden
als `<bestand>#NAAM`. Een waarde van jou, zoals het samengevoegde attribuut, staat alleen als hash; het
endpoint of een token nooit. Je gebruikersinstellingen staan niet in de lijst bestanden die init
maakte. `created.toml` is gedeeld, dus een record kan van een collega zijn: een record van
`user:settings.json` telt alleen als jouw bestand die sleutel nog met die hash heeft, en een record van
`.claude/settings.local.json` dat in jouw checkout niet bestaat laat init staan. Daar leunen twee dingen
op:

- `init --upgrade` onderhoudt alleen wat een record heeft, en stelt niets voor en vraagt niets. Hij
  raakt `.claude/settings.local.json` en je gebruikersinstellingen alleen aan met `claude_env = true`
  (voor de eerste ook alleen als dat bestand in jouw checkout bestaat). Komt een waarde niet meer overeen
  met haar record (je paste hem met de hand aan), dan blijft hij staan met `kept:`; een sleutel die je
  verwijderde komt met `--upgrade` niet terug (een gewone `init` met `claude_env = true` zet hem wel terug,
  zie hierboven). Met `claude_env = false` en een bestaand record doet
  `--upgrade` niets.
- `uninstall` verwijdert in de projectbestanden de sleutels waarvan de waarde nog het record is, en een
  bestand dat init zelf maakte en dat daarna leeg is. In je gebruikersinstellingen verwijdert hij alleen
  sleutels met een passende hash én als `host.toml` `claude_env = true` heeft: zonder die keuze zijn de
  sleutels van jou en blijven ze staan, met een regel. Hij toont eerst het verschil, drukt na afloop
  een regel af dat die sleutels voor al je repos golden, en verwijdert het bestand nooit; een leeg
  geworden `env` gaat weg. Een aangepaste waarde blijft met `kept:`.

Staan de zes telemetriesleutels nog in `.claude/settings.json` met een waarde die nog het record is, dan
haalt een volgende `init` of `init --upgrade` ze daar weg.

**Codex.** Init zet hier niets voor Codex. Volgens de Codex-documentatie slaat Codex `otel` over in een
project-lokale `.codex/config.toml`; voeg de sectie zelf toe aan `~/.codex/config.toml`:

```toml
[otel]
exporter = { otlp-http = { endpoint = "http://127.0.0.1:4318/v1/logs", protocol = "binary" } }
```

`[otel.span_attributes]` geldt naar onze onderzoeksnotitie alleen voor geëxporteerde spans
(`docs/developer/research/notes/2026-12-10-kwaliteitstelemetrie-coding-agents/otel_semconv_en_harnesses.md`),
niet voor logs en metrics.

**Beperkingen van de harnassen (waarom init zo verdeelt).** Volgens de documentatie van Claude Code
negeert het sinds v2.1.282 in project- en lokale instellingen de OpenTelemetry-exportvariabelen
(`CLAUDE_CODE_ENABLE_TELEMETRY`, `OTEL_LOGS_EXPORTER`, `OTEL_METRICS_EXPORTER`, `OTEL_LOG_TOOL_DETAILS`
en de `OTEL_EXPORTER_OTLP_*`-sleutels voor endpoint, protocol en headers); alleen waarden die telemetrie
uitzetten (`none`, `0`) gelden nog. Ze werken in je gebruikersinstellingen, beheerde instellingen, je
shell of een `--settings`-bestand. Zie
[Variables Claude Code ignores in env](https://code.claude.com/docs/en/settings-reference#variables-claude-code-ignores-in-env)
en de [lijst met omgevingsvariabelen](https://code.claude.com/docs/en/env-vars).
`OTEL_RESOURCE_ATTRIBUTES` staat niet in die lijst, dus dat attribuut blijft in de projectinstellingen.
Een sessie zonder `/status`-melding is geen bewijs dat het werkt: controleer met `claude doctor` en of
de collector data ontvangt.

**Waarschuwing voor collega's.** In `.claude/settings.json` komt alleen `lighthouse.repo=<repo>`; dat
geldt voor iedereen die de repo pullt. Telemetrie naar de collector staat per gebruiker aan, omdat elk
zijn eigen gebruikersinstellingen kiest; een collega die niet koos, stuurt niets naar de collector en
houdt zijn eigen backend. Let op: een projectwaarde wint van een gebruikerswaarde en `env` wordt per
sleutel samengevoegd, dus in deze repo vervangt die `OTEL_RESOURCE_ATTRIBUTES` de eigen waarde van elke
collega (gebruikersinstellingen of shell), ook van wie nee zei; alleen wie ja zei krijgt een
samengevoegde waarde in `.claude/settings.local.json`.

**Waarschuwing.** `lighthouse host-check` en de tick melden op stderr één regel als
`[otel_collector]` aan staat en niets luistert op `127.0.0.1:4317`. Dat verandert geen exitcode en
stopt geen run.

**Grenzen.** Het bestand bevat alleen wat de ingest leest. Een host zonder collector, of met
`enabled = false`, leest niets, ook niet via een ander pad dan `otel_dir`. `init --upgrade` vraagt
niets en noteert alleen dat de tabel ontbreekt, of dat `lighthouse init` `otelcol.yaml` kan vernieuwen. De bewijzen (geen persoonsgegevens in het bestand,
ongewijzigd forward zonder reviewrecords, rechten, rotatie) staan in `internal/otelcollector/proof_test.go`; ze draaien
met `LIGHTHOUSE_OTELCOL_BIN` op een host met de binary en worden anders overgeslagen.

## Send to a hub

A work machine (the laptop where sessions run) can send its level log and its telemetry to the hub, the
machine that runs `lighthouse serve`, so the UI there shows every machine. Without `[hub] url` nothing
is sent and nothing changes. What is sent and how: [hub-sync.md](hub-sync.md).

On the work machine, in `host.toml`:

```toml
[hub]
url = "https://hub.example.ts.net"        # https, or http to loopback
token_file = "/home/me/.config/lighthouse/hub.token"
machine = "laptop"                         # lowercase letters, digits, - or _
```

On the hub, in `host.toml`: its own name and one entry per machine that may send, each with a token
file. The hub has no `url`, so it never sends to itself, and a machine entry may not be named like the
hub (`hub` when `machine` is unset). Every entry needs a token file of its own: two entries with the
same file are refused.

```toml
[hub]
machine = "hub"

[hub.machines.laptop]
token_file = "/home/me/.config/lighthouse/laptop.token"
```

The token file holds one secret string, the same on both machines; the hub reads it on every request,
and the token names the machine. Without `[hub.machines]` the hub has no ingest route.

`lighthouse hub send` sends by hand; `lighthouse telemetry collect` ends with the same send, under a
deadline of 30 seconds. A refusal by the hub (`hub weigert: 401 ...`) shows in `hub send` and in
`lighthouse level`. `serve` refuses every Host that is not an IP address, `localhost` or a `*.ts.net`
name with 403 `forbidden host` (`internal/server/host.go`), so a `[hub] url` with another host name
shows up as that refusal.

## Run the tick

`lighthouse tick` is the dispatcher. With `[dispatch] workplace = "local"` in `host.toml` it needs no
kenn-forge: each run gets a git worktree and a detached `claude -p` on this host (see
[workplace.md](workplace.md#lokaal) and [tick.md](tick.md)). The host needs Linux with `/proc`, `git`,
`setsid` from util-linux and `claude` on the `PATH` of the tick.

Fetch the unit, [lighthouse-tick.service](../deploy/systemd/lighthouse-tick.service), and its timer,
[lighthouse-tick.timer](../deploy/systemd/lighthouse-tick.timer), the way you fetched `lighthouse.service`:
the tag of your binary for `<tag>`, and an `ExecStart` path that matches where the binary lives.

```bash
curl -fsSLo ~/.config/systemd/user/lighthouse-tick.service https://raw.githubusercontent.com/CorneeldH/lighthouse/<tag>/deploy/systemd/lighthouse-tick.service
curl -fsSLo ~/.config/systemd/user/lighthouse-tick.timer https://raw.githubusercontent.com/CorneeldH/lighthouse/<tag>/deploy/systemd/lighthouse-tick.timer
systemctl --user daemon-reload
systemctl --user enable --now lighthouse-tick.timer
loginctl enable-linger "$USER"
```

With a clone, copy both files from `deploy/systemd/` instead. Enable the timer, not the service; it runs
the tick two minutes after boot and every three minutes after. `enable-linger` keeps the timer running
when you are not logged in.

Two choices in the unit are on purpose:

- `KillMode=process`. A detached run lives in the cgroup of the unit. With the default
  `KillMode=control-group` systemd kills every process of the cgroup when the tick ends, so each run
  would die with the tick that started it. While runs live, systemd logs `Found left-over process … in
  control group while starting unit. Ignoring.` on each tick; that is expected.
- No hardening (`ProtectHome=`, `ProtectSystem=`, `NoNewPrivileges=`). The runs inherit the unit's
  namespace and must write the worktree, `~/.claude` and the state directory, and run git, go and the
  test gate.

Put `GH_TOKEN` in `~/.config/lighthouse/forge.env` (mode `0600`), the file `lighthouse.service` also
reads (see *Connect the forge*). Issue runs inherit the token, so a run has the rights of the
dispatcher. A scheduled run starts without the token variables in its environment, but it still runs
as your user and can read what you can read, such as `gh`'s `hosts.yml`.
`claude` must be on the unit's `PATH`; the unit adds `%h/.local/bin`, where the claude installer puts it.
It also adds `/usr/local/go/bin`, where the official Go distribution puts `go`, which runs and the test
gate need.

Without systemd, run the tick from cron. Cron sets no `XDG_RUNTIME_DIR`, which the tick needs, so the
line sets it:

```text
*/5 * * * * export XDG_RUNTIME_DIR=/run/user/$(id -u) PATH="$HOME/.local/bin:$HOME/go/bin:/usr/local/bin:/usr/local/go/bin:/usr/bin:/bin"; set -a; . "$HOME/.config/lighthouse/forge.env"; set +a; lighthouse tick
```

### The workflow pusher

A run never pushes a commit that touches `.github/workflows/`: GitHub refuses it for a token without
`workflow` scope, and no run gets such a token. The tick starts the workflow pusher instead
(`lighthouse push-workflows`, see [tick.md](tick.md#wat-tick-doet)). It needs its own token and a few
tools on the tick host. Without `[dispatch.workflow_push]` in `host.toml` the route is off and a handoff
`next: push-workflows` is returned to you.

- **The token.** A fine-grained personal access token for the repositories of the controller only, with
  repository permissions *Contents* (read and write) and *Workflows* (read and write), and nothing else.
  It is not the `GH_TOKEN` of `forge.env`: that token stays without workflow rights, and the workflow token
  never goes into the environment of the tick, a run or a reviewer.
- **The file.** One token in a regular file, owned by you, with mode exactly `0600`; the pusher refuses
  `0400`, a symlink, a looser mode and a file with more than one token. Put it outside every worktree and outside every path a reviewer binds. A reviewer can never bind the
  token file, `~/.config/lighthouse`, `~/.config/gh` or `~/.kenn/forge`. Name it in `[dispatch.workflow_push] token_file`.
- **More than one owner.** A fine-grained token belongs to one resource owner. When the controller
  serves repositories of your own account and of an organisation, create one token per owner, each in a
  file of its own with the same rules, and name the extra ones per owner in
  `[dispatch.workflow_push.token_files]`; see [tick.md](tick.md#dispatchworkflow_push). An owner without an
  entry uses `token_file`.
- **The tools.** `bwrap` (bubblewrap), `actionlint` and `zizmor` must be on the `PATH` of the tick; the
  pusher inherits it. A missing one is a red step with `COULD NOT CHECK`, never a green one: the Vraag on
  the issue says which tool is missing, and nothing is pushed. The real output formats of `actionlint`
  and `zizmor` are checked against fakes only: run the pusher once by hand on a real repository before
  you rely on it.
- **The reviewers.** Optional, two or three, set in `[[dispatch.workflow_push.reviewers]]`; see
  [tick.md](tick.md#dispatchworkflow_push). The review starts in `shadow` mode: it runs, but only you
  decide, by answering `push`.
- **The intent check.** Optional, one reviewer without a topic, set in
  `[dispatch.workflow_push.intent]` (`command`, `binds`, `env`, validated like a reviewer). For a
  pre-merge change that adds no event, action, pin, permission, secret, runner, environment or image
  to an existing workflow, it weighs the diff against the issue, spec and plan; its `approve` pushes
  without the security review, in `shadow` and in `enforce`, and its `reject` asks you. A question of the
  review says whether the reviewers or this table are missing, and `lighthouse level` names it too.

  ```toml
  [dispatch.workflow_push.intent]
  command = ["claude", "-p", "--tools", ""]
  ```

- **A push by hand.** When you push the branch yourself under an open pusher question, the next tick
  sees that the branch holds its `sha` and starts the pusher once, without a permit: it finds the SHA
  on origin and carries the chain on, as after its own push.
- **The merge.** Whether GitHub refuses an API merge of a workflow-touching PR for a token without
  `workflow` scope has not been verified. The merge by the pusher is therefore built, and the tick uses
  it only for a PR whose branch has a pusher comment; any other PR is merged by the tick as before.

### `[decisions]` in `lighthouse.toml`

Who decides at the decision points of the workflow route is set per repository, in its `lighthouse.toml`
(what each point asks and does: [tick.md](tick.md#beslispunten)):

```toml
[decisions.workflow-push]
decider = "agent"     # rule | agent | human

[decisions.workflow-merge]
decider = "human"     # rule | agent | human
```

- **Points.** Only `workflow-push`, `workflow-merge`, `ci-rerun`, `question`, `resume`, `adopt`, `permission` and `design` can be set. Without an entry `workflow-push` is `agent`
  under `review = "enforce"` in `host.toml` and `human` otherwise, and `workflow-merge` is `rule`: the merge
  as it is today when no workflow lands differently from what was reviewed. At such a deviation the merge step of the pusher
  starts a new review, and `rule` (or no entry) means `agent` under `review = "enforce"` and `human` otherwise; it needs git 2.38 or newer on the host (`git merge-tree --write-tree`), an older git is a failure with a second attempt (see [tick.md](tick.md#beslispunten)). `question` is `human`, and `agent` needs `[dispatch.question_judge]` in `host.toml` (see [tick.md](tick.md#dispatchquestion_judge)); it lets a run's own recommendation answer a 🤖 Question. `resume` is `human` too, and `agent` needs the same `[dispatch.question_judge]`; it lets an agent continue the work after a 🤖 Investigated with `needs_session` (see [tick.md](tick.md#beslispunten)). `permission` is `human` too (and not enabled in lighthouse's own `lighthouse.toml`), and `agent` needs the same shared `[dispatch.question_judge]`; it lets an agent allow one tool on one path inside the run's worktree after a permission prompt, once per tool and path per session (see [tick.md](tick.md#beslispunten)). `design` is `human` too, and `agent` needs `[dispatch.judges.design]` or the shared `[dispatch.question_judge]`; it lets an agent start a brainstorm run without a human for an issue at triage gate 4c or at a brainstorm Handoff, once per issue (see [tick.md](tick.md#beslispunten)). `decisions-change` is always `human`.
- **`adopt`.** `[decisions.adopt]` takes `decider` (`agent` or `human`, default `human`) and `kinds`, the scheduled jobs whose candidates the agent may decide: `reflect` (lessons only) and `architecture-scan`. `agent` without `kinds` is a fault of the point. The judge comes from `[dispatch.judges.adopt]` in `host.toml`, else from `[dispatch.question_judge]`; the same fallback holds for `question` and `resume` (`[dispatch.judges.<point>]`, see [tick.md](tick.md#dispatchjudgespunt)). Lighthouse itself does not enable this point.
  ```toml
  [decisions.adopt]
  decider = "agent"
  kinds   = ["reflect", "architecture-scan"]
  ```
- **`ci-rerun`.** Allows `rule` (default: answer `red`, the fix-pr route), `human` (the tick asks per red job of an
  own PR whether to rerun it once) and `agent` (a judge reads the end of the failed job's log and answers `flaky`,
  `red` or `human`, with at most three reruns and three fix-pr runs per PR). `agent` needs `[dispatch.judges.ci-rerun]`
  or the shared `[dispatch.question_judge]` in `host.toml`; without either the point is `human`, with a line in the tick
  log, so every red job becomes a Question. A rerun needs the token permission *Actions: read and write* on GitHub (the
  GitLab token uses the job retry endpoint). A 403 or 404 gives the issue back with `reason_ci_rerun_failed`. What the
  tick does per answer: [tick.md](tick.md#beslispunten).
- **`agent` needs reviewers (workflow points only).** For `workflow-push` and `workflow-merge`, `agent` needs
  `[[dispatch.workflow_push.reviewers]]` in `host.toml`; without them the point falls back to `human`. `question`
  needs no reviewers: its `agent` needs `[dispatch.question_judge]`. A `workflow-push` setting that is not `agent` while `host.toml` says `review = "enforce"`
  is one line in the tick log.
- **Where it is read.** The tick reads the table from `origin/<default branch>`, never from a worktree, so a
  branch cannot change its own decider before it is merged. A fault in one point (unknown point or decider,
  not allowed for the point) sends that point to `human`; the others stay. When the tick cannot read
  `origin/<default branch>` at all, the pusher and merge-pusher routes of the repository wait for the next tick.
- **A PR that widens it.** A PR that makes a point less strict (`human` to `agent` to `rule`) is not merged
  by any route. The controller posts a Vraag (`point: decisions-change`) and waits for a human `yes`; a scheduled
  job fails with `PR #<n> widens [decisions]`.
- **The token must be another login than you.** A comment by the login of the lighthouse token is never read as an
  answer to a `workflow-merge` or `decisions-change` Vraag. When the token is a personal access token of the same
  GitHub user who answers, those Vragen stay unanswered, silently. Use a separate login (a machine user) for the token of `forge.env`.

### Scheduled runs

A repository can have runs on a fixed schedule, without an issue (#121, see
[tick.md](tick.md#geplande-runs)). Each `[[schedule]]` block in its `lighthouse.toml` is one schedule:

```toml
[[schedule]]
name = "codebase-map"   # required; [a-z0-9-]+, unique per repository: it goes into a branch name
job  = "map-refresh"    # required; map-refresh, reflect, map-planned, architecture-scan, issue-contradictions, measure-recovery, design-metrics, coconut-audit, dependabot-repair, ci-test-duration or backlog-suggest
cron = "0 4 1 * *"      # required; five fields, in the local time of the host
# profile = "software"  # the profile of the run; default [controller] profile

[schedule.params]       # per job; every parameter has a default
publish_dir = "docs/developer/codebase"

[[schedule]]
name = "architecture-scan"
job  = "architecture-scan"
cron = "0 6 1 1,4,7,10 *"   # quarterly, 06:00 on the 1st

[[schedule]]
name   = "reflect"
job    = "reflect"
cron   = "0 1 * * MON"
weeks  = 2              # weeks and anchor go together: only the week of anchor and every
anchor = "2026-10-12"   # weeks-th week after it count (a week runs Monday to Sunday)
```

An invalid block makes the repository's config invalid, like any other config error. Jobs `map-refresh`,
`reflect`, `map-planned`, `architecture-scan`, `issue-contradictions`, `measure-recovery`, `design-metrics`, `coconut-audit`, `dependabot-repair`, `ci-test-duration` and `backlog-suggest` are available (their params are in [tick.md](tick.md#job-map-refresh), [tick.md](tick.md#job-reflect), [tick.md](tick.md#job-architecture-scan) and [tick.md](tick.md#job-measure-recovery); `design-metrics` takes none, see [tick.md](tick.md#job-design-metrics); `coconut-audit` takes none, see [tick.md](tick.md#job-coconut-audit); `dependabot-repair` takes none, see [tick.md](tick.md#job-dependabot-repair); `ci-test-duration` takes none, see [tick.md](tick.md#job-ci-test-duration); `map-planned` takes none, see [tick.md](tick.md#job-map-planned); `backlog-suggest` takes none and opens no PR, see [tick.md](tick.md#job-backlog-suggest); `issue-contradictions` takes `command`, `tools`, `max_runtime` and `labels`, see [tick.md](tick.md#tegenspraken)). An older binary refuses a `lighthouse.toml` with a `job` it does not know and skips the repo, so rebuild the host after the merge that adds such a block. A schedule
that names a job the binary does not know makes the tick report, at each gather of the repo,
`lighthouse: <repo> scheduled:<name>:<slot>: no job <job>` (a line, not an error: the tick still exits 0 and
saves its state) and start nothing.

A scheduled run ends in a pull request that the tick merges itself once it is green. The target
repository's CI must be able to get that PR green with only the paths the job may write: a
repository whose CI demands, say, a changelog fragment in every PR needs a configuration that lets
these PRs through. Otherwise every period closes a red PR as `failed`. A repository with no CI
checks at all never merges either: the tick requires the checks to be `SUCCESS`, so such a PR is
closed as `failed` after 60 minutes. The token needs *Contents:
write* and *Pull requests: write* to push the branch, open, merge and close the PR and delete the
branch.

## A node for another host

A kenn-forge node that runs content for a tick on another host (`[dispatch.nodes.<name>]` with
`serve_url`, see [tick.md](tick.md#nodes)) runs `lighthouse serve` too. Its `host.toml` needs:

```toml
[node]
token_file = "/abs/path/node.token"      # bearer token the tick sends; same content as serve_token_file there

[dispatch.forge]
url = "http://127.0.0.1:8091"
token_file = "/abs/path/forge.token"     # the node's own kenn-forge token; serve refuses to start without it
unit_prefix = "lighthouse-"

[dispatch.profiles.software]             # every profile name the tick uses: mandatory
```

To give a run on this node a transcript link, set `[dispatch] transcript_url` in the node's own
`host.toml` (for example `http://127.0.0.1:8080/sessions/{session}`, the agentsview on the node):
the node reports it in `GET /api/node/v1/info` and the tick uses it for the runs on that node.
Without the key a run on the node gets no link.

Telemetry of Codex and OpenCode (#793) is read through that same agentsview, with the
`[agentsview] url` of `host.toml`. Let agentsview read these sources: `~/.codex`,
`~/.codex-specreview` (or the directory in `$CODEX_SPECREVIEW_HOME`) and the data directory of
OpenCode. Without the second the Codex reviews are missing from the telemetry: the report then
says `agentsview leest geen Codex` (`no_codex_source`). The sessions of Claude Code do not depend
on agentsview. A missing `~/.codex` or OpenCode directory gives no error and no status of its own:
agentsview then returns no sessions of that harness, the state stays `ok` and the coverage line
of Codex or OpenCode counts 0 sessions. Only the missing `~/.codex-specreview` is reported.
Decision and limits: [telemetry-bronnen.md](telemetry-bronnen.md).

Without `[node]` the routes under `/api/node/v1/` answer 404. A profile the tick uses but the node does
not list gets 400 on transcript, stop and kill. `lighthouse ask` must be on the `PATH` of the agent
(the claude the node's forge starts), not only of the service. The `mcp_config` of a profile with `node`
in the tick's `host.toml` is a path on that node: the tick sends it unchanged and never reads it.
The state files of the node (PAUSE, alarm, markers) are mode `0600` in a `0700` directory; when the
runs live in a container, its uid must match.

On macOS, run `serve` as a launchd agent: [com.lighthouse.serve.plist](../deploy/launchd/com.lighthouse.serve.plist).
`serve` binds loopback and has no TLS: put `tailscale serve` in front (see *Reach it from your tailnet*
below) and give the tick that https address as `serve_url`. Use the tailnet name of your own node; never
`tailscale funnel`.

## Reach it from your tailnet

[tailscale-serve.sh](../deploy/tailscale-serve.sh) exposes the local server over HTTPS on the
tailnet. It takes the port as an optional argument (default 8127).

One-time prerequisites:

```bash
sudo tailscale set --operator="$USER"
```

Also enable HTTPS certificates in the tailnet admin console. Then fetch the script for your
release tag (see `<tag>` above) and run it:

```bash
curl -fsSLO https://raw.githubusercontent.com/CorneeldH/lighthouse/<tag>/deploy/tailscale-serve.sh
chmod +x tailscale-serve.sh
./tailscale-serve.sh
```

With a clone, run `deploy/tailscale-serve.sh` instead.

Turn it off with `tailscale serve --https=<port> off`. Never use `tailscale funnel`: it
publishes the server on the public internet.

## Security

The server has no authentication, on purpose. The tailnet is the access boundary: any device on
the tailnet can do everything the API can. The server binds loopback, so nothing outside the
host and the tailnet sees it. Today the API is read-only; once lighthouse starts runs, any
device on the tailnet can start one.

`/api/questions` and `/api/returned` show the issue titles and question text of the served
repositories, private ones too (read with the server's token), to every device that can reach
the server. `/api/runs` shows their issue titles and the commands of their runs.
