# Architecture

Lighthouse is one Go binary, `lighthouse`, that carries its packs inside it. `lighthouse init`
copies a pack's skills, hooks, workflows and a managed block of `AGENTS.md` into a repository and
records them in a manifest, so that `init --upgrade` and `uninstall` know what is lighthouse's.
In that repository the agent harness runs the hooks through `.claude/hooks/lighthouse/run.sh`,
which calls `lighthouse hook <name>`: every gate is Go code in the binary, and the skills call
deterministic `lighthouse` subcommands instead of shell. On a host that runs the controller,
`lighthouse tick` runs on a timer and decides per served repo which issue runs and scheduled runs
to start, resume, merge or give back, within the usage brake, while `lighthouse serve` shows the
same state in a single-page app; both share one SQLite database. Start from the table below and
zoom in to the doc of the area you work in. The domain terms (run, workplace, stand, brake, …)
are defined once in the [glossary](../woordenlijst.md).

<!-- lighthouse:begin architecture -->
| Area | Summary |
|---|---|
| [core](core.md) | The hooks, gates and chain skills of pack/core that hold an unattended run to the rules in every repo. |
| [dispatcher](dispatcher.md) | The tick: gathers, decides and applies runs per repo, in workplaces, within the brake, and merges deterministically. |
| [init](init.md) | lighthouse init and --upgrade: installs the packs into a repo against a manifest, and uninstall takes them out again. |
| [meta](meta.md) | This repo as a fast loop for agents: CI and its domains, the dogfood checks, test helpers and docs for contributors. |
| [packs](packs.md) | The language packs (Go, Python, Shell, Node, PowerShell, Expo) and their gates: lint, imports, complexity, tests. |
| [product](product.md) | The lighthouse binary and its command line, self-update, releases, the website and the documentation for users. |
| [questions](questions.md) | Measures how often the recommended choice of a question wins, and holds the decision right per question kind. |
| [server](server.md) | lighthouse serve: the HTTP API over SQLite and the forge, and the embedded SPA that shows the Inbox, runs and usage. |
| [settings](settings.md) | Shows and changes the settings of a repo in serve and the CLI: every repo value becomes a commit on one settings PR. |
| [usage](usage.md) | Measures the subscription usage windows, writes the one alarm, and has the usage-gate wrap sessions up in time. |

```mermaid
graph LR
  core
  dispatcher
  init
  meta
  packs
  product
  questions
  server
  settings
  usage
  core --> dispatcher
  core --> init
  core --> product
  core --> server
  core --> usage
  dispatcher --> core
  dispatcher --> init
  dispatcher --> meta
  dispatcher --> packs
  dispatcher --> product
  dispatcher --> questions
  dispatcher --> server
  dispatcher --> usage
  init --> core
  init --> dispatcher
  init --> meta
  init --> product
  meta --> core
  meta --> dispatcher
  meta --> init
  packs --> init
  product --> core
  product --> dispatcher
  product --> init
  product --> meta
  product --> packs
  product --> questions
  product --> server
  product --> settings
  product --> usage
  questions --> core
  questions --> dispatcher
  server --> core
  server --> dispatcher
  server --> init
  server --> product
  server --> settings
  server --> usage
  settings --> core
  settings --> dispatcher
  settings --> init
  settings --> meta
  settings --> product
  settings --> usage
  usage --> core
  usage --> init
```
<!-- lighthouse:end architecture -->

What is in the binary, what only this repo has and what is on its way in is in [factory.md](factory.md).

Which boundaries still hold when a run uses Codex instead of Claude Code is in [harness-matrix.md](harness-matrix.md).
