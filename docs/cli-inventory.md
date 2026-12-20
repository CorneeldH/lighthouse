# CLI inventory

Generated from the cobra tree by `TestCLIInventory`; do not edit by hand. Each command is held against the agent checklist. The conventions are in [the product architecture](architecture/product.md).

## Known deviations

- `COULD NOT CHECK` exits 3 everywhere, except that `checkpoint-scan` keeps exit 2 for a usage error (printed with a `COULD NOT CHECK` line, because its hook reads 1 as findings) and for limit outcomes, which print no such line: BLOCKED (volume or remote rule), an abort at the memory ceiling and a chunk whose `git push` failed → #993.
- `pr-body-gate` exits 64 for a usage error, the scan gates exit 0 or 10 and `triage` exits 2 for a panic: each follows the contract of its caller, so it stays.
- Cobra usage errors (an unknown flag, a wrong number of arguments) exit 1, not 2, in every command that does not catch them itself → #994.

## Points that cannot be tested

- Errors on stderr that name the next step: each message needs a judgement, so no machine check applies.
- Stable fields: deferred to the command family issues that pin golden JSON.

## Rejected points

- An open pipe without data: a harness that keeps stdin open and writes nothing blocks the command. That cannot be told apart from a slow writer without a timeout.

## Commands

| command | hidden | json | example | exit | stdin |
|---|---|---|---|---|---|
| `agent-audit` | no | → #988 | → #991 | yes | none |
| `architecture` | yes | group | group | group | group |
| `architecture affected` | no | → #988 | → #991 | yes | none |
| `architecture check` | no | → #988 | → #991 | yes | none |
| `architecture closes` | no | → #988 | → #991 | yes | payload |
| `architecture generate` | no | it writes the generated blocks into the architecture docs; the files are the result | → #991 | yes | none |
| `ask` | no | it posts one comment and prints its URL, or with --dry-run the question for a person to read | → #991 | → #992 | none |
| `board-start` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | → #992 | none |
| `brake` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `brake faults` | no | flag | yes | yes | none |
| `brake seen` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | the exit codes are in the help of the parent command | none |
| `channel` | no | it prints one word, release or dev, that a script reads as is | → #991 | → #992 | none |
| `check-hooks` | no | → #988 | → #991 | yes | none |
| `check-instructions` | no | → #988 | → #991 | yes | none |
| `checkpoint-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `checkpoint-scan entire-remote` | no | plumbing of the pre-push hook: it prints the lines the hook script reads | → #991 | → #992 | none |
| `checkpoint-scan push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | → #991 | → #992 | none |
| `checkpoint-scan remote-exclusion` | no | plumbing of the pre-push hook: it prints the lines the hook script reads | → #991 | → #992 | none |
| `checkpoint-scan run-bounded` | no | it runs another command and passes its output through | → #991 | → #992 | none |
| `checkpoint-scan scan` | no | a step of the git pre-push hook: git shows its output to the person who pushes | → #991 | → #992 | none |
| `cleanup` | no | flag | yes | yes | none |
| `codex-usage` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `codex-usage budget` | no | default | → #991 | → #992 | none |
| `codex-usage read` | no | default | → #991 | → #992 | none |
| `compare-reviewers` | yes | → #989 | → #991 | → #992 | none |
| `complexity` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `complexity check` | no | → #988 | → #991 | → #992 | none |
| `complexity roots` | no | it prints one Node root per line for the script that installs them | → #991 | → #992 | none |
| `complexity show` | no | → #988 | → #991 | → #992 | none |
| `complexity tighten` | no | it writes the baseline file; the file is the result | → #991 | → #992 | none |
| `config` | no | flag | yes | yes | none |
| `design-metrics` | no | group | group | group | group |
| `design-metrics measure` | no | → #989 | yes | yes | none |
| `design-metrics report` | no | → #989 | yes | yes | none |
| `direction` | no | group | group | group | group |
| `direction check` | no | → #988 | → #991 | yes | none |
| `direction refs` | no | → #988 | → #991 | yes | none |
| `evidence` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `evidence check` | no | → #988 | → #991 | → #992 | none |
| `evidence publish` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | → #992 | none |
| `evidence run` | no | → #988 | → #991 | → #992 | none |
| `forge` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge advisory` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge advisory create` | no | flag | → #991 | → #992 | none |
| `forge api` | no | it prints the response body of the forge API unchanged, which is JSON when the forge answers JSON | → #991 | → #992 | none |
| `forge issue` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge issue block` | no | flag | → #991 | → #992 | none |
| `forge issue blockers` | no | default | → #991 | → #992 | none |
| `forge issue blocking` | no | default | → #991 | → #992 | none |
| `forge issue changes` | no | default | → #991 | → #992 | none |
| `forge issue close` | no | flag | → #991 | → #992 | none |
| `forge issue comment` | no | flag | → #991 | → #992 | none |
| `forge issue create` | no | flag | → #991 | → #992 | none |
| `forge issue edit` | no | flag | → #991 | → #992 | none |
| `forge issue list` | no | default | → #991 | → #992 | none |
| `forge issue reopen` | no | flag | → #991 | → #992 | none |
| `forge issue search` | no | default | → #991 | → #992 | none |
| `forge issue status` | no | default | → #991 | → #992 | none |
| `forge issue view` | no | default | → #991 | → #992 | none |
| `forge label` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge label create` | no | flag | → #991 | → #992 | none |
| `forge label list` | no | default | → #991 | → #992 | none |
| `forge milestone` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge milestone create` | no | flag | → #991 | → #992 | none |
| `forge milestone edit` | no | flag | → #991 | → #992 | none |
| `forge milestone list` | no | default | → #991 | → #992 | none |
| `forge milestone view` | no | default | → #991 | → #992 | none |
| `forge pr` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `forge pr checks` | no | default | → #991 | → #992 | none |
| `forge pr comment` | no | flag | → #991 | → #992 | none |
| `forge pr create` | no | flag | → #991 | → #992 | none |
| `forge pr list` | no | default | → #991 | → #992 | none |
| `forge pr view` | no | default | → #991 | → #992 | none |
| `forge visibility` | no | flag | → #991 | → #992 | none |
| `gate` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `gate go` | no | it passes the output of the command it runs through unchanged | → #991 | → #992 | passthrough |
| `gate node` | no | it passes the output of the npm scripts it runs through unchanged | → #991 | → #992 | passthrough |
| `gather` | no | default | → #991 | → #992 | none |
| `handle-return` | no | it posts one comment and prints its URL | → #991 | → #992 | none |
| `headings` | no | it prints one heading line for a skill to write as is | → #991 | → #992 | none |
| `history` | no | default | → #991 | yes | none |
| `hook` | no | the output follows the hook contract of the harness, not a report | yes | hook contract: exit 2 blocks, see CLAUDE.md | payload |
| `hub` | no | group | group | group | group |
| `hub send` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | yes | none |
| `imports` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `imports check` | no | → #988 | → #991 | → #992 | none |
| `init` | no | it writes files into the repository and shows a diff for a person to approve | yes | yes | prompt |
| `labels` | no | group | group | group | group |
| `labels migrate` | no | it renames labels on the forge and rewrites config files after a confirmation | yes | yes | prompt |
| `level` | no | flag | yes | yes | none |
| `level log` | no | flag | yes | yes | none |
| `lint` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | → #992 | none |
| `lint check` | no | → #988 | → #991 | → #992 | none |
| `map` | no | group | group | group | group |
| `map check` | no | → #988 | → #991 | yes | none |
| `map generate` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | yes | none |
| `measure-fix-pr-kpi` | no | → #989 | → #991 | → #992 | none |
| `measure-recovery` | no | it stores the measurement in lighthouse.db and prints only the traits it could not record | → #991 | yes | none |
| `measure-start-issue-kpi` | no | → #989 | → #991 | → #992 | none |
| `memory` | no | group | group | group | group |
| `memory scan` | no | format | → #991 | → #992 | none |
| `pause` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | → #992 | none |
| `pins` | no | group | group | group | group |
| `pins check` | no | flag | yes | yes | none |
| `pins lane` | no | it writes issues and draft PRs on the forge; they are the result | → #991 | yes | none |
| `plan-review-record` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `plan-review-record accept-open` | no | it rewrites the round file in the attempt directory; the file is the result | → #991 | the exit codes are in the help of the parent command | none |
| `plan-review-record pr-open-points` | no | it prints markdown blocks for the PR body | → #991 | the exit codes are in the help of the parent command | none |
| `plan-review-record start` | no | it prints the path of the attempt directory it reserved, for the next step to use | → #991 | the exit codes are in the help of the parent command | none |
| `plan-review-record write` | no | it writes JSON files to the data directory; the files are the result | → #991 | the exit codes are in the help of the parent command | none |
| `post-artefact` | no | it posts comments on the issue; the comments are the result | → #991 | yes | none |
| `post-artefact fetch` | no | it writes the work file; the file is the result | → #991 | yes | none |
| `pr-body-gate` | no | the output follows the contract of pr-create-gate, which reads the exit code | yes | yes | payload |
| `priorities` | no | flag | yes | yes | none |
| `priorities set-rank` | no | flag | yes | yes | none |
| `protocol` | no | group | group | group | group |
| `protocol parse-header` | no | default | yes | yes | payload |
| `protocol robot` | no | it prints one fixed line, the robot that opens a protocol comment | → #991 | → #992 | none |
| `push-workflows` | no | a step of a controller run that tick starts; it pushes and posts on the forge | → #991 | → #992 | none |
| `questions` | no | flag | yes | yes | none |
| `red-cause` | no | default | → #991 | → #992 | none |
| `releases` | no | default | → #991 | → #992 | none |
| `report` | no | → #989 | → #991 | yes | none |
| `returned` | no | flag | yes | yes | none |
| `review-index` | no | it writes the index into lighthouse.db and prints a one-line summary | → #991 | → #992 | none |
| `review-pair` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `review-pair blind` | no | it prints the blind A/B table for the reviewing session to read | → #991 | the exit codes are in the help of the parent command | none |
| `review-pair merge` | no | it writes round-1.json with its sidecars and prints the unblinded table for the session to read | → #991 | the exit codes are in the help of the parent command | none |
| `review-run` | no | it writes the JSON result of the round to OUT | → #991 | yes | none |
| `roborev-comment` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `roborev-comment render` | no | it prints a markdown comment for the PR | → #991 | the exit codes are in the help of the parent command | none |
| `roborev-gate` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `roborev-gate body-line` | no | it prints one line for the PR body | → #991 | the exit codes are in the help of the parent command | none |
| `roborev-gate classify` | no | default | → #991 | the exit codes are in the help of the parent command | none |
| `roborev-gate fixed` | no | default | → #991 | the exit codes are in the help of the parent command | none |
| `roborev-gate gate` | no | default | → #991 | the exit codes are in the help of the parent command | none |
| `roborev-gate record` | no | it writes the state file of the review; the file is the result | → #991 | the exit codes are in the help of the parent command | none |
| `route-mark` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | → #992 | none |
| `run` | no | → #990 | yes | → #992 | none |
| `runs` | no | flag | yes | yes | none |
| `scheduled` | no | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `scheduled failures` | no | flag | yes | yes | none |
| `scheduled seen` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | the exit codes are in the help of the parent command | none |
| `secret-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `secret-scan pre-push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | payload |
| `self-update` | no | it replaces the binary and prints one line per step | → #991 | → #992 | none |
| `serve` | no | it runs the server, whose endpoints serve the JSON | → #991 | → #992 | none |
| `state` | no | group | group | group | group |
| `state label` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | the exit codes are in the help of the parent command | none |
| `state return` | no | it writes files or forge state and prints one confirmation line; the exit code is the result | → #991 | the exit codes are in the help of the parent command | none |
| `state show` | no | → #990 | → #991 | the exit codes are in the help of the parent command | none |
| `telemetry` | no | group | group | group | group |
| `telemetry collect` | no | it writes to lighthouse.db and prints one line per transcript it skipped | → #991 | yes | none |
| `telemetry components` | no | default | → #991 | yes | none |
| `telemetry coverage` | no | default | → #991 | yes | none |
| `telemetry timeline` | no | default | → #991 | yes | none |
| `telemetry trajectories` | no | default | → #991 | yes | none |
| `tick` | no | → #990 | → #991 | → #992 | none |
| `trajectory` | no | → #989 | → #991 | yes | none |
| `triage` | no | → #990 | yes | → #992 | none |
| `turn-roots` | no | it prints one checkout per line for the Stop hook that reads it | yes | yes | payload |
| `unblock-dependents` | no | it writes comments and labels and prints a summary that also goes to $GITHUB_STEP_SUMMARY | → #991 | → #992 | none |
| `uninstall` | no | it removes files from the repository after a confirmation | yes | yes | prompt |
| `usage` | no | group | group | group | group |
| `usage alarm` | no | it prints the alarm line the shell guard reads, or nothing | → #991 | → #992 | none |
| `usage codex` | no | default | → #991 | the exit codes are in the help of the parent command | none |
| `usage refresh` | no | it prints one outcome line; the cache and the alarm file are the result | → #991 | the exit codes are in the help of the parent command | none |
| `usage report` | no | default | → #991 | the exit codes are in the help of the parent command | none |
| `usage tick` | no | it prints one outcome line; the cache and the alarm file are the result | → #991 | the exit codes are in the help of the parent command | none |
| `version` | no | it prints the version line and the line of the embedded UI | → #991 | → #992 | none |
| `version compare` | no | it prints -1, 0 or 1, a value a script reads as is | → #991 | → #992 | none |
| `vuln-scan` | yes | a parent command: without a subcommand it only reports a usage error | a parent command: the examples belong to its subcommands | yes | none |
| `vuln-scan pre-push` | no | a step of the git pre-push hook: git shows its output to the person who pushes | yes | yes | payload |
| `vuln-scan range` | no | a CI step: the job reads the exit code and the report is for the log | → #991 | the exit codes are in the help of the parent command | none |
| `worktree-audit` | no | → #989 | → #991 | yes | none |
