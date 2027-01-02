# Setup levels

Lighthouse has three setup levels: `light`, `standard` and `strict`. A level sets the stand of
each component (`off`, `log` or `on`) and the value of the flags, such as `labels`. A first
`lighthouse init` in a new repository without `--level` chooses `light`, and the agent guide
always asks for the level; see [Start small](install.md#start-small) for the commands.
`lighthouse level` reads the level and the stand per component;
`lighthouse init --upgrade --level <name>` switches to another level.

- `off`: the component is not installed.
- `log`: the hook runs, never blocks, says nothing in the chat and counts what it would have
  reported; `lighthouse level` shows the count (`--json` for a machine, `--since <moment>` for a
  period) and `lighthouse level log` lists the entries (`--component`, `--since`, `--until`,
  `--limit`, `--json`). The logbook is per machine: `lighthouse serve` (tab *Steer*, or `lighthouse steer`) sees only
  what hooks on that machine wrote, unless it is a hub.
  On a hub (see [hub-sync.md](hub-sync.md)) `lighthouse level` adds a line per component with the
  count per machine and when each machine last sent, for example
  `hub 2 · laptop 5 (last sent 2026-12-18 09:12)`; without lines from other machines the output is
  as before.
- `on`: the full behaviour. A gate blocks. `worktree-check` blocks on `standard` and `strict` and warns on `light`: its stand stays `on`, its behaviour follows the level.

The `onFailure: "block"` field of a gate (it blocks when the gate times out or fails to start) is written to `.claude/settings.json` only while the hook's stand is `on` and, for `worktree-check`, the level is `standard` or `strict`. Claude Code blocks on it from **2.1.295**; an older version lets the call through.

A skill is only `off` or `on`.

## What each level skips and why

The stands come from the `levels.toml` file of each package under `pack/`.

| Component | `light` | `standard` | `strict` | Why it is off or logged on `light` | Problem it prevents |
|---|---|---|---|---|---|
| `main-commit-gate` | on | on | on | Core rule: nothing lands on `main`. | Work landing on `main` without a PR when the repo has no branch protection. |
| `worktree-check` | on | on | on | Core rule: no writes in the main checkout. It blocks from `standard` on; on `light` it only warns. `.claude/allow-main` lets a write through. | Edits made in the main checkout, where they mix with other work and skip the worktree. |
| `memory-gate` | log | on | on | Core rule: no harness memory; `log` counts the writes it would have blocked. | A rule that lives in one machine's harness memory and is lost for everyone else. |
| `pr-create-gate` | on | on | on | Core rule: every PR names its issue. | A PR that cannot be traced to an issue or an explicit reason. |
| `bash-write-check` | on | on | on | Carrier: it applies the stands of the write checks below. | A file written through Bash that escapes the write checks, such as the link and language checks. |
| `test-weakening-check` | log | log | log | It never blocks, on any stand: a weakened test is a judgment, so `log` records it and `on` shows one line per case. Controller-run lines reach the repo logbook only after the next `lighthouse tick`. An `--amend` counts the same content again; a run on another node is not seen. | A test deleted, skipped, loosened (test config) or silenced inline, or a `fix` commit without a test, with nobody noticing. |
| `commit-test-gate` | off | on | on | At first the PR and its CI carry the quality, not a test run after each commit. | A red commit that nobody notices until CI. |
| `md-link-check` | log | on | on | Many `.md` writes, so much noise in the first step; `log` counts what it would have blocked. | Dead or absolute links in docs. |
| `code-language-check` | log | on | on | Only acts with `[project] code_language` set; `log` counts what it would have reported. | Names and comments in the wrong language. |
| `secret-scan` | off | on | on | A git hook, not a Claude hook: `init` writes a block at the top of `.git/hooks/pre-push` that scans every push with the pinned gitleaks, so a `light` repo does not have to install gitleaks; on `standard` and `strict` it must be on the `PATH`. It has no `log` stand; see [secret-scan.md](secret-scan.md). | A secret that reaches the remote in a push. |
| `vuln-scan` | off | on | on | Runs from the same `pre-push` block as `secret-scan` and in the workflow `lighthouse-vuln-scan.yml`: it blocks a push or PR that adds a known vulnerable dependency, with the pinned osv-scanner, so a `light` repo does not have to install osv-scanner and gets no workflow. It has no `log` stand; see [vuln-scan.md](vuln-scan.md). | A known vulnerable dependency that enters the repo unnoticed. |
| `sensitive-refs` | off | off | off | Off at every level: only `[components]` in `lighthouse.toml` turns it on. `lighthouse sensitive-refs check` scans the tracked files for the patterns of `.sensitive-refs.toml` and the names of a per-repo list kept outside the repo, and never prints a value or a line. | A reference to a specific party, machine or account that reaches a public repo or forge unnoticed. |
| `architecture-check` | off | on | on | The workflow `lighthouse-architecture-check.yml` runs `lighthouse architecture check` on every PR and push to the default branch: it blocks a PR where the architecture docs drift from the code or a directory listed in `[paths] retired` comes back; a `light` repo gets no workflow; `[paths] retired` counts once `[paths] architecture` is set. It has no `log` stand; see [levende-docs.md](levende-docs.md). | Living docs that drift from the code, or retired directories that come back. |
| Lint and format hooks of the language packs (`gofmt-check`, `go-lint-gate`, `ruff-format-check`, `ty-gate`, `shell-lint-check`, `powershell-lint-check`) | off | on | on | Lint and format come after the way of working. | `gofmt-check`: Unformatted Go. `go-lint-gate`: Go lint findings. `ruff-format-check`: Unformatted or ruff-flagged Python. `ty-gate`: Python type errors and unresolved imports. `shell-lint-check`: Shell scripts with shellcheck findings. `powershell-lint-check`: PowerShell scripts with analyzer findings. |
| Imports gates of the language packs (`go-imports-gate`, `python-imports-gate`, `node-imports-gate`) | on | on | on | They guard the declared imports at every level; what a repository already had when it adopted lighthouse is the [baseline](#the-imports-gate-and-its-baseline), reported and never blocking. | An import that no manifest declares, found only when the build or CI fails. |
| Complexity gates of the language packs (`go-complexity-gate`, `node-complexity-gate`) | off | on | on | The complexity limit comes after the way of working, like lint. | A function whose complexity grows past the limit without anyone deciding it. |
| Standard skills of the language packs (`go-standard`, `python-standard`, `shell-standard`) | off | on | on | They follow their hooks: their text describes lint and format hooks that are off on `light`. | A language skill whose rules the agent has not read before it writes code. |
| Skill `frontend-stack` (node pack) | on | on | on | A first init picks light, and the skill leans on no hook. | A new frontend whose stack is picked again from scratch in every repository. |
| Skills `start-issue`, `route-issue`, `forge`, `write-pr`, `close-issue`, `write-handoff`, `place-instruction`, `upgrade`, `migrate-memory` | on | on | on | The chain from issue to PR to a closed issue, plus the way up. | Work that starts without the chain of issue, worktree, board status and PR. |
| Skills `write-issue`, `fix-pr`, `audit-worktrees`, `audit-agent-config`, `test-standard` | off | on | on | Maintenance of the chain. | Issues, PRs and branches that rot, with no skill to repair or audit them. |
| Skill `demo-video` (demo-video pack) | on | on | on | The one component of the demo-video pack; no level switches it. | A demo video made by hand, with a voice, subtitles and an AI label that nobody can reproduce or check. |
| Skill `refresh-expo-lockfiles` (expo pack) | on | on | on | The one component of the expo pack; no level switches it. | A stale Expo lockfile. |
| Skill `map-planned` | off | on | on | Places planned issues on their map; part of issue management. | Planned issues that are on no map. |
| Skill `architecture-scan` | off | on | on | Proposes deepening candidates; the scheduled job of the same name runs it. | Shallow modules that nobody proposes to deepen. |
| Skill `issue-contradictions` | off | on | on | Reports open issues that contradict each other; the scheduled job of the same name runs it. | Open issues that contradict each other, a missing relation or a duplicate that no fixed rule can see. |
| Skill `reflect` | off | on | on | Proposes skill candidates and lessons from recurring review findings; the scheduled job of the same name runs it. | A review finding that returns trajectory after trajectory without a test, hook, instruction or doc line that stops it. |
| Skill `gsd-map-codebase` (with its agent `gsd-codebase-mapper`) | off | on | on | Writes the codebase map; the scheduled job `map-refresh` runs it. It needs the npm package `get-shit-done-cc`. | A codebase map that goes stale while the code moves. |
| Skill `security-sweep` | off | on | on | Audits the standing state of the repo and the lighthouse host; started by hand. | A standing weakness in the repo or the host that nobody looks for. |
| Skills `review-spec`, `review-plan` | off | off | on | They ask Codex for a review by a second model family. | A spec or plan that only the model that wrote it has checked. |
| `glossary` | off | on | on | The glossary template comes after the way of working; init seeds it at `[paths] glossary` only when the component is on. An existing file is never overwritten. | A project whose agents have no glossary of the domain terms to read. |
| Flag `labels` | off | on | on | Labels belong to the issue management of `standard`. | Issues without the labels that issue management relies on. |

The expo pack has one component, the skill `refresh-expo-lockfiles`, and it is on at every level.
The base components (`run.sh`, `blocking`, `usage-gate`, `permission-check`,
`workflow-push-gate`, `level-check`, `telemetry-collect-check`, `session-chain-check`, `no-verify-check`) are never
switched. They have no stand, so they are not in the table above; what each one prevents:

| Base component | Problem it prevents |
|---|---|
| `run.sh` | A hook that cannot run, or a gate that fails open when the dispatcher itself breaks. |
| `blocking` | A hook that could not check and lets the call through anyway. |
| `usage-gate` | A session that runs into the usage limit in the middle of a step and loses its state. |
| `permission-check` | A controller run that waits on a permission prompt and looks silent. |
| `workflow-push-gate` | A controller run pushing a change to `.github/workflows/`, which only the workflow pusher may push. |
| `level-check` | A core gate that is switched off without anyone noticing. |
| `telemetry-collect-check` | A session whose lighthouse and pack versions are never recorded. |
| `session-chain-check` | A session whose chain skill and branch are never recorded, so interactive reviews and lanes cannot be told apart in the telemetry. |
| `no-verify-check` | A commit that skips the hooks and the test gate with `--no-verify`. |

## The imports gate and its baseline

The imports gates (`go-imports-gate`, `python-imports-gate`, `node-imports-gate`) are `on` at every
level: they are base behaviour of the language packs, so `.lighthouse/components.toml` does not list
them (it lists only what is not `on`) and `lighthouse level` counts them in `N components on`. What
differs per repository is what counts as blocking: the gate blocks on a **new** finding, not on debt
the repository already had.

- A repository's existing undeclared imports are recorded in `.lighthouse/imports-baseline.toml`,
  one `[[finding]]` per file, rule and import (no line number, so a moved line stays the same
  finding). A first `lighthouse init` writes it, when a language pack is installed and the project
  can be checked (for Python: `uv` and a `.venv`). Node is left to you: its checker (knip) can run
  the project's own JavaScript configuration, which init does not do for a repository nobody has
  reviewed; run `lighthouse imports baseline --lang node` yourself. Recording one language keeps the
  entries of the others. When it cannot, init says so, writes nothing and
  every finding is new until you run `lighthouse imports baseline`.
- With the file present, `lighthouse imports check` ends each finding in `[baseline]` or `[new]`.
  Only a `[new]` finding makes exit 1 and blocks the Stop hook or the commit; `[baseline]` findings
  are reported (a message at Stop) and never block, also at `light`. Without the file nothing is
  labelled and every finding blocks, as before.
- A new undeclared import in a commit of the session is `[new]` and blocks at every level.
- Clear the baseline by declaring the dependency in its manifest, then run
  `lighthouse imports baseline` again: it records the findings of today, so the file only shrinks as
  you fix them. Commit the file; deleting it makes every finding new.

## The Next convention

Every blocking message of the Go core hooks ends in a paragraph that starts with `Next:` and says
what the agent does now, so a block is a way forward and not a dead end. `COULD NOT CHECK` is
outside the convention: the hook checked nothing, so no single step fits every cause. The
`usage-gate` is outside it too, because its reason is already the instruction to stop. The shell
hooks of the language packs are outside it for now: their findings are the action. The `memory-gate`
deny ends in `Next:` as well, kept by `TestMemoryDeniedEndsInNext` in `internal/hooks/memorygate_test.go`
and not by the two tests. Two tests keep the rule:
[`nextparagraph_test.go`](../internal/hook/nextparagraph_test.go) reads the source and requires
the `Next:` tail of every `hook.Block`, and [`next_test.go`](../internal/canary/next_test.go)
runs each blocking canary case and requires the same tail on the real message.

## Controller knobs per level

The controller (`[controller]` in `lighthouse.toml`) takes the default of two review knobs from the
installed level. The result with the pack as it is:

| Level | `spec_review` | `plan_review` | `bij_rondegrens` | Why |
|---|---|---|---|---|
| `light` | `false` | `false` | `doorgaan` | The review skills are off: a review asks Codex, a second model family. `fix-pr` is off too, but the dispatcher still starts a `fix-pr` run on a red PR. |
| `standard` | `false` | `false` | `doorgaan` | The same. |
| `strict` | `true` | `true` | `doorgaan` | The reviews run; at the round limit the run goes on with the open points as `accepted_open`. |

The order for `spec_review` and `plan_review`:

1. An explicit key in `[controller]` wins, in both directions.
2. Otherwise the level: `false` when `skill:review-spec` (for `spec_review`) or `skill:review-plan`
   (for `plan_review`) is `off` in `.lighthouse/components.toml`.
3. Otherwise `true`.

A repo without `.lighthouse/components.toml` keeps both knobs on. An explicit `spec_review = true`
on a level where `skill:review-spec` is off makes the run hand back with `reason_skill_missing`:
the key says to review, and the skill is not there.

`bij_rondegrens` defaults to `"doorgaan"` at every level. The number of slots (`slots` in
`[dispatch]` of `host.toml`) is not a knob of the level: it belongs to the host, not to the repo.

Permissions are the same at every level: no level adds to or removes from
`permissions.allow`, and no level answers a permission, a security question or a controller question automatically. The core rules stay
on at every level. Only an override in `[components]` of `lighthouse.toml` turns a core gate off,
and then `init`, the session start and the managed block in `AGENTS.md` warn about it.
