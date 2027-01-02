# CLI inventory

Generated from the cobra tree by `TestCLIInventory`; do not edit by hand. Each command is held against the agent checklist. The conventions are in [the product architecture](architecture/product.md).

## Known deviations

- `COULD NOT CHECK` exits 3 everywhere, except that `checkpoint-scan` keeps exit 2 for a usage error (printed with a `COULD NOT CHECK` line, because its hook reads 1 as findings) and for limit outcomes, which print no such line: BLOCKED (volume or remote rule), an abort at the memory ceiling and a chunk whose `git push` failed → #993.
- `pr-body-gate` exits 64 for a usage error, the scan gates exit 0 or 10 and `triage` exits 2 for a panic: each follows the contract of its caller, so it stays.
- Cobra usage errors (an unknown flag, a wrong number of arguments) exit 2 in every command except `hook` (the harness reads 2 as a block) and `route-mark` (own flag parser, where 2 already means a config or token error); `board-start` and `pr-body-gate` have their own parser.

## Points that cannot be tested

- Errors on stderr that name the next step: each message needs a judgement, so no machine check applies.
- Stable fields: deferred to the command family issues that pin golden JSON.

## Rejected points

- An open pipe without data: a harness that keeps stdin open and writes nothing blocks the command. That cannot be told apart from a slow writer without a timeout.

## Commands

| command | hidden | json | example | exit | stdin |
|---|---|---|---|---|---|
| `agent-audit` | no | flag | yes | yes | none |
| `architecture` | no | group | group | group | group |
| `architecture affected` | no | flag | yes | yes | none |
| `architecture check` | no | flag | yes | yes | none |
| `architecture closes` | no | flag | yes | yes | payload |
| `architecture generate` | no | it writes the generated blocks into the architecture docs; the files are the result | yes | yes | none |
| `ask` | no | it posts one comment and prints its URL, or with --dry-run the question for a person to read | yes | yes | none |
| `backlog` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `backlog judge` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `backlog suggestions` | no | flag | yes | yes | none |
| `board-start` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `brake` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `brake faults` | no | flag | yes | yes | none |
| `brake seen` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `channel` | no | it prints one word, release or dev, that a script reads as is | yes | yes | none |
| `check-hooks` | no | flag | yes | yes | none |
| `check-instructions` | no | flag | yes | yes | none |
| `checkpoint-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `checkpoint-scan entire-remote` | no | plumbing of the pre-push hook: it prints the lines the hook script reads | yes | yes | none |
| `checkpoint-scan push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | none |
| `checkpoint-scan remote-exclusion` | no | plumbing of the pre-push hook: it prints the lines the hook script reads | yes | yes | none |
| `checkpoint-scan run-bounded` | no | it runs another command and passes its output through | yes | yes | none |
| `checkpoint-scan scan` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | none |
| `cleanup` | no | flag | yes | yes | none |
| `coconut-audit` | no | flag | yes | yes | none |
| `codex-usage` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `codex-usage budget` | no | default | yes | yes | none |
| `codex-usage read` | no | default | yes | yes | none |
| `compare-reviewers` | yes | flag | yes | yes | none |
| `complexity` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `complexity check` | no | flag | yes | yes | none |
| `complexity roots` | no | it prints one Node root per line for the script that installs them | yes | yes | none |
| `complexity show` | no | flag | yes | yes | none |
| `complexity tighten` | no | it writes the baseline file; the file is the result | yes | yes | none |
| `config` | no | flag | yes | yes | none |
| `config discard` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `config pr` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `config set` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `contradictions` | no | flag | yes | yes | none |
| `design-metrics` | no | group | group | group | group |
| `design-metrics measure` | no | flag | yes | yes | none |
| `design-metrics report` | no | flag | yes | yes | none |
| `direction` | no | group | group | group | group |
| `direction check` | no | flag | yes | yes | none |
| `direction refs` | no | flag | yes | yes | none |
| `direction show` | no | flag | yes | yes | none |
| `evidence` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `evidence check` | no | flag | yes | yes | none |
| `evidence publish` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `evidence run` | no | flag | yes | yes | none |
| `forge` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge advisory` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge advisory create` | no | flag | yes | yes | none |
| `forge api` | no | it prints the response body of the forge API unchanged, which is JSON when the forge answers JSON | yes | yes | none |
| `forge issue` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge issue block` | no | flag | yes | yes | none |
| `forge issue blockers` | no | default | yes | yes | none |
| `forge issue blocking` | no | default | yes | yes | none |
| `forge issue changes` | no | default | yes | yes | none |
| `forge issue close` | no | flag | yes | yes | none |
| `forge issue comment` | no | flag | yes | yes | none |
| `forge issue create` | no | flag | yes | yes | none |
| `forge issue edit` | no | flag | yes | yes | none |
| `forge issue list` | no | default | yes | yes | none |
| `forge issue reopen` | no | flag | yes | yes | none |
| `forge issue search` | no | default | yes | yes | none |
| `forge issue status` | no | default | yes | yes | none |
| `forge issue view` | no | default | yes | yes | none |
| `forge label` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge label create` | no | flag | yes | yes | none |
| `forge label list` | no | default | yes | yes | none |
| `forge milestone` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge milestone create` | no | flag | yes | yes | none |
| `forge milestone edit` | no | flag | yes | yes | none |
| `forge milestone list` | no | default | yes | yes | none |
| `forge milestone view` | no | default | yes | yes | none |
| `forge pr` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `forge pr checks` | no | default | yes | yes | none |
| `forge pr comment` | no | flag | yes | yes | none |
| `forge pr create` | no | flag | yes | yes | none |
| `forge pr list` | no | default | yes | yes | none |
| `forge pr view` | no | default | yes | yes | none |
| `forge visibility` | no | flag | yes | yes | none |
| `gate` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `gate go` | no | it passes the output of the command it runs through unchanged | yes | yes | passthrough |
| `gate node` | no | it passes the output of the npm scripts it runs through unchanged | yes | yes | passthrough |
| `gather` | no | default | yes | yes | none |
| `handle-return` | no | it posts one comment and prints its URL | yes | yes | none |
| `headings` | no | it prints one heading line for a skill to write as is | yes | yes | none |
| `history` | no | default | yes | yes | none |
| `hook` | no | the output follows the hook contract of the harness, not a report | yes | hook contract: exit 2 blocks, see CLAUDE.md | payload |
| `hub` | no | group | group | group | group |
| `hub send` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `imports` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `imports baseline` | no | flag | yes | yes | none |
| `imports check` | no | flag | yes | yes | none |
| `inbox` | no | flag | yes | yes | none |
| `init` | no | it writes files into the repository and shows a diff for a person to approve | yes | yes | prompt |
| `labels` | no | group | group | group | group |
| `labels migrate` | no | it renames labels on the forge and rewrites config files after a confirmation | yes | yes | prompt |
| `level` | no | flag | yes | yes | none |
| `level log` | no | flag | yes | yes | none |
| `lint` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `lint check` | no | flag | yes | yes | none |
| `map` | no | group | group | group | group |
| `map check` | no | flag | yes | yes | none |
| `map generate` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `measure-fix-pr-kpi` | no | flag | yes | yes | none |
| `measure-recovery` | no | it stores the measurement in lighthouse.db and prints only the traits it could not record | yes | yes | none |
| `measure-start-issue-kpi` | no | flag | yes | yes | none |
| `memory` | no | group | group | group | group |
| `memory scan` | no | format | yes | yes | none |
| `pause` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `pins` | no | group | group | group | group |
| `pins check` | no | flag | yes | yes | none |
| `pins lane` | no | it writes issues and draft PRs on the forge; they are the result | yes | yes | none |
| `plan-review-record` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `plan-review-record accept-open` | no | it rewrites the round file in the attempt directory; the file is the result | yes | the exit codes are in the help of the parent command | none |
| `plan-review-record pr-open-points` | no | it prints markdown blocks for the PR body | yes | the exit codes are in the help of the parent command | none |
| `plan-review-record start` | no | it prints the path of the attempt directory it reserved, for the next step to use | yes | the exit codes are in the help of the parent command | none |
| `plan-review-record write` | no | it writes JSON files to the data directory; the files are the result | yes | the exit codes are in the help of the parent command | none |
| `post-artefact` | no | it posts comments on the issue; the comments are the result | yes | yes | none |
| `post-artefact fetch` | no | it writes the work file; the file is the result | yes | yes | none |
| `pr-body-gate` | no | the output follows the contract of pr-create-gate, which reads the exit code | yes | yes | payload |
| `priorities` | no | flag | yes | yes | none |
| `priorities set-rank` | no | flag | yes | yes | none |
| `protocol` | no | group | group | group | group |
| `protocol parse-header` | no | default | yes | yes | payload |
| `protocol robot` | no | it prints one fixed line, the robot that opens a protocol comment | yes | yes | none |
| `push-workflows` | no | a step of a controller run that tick starts; it pushes and posts on the forge | yes | yes | none |
| `questions` | no | flag | yes | yes | none |
| `questions measure` | no | it prints counts per kind and outcome as plain text; the verdict is a word per kind; --write-scores writes only controller questions | yes | yes | none |
| `questions rights` | no | it prints one `<kind> ask\|self` line per kind; the line is the structure | yes | yes | none |
| `red-cause` | no | default | yes | yes | none |
| `releases` | no | default | yes | yes | none |
| `report` | no | flag | yes | yes | none |
| `returned` | no | flag | yes | yes | none |
| `review-index` | no | it writes the index into lighthouse.db and prints a one-line summary | yes | yes | none |
| `review-pair` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `review-pair blind` | no | it prints the blind A/B table for the reviewing session to read | yes | the exit codes are in the help of the parent command | none |
| `review-pair merge` | no | it writes round-1.json with its sidecars and prints the unblinded table for the session to read | yes | the exit codes are in the help of the parent command | none |
| `review-run` | no | it writes the JSON result of the round to OUT | yes | yes | none |
| `roborev-comment` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `roborev-comment render` | no | it prints a markdown comment for the PR | yes | the exit codes are in the help of the parent command | none |
| `roborev-gate` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `roborev-gate body-line` | no | it prints one line for the PR body | yes | the exit codes are in the help of the parent command | none |
| `roborev-gate classify` | no | default | yes | the exit codes are in the help of the parent command | none |
| `roborev-gate fixed` | no | default | yes | the exit codes are in the help of the parent command | none |
| `roborev-gate gate` | no | default | yes | the exit codes are in the help of the parent command | none |
| `roborev-gate record` | no | it writes the state file of the review; the file is the result | yes | the exit codes are in the help of the parent command | none |
| `route-mark` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | yes | none |
| `run` | no | flag | yes | yes | none |
| `runs` | no | flag | yes | yes | none |
| `scheduled` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `scheduled failures` | no | flag | yes | yes | none |
| `scheduled seen` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `secret-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `secret-scan pre-push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | payload |
| `self-update` | no | it replaces the binary and prints one line per step | yes | yes | none |
| `sensitive-refs` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `sensitive-refs check` | no | a gate: the caller reads the exit code, the lines are for a human | yes | yes | none |
| `serve` | no | it runs the server, whose endpoints serve the JSON | yes | yes | none |
| `state` | no | group | group | group | group |
| `state answer` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state controller` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state done` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state label` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state restore` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state return` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | yes | the exit codes are in the help of the parent command | none |
| `state show` | no | flag | yes | the exit codes are in the help of the parent command | none |
| `steer` | no | flag | yes | yes | none |
| `telemetry` | no | group | group | group | group |
| `telemetry clocks` | no | group | group | group | group |
| `telemetry clocks collect` | no | it writes to lighthouse.db and prints one summary line; a skipped issue is a line on stderr | yes | yes | none |
| `telemetry collect` | no | it writes to lighthouse.db and prints one line per transcript it skipped | yes | yes | none |
| `telemetry compare` | no | flag | yes | yes | none |
| `telemetry components` | no | default | yes | yes | none |
| `telemetry coverage` | no | default | yes | yes | none |
| `telemetry mutation` | no | flag | yes | yes | none |
| `telemetry recovery` | no | group | group | group | group |
| `telemetry recovery label` | no | an interactive session: a human judges each PR at a terminal | yes | yes | prompt |
| `telemetry recovery report` | no | flag | yes | yes | none |
| `telemetry recovery sample` | no | it stores the sample in lighthouse.db and prints one line of counts | yes | yes | none |
| `telemetry scope` | no | flag | yes | yes | none |
| `telemetry timeline` | no | default | yes | yes | none |
| `telemetry trajectories` | no | default | yes | yes | none |
| `tick` | no | flag | yes | yes | none |
| `trajectory` | no | flag | yes | yes | none |
| `triage` | no | flag | yes | yes | none |
| `turn-roots` | no | it prints one checkout per line for the Stop hook that reads it | yes | yes | payload |
| `unblock-dependents` | no | it writes comments and labels and prints a summary that also goes to $GITHUB_STEP_SUMMARY | yes | yes | none |
| `uninstall` | no | it removes files from the repository after a confirmation | yes | yes | prompt |
| `usage` | no | group | group | group | group |
| `usage alarm` | no | it prints the alarm line the shell guard reads, or nothing | yes | yes | none |
| `usage codex` | no | default | yes | the exit codes are in the help of the parent command | none |
| `usage refresh` | no | it prints one outcome line; the cache and the alarm file are the result | yes | the exit codes are in the help of the parent command | none |
| `usage report` | no | default | yes | the exit codes are in the help of the parent command | none |
| `usage tick` | no | it prints one outcome line; the cache and the alarm file are the result | yes | the exit codes are in the help of the parent command | none |
| `version` | no | it prints the version line and the line of the embedded UI | yes | yes | none |
| `version compare` | no | it prints -1, 0 or 1, a value a script reads as is | yes | yes | none |
| `vuln-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `vuln-scan pre-push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | payload |
| `vuln-scan range` | no | a CI step: the job reads the exit code and the report is for the log | yes | the exit codes are in the help of the parent command | none |
| `worktree-audit` | no | flag | yes | yes | none |
