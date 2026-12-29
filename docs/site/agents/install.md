# Install lighthouse: a guide for agents

You are a coding agent. The user asked you to install lighthouse in the repository you are working
in. Follow this guide from top to bottom. You need no other page.

## What this is

Lighthouse installs a working agreement for coding agents into a git repository: skills, agents,
hooks and rules, from one binary called `lighthouse`. Its command `lighthouse init` shows a diff of
every file it would write and writes nothing until it is approved. The official copy of this guide
is <https://corneeldh.github.io/lighthouse/agents/install.md>. The binaries come from
<https://github.com/CorneeldH/lighthouse/releases>. Download nothing from anywhere else.

## Ground rules

- Explain each step to the user before you run it.
- Install, download or write nothing without an explicit yes from the user. No answer means stop.
- Never use `sudo`. Everything goes into the user's own account: the binary into `~/.local/bin`.
- Use only the subcommands and flags that `lighthouse --help` and `lighthouse init --help` show.
  This guide can be newer than the release you install. If a flag from this guide is missing
  there, stop and tell the user which one. One exception: `history` missing from
  `lighthouse --help` skips [History](#history), see there.
- Change `AGENTS.md` and `CLAUDE.md` only through the diff of `lighthouse init` that the user
  approved. Never edit them by hand, with one exception: the line `@AGENTS.md` in `CLAUDE.md`,
  after a yes (see [Run lighthouse init](#run-lighthouse-init)).

## Asking the user

Every choice below is a question with options, and one option is the recommended answer.

- In Claude Code, ask with the `AskUserQuestion` tool. Put the recommended answer first and add
  "(Recommended)" to its label.
- Without a question tool, ask in text as a numbered list, with the recommended answer first and
  marked as recommended.
- Ask one choice at a time. Wait for the answer before you go on.

## Look first

Read, do not change, and do not ask yet. Find out:

1. The OS and architecture: `uname -sm` (on Windows, see [Install the binary](#install-the-binary)).
2. Whether `lighthouse` is on the `PATH`, and which version: `command -v lighthouse` and
   `lighthouse version`.
3. Whether this is a git repository with an `origin` on GitHub: `git remote get-url origin`. If
   it is not a git repository, stop: `init` needs one. Tell the user, and do not run `git init`
   yourself.
4. Whether lighthouse is already installed here: does `lighthouse.toml` or
   `.lighthouse/manifest.toml` exist? If `.lighthouse/manifest.toml` exists, stop. Tell the user
   lighthouse is already installed; updating it is outside this guide.
5. Which requirements are on this machine. Only note them: which ones the repository needs depends
   on the level and the packages, and the dry run says that as `missing dependency: …` lines
   (choice 5). Check each tool with `command -v <tool>`, `tomllib` (only for the `python` package) with
   `python3 -I -c 'import tomllib'`, `PSScriptAnalyzer` (only for the `powershell` package) with
   `pwsh -NoProfile -NonInteractive -Command "if (-not (Get-Module -ListAvailable PSScriptAnalyzer)) { exit 1 }"`, and `superpowers` in
   `~/.claude/plugins/installed_plugins.json`.
6. Which languages the repository uses (`git ls-files`): this decides which packages `init` picks.

| Tool | Package | Without it |
|---|---|---|
| `python3`, `tomllib` (Python 3.11+) | python | `ty-gate`, `gate_python` and `python-standard` cannot run. The other packages need no Python. |
| `git` | core, expo, go, powershell, shell | Nothing works. |
| `gitleaks` | core | Needed for: `secret-scan` (`standard` and `strict`). The scan for secrets in a push reports `COULD NOT CHECK`; no push was scanned. |
| `jq` | core, go, powershell, python, shell | The hooks cannot read their payload and report `COULD NOT CHECK`. |
| `gh` | core, python | The skills that do not yet use `lighthouse forge` cannot reach GitHub. The chain skills need `gh` only for the fallback `gh auth token`. |
| `superpowers` | core, expo | The skills cannot hand off worktrees, specs, plans and debugging. |
| `codex` (optional) | core | The two adversarial reviews stop with `CODEX_MISSING`. |
| `roborev` (optional) | core | Optional. With `[review] roborev = "local"`, `/lighthouse-write-pr` skips its local review and says so in the PR body ([Opt-in: roborev](https://github.com/CorneeldH/lighthouse/blob/main/docs/install.md#opt-in-roborev)). |
| `uv` | python, demo-video | The `demo-video` engine cannot start. The test gate `uv run pytest -q` and `ty-gate` cannot start. |
| `ffmpeg`, `ffprobe` | demo-video | The `demo-video` engine cannot mix or measure a video. Only needed with `--pack demo-video`. |
| `go`, `gofmt`, `golangci-lint` | go | Go code is not formatted or linted. |
| `node`, `npm` | node | The node test gate reports `COULD NOT CHECK`. |
| `npx` | node | `node-imports-gate` and `node-complexity-gate` report `COULD NOT CHECK`; nothing was checked for undeclared imports or complex functions. |
| `osv-scanner` | go, python, node, expo | Needed for: `vuln-scan` (`standard` and `strict`; off on `light`). The scan for vulnerable dependencies reports `COULD NOT CHECK`; no dependency was checked. |
| `pwsh`, `PSScriptAnalyzer` | powershell | The `powershell-lint-check` hook blocks with `COULD NOT CHECK` on a `.ps1` or `.psm1` file. Install the module with `Install-Module PSScriptAnalyzer -Scope CurrentUser -Force` (or `-Scope AllUsers`, with admin rights). |
| `curl`, `tar`, `xz` | shell | No `shellcheck` download; sha256sum or shasum verifies it; the `shell-lint-check` hook blocks. |

Report what you found to the user in one block, without the missing requirements: name a missing
tool only after the dry run, and only when `init` reports it (choice 5). Then go to the choices.

## Choices

The order is: first read [Your setup](#your-setup) to decide whether this machine is the one where
lighthouse belongs (a Windows laptop with Claude Code on the server is not), then choice 1, then
[Install the binary](#install-the-binary), then [History](#history), then choices 2 and 3. Then
run the first dry run, with the level of choice 2, in step 1 of
[Run lighthouse init](#run-lighthouse-init). Choices 4 to 10 depend on what that dry run prints:
ask them after it, in step 2, in order. Skip a choice that does not apply; a choice whose Notes
say `Ask only at level …` does not apply at any other level. History needs the binary, so ask
choice 1 first and install the binary before you ask the others.

| # | Choice | Options, recommended first | Notes |
|---|---|---|---|
| 1 | Download the binary to `~/.local/bin` | yes · no, I install it myself | Ask only if `lighthouse` is not on the `PATH`. On "no", wait until it is. |
| 2 | Level (`--level`) | the `level.recommended` of [History](#history) · the other two of `light`, `standard`, `strict`; without a History report, or after "none", recommend `light` | Always ask, also without a History report. Say in one line per level what it turns on and what it leaves off, from [What each level turns on](#what-each-level-turns-on). The answer goes into the first dry run as `--level <level>`. A user who wants a component that the chosen level leaves off turns it on after the install in `[components]` in `lighthouse.toml` (for example `commit-test-gate = "on"`; a skill takes the quoted `skill:` key, for example `"skill:review-spec" = "on"` and `"skill:review-plan" = "on"`, because a bare `review-spec = "on"` fails with `unknown component`) and then runs `lighthouse init --upgrade`. |
| 3a | Language of issues, PRs and commits (`[project] language`) | `nl` or `en`: recommend the language the user speaks with you now, and `en` for any other language | These are the only two values; any other is an error. |
| 3b | Code in English (`[project] code_language = "en"`) | yes · no | Ask only if 3a is `nl`. |
| 4 | Packages | what `init` picks · a package added or left out | Read the `Packages: …` line of the dry run. Ask once per change. Add with `--pack <name>`, leave out with `--no-pack <name>`. |
| 5 | Each missing requirement | the user installs it · skip it | Ask only for a tool a dry run reports as `missing dependency: <tool> (needed by: …)`, never from what [Look first](#look-first) found; after a package change in choice 4, take the lines from a dry run that includes that change: `init` leaves out a tool that the level does not need (`gitleaks` on `light`, `codex` below `strict`). Superpowers and Codex are choices 6 and 7. Find the command for this OS in [Install the core tools](https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#install-the-core-tools), instead of making one up. Run it only after a yes, and never with `sudo`: a command that needs `sudo`, the user runs. |
| 6 | Superpowers | yes · no | Ask only when the dry run reports `missing dependency: superpowers`. Without Superpowers, 11 lighthouse skills cannot hand off. Name the install command from the Superpowers README (<https://github.com/obra/superpowers>); the user runs it, or approves that you do. |
| 7 | Codex for the adversarial reviews | yes, if the user has a subscription · no | Ask only at level strict or higher, and only when the dry run reports `missing dependency: codex`. Below `strict` the two reviews are off, and `init` does not report `codex`. Without `codex`, the two reviews stop with `CODEX_MISSING`. |
| 8 | Test gate (`[test_gate] command`) | a command you derive from the repository · another command · off (`command = ""`) | Ask only at level standard or higher. On `light`, `commit-test-gate` is off, so nothing runs the command. The `python` package proposes `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`. Without a gate, every commit passes with `no test command configured, nothing was tested`. |
| 9 | Label taxonomy | no, not now · yes | Ask only at level light. On `standard` and `strict` the level turns the taxonomy on, so a "no" is ignored: `init` puts it in the diff without `--labels`. On "yes", add `--labels` to the command. It puts a taxonomy file (`docs/developer/labels.md`, or the existing `[paths] labels`), `[labels]` and `[paths] labels` in the diff; an existing taxonomy file is left as it is. |
| 9a | Also create the labels on the forge | yes · no, only show me the commands | Ask after a yes on choice 9, and at `standard` and `strict`, where the taxonomy is always in the diff. On "yes", add `--create-labels`, with `--labels` next to it at every level: `--create-labels` needs `--labels`. It needs a token with rights on the repository (`GH_TOKEN` or `GITLAB_TOKEN`, on GitHub also `gh auth token`, on GitLab also `glab auth git-credential get` and `git credential fill` for `[forge] host`), and creates only the missing labels; existing labels stay as they are. With nothing to apply (`No changes.`) the flag still creates the missing labels: the flag is the approval. |
| 10 | Board (`[forge.board]`) | no, not now · yes | On "yes", point the user to the board section of <https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#configure-lighthousetoml>. Do not fill in its four IDs yourself. |

In Codex or OpenCode, ask the same choices, with two differences:

- Choice 6: point to the Superpowers instructions for that harness. `init` looks for Superpowers
  only in Claude Code's plugin list, so there it always reports
  `missing dependency: superpowers`, also when it is installed. Tell the user that this message is
  expected. The skills for Codex and OpenCode are in `.agents/skills`.
- Choice 8: hooks run only in Claude Code. Tell the user that the test gate does not run by itself
  there: they run the command themselves before a commit.

### What each level turns on

From `pack/core/levels.toml`. A component that is `log` runs, never blocks and only counts what it
would have reported (`lighthouse level` shows the counts).

| Level | On | Off, or log only |
|---|---|---|
| `light` | The chain: `main-commit-gate`, `worktree-check` (it only warns on `light`), `pr-create-gate`, `bash-write-check`, and the chain skills (`start-issue`, `route-issue`, `forge`, `write-pr`, `close-issue`, `write-handoff`, `place-instruction`, `migrate-memory`, `upgrade`). | Off: `commit-test-gate`, `secret-scan`, `vuln-scan`, `sensitive-refs`, `architecture-check`, the glossary, the label taxonomy, and the skills `write-issue`, `fix-pr`, `audit-worktrees`, `audit-agent-config`, `test-standard`, `review-spec`, `review-plan`, `map-planned`, `architecture-scan`, `reflect`, `gsd-map-codebase` and `security-sweep`. Log only: `test-weakening-check`, `memory-gate`, `md-link-check`, `code-language-check`. |
| `standard` | All of `light`, plus `commit-test-gate`, `secret-scan` (needs `gitleaks`), `vuln-scan` (needs `osv-scanner` in a package that names it), `architecture-check`, `memory-gate`, `md-link-check`, `code-language-check`, the glossary, the label taxonomy, and the skills that `light` leaves off, except the two reviews. | Off: `review-spec`, `review-plan`, `sensitive-refs`. Log only: `test-weakening-check`. |
| `strict` | All of `standard`, plus the adversarial reviews `review-spec` and `review-plan` (need `codex`). | Off: `sensitive-refs`. Log only: `test-weakening-check`. |

## Install the binary

Only after a yes on choice 1. Run the block for the platform from `uname -sm`, in one go: it
downloads the binary, checks it against `SHA256SUMS` before it is used, and stops at the first
step that fails.

Linux x86-64 (`Linux x86_64`):

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_linux_amd64 &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
sha256sum --check --ignore-missing SHA256SUMS &&
chmod +x lighthouse_linux_amd64 &&
mkdir -p ~/.local/bin && mv lighthouse_linux_amd64 ~/.local/bin/lighthouse &&
~/.local/bin/lighthouse version
```

Linux ARM (`Linux aarch64`):

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_linux_arm64 &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
sha256sum --check --ignore-missing SHA256SUMS &&
chmod +x lighthouse_linux_arm64 &&
mkdir -p ~/.local/bin && mv lighthouse_linux_arm64 ~/.local/bin/lighthouse &&
~/.local/bin/lighthouse version
```

macOS Apple silicon (`Darwin arm64`):

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_darwin_arm64 &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
shasum -a 256 -c --ignore-missing SHA256SUMS &&
chmod +x lighthouse_darwin_arm64 &&
mkdir -p ~/.local/bin && mv lighthouse_darwin_arm64 ~/.local/bin/lighthouse &&
~/.local/bin/lighthouse version
```

macOS Intel (`Darwin x86_64`):

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_darwin_amd64 &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
shasum -a 256 -c --ignore-missing SHA256SUMS &&
chmod +x lighthouse_darwin_amd64 &&
mkdir -p ~/.local/bin && mv lighthouse_darwin_amd64 ~/.local/bin/lighthouse &&
~/.local/bin/lighthouse version
```

If `~/.local/bin` is not on the `PATH`, tell the user to add `export PATH="$HOME/.local/bin:$PATH"`
to their shell profile, and call `~/.local/bin/lighthouse` by its full path until then.

Native Windows (`uname -sm` gives `MINGW64_NT-… x86_64`): Claude Code runs your Bash tool and the
hooks in Git Bash, so Git for Windows must be installed. Without it, Claude Code runs the hooks in
PowerShell and they do not work: tell the user and stop. In Git Bash:

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_windows_amd64.exe &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
sha256sum --check --ignore-missing SHA256SUMS &&
mkdir -p ~/.local/bin && mv lighthouse_windows_amd64.exe ~/.local/bin/lighthouse.exe &&
~/.local/bin/lighthouse.exe version
```

The hooks look `lighthouse` up on the Windows `PATH`. Tell the user to add
`%USERPROFILE%\.local\bin` to their user `PATH` (Settings, *Edit environment variables for your
account*) and to restart Claude Code. Do not run `setx PATH` yourself: it truncates a long `PATH`.
A user who works in WSL installs inside WSL with the Linux x86-64 block instead. After `init`,
`lighthouse check-hooks` says whether the hooks can run on the machine.

Then run `lighthouse --help` and `lighthouse init --help`, and hold this guide to them (see
[Ground rules](#ground-rules)). Go on with [History](#history), then ask choices 2 and 3 from
[Choices](#choices).

## Your setup

Read this before choice 1: lighthouse belongs on the machine where Claude Code runs and the hooks
run. Recognise the setup from the `uname -sm` of [Look first](#look-first):

- `Linux` with `$SSH_CONNECTION` set: a Linux server that the user works on over SSH. Install here.
  The hooks run on this server. What the server must provide is in
  [host-assumptions.md](https://github.com/CorneeldH/lighthouse/blob/main/docs/host-assumptions.md).
- `MINGW64_NT-…`: native Windows in Git Bash. Install here, with the Windows block of
  [Install the binary](#install-the-binary).
- `Linux` with `microsoft` in `/proc/version`: WSL. Install inside WSL, with the Linux block.
- A Windows laptop that only connects to a server over SSH or VS Code Remote: ask the user where
  Claude Code runs. If it runs on the server, install on the server and not on the laptop; stop
  here and let the user start you there. Details per route are in
  [Your setup](https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#your-setup).

Without Tailscale, kenn-forge or a dispatcher there is nothing extra to do: `init` reports
`host.toml not proposed` and goes on. Write no `host.toml` yourself; if the user wants one, point to
[A host.toml without Tailscale](https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#a-hosttoml-without-tailscale).

For a missing tool (choice 5, after the dry run), name only the package manager of the OS (`apt`
on Debian and Ubuntu, `brew` on macOS, `winget` on Windows) and point to
[Install the core tools](https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#install-the-core-tools)
for the commands. Install nothing without a yes (see [Ground rules](#ground-rules)).

## History

Lighthouse can read the Claude Code transcripts of this repository and propose a start level and
a few settings from how the user already works. It needs the binary, so it comes after
[Install the binary](#install-the-binary) and before choice 2: its results give the recommended
answer of choice 2 (the level) and the advice, and a `--labels` knob that counts only on `light`,
where choice 9 is asked. It never picks the level
itself: choice 2 is always asked.

If `history` is not in `lighthouse --help` (an older release on the `PATH`), skip this section and
put one line under "Still open": history analysis skipped, the release has no `lighthouse history`.
This is the exception to the ground rule that stops on a missing flag.

1. Ask the user, as a choice with the recommended answer first: **local** (recommended) · deep ·
   none. Say what each level reads, in the user's language:
   - local: `lighthouse history` reads the transcripts on this machine and prints one JSON report
     of counts, branch names and path patterns. It sends nothing and prints no prompt, tool
     output or file content.
   - deep: as local, and you then re-read a few transcript lines the report points to. Say
     the consent text for your harness:
     - In Claude Code: "Deep re-reads fragments of earlier sessions; that costs tokens."
     - In Codex and OpenCode, add: "The fragments go to <provider>, not to Anthropic." Name the
       provider of the harness you run in.
   - none: nothing is read.
2. none: run nothing, and go on with choice 2, with `light` as the recommended level.
3. local: run `lighthouse history` in the root of the repository.
4. deep: run `lighthouse history --sources`. For each finding with `confidence: "low"` and a
   `sources` list, read at most the lines it names, one at a time:

   ```bash
   sed -n '<n>p' <file> | cut -c1-4000
   ```

   A transcript line can be megabytes, so always cut it. Read at most 10 lines per finding and 50
   in all. A finding with `status: "no_data"` has no sources; skip it. Use what you read only to
   add to the explanation; never change the `measured` values.
5. Present all proposals to the user in one message, in the user's language and with a short
   explanation each: first the level (`level.recommended`) with its `level.reason`, then per
   finding the `meaning` and the `proposal` (`proposal.text` and `meaning` are English; translate
   them). A `proposal.kind` of `knob` is a choice the user accepts or declines; it carries a
   `flag`. An `advice` is an explanation with nothing to do. After a deep run, say which points
   you filled in from the lines you read. The level is the recommended answer of choice 2, which
   you ask next; the accepted knobs go into the `init` command in
   [Run lighthouse init](#run-lighthouse-init).
6. If `lighthouse history` exits 1 or 2, quote its stderr line to the user and go on without a
   report, with `light` as the recommended level of choice 2. Do not retry with other flags.

The report has `"schema": 1`, `sessions`, `skipped_lines`, `level` and `findings`. Each finding
has `key` (`trunk`, `work_tracking`, `memory`, `shell`, `hooks` or `worktrees`), `status`
(`found`, `none` or `no_data`) and `confidence` (`high` or `low`). With no transcripts the
command still exits 0: `sessions` is 0, every finding is `no_data` and the level is `light` with
the reason `no history`; say so and go on with choice 2. When the report has a `hint` (for example the
candidate `/mnt/c/Users/<name>/.claude/projects` under WSL), ask the user before you run the
command again with `--projects-dir <dir>`: it is the same consent, but another directory.

## Run lighthouse init

In the root of the repository:

1. Dry run: run `init` once with the level of choice 2 and an empty stdin, without approval:

   ```bash
   lighthouse init --level <level> </dev/null
   ```

   The level goes into this first dry run, because it decides which components, and so which
   requirements, `init` proposes. `init` prints `Packages: …`, any `missing dependency: …` lines and a diff per file, then asks
   `Apply these changes? [y/N]`. The empty stdin counts as no: it prints
   `lighthouse init: nothing written`, writes nothing and exits 1. That is the expected result
   here.
2. Ask choices 4 to 10 now, in order, from what the dry run printed: the packages, each
   `missing dependency: …` line (Superpowers and Codex have their own choice), then Codex, the
   test gate, labels and the board, each only at the level its Notes name. After a package
   change in choice 4, run the dry run again with that `--pack` or `--no-pack` before choices 5
   to 7: a package adds or drops requirements, so take the `missing dependency: …` lines from
   that run. Build the command:
   `lighthouse init --level <level>`, plus a `--pack <name>` or `--no-pack <name>` for every
   change from choice 4, plus the `flag` of every knob the user accepted in [History](#history),
   plus `--labels` after a yes on choice 9, and `--labels --create-labels` after a yes on
   choice 9a. Run the last dry run with those flags, for example
   `lighthouse init --level light --no-pack shell --labels </dev/null`, so the diff the user
   approves is the diff of the final command.
3. Show the diff to the user, or summarise it per file and offer the full diff. Ask for approval.
4. After a yes, run the same command with one `y` on stdin:

   ```bash
   printf 'y\n' | lighthouse init --level <level>
   ```

   Add the other flags from step 2 after `init`, for example
   `printf 'y\n' | lighthouse init --level standard --labels --create-labels`. The same single `y` approves the
   taxonomy; `--create-labels` asks nothing more. Without `--create-labels`, `init` prints the
   missing labels as `lighthouse forge label create` lines, which work on GitHub and GitLab, and still exits 0: show those lines to the user.
   Do not approve with `--yes`. On a machine with
   Tailscale, `init` asks a second question after the diff: `Write ~/.config/lighthouse/host.toml?
   [y/N]`. The dry run never reaches it, so the user has not seen it, and `--yes` would write
   `host.toml` without asking. With one `y`, the second question reads the end of stdin, and that
   counts as no. `host.toml` is for `lighthouse serve` and the test gate's `gate_*` keys; this guide does not write it.
   After it wrote, this first `init` prints an agent-audit summary (sources, conflicts, overlap
   candidates) that changes nothing. Put each conflict and candidate under "Still open", with
   `/lighthouse-audit-agent-config` for a verdict on the candidates.
5. Write the answers of choices 3a, 3b and 8 into `lighthouse.toml`, under `[project]` and
   `[test_gate]`. Show the user the change. Choice 10 writes nothing here.
6. If `init` printed
   `` warning: CLAUDE.md does not import AGENTS.md; add a line `@AGENTS.md` so Claude Code reads the lighthouse rules ``,
   `init` left the existing `CLAUDE.md` alone on purpose. Ask the user: add the line
   `@AGENTS.md` at the top of `CLAUDE.md`? Options: yes (recommended: without it Claude Code
   does not read the lighthouse rules) · no. After a yes, add that one line, change nothing else
   in `CLAUDE.md`, and show the user the diff. After a no, put it under "Still open". Then go
   on; do not wait for the user to ask.
7. If `init` printed `warning: <path> is ignored by git (<source>:<line>:<pattern>)`, git
   ignores a file that `init` installed, so it never reaches a commit and other clones and
   worktrees lack it (the hooks break there). Tell the user which path and which rule. Ask: add an
   exception for it? Options: yes (recommended: without it the install is incomplete in every
   other clone) · no. After a yes, add only the lines the warning names, in that `.gitignore` (or
   `.git/info/exclude`). When the pattern ignores a whole directory (`.claude/`, with or without the trailing slash, also `/.claude`), a bare
   `!<path>` line does nothing, because git cannot re-include a file whose directory is ignored;
   the warning then names the lines to add after the rule, in this order: `!.claude/`, `.claude/*`,
   then one `!.claude/<entry>` per installed entry (`!.claude/hooks/`, `!.claude/settings.json`,
   and so on). For any other pattern (`.claude/**`, a glob) a `!` line does not re-include below
   it: replace the pattern itself, or remove it. Check each installed path with
   `git check-ignore -q <path>`: it must exit 1 (`-v` still prints the `!` line that re-includes a
   file by name, which is fine). Show the user the diff. After a no, put it under "Still open".
   Then go on; do not wait for the user to ask.
8. Go to [Check](#check).

## Check

Run:

```bash
lighthouse init --upgrade </dev/null
```

Read stdout and stderr apart. Stdout must be exactly `No changes.`. Stderr can still carry notes
on a healthy install: `missing dependency: …` for a tool the user skipped,
`note: host.toml is missing …`, and `package <name> fits this repository …` (or, for several, one `packages: <a>, <b> fit this repository but are not installed; add one with: lighthouse init --upgrade --pack <name>` line) for a package the
user left out. They are not failures; see [When something fails](#when-something-fails).

If stdout shows a diff instead, the empty stdin declines it: `init` prints
`lighthouse init: nothing written` and exits 1. Show that diff to the user, ask again, and after a
yes run `printf 'y\n' | lighthouse init --upgrade`. Repeat until stdout is `No changes.`.

## Final report

End with this block, filled in:

```text
lighthouse installed

Version:        <output of `lighthouse version`>
Packages:       <the Packages line of init>
Questions:      <each choice, with the answer the user gave>
Files written:  <the files from the approved diff, plus lighthouse.toml>
Check:          <output of the last `lighthouse init --upgrade`>
Still open:     <requirements skipped, Superpowers or Codex not installed, the board, warnings>
Next step:      open a first issue and run /lighthouse-start-issue <number>
```

For the first issue, point the user to "Your first issue" in
<https://github.com/CorneeldH/lighthouse/blob/main/docs/getting-started.md#your-first-issue>.

## When something fails

Each message below is what `lighthouse init` prints. Quote it to the user, then do what it says
here.

- `missing dependency: <tool> (needed by: …)`: `init` goes on. Add the tool to "Still open" in
  the final report, unless the user already chose to install it (choice 5). In Codex and OpenCode,
  `missing dependency: superpowers` is expected (see [Choices](#choices)).
- `` lighthouse init: this repository is already initialized; use `lighthouse init --upgrade` ``:
  stop. Lighthouse is already installed; updating is outside this guide.
- `lighthouse init: <dir> is not a git repository (or git failed)`: stop. Tell the user that
  `init` runs in the root of a git repository.
- `lighthouse init: refused: <n> locally modified unit(s); rerun with --force to overwrite`:
  stop and report it. Do not add `--force`.
- `warning: no GitHub or GitLab remote 'origin': [forge] not proposed in lighthouse.toml; skills that need the forge will fail until you add it`:
  tell the user. Add `[forge]` only with the user's `owner/name` (GitLab: `group/…/name`), after a yes,
  or, for a self-hosted GitLab, run `lighthouse init --upgrade --forge-host <host>`.
- `` warning: CLAUDE.md does not import AGENTS.md; add a line `@AGENTS.md` so Claude Code reads the lighthouse rules ``:
  ask for the line, as step 6 of [Run lighthouse init](#run-lighthouse-init) says.
- `warning: <path> is ignored by git (<source>:<line>:<pattern>)`: ask for an exception, as step 7
  of [Run lighthouse init](#run-lighthouse-init) says.
- `lighthouse init: package <name> is not in this binary`: the release lacks that package. Drop
  its `--pack <name>` and tell the user.
- `lighthouse init: --create-labels needs --labels`: add `--labels`, or drop `--create-labels`.
- `lighthouse init: nothing written` after step 4: the `y` did not reach `init`. Check the pipe,
  and do not switch to `--yes`.
- `lighthouse: unknown flag: --<name>`: the release lacks a flag from this guide. Stop and report
  it (see [Ground rules](#ground-rules)).
- `warning: host.toml not proposed: tailscale ip unavailable; lighthouse works without host.toml. …`: harmless for this guide. Mention it in the final report.
- `note: host.toml is missing (…); skills that check the host will report it`, on `--upgrade`:
  expected, because this guide leaves `host.toml` unwritten. Mention it in the final report.
- `package <name> fits this repository (found …); add it with: lighthouse init --upgrade --pack <name>`,
  on `--upgrade`: the user left this package out at choice 4. Do not add it; mention it in the
  final report.
  With several such packages it is one line: `packages: <a>, <b> fit this repository but are not
  installed; add one with: lighthouse init --upgrade --pack <name>`; treat it the same.
