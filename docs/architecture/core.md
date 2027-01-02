---
area: core
summary: The hooks, gates and chain skills of pack/core that hold an unattended run to the rules in every repo.
packages:
  - internal/automemory
  - internal/bashwrites
  - internal/boardstart
  - internal/canary
  - internal/checkinstr
  - internal/checkpointscan
  - internal/codelang
  - internal/commitgate
  - internal/datadir
  - internal/deadline
  - internal/dirglob
  - internal/evidence
  - internal/fixturesetup
  - internal/flock
  - internal/fnmatch
  - internal/forge/...
  - internal/frontmatter
  - internal/gitenvscrub
  - internal/gitinvocations
  - internal/gitpath
  - internal/history
  - internal/hook
  - internal/hookcheck
  - internal/hooks
  - internal/issuestate
  - internal/levellog
  - internal/levelreport
  - internal/levels
  - internal/mdlinks
  - internal/orderedjson
  - internal/packcontract
  - internal/postartefact
  - internal/prbody
  - internal/procrun
  - internal/protocol
  - internal/pytext
  - internal/repoidentity
  - internal/review
  - internal/routemark
  - internal/roborev
  - internal/scriptcase
  - internal/secretscan
  - internal/sensitiverefs
  - internal/shellcmd
  - internal/transcripts
  - internal/turnroots
  - internal/unblock
  - internal/vulnscan
  - internal/weakening
  - internal/wordcount
  - internal/workflowguard
  - internal/worktreeaudit
  - internal/worktreeroot
skills:
  - pack/core/skills/architecture-scan
  - pack/core/skills/audit-agent-config
  - pack/core/skills/audit-worktrees
  - pack/core/skills/close-issue
  - pack/core/skills/fix-pr
  - pack/core/skills/forge
  - pack/core/skills/gsd-map-codebase
  - pack/core/skills/issue-contradictions
  - pack/core/skills/map-planned
  - pack/core/skills/migrate-memory
  - pack/core/skills/place-instruction
  - pack/core/skills/reflect
  - pack/core/skills/review-plan
  - pack/core/skills/review-spec
  - pack/core/skills/route-issue
  - pack/core/skills/security-sweep
  - pack/core/skills/start-issue
  - pack/core/skills/test-standard
  - pack/core/skills/write-handoff
  - pack/core/skills/write-issue
  - pack/core/skills/write-pr
paths:
  - path: pack/core/hooks/
    summary: The hook launcher run.sh, the hook registrations and the list of blocking hooks.
  - path: pack/core/workflows/
    summary: The workflows init installs in a repo on GitHub, such as unblock-dependents.
  - path: pack/core/scripts/
    summary: The shell side of the pre-push secret scan.
  - path: pack/core/agents/
    summary: The subagents the chain skills start, such as the issue impact scout.
---

# Core

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/automemory](../../internal/automemory) | Package automemory recognises the paths of Claude Code's auto-memory. |
| [internal/bashwrites](../../internal/bashwrites) | Package bashwrites is the Go port of the former pack/core/lib/bash_writes.py: what a Bash call wrote, found from the git state, and the gates that judge it. |
| [internal/boardstart](../../internal/boardstart) | Package boardstart is `lighthouse board-start`: it moves a picked-up issue from board status `To do` or `On hold` to `In progress`, and with `--reopen` a reopened issue from `Done` back. |
| [internal/canary](../../internal/canary) | Package canary proves that every blocking rule of the core and language-pack hooks has a canary case on which the real hook blocks, and that no canary exists without its rule; it has only test files. |
| [internal/checkinstr](../../internal/checkinstr) | Package checkinstr is `lighthouse check-instructions`: the generic deterministic checks over the instruction layer of a repo, 1, 2, 3, 4, 5, 7, 8, 10, 11, 14 and 15. |
| [internal/checkpointscan](../../internal/checkpointscan) | Package checkpointscan is the secret scan of the checkpoint branches: it finds the blobs a push would send, scans them in batches under a resource ceiling and keeps a ledger of the blobs that came out clean. |
| [internal/codelang](../../internal/codelang) | Package codelang detects code that is not written in English. |
| [internal/commitgate](../../internal/commitgate) | Package commitgate holds the ports of the helpers of commit-test-gate and the gate itself. |
| [internal/datadir](../../internal/datadir) | Package datadir says where the review records live. |
| [internal/deadline](../../internal/deadline) | Package deadline runs a command until an absolute deadline, then stops its process group. |
| [internal/dirglob](../../internal/dirglob) | Package dirglob globs below a literal base directory. |
| [internal/evidence](../../internal/evidence) | Package evidence holds the allowlist of an Evidence row (the Command cell of `### Evidence #N`), the runner with its output cap and deadline, and `run` over a whole PR body. |
| [internal/fixturesetup](../../internal/fixturesetup) | Package fixturesetup builds the directory tree of a shared-fixture `setup` (tests/pack/fixtures) and fills its placeholders. |
| [internal/flock](../../internal/flock) | Package flock takes exclusive, non-blocking advisory locks on files. |
| [internal/fnmatch](../../internal/fnmatch) | Package fnmatch matches a name against a glob with the semantics of Python's fnmatch.fnmatchcase. |
| [internal/forge](../../internal/forge) | Package forge reads and writes issues, comments, acknowledgements and the board of a forge; GitHub is the one implementation so far. |
| [internal/forge/forgesuite](../../internal/forge/forgesuite) | Package forgesuite is the contract every forge.Forge implementation keeps. |
| [internal/forge/forgetest](../../internal/forge/forgetest) | Package forgetest is a fake GitHub for tests of forge and its callers. |
| [internal/forge/gitlabtest](../../internal/forge/gitlabtest) | Package gitlabtest is a fake GitLab for tests of the GitLab forge client and its callers. |
| [internal/frontmatter](../../internal/frontmatter) | Package frontmatter reads a field from the YAML frontmatter of a markdown file, the way the awk of the shell checks did: a flat `key: value` line, or a folded or literal block scalar. |
| [internal/gitenvscrub](../../internal/gitenvscrub) | Package gitenvscrub removes the git variables that point a git command at another repository. |
| [internal/gitinvocations](../../internal/gitinvocations) | Package gitinvocations finds `git commit` and `git push` inside an arbitrary shell command. |
| [internal/gitpath](../../internal/gitpath) | Package gitpath normalises path output of git commands to the native form of the operating system. |
| [internal/history](../../internal/history) | Package history reads Claude Code transcripts and measures how a repo is worked in. |
| [internal/hook](../../internal/hook) | Package hook is the runtime behind `lighthouse hook <name> [stand]`: a registry of hooks, the exit codes and output they produce, and the notices that tell a session that the installed binary and the repository disagree (spec, hook runtime). |
| [internal/hookcheck](../../internal/hookcheck) | Package hookcheck is `lighthouse check-hooks`, which checks whether every hook lighthouse installed runs on this machine. |
| [internal/hooks](../../internal/hooks) | Package hooks holds the hooks that run as `lighthouse hook <name>`. |
| [internal/issuestate](../../internal/issuestate) | Package issuestate holds the deterministic rules of the issue status model: the state of an issue, the rank rule for its blocking label and giving an issue back to `To do`. |
| [internal/levellog](../../internal/levellog) | Package levellog is the logbook of the stand `log`: one JSON line per report a component would have made, in a file per shared repository, outside the tracked files. |
| [internal/levelreport](../../internal/levelreport) | Package levelreport builds the report behind `lighthouse level`: the level of the repo, the stand of every component and how often the components on `log` would have reported. |
| [internal/levels](../../internal/levels) | Package levels models the entry levels (instapniveaus): which component of a pack is off, logging or on at a level, and what a repo has installed. |
| [internal/mdlinks](../../internal/mdlinks) | Package mdlinks extracts markdown links the way the former Python link parser of pack/core did: a link in a file is relative and points to an existing target, an absolute link is always a problem. |
| [internal/orderedjson](../../internal/orderedjson) | Package orderedjson reads and writes JSON while keeping the key order of objects. |
| [internal/packcontract](../../internal/packcontract) | Package packcontract holds contract tests on the text under pack/: skills, agents, the PR template, the workflow and fragments. |
| [internal/postartefact](../../internal/postartefact) | Package postartefact is `lighthouse post-artefact <nr> <file>`: it posts a spec or plan file (a committed one, or a work file git ignores) as a version chain of issue comments. |
| [internal/prbody](../../internal/prbody) | Package prbody checks a `gh pr create` body for a valid form. |
| [internal/procrun](../../internal/procrun) | Package procrun is the exec seam of the skill commands: they run `gh` and `git` through a Func, so a test can replay the calls (internal/scriptcase) instead of starting a process. |
| [internal/protocol](../../internal/protocol) | Package protocol reads and renders the `🤖 <kind>` comments of the lighthouse protocol. |
| [internal/pytext](../../internal/pytext) | Package pytext holds the few text rules of Python that the ported skill scripts depend on and that Go's standard library words differently: `str.strip`, `str.split`, `str.splitlines`, `html.escape`, `json.dumps` of a string and the universal newlines of `subprocess.run(text=True)`. |
| [internal/repoidentity](../../internal/repoidentity) | Package repoidentity tells whether a tree is a checkout of this project's repo beyond `--git-common-dir`: the same `origin` host and path, whatever the form (https, ssh, scp), is the same repo. |
| [internal/review](../../internal/review) | Package review runs one adversarial review round through an external Codex session. |
| [internal/roborev](../../internal/roborev) | Package roborev is the gate of the local roborev review that `write-pr` runs before `gh pr create`, the port of roborev_gate.py: the size rule, the per-branch state files, the classification of raw review output, the record of decisions and the security review of sensitive paths. |
| [internal/routemark](../../internal/routemark) | Package routemark is `lighthouse route-mark`: it records the route start-issue chose as a triage marker comment. |
| [internal/scriptcase](../../internal/scriptcase) | Package scriptcase replays the `gh` calls of a skill-command fixture (tests/pack/fixtures/scripts/<command>/cases.json). |
| [internal/secretscan](../../internal/secretscan) | Package secretscan holds the pre-push secret scan of pack/core: the gitleaks pin and what runs around it. |
| [internal/sensitiverefs](../../internal/sensitiverefs) | Package sensitiverefs checks a repository for references that must not be committed: patterns from a config in the repo and a per-repo list of names kept outside it. |
| [internal/shellcmd](../../internal/shellcmd) | Package shellcmd starts `<shell> -c <script>` the way Claude Code starts a shell-form hook. |
| [internal/transcripts](../../internal/transcripts) | Package transcripts finds the Claude Code transcripts that belong to a repo. |
| [internal/turnroots](../../internal/turnroots) | Package turnroots is the Go port of pack/core/lib/turn_roots.py (#54, #80; the Python is gone since #278): in which checkouts of this project did the turn write, and did it touch a path that matches a pattern there? |
| [internal/unblock](../../internal/unblock) | Package unblock is `lighthouse unblock-dependents`: it releases the issues that waited on a just-closed issue, on the forge of the repo (GitHub or GitLab). |
| [internal/vulnscan](../../internal/vulnscan) | Package vulnscan holds the vulnerable-dependency scan: the osv-scanner pin and what runs around it. |
| [internal/weakening](../../internal/weakening) | Package weakening finds changes that weaken a repository's safety net: deleted tests, added skips, loosened lint or complexity configuration and inline suppressions. |
| [internal/wordcount](../../internal/wordcount) | Package wordcount counts words the way check 10 of `lighthouse check-instructions` does: with `wc -w`. |
| [internal/workflowguard](../../internal/workflowguard) | Package workflowguard measures whether a push touches .github/workflows/, the one change a controller run never pushes itself: the workflow pusher does, after its checks. |
| [internal/worktreeaudit](../../internal/worktreeaudit) | Package worktreeaudit is `lighthouse worktree-audit`: one join over worktrees, PR state, branches and sessions, judged on a ladder whose first hit wins and whose top is safety. |
| [internal/worktreeroot](../../internal/worktreeroot) | Package worktreeroot resolves where the worktrees of a repo live: the `[worktree] root` key. |
| [pack/core/skills/architecture-scan](../../pack/core/skills/architecture-scan) | Use when the scheduled job architecture-scan starts it, or by hand to scan the codebase for shallow modules and propose deepening candidates, ranked. |
| [pack/core/skills/audit-agent-config](../../pack/core/skills/audit-agent-config) | Audits the agentic configuration of this repo, its user and its plugins with `lighthouse agent-audit`, and judges each project hook that may overlap a lighthouse hook. |
| [pack/core/skills/audit-worktrees](../../pack/core/skills/audit-worktrees) | Audits worktrees, local and remote branches, PR state and sessions of this repo in one table with a verdict per row. |
| [pack/core/skills/close-issue](../../pack/core/skills/close-issue) | Close issues with proper verification of Acceptance Criteria and Definition of Done. |
| [pack/core/skills/fix-pr](../../pack/core/skills/fix-pr) | Use when an existing pull request in this repo is red or has merge conflicts, or when a green PR carries an unprocessed roborev review comment (findings without a `roborev-verwerkt` marker) — "fix pr 596", "fix 595", "612 has conflicts, fix it", "627 pr has errors", "PR 585 is red". |
| [pack/core/skills/forge](../../pack/core/skills/forge) | Reference of what differs per forge (GitHub, GitLab): board status, blockers, sub-issues, closing keywords, the proxy quirk, what closing an issue needs and CI actions, one file per forge with the same sections. |
| [pack/core/skills/gsd-map-codebase](../../pack/core/skills/gsd-map-codebase) | Analyze codebase with parallel mapper agents to produce .planning/codebase/ documents. |
| [pack/core/skills/issue-contradictions](../../pack/core/skills/issue-contradictions) | Use when the scheduled job issue-contradictions starts it, or by hand to find open issues that contradict each other: a missing relation, opposite demands, one that supersedes another, or a duplicate. |
| [pack/core/skills/map-planned](../../pack/core/skills/map-planned) | Use when the scheduled job map-planned starts it, or by hand to put planned issues on their map. |
| [pack/core/skills/migrate-memory](../../pack/core/skills/migrate-memory) | Moves the Claude Code auto-memory files of this repo to where they belong — an instruction, an issue, a doc, host.toml — or drops them, one group at a time with your agreement. |
| [pack/core/skills/place-instruction](../../pack/core/skills/place-instruction) | Decides on which layer a new instruction belongs — CLAUDE.md or AGENTS.md, a path-scoped .claude/rules/ rule, a skill or a hook — and enforces the pairing rule (no hook without a counterpart). |
| [pack/core/skills/reflect](../../pack/core/skills/reflect) | Use when the scheduled job reflect starts it: reads one corpus of session prompts and review findings, and writes one result file with skill candidates and lessons, each lesson with exactly one destination (test/lint, hook, instruction or area doc). |
| [pack/core/skills/review-plan](../../pack/core/skills/review-plan) | Has an implementation plan reviewed adversarially by an agent from a different model family (Codex, read-only, clean context) against the spec and the repo — round 1 an executability review, after that only scoped verification of the fixes. |
| [pack/core/skills/review-spec](../../pack/core/skills/review-spec) | Has a spec reviewed adversarially by an agent from a different model family (Codex, read-only, clean context) against the repo — round 1 a review, after that only scoped verification of the fixes. |
| [pack/core/skills/route-issue](../../pack/core/skills/route-issue) | Read-only triage of one or more issues in this repo — five gates (blocker, known recipe, bug, instruction layer, design depth), first hit wins, and per issue exactly one line with the route. |
| [pack/core/skills/security-sweep](../../pack/core/skills/security-sweep) | Periodic audit of the standing state of this repo and its lighthouse host, whether or not anything changed this week: refs on origin that never passed a gate, chains of defensible choices that fail open together, tokens and permissions on the forge, data in the wrong place. |
| [pack/core/skills/start-issue](../../pack/core/skills/start-issue) | Use when starting work on a GitHub issue in this repo — "pick up 610", "start on issue 526", "look at 623". |
| [pack/core/skills/test-standard](../../pack/core/skills/test-standard) | Use when writing, changing, fixing or reviewing a test, a mock, a fake or an assert; when adjusting a test after a red run; and when planning a test strategy, before any file is open. |
| [pack/core/skills/write-handoff](../../pack/core/skills/write-handoff) | Write the start command for the next session. |
| [pack/core/skills/write-issue](../../pack/core/skills/write-issue) | Writing and maintaining GitHub issues and milestones of this repo. |
| [pack/core/skills/write-pr](../../pack/core/skills/write-pr) | Use before every `lighthouse forge pr create` in this repo (a PR, an MR on GitLab; the gate also stops `gh pr create` and `glab mr create`) — "make a PR", the push + PR choice in finishing-a-development-branch, or when pr-create-gate blocks. |
| [pack/core/hooks/](../../pack/core/hooks) | The hook launcher run.sh, the hook registrations and the list of blocking hooks. |
| [pack/core/workflows/](../../pack/core/workflows) | The workflows init installs in a repo on GitHub, such as unblock-dependents. |
| [pack/core/scripts/](../../pack/core/scripts) | The shell side of the pre-push secret scan. |
| [pack/core/agents/](../../pack/core/agents) | The subagents the chain skills start, such as the issue impact scout. |

**Depends on:** [dispatcher](dispatcher.md), [init](init.md), [meta](meta.md), [product](product.md), [server](server.md), [usage](usage.md)

**Used by:** [dispatcher](dispatcher.md), [init](init.md), [meta](meta.md), [product](product.md), [questions](questions.md), [server](server.md), [settings](settings.md), [usage](usage.md)
<!-- lighthouse:end architecture -->

## What it does

Core is what `pack/core` puts to work in a repository: the hooks that block a commit on `main`, a
`--no-verify`, a PR body without an issue line or a write that breaks a rule, and the chain skills
that carry an issue from `start-issue` to `close-issue`. Every hook is a Go function behind
`lighthouse hook <name>`, registered in `internal/hooks` and run by the runtime in `internal/hook`;
`pack/core/hooks/run.sh` only finds the binary and hands over. The skills call deterministic
`lighthouse` subcommands (forge, board-start, evidence, post-artefact, unblock-dependents) instead
of shell, so one chain works on GitHub and GitLab and the scripts can be tested.

## Main flows

- **Living docs in CI.** `pack/core/workflows/architecture-check.yml` runs `lighthouse architecture check` on a PR and on a push to the default branch; exit 1 and exit 3 make the job red, and without `[paths] architecture` the command prints `off` and stays green. The component `architecture-check` is off on `light`, on from `standard`; lighthouse itself keeps the step in `ci.yml`, turns the component off and also runs `go run ./cmd/lighthouse architecture check` in its local `[test_gate] command`, so an over-long doc is red before the push ([levende-docs.md](../levende-docs.md)).
- **A hook call.** Claude Code runs `run.sh <hook>`, which runs `lighthouse hook <hook>`. `internal/hook` reads the stand of the component from the levels (`internal/levels`), skips an `off` hook, writes a `log` hook's verdict to `internal/levellog` (`Entries`, `ParseMoment` read it back) and turns the verdict into an exit code: 0 passes, 2 blocks, 3 is `COULD NOT CHECK`, which `run.sh` turns into a block for every hook in `pack/core/hooks/blocking`. The hooks themselves live in `internal/hooks`, with the heavier gates in their own packages: `internal/commitgate` (main-commit-gate, commit-test-gate), `internal/bashwrites` and `internal/turnroots` (what a Bash call wrote, in which checkout), `internal/codelang` (code-language-check), `internal/mdlinks` (md-link-check), `internal/prbody` (pr-create-gate), `internal/workflowguard` (workflow-push-gate) and `internal/weakening` (test-weakening-check).
  - `session-chain-check` (#826, a base hook, never blocks) records the chain skill and branch of a session as time windows; the skill-to-chain-part map is `internal/telemetry/chainparts`. `internal/levelreport` is the only place the level report is built; `lighthouse level`, `lighthouse steer` and `serve` share it. Each `levels.toml` has a `[prevents]` table (the problem a component stops), read by `internal/levels`.
- **Gate runs (#1261).** `hook.Run` writes one line per run of a known hook that is not `off` (gate, start, duration in microseconds, outcome, a random id; no command, path or session text) to `<key>.runs.jsonl` beside the level log (`levellog.AppendRun`, `internal/hook/runrecord.go`). A hook that `bash-write-check` starts records its own run. A failing write changes no verdict. The duration covers only the work of the hook inside the Go process, not the process start or `run.sh`.
  - Outcome, first hit wins: `cnc` (exit 3, a panic, or `COULD NOT CHECK` in what the hook says, also when it blocks), `blocked` (exit 2, a `deny` or `block` decision; on exit 2 a declared reason tag that comes before the token makes it `blocked`, so quoted test output decides nothing), `notice` (exit 0 with output; the version and build notices of the runtime do not count), else `passed`. On stand `log` the outcome of a hook comes from its verdict, so `blocked` means "would have blocked"; not so for `vuln-scan`, below.
  - The pre-push gates `secret-scan`, `vuln-scan` and `sensitive-refs --pre-push` record outside the hook registry (`internal/cli/gaterun.go`), not outside a work tree or for a check by hand. `secret-scan` and `sensitive-refs` run only on stand `on`. `vuln-scan` runs on every stand except `off`, and also when the accepted branch has it on: on `log` it records and really blocks.
  - A scan gate never records `notice`. A `vuln-scan` that could not measure because it has no base counts as `passed`; a gitleaks scan aborted at its memory ceiling counts as `blocked`.
  - A controller run writes `gate-runs.jsonl` in its run directory, and records nothing without a usable one. The tick hands it over to the repo logbook (`levellog.HandoverRuns`) and then folds it; `telemetry collect` folds the logbook of its repo too. `levellog.FoldRuns` renames the file, stores the lines in `lighthouse.db` ([server-telemetry](server-telemetry.md)) and removes it after the commit. A fold failure is one line and never changes an exit code.
  - A run logbook of 16 MB or more gets no new lines until a fold empties it (`levellog.AppendRunFile`), so a machine that never folds does not fill its disk.
  - Known limits: there is no line when `lighthouse` is absent, when the binary does not know the hook, or when the harness timeout kills it. A gate without any recorded run (the git pre-push block is absent, the hook is not registered in the harness, the scan runs only in CI, or it never fired) is unmeasured in the audit, not 0. `session-chain-check` and `telemetry-collect-check` report `COULD NOT CHECK` only in `hook.log`, so such a run counts as `passed`. A run directory without a matching run or served repo keeps printing a line each tick.
- **Weakened tests.** `test-weakening-check` (PostToolUse `Bash`) counts the commits a `git commit`
  call added (reflog of `HEAD` against a pre-record in `commitgate.StateDir`) per case:
  `deleted-test`, `added-skip`, `loosened-config`, `inline-suppress`, `fix-without-test`. It never
  blocks: on `on` a `systemMessage` and exit 0 (so no `Next:` paragraph), one `LogLines` entry per
  case. A controller run writes `level-log.jsonl` in its run directory; every tick moves it to the
  repo logbook (`levellog.Handover`, `handoverRunLogs`), so lines show after the next tick.
- **Finding git commands.** `internal/gitinvocations` finds `git commit` and `git push` in an
  arbitrary shell command, also behind `cd` and `git -C`; every git path that comes back from git
  goes through `internal/gitpath` so that Windows output compares the same.
- **The chain on a forge.** The skills talk to the forge through `lighthouse forge`, built on `internal/forge` (GitHub over REST, GitLab, contract in `internal/forge/forgesuite`, fakes in `internal/forge/forgetest` and `internal/forge/gitlabtest`). With `[forge] status = "labels"` (see [labelstatus](../woordenlijst.md)) the four board methods of `forge.Forge` read and write one status label per issue instead of a board (`internal/repoconfig` `Labels.StatusEdit` computes the edit, `internal/config` holds `forge.status` and the `labels.status_*` keys), and a `[forge.board]` table beside it is a config error. `internal/boardstart` moves the board status, `internal/issuestate` holds the status model, `internal/protocol` renders the `🤖` comments (among them `🤖 Afgehandeld`, `RenderHandled`: a Returned settled by a human without a label), `internal/postartefact` posts a spec or plan, `internal/unblock` releases waiting issues after a close.
  - `forge.Forge` has `ChangeFiles` and `RefChecks` for `lighthouse red-cause` (`product.md`). `forge.Forge.RerunJob` runs one failed job of a PR again, only while the head is still the given SHA (`ErrHeadMoved` otherwise); the tick calls it for the `ci-rerun` decision point ([dispatcher.md](dispatcher.md)). `forge.Forge.ListOpenPRs` lists the open PRs of a repo with their author (GitHub and GitLab alike); the tick reads it for the `merge-auto` decision point (#813, [dispatcher.md](dispatcher.md)). **Forge calls through a gate.** `forge.Gate` (`internal/forge/gate.go`) caps the calls in flight per repo and over all repos, and gives each call its own timeout that starts only once the call has its slot and also covers reading the body; `forge.Parallel` (`internal/forge/parallel.go`) runs the per-item `blocked_by` and PR reads of a board in parallel. `lighthouse serve` gives each repo its own client through the gate; a tick and `lighthouse forge` keep one client with the 30 s timeout. `internal/forge/gate_test.go:TestGateCapsPerRepoAndShared`.
  - A `forge.Check` carries `CompletedAt` (zero while it runs); the tick sets `forge.PR.JobDoneAt`, the newest one per job, with `JobsPending` (a job still runs) and `NoRedCheck` (no check or commit status is red).
- **Work files.** A spec or plan is a work file that git ignores. `post-artefact <nr> <file>`
  posts it as a version chain without a commit, and `post-artefact fetch` writes it back from the
  chain of the issue (newest complete version, trusted authors only). A skipped author is named
  by login in the output, also when a whole chain had no trusted version. The review records of
  `internal/review` keep a copy of the work file in the record directory, so a review can be
  replayed after the file is gone.
- **Before a PR.** `write-pr` runs the local roborev review (`internal/roborev`; `SensitivePaths`
  against `review.security_paths` sets `review_types` and `security`), the Evidence rows of a body
  run through the allowlist of `internal/evidence`, and `internal/prbody` checks the body form that
  pr-create-gate reads. Every PR that refs an issue carries a `Docs` row with `lighthouse
  architecture affected`: it derives the touched areas from the diff and exits 1 while an area has
  no doc change in it (`--except <area>` with a reason in the AC cell is the only way out).
  `review-spec`/`review-plan` run one Codex round (`internal/review`) after `direction refs <file>`.
  When `host.toml` enables the local collector and it answers, `review-run` starts Codex with OTel logs to it,
  labelled with repo, chain part, review id and the issue of `--issue` (`internal/review/otel.go`), so the
  review's tokens and estimated cost reach telemetry ([telemetry-bronnen](../telemetry-bronnen.md)); without
  a collector the round runs as before.
- **UI evidence.** `lighthouse evidence publish` commits a UI row's screenshot to the orphan branch
  `lighthouse-evidence`; `evidence run` checks its provenance ([details](../ui-evidence.md)).
- **Review findings.** `roborev-gate record --done` writes a roborev record next to its state (`internal/roborev/reviewrecord.go`, `<data>/roborev-review/<chain>/<attempt>/record.json`, one chain per round), and `review-index` (`internal/review/index.go`) puts it in `findings` next to the plan and spec records, as `pr_review` with `reviewer_source = roborev` and no `review_runs` row; the text stays in the records, where the scheduled job `reflect` reads it ([dispatcher](dispatcher.md), [review-index.md](../review-index.md)).
- **Audits.** `internal/worktreeaudit` judges worktrees and branches (rows as data: `RowDoc`; a merged PR is compared on its head commit, `forge.PullHead.HeadSHA`, unique work on file content, a session counts from a subdirectory and from another clone with the same `origin`), `internal/checkinstr` checks the
  instruction layer, `internal/hookcheck` checks every installed hook runs (with `Env.Quiet`, as `init` runs it: only deviations and one summary line; its CRLF step skips binary files and files `git check-ignore` names, such as `__pycache__/*.pyc`), and
  `internal/history` with `internal/transcripts` reads the Claude Code transcripts of a repo.
- **Proving the gates.** `internal/canary` runs the real hooks on one canary case per blocking rule; `internal/packcontract` holds the contract tests on the skill text, and `internal/scriptcase` with
  `internal/procrun` replays the `gh` and `git` calls of the skill commands.
- **Code language of the demo-video pack.** `internal/codelang` still checks `pack/**`; the Dutch example stories of `pack/demo-video` are the one exempt path (`code_language_exempt` in `lighthouse.toml`), and `internal/codelang/corpus_test.go` covers the pack's Python.
- **Question kind in the Question header (#877).** `internal/protocol` renders and parses the optional header field `kind:` (`technical`, `interaction`, `model`, or `mixed`) of a 🤖 Question. The `start-issue` skill hands `superpowers:brainstorming` the decision right: it reads `lighthouse questions rights`, decides a kind set to `self` itself under the spec section "Zelf beslist" and asks the human for an `ask` kind ([ask.md](../ask.md#soort-vraag)).

## Invariants

- Every run of a hook that is not `off` leaves one run line, also on stand `log`, and a failing write changes nothing, `internal/hook/runrecord_test.go:TestRunRecordsOutcomePerStandOn`, `TestRunLogStandRecordsRunToo`, `TestRunOffRecordsNothing` and `TestFailingRecorderChangesNothing`.
- A run line that is folded twice counts once, `internal/levellog/fold_test.go:TestFoldRunsCrashAfterCommitDoesNotDoubleCount`.
- A gate that cannot check says `COULD NOT CHECK` (exit 3) instead of passing: an unknown or panicking hook exits 3,
  `internal/hook/hook_test.go:TestUnknownHookExits3` and `internal/hook/hook_test.go:TestPanickingHookExits3`.
- No core hook blocks with a bare exit code; every block goes through a declared reason, `internal/hook/static_test.go:TestNoBareBlockCodeInCoreHooks`.
- Every blocking rule of a core hook has a canary case and every canary case has its rule, `internal/canary/core_cases_test.go:TestEveryCoreReasonHasACanaryCase` and `internal/canary/lists_test.go:TestCoreReasonsMatchBlockingFile`.
- Every blocking message ends in a `Next:` paragraph (not `COULD NOT CHECK`, `usage-gate`, pack shell hooks; `memory-gate` does), `internal/hook/nextparagraph_test.go:TestBlockMessagesEndInNext`, `internal/canary/next_test.go:TestEveryBlockingCanaryEndsInNext`, `internal/hooks/memorygate_test.go:TestMemoryDeniedEndsInNext`.
- A canary never skips, `internal/canary/lists_test.go:TestCanaryNeverSkips`.
- A commit on `main` is blocked, also from a linked worktree, `internal/hooks/maincommitgate_test.go:TestMainCommitGateBlocksACommitOnMain` and `internal/hooks/maincommitgate_test.go:TestMainCommitGateFromAWorktree`.
- `--no-verify` is blocked on every branch, also when main-commit-gate is off, `internal/hooks/noverifycheck_test.go:TestNoVerifyCheckStillBlocksWhenMainCommitGateIsOff`.
- `worktree-check` blocks an `Edit` or `Write` into the main checkout of the session's repo on the default branch from `standard` on and only warns at `light`; the allow-main escape file lets the write through, a path git ignores is told it is never committed and nothing on main cleans it up, and a check that cannot run blocks with `COULD NOT CHECK`, `internal/hooks/worktreecheck_test.go:TestWorktreeCheckBlocksOnTheMainCheckoutAtStandard`, `TestWorktreeCheckWarnsAtLight`, `TestWorktreeCheckAllowMainLetsTheWriteThrough`, `TestWorktreeCheckBlockMessageForAnIgnoredPath` and `TestWorktreeCheckCouldNotCheckBlocksAtStandard`.
- `worktree-check` leaves a linked worktree, another branch and a path outside any repo free and only warns for the main checkout of another repo, so a controller run notices nothing; a session in a worktree is still blocked at its own main checkout. `bash-write-check` does not carry the check, so a Bash write or a write by a tool's own process (such as the superpowers companion) is not caught, `internal/hooks/worktreecheck_test.go:TestWorktreeCheckStaysSilentInALinkedWorktreeAtStandard`, `TestWorktreeCheckStaysSilentOnAFeatureBranchAtStandard`, `TestWorktreeCheckStaysSilentOutsideAnyRepoAtStandard`, `TestWorktreeCheckOnlyWarnsForAnotherRepoOnMain` and `TestWorktreeCheckBlocksAWorktreeSessionWritingIntoItsOwnMainCheckout`.
- Every file that reads a git path imports `internal/gitpath`, `internal/gitpath/guard_test.go:TestEveryGitPathReadUsesGitpath`.
- `ParseArtefactMeta` keeps unknown metadata keys in `Extra` in line order, also past a renamed legacy key, `internal/protocol/artefact_extra_order_test.go:TestParseArtefactMetaKeepsExtraOrder`.
- `ArtefactVersionByHash` finds the highest complete version of a spec or plan chain by its hash, also an older one that `CurrentArtefact` no longer returns; the realized judge reads the text a finding was decided on through it, `internal/protocol/artefact_test.go:TestArtefactVersionByHash`.
- The forge clients keep one contract, GitHub and GitLab alike, `internal/forge/github_contract_test.go` and `internal/forge/gitlab_contract_test.go`. Label events (#852) are the exception: `forge.LabelEventer` (`internal/forge/labelevents.go`) lists the labelings and unlabelings of an issue with their times, only `(*GitHub).LabelEvents` implements it (a paged GraphQL `timelineItems` query), and it sits beside `forge.Forge`, so GitLab and the contract suite stay as they are. `forge.SearchLinker` (`internal/forge/searchlink.go`, #1214) is the same kind of optional interface: `(*GitHub).SearchURL` and `(*GitLab).SearchURL` give the issue-search URL of the web host with a `{q}` placeholder (`""` when the host is unknown), `guarded` delegates it, and `lighthouse serve` puts it in the Priorities response as `search_url`; the contract suites stay as they are, `internal/forge/searchlink_test.go`.
- Only a comment of an author that `dispatch.Trust` accepts counts in a spec or plan chain, in `fetch`, the dispatcher and the pusher alike, `internal/postartefact/fetch_test.go:TestFetchWithoutTrustFailsClosed`.
- A work file is never read from the worktree by the pusher; its intent review gets the issue chain and the branch commit only,
  `internal/pusher/intent_test.go:TestIntentDocsNeverReadsWorktreeFile`.
- A record keeps a copy of the work file it reviewed, `internal/review/record_test.go:TestWriteCopiesWorkFileIntoRecordDir`.
- `plan-review-record start` puts the attempt directory under `.lighthouse/work/<kind>-review/` in the repository, never under `TMPDIR`: a round file outside the project asks a controller run for a permission that no rule on one path ever answers again (#997). Its own `.gitignore` keeps the work tree clean for `review-pair`, `internal/cli/planreviewrecord_test.go:TestStartAttemptDirLeavesTheTreeClean`.
- `review-plan` and `review-spec` name their prompts and schemas with the path from the repo root of the harness copy (`.claude/skills/lighthouse-<name>/...`, `.agents/skills/lighthouse-<name>/...`), never bare: a session that guesses the path asks for one that does not exist (#906, #942), `internal/packs/core_test.go:TestReviewSkillsNameOwnFilesFromRepoRoot`.
- `architecture affected` exits 1 for an untouched area, and 3 when it cannot measure, `internal/architecture/affected_test.go:TestAffectedUntouchedExits1` and `internal/cli/architecture_test.go:TestAffectedEmptyDiffExits3`.
- `pack/core` names no worktree folder of one repo; skills resolve the root at runtime with `lighthouse config worktree.root`, not through an `init` placeholder, because `init --upgrade` would rewrite every skill whenever `[worktree] root` changes, `internal/packcontract/worktreeroot_test.go:TestPackHardcodesNoWorktreeFolder` and `internal/packcontract/worktreeroot_test.go:TestWorktreePathSkillsResolveTheRoot`.
- commit-test-gate (unless `on = "pr"`) tests a commit after it lands, from the HEAD recorded before it; red asks for a new fix commit,
  `internal/commitgate/prepost_test.go:TestPostRunsTheMovedRoots` and `internal/commitgate/gate_test.go:TestRedRunInPostSaysFixInANewCommit`.
- commit-test-gate records every gate run (green, red or skipped) in the table `test_gate_runs` of `lighthouse.db` through a recorder in `internal/hooks` (`gate_history.go`), for the test part of `coconut-audit` (#1344, [product.md](product.md)); a run that ends in `COULD NOT CHECK` is not recorded, and a failing write never changes the gate verdict, `internal/hooks/gate_history_test.go:TestCommitTestGateRecordsIntoTheDatabase`.
- code-language-check's model layer judges only layer-1 doubts and only adds findings; a failed chain warns instead of blocking,
  `internal/codelang/report_test.go:TestFailedChainNotice`.
- close-issue removes a branch only at audit verdict `cleanup: yes`; a failed PR lookup, no merged PR or the session's own cwd gives
  none, `internal/worktreeaudit/fixtures_test.go:TestRenderCases`.
- close-issue's after-merge check (B7) hands off to `start-issue` without a question only when every open criterion is code or docs, and once per PR, `internal/packcontract/closeissue_test.go:TestCloseIssueB7CodeOrDocsNeedsNoQuestion`.
- After an approved spec at gate 4c, start-issue runs review-spec in the same session, and write-handoff then gives advice and asks interactive or controller for the reviewed spec; an unreviewed spec is never posted to the controller without a question, `internal/packcontract/issueflow_test.go:TestStartIssueReviewsTheApprovedSpecBeforeThePlanChoice` and `internal/packcontract/issueflow_test.go:TestHandoffSpecSeamAsksInteractiveOrController`. write-pr's watch treats a `cancel` check as no `fail`, `internal/packcontract/writepr_test.go:TestWritePRV5HandsOffToCloseIssue`. write-handoff shows a handoff once: with a start button (`suggestSession`) one reference line takes the place of the full block, without one the block is printed as before, `internal/packcontract/issueflow_test.go:TestHandoffPrintsTheBlockOnlyWithoutAStartButton`.
- write-issue writes an acceptance criterion as a result observable after the merge, never an action, and start-issue reports an action criterion with a measurable form without blocking the start, `internal/packcontract/writeissue_test.go:TestWriteIssueAcceptanceCriterionNamesAResultNotAnAction` and `internal/packcontract/issueflow_test.go:TestStartIssueReportsAnActionCriterionWithoutBlocking`.
- start-issue says the route line of route-issue is no end point and names the next step per outcome, above all the restart handoff (`next: /lighthouse-start-issue <nr>`) at `— blocker #<x> open`, so a controller run never ends on the line alone; no tick-side safety net, as the pack instruction is the one place the run is told what to do, `internal/packcontract/issueflow_test.go:TestStartIssueRouteLineIsNoEndpoint`.
- The pre-push secret scan blocks (`COULD NOT CHECK`) without the pinned gitleaks, `e2e/prepushscan_test.go:TestPrePushScanOtherGitleaksVersionRefuses` and `e2e/prepushscan_test.go:TestPrePushScanWithoutGitleaksRefusesEveryRemote`.
- `sensitive-refs check` (off at every level, [sensitive-refs.md](../sensitive-refs.md)) prints `path:line: kind`, never a value or a line, and `(path hidden)` for a path that holds a name; a `.gitleaksignore` entry for a rule of `.sensitive-refs.toml` is `COULD NOT CHECK` (exit 3), and a fork or Dependabot PR without the secret ends the workflow red, never skipped, `internal/sensitiverefs/report_test.go`, `internal/sensitiverefs/scan_test.go:TestCheck_OutputNeverHoldsValue`, `internal/sensitiverefs/scan_gitleaks_test.go:TestRealGitleaks_IgnoreFileCannotSilenceHit` and `internal/packcontract/workflowsensitiverefs_test.go`.
- With `sensitive-refs` named `on`, every forge write that carries free text is checked before a request leaves, and a hit sends no request at all (also no read after it): `forge.Open` wraps the forge in `forge.Guarded` with a `forge.Guard`; `cli.forRepo` takes the guard out of the config, asserts `*forge.GitHub` for `EnrichMemo` and only then wraps, so the memo survives, `internal/cli/sensitive_refs_guard_test.go:TestGuard_EnrichMemoSurvivesGuard`. Every `Forge` method is in exactly one of the guarded and the exempt list, `internal/forge/guard_test.go:TestGuarded_TableCoversEveryForgeMethod`; the conformance suite asserts zero requests per guarded method on both forges, `internal/forge/forgesuite` case `GuardRefusesWritesWithZeroRequests`, and its table must equal the guarded list, `internal/forge/guard_contract_test.go`.
  - Exempt: reads and writes whose only input is a number, sha, branch or option name; `API` checks every field value, a typed `@file` by its contents, `internal/forge/guard_test.go:TestGuarded_APITypedFileIsRead`. A failed load is `COULD NOT CHECK` and refuses, not remembered, `internal/cli/sensitive_refs_guard_test.go:TestGuard_FailedLoadIsNotRemembered`. The refusal holds `field:line: kind`, never a value, `internal/cli/sensitive_refs_guard_test.go:TestGuard_RefusalLeaksNoValue`; the component off changes nothing, `internal/cli/sensitive_refs_guard_test.go:TestGuard_ComponentOffChangesNothing`. Protocol comments skip the pattern check only on a `worktree:`/`anchor:` line under the worktree root or an exempt value and on a `transcript:`/`command:` line that is exactly an exempt value; names are always checked, `internal/cli/sensitive_refs_guard_test.go:TestGuard_ProtocolCommentExemptions`. `lighthouse forge`, `post-artefact` and the tick share this guard, `internal/cli/sensitive_refs_guard_test.go:TestGuard_IssueCommentPRPostArtefactRefuseHit`.
- An unreadable Codex budget skips the roborev review; only a measured `fallback` turns to Claude, `internal/roborev/agent_test.go:TestReviewAgentKeepsUnreadableAsSkip`.
- In a `version = "dev"` checkout `run.sh` builds the branch binary detached, never waits, and runs the previous binary meanwhile, `e2e/runsh_test.go:TestRunShBuildsOnceAndNeverWaits` and `e2e/runsh_test.go:TestRunShRunsThePreviousBinaryDuringTheBuild`.
- A checkout binary that stops on a key of `lighthouse.toml` it does not know (a merge of main before the rebuild) is retried once with `lighthouse` on the PATH; when that binary does not know the key either, the hook blocks and names the binary, the key and the `use-path` marker, `e2e/runsh_unknownkey_test.go:TestRunShUnknownKeyRetriesWithThePathBinary` and `e2e/runsh_unknownkey_test.go:TestRunShUnknownKeyUnknownToBothBlocks`.
- A binary of another version than the manifest still checks and notes it once per session, not COULD NOT CHECK, `internal/hook/hook_test.go:TestVersionNoticeOncePerSession`.
- Without the `lighthouse` binary a blocking hook still blocks: `run.sh` says `COULD NOT CHECK: lighthouse not on PATH` (exit 2) for
  every hook in `pack/core/hooks/blocking`, also when a tool such as `grep` is missing, and only warns for the others,
  `e2e/runsh_test.go:TestRunShMissingBinary` and `e2e/runsh_test.go:TestRunShMissingToolStillBlocksABlockingHook`.
- A commit on the default branch is still tested before it lands: `commit-test-gate pre` runs the gate for a root on
  `forge.default_branch`, because `allow-main` or `git commit && git push` in one call reaches origin before any post hook speaks; other
  roots only record HEAD. A commit in a `run_in_background` call is not recorded and says so in a notice,
  `internal/commitgate/prepost_test.go:TestPreDefaultOnTestsCommit` and
  `internal/commitgate/roots_test.go:TestPreNotesABackgroundCommit`.
- With `[test_gate] on = "pr"` a missing `origin/<default>` blocks (no merge-base is `COULD NOT CHECK`), it does not pass,
  `internal/commitgate/pr_test.go:TestPrMissingOriginRefBlocks`.
- `bash-write-check` spends its deadline per file, not per gate: a file whose first gate started gets all its gates, so a post under time
  pressure judges one whole file and the next post moves on; a per-gate check left the first file `pending` forever,
  `internal/bashwrites/post_test.go:TestDeadlineMakesProgressOverManyFiles`.
- The gates (`main-commit-gate`, `no-verify-check`, `commit-test-gate pre`, `pr-create-gate`, `workflow-push-gate`, `memory-gate`,
  `worktree-check`) carry `"onFailure": "block"`: a gate that times out or fails to start blocks, from Claude Code **2.1.295** (older
  lets the call through), `e2e/registrations_test.go:TestHookRegistrations`. Init keeps it per stand and level ([init](init.md)).
- `bash-write-check pre` has `timeout` 15 s, no `onFailure`, and a `preDeadline` of 12 s. `post` blocks with `COULD NOT CHECK` when `pre`
  left no marker and no ledger row, unless the call creates the root (`createsRoot`), `internal/bashwrites/post_test.go:TestPostBlocksWhenNoMarkerAndNoLedgerRow`.
- `check-hooks` runs `pre` before `post`; a `timed out` line names a busy machine, `internal/hookcheck/smoke_test.go:TestSmokeRunsPreBeforeBashWritePost`.
- A Stop check (`go-check`, `ty-check`) skips a checkout only when the turn provably touched no path of its domain; in doubt (no readable
  prompt timestamp, a failing git call, a path with a newline or tab) the root counts as touched. Accepted gaps: a dirty path from an
  earlier turn and a Bash write to an ignored file do not count, `internal/turnroots/turnroots_test.go:TestClassifyDoubtHasNoFiles`.
- code-language-check reads the config of the repo of the written file: without `lighthouse.toml` or `code_language` there it passes
  silently (off is a setting, not a doubt). An exempt glob, a file `init` manages and string literals are never checked; only a broken
  config or manifest is `COULD NOT CHECK`. The model-layer chain comes from the session only, never from the written file's repo,
  `internal/codelang/check_test.go:TestCheckOffWithoutTOML` and `internal/codelang/check_test.go:TestManifestWithoutPathIsCannotCheck`.
- `memory-gate` never blocks a read of an auto-memory directory (the migration must read it) and watches Bash through its own `PreToolUse
  Bash` registration scanning the write targets: `bash-write-check` cannot, because it sees only files of a repo and its `pre` never
  blocks, `internal/hooks/memorygate_test.go:TestMemoryGate`.
- `Closes #N` needs its Evidence table under every `pr_gate.issue` value: `optional` loosens only `No issue` and `Refs`,
  `internal/prbody/pr_gate_test.go:TestCheckBodyPRGate`.
- The Evidence allowlist takes a pytest `-m` expression only of letters, digits, `_`, spaces and parentheses, and `uv run --with pytest
  pytest` only in exactly that form; the narrow charset keeps `;`, `*` and command substitution out,
  `internal/evidence/fixtures_test.go:TestFixtures`.
- `architecture affected` counts `skills:` and `paths:` next to `packages:`, so a PR that only changes a file under `pack/core/skills`
  touches an area and the Docs check cannot go silently green, `internal/architecture/affected_test.go:TestAffectedSkillsAndPathsCount`.
- The `roborev-log` line is written so no finding text can close the HTML comment (`<`, `>`, `-` escaped), and a comment never exceeds
  GitHub's 65536 characters (counted in runes): only the raw `<details>` output is cut, and a log plus table that alone exceed the limit
  are refused, `internal/roborev/comment_test.go:TestLogLineEscapesHostileReason` and
  `internal/roborev/comment_test.go:TestRenderTruncatesOnlyTheRawOutput`.
- A budget check that does not start, prints no JSON or panics never stops a review round: `review-run` writes a synthetic
  `not_measurable` decision and Codex runs on, `internal/review/runner_ports_test.go:TestBudgetSeamAnswer`.
- `unblock-dependents` releases only on `completed` (an empty close reason counts as completed on GitLab) and reads, edits or reports
  only what carries the blocking label and lives in this repo (a dependent without it only gets its saved action restored). Comments come before the label, so a failed comment leaves the label and a
  restart catches it, `internal/unblock/unblock_test.go:TestNotCompletedReleasesNothing` and `internal/unblock/unblock_test.go:TestFailingCommentLeavesTheLabel`.
- `issuestate.Apply` lets `needs_action` and a `blocked_issue` or `blocked_external` label stand side by side, in either order: the block is applied at display time (`issuestate.Of` reads the pair as blocked), not at label time, and no `pending_action` marker is written any more, `internal/issuestate/label_test.go:TestSetLabelBlockKeepsNeedsAction`, `internal/issuestate/label_test.go:TestSetLabelNeedsActionKeepsBlock` and `internal/issuestate/pending_test.go:TestApplyBlockWritesNoMarker`. Only `blocked_issue` still removes `blocked_external`. The one cleanup is the `check_on` fire of the tick, which adds `needs_action` next to `blocked_external`: a new date (or none) set over it removes that prompt, `internal/issuestate/label_wait_test.go:TestLabelAfterAFireRemovesThePrompt`.
  - A legacy open `pending_action` marker stays readable: `issuestate.Restore` puts `needs_action` back only when no block label is left (an open `blocked_by` relation does not count), `unblock-dependents` restores after a release and for a dependent without the label (a rerun), and a failed restore is a summary line and a red run, `internal/issuestate/pending_test.go:TestRestoreIgnoresAnOpenRelation`, `internal/unblock/unblock_test.go:TestReleaseRestoresTheSavedAction` and `internal/unblock/unblock_test.go:TestRerunRestoresADependentWithoutTheLabel`. A `blocked_external` label can carry a date: `lighthouse state` (`issuestate/label_wait.go`) posts a `wait_date` marker (`internal/waitdate`; `wait_date_fired` records a fired `check_on`) and `state show` prints it; only a comment of a login with `admin`, `maintain` or `write` role counts, and the tick applies it (`internal/waitsweep`, see [dispatcher.md](dispatcher.md)).
- `issuestate.ClearAction` takes `needs_action` off and closes an open `pending_action` marker as done, leaving the other labels; `protocol.RenderAnswer` renders an answer to a 🤖 Question (a bare option text per sub-question) and `protocol.GrantsRights` marks an answer that grants rights, `internal/issuestate/label_test.go:TestClearActionRemovesOnlyNeedsAction` and `internal/protocol/question_test.go`.
- `lighthouse route-mark <nr> <gate>` is telemetry, not a gate: it marks only a route that runs and skips a repeat of the newest marker's
  gate; `start-issue` goes on whatever it prints. A marker without a stop makes `triage` skip the issue, so it never lands on
  `Controller`, `internal/routemark/routemark_test.go:TestRunSkipsSameGate` and
  `internal/triage/facts_test.go:TestCandidateSkipsRouteMark`.
- `issuestate.GateZero` stops only on `blocked_external` (also next to a `blocked_issue` with an open blocker) and on `blocked_issue` without an open blocker; an open blocker alone is no gate 0 stop, `triage` judges the issue and keeps it off `Controller` (unless its only open blocker is already active), `internal/issuestate/state_test.go:TestGateZero`.
- `write-issue` and `map-planned` name no label, path or field of one repo's map; they come from the taxonomy table of the repo they run
  in, and without a table or row nothing changes, `internal/packcontract/mapplanned_test.go:TestMapPlannedSkillNamesNoLabelOrPath` and
  `internal/packcontract/placefields_test.go:TestSkillsNameNoFieldOfTheDocument`.
- A `TokenError` after a failed credential fallback on GitHub also names `gh auth login`, `internal/forge/token_test.go:TestTokenErrorGitHubFallbackNamesGhLogin`.
- `lighthouse forge advisory create` never falls back to an ordinary issue: denied or unavailable it exits non-zero and prints no ID, so a finding of a public repo stays in the chat, `internal/cli/forgecmd_write_test.go:TestAdvisoryCreateDeniedFailsWithoutOutput`.
- A roborev record that cannot be written is a warning, never an error of `roborev-gate record`; a branch without `issue-<nr>-` writes none, and the record gives no `review_runs` row, `internal/roborev/record_test.go:TestRecordReviewRecordFailureIsWarning`, `internal/roborev/reviewrecord_test.go:TestNoTrajectoryNoRecord` and `internal/review/index_test.go:TestIndexRoborevNoReviewRun`.
- The heading `transcript_none` in `pack/core/headings.toml` is the line a 🤖 Teruggegeven carries when a run on a node has no transcript link; `internal/protocol/render.go` writes it (no test yet). The heading `decision_question_question` in `pack/core/headings.toml` is the question of the `question` decision point; `internal/protocol/question.go` (`AgentAnswerPrompt`) renders the resume prompt after the agent adopted the recommended options, `internal/protocol/question_test.go:TestAgentAnswerPromptNamesTheDecision`. The heading `decision_question_resume` is the question of the `resume` decision point. The heading `decision_question_permission` is the question of the `permission` decision point (#1082). The heading `decision_question_design` is the question of the `design` decision point (#1080); `triage_design_headless` and `triage_design_advice` are the lines of the triage comment at gate 4c.
- No PR body crashes `prbody`, and a `Closes #N` line is found in any text around it (fuzz in CI, see [meta](meta.md)), `internal/prbody/fuzz_test.go:FuzzCheckBody`, `FuzzClosesTargetsFindsEmbedded`.

## Where to start reading

- `internal/hook/hook.go`: the runtime, the exit codes and the stands.
- `internal/hooks/hooks.go`: the registry of every hook, then the hook you need.
- `pack/core/hooks/blocking`: which hooks may block, the list the canary tests read.

## Rejected approaches

- A model or external detector in a hook on every write: too slow, costs money, not offline (N1).
- A merge command in `lighthouse forge`: only the tick merges, deterministically (N2).
- The issue comment as the source of a spec or plan, a comment id or hash as the work-file key, and "the diff touches `docs/`" as the
  `Docs` check: see [meta](meta.md).
- A `lighthouse forge` command for what only one forge has (Projects v2, sub-issues, CI reruns): that stays `lighthouse forge api` plus
  the per-forge reference in `pack/core/skills/forge`.
- A scheduled `security-sweep`: a published result is an attack map, so the skill stays manual.
- Layer 1 of code-language-check comparing against German, French and Spanish too: four times the false alarms (96 against 23) and no
  extra Dutch caught. It compares English with Dutch only; the frequency table holds exactly those two columns.
- Keeping the hooks in bash with `python3 x.py` swapped for `lighthouse lib x`, or porting only the thin hooks: the heavy gates stay in
  bash, which is the Git Bash problem on Windows, and two languages need two test suites. Every core hook is Go behind `lighthouse hook
  <name>`.
- Triggering the roborev review from the PR (a self-hosted runner or `lighthouse tick`): a runner on a public repo runs fork code on the
  owner's machine, and either way the review lands in a cold second session after CI already ran. It runs in `write-pr` before the PR
  opens.
- Letting `write-pr` add missing map items to every PR, or `write-issue` open its own PR per issue: parallel runs add the same item
  (conflicts, extra fix-pr runs) and a PR gets changes that do not belong to it. The scheduled `map-planned` job adds them in one PR. A
  planned step carries place, `label` and `what` only: the issue rarely has `how`, `when` or `without`, so the job would invent them.
- Installing the pre-push secret scan through `core.hooksPath` or a hook manager (lefthook, pre-commit): `core.hooksPath` is local config
  and absent from a clone, and entire writes its hook in `.git/hooks`, which would stop counting. `init` writes an idempotent block at
  the top of `.git/hooks/pre-push`; with `core.hooksPath` set it writes none and says `COULD NOT CHECK`.
- Keeping the work file in the lighthouse data directory, outside the repo: a controller devcontainer mounts that directory mostly
  read-only and a path outside the repo breaks `gitpath` and the pusher.
- Running Evidence rows through `deadline.RunCapture`: it writes to a temp file without a cap, so `cat /dev/zero` fills the disk until
  the timeout. `internal/evidence` has its own runner (4 MiB, deadline, process group killed):
  `internal/evidence/run_test.go:TestRunRowOutputCapped`.

## Known pitfalls

- A run directory with an unknown session or corrupt checkpoint keeps the tick red: `handoverRunLogs`
  keeps the file and reports once per tick; a bad line leaves `level-log.<n>.unreadable`. Fix the
  cause or delete `<state>/runs/<session>` (or its `.checkpoint`).
- `test-weakening-check` counts from the reflog: parallel Bash calls in one repo and session can
  count each other's commits, `--amend` counts the content again, and a run on another node writes
  to that node's run directory, which this node's tick does not read.
- `memory-gate` is not in `pack/core/hooks/blocking` on purpose: with an older binary it falls away
  silently instead of blocking every write; `autoMemoryEnabled: false` from `init` comes first.
- The gitpath guard checks one import per file: a second raw git-path read in a file that imports
  `internal/gitpath` passes it. `internal/levellog` is allowlisted: it cleans `--git-common-dir`
  itself, so the hash key of the existing logbooks stays put.
- A gate's output goes to a temp file, never a pipe: `exec.Cmd.Wait` on a pipe waits for every grandchild: `internal/deadline/deadline_test.go:TestRunCaptureDoesNotWaitForAGrandchild`.
- `mergeable: null` from GitHub (still computing) reads as `UNKNOWN`, never `CONFLICTING`: `internal/forge/pr_test.go:TestMergeable`.
- gitleaks exits 0 on `fatal: Invalid revision range`, so the secret-scan workflow checks every
  endpoint itself (`git cat-file -e`) and falls back to `origin/<default>..<after>`, never to an
  empty range, `internal/packcontract/workflowsecretscan_test.go:TestSecretScanWorkflowPushRangeFallsBack`.
