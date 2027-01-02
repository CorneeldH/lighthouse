# Getting started

Lighthouse is a set of skills, hooks and instructions that `lighthouse init` installs into your
repository, so that an AI coding agent works in the same chain from issue to merged PR every
time. It is for a developer with a GitHub repository and Claude Code. Without the controller
(`lighthouse serve`, early development) you already get worktrees, a test gate before every
commit, PR bodies with evidence and, with `codex`, adversarial reviews.

## Requirements

`lighthouse init` picks packages by what it finds in your repository: `core` always, and `go`,
`python`, `shell`, `node` or `expo` when they apply. Each package names the tools it needs.

| Requirement | Package | Needed for | Without it |
|---|---|---|---|
| Claude Code | all | running the skills and the hooks | The hooks do not run. Codex and OpenCode read `AGENTS.md`, but nothing enforces it: run the test gate yourself. |
| Python 3.11+ (`python3`, `tomllib`) | python | `ty-gate`, `gate_python` and the `python-standard` skill | Those hooks and that skill cannot run. The other packages need no Python. |
| `git` | core, expo, go, powershell, shell | worktrees, the commit gates, every skill | Nothing works: the hooks report `COULD NOT CHECK`; the blocking ones block, `worktree-check` blocks from `standard` on and only warns on `light`. |
| `gitleaks` | core | `secret-scan`, the scan for secrets in a push (`standard` and `strict`) | The scan reports `COULD NOT CHECK`; no push was scanned for secrets. |
| `jq` | core, go, powershell, python, shell | the helper commands of the skills | Those skill steps fail. Every hook runs in the `lighthouse` binary and needs no `jq`. |
| `gh` | core, python | reading and writing issues and PRs in the skills that do not yet use `lighthouse forge` | Those skills cannot reach GitHub. `pr-create-gate` passes without counting the acceptance criteria, and says so. The chain skills `start-issue`, `route-issue`, `write-issue` and `write-pr` go through `lighthouse forge` and need `gh` only for the fallback `gh auth token`. |
| `superpowers` (Claude Code plugin) | core, expo | the steps the skills hand off: worktrees, brainstorming, plans, debugging | The skills cannot hand off; `/lighthouse-start-issue` loses its worktree, spec and plan steps. |
| `codex` (optional) | core | adversarial reviews by another model family; `lighthouse usage codex` | `/lighthouse-review-spec` and `/lighthouse-review-plan` stop with `CODEX_MISSING`. |
| `roborev` (optional) | core | the local review `/lighthouse-write-pr` runs itself when `[review] roborev = "local"` ([Opt-in: roborev](install.md#opt-in-roborev)) | Optional. Without it the review is skipped (`geen roborev of codex op PATH`) and the PR body says so; nothing else breaks. |
| `uv` | python, demo-video | `ruff-format-check`, `ty-gate`, `python-imports-gate` (deptry), the test gate `uv run pytest -q` (through `python3 .lighthouse/scripts/gate_python.py`) | `ty-gate` and `python-imports-gate` report `COULD NOT CHECK`; `ruff-format-check` falls back to `ruff` on the `PATH`, else blocks with `COULD NOT CHECK`. The test gate `uv run pytest -q` cannot start: `commit-test-gate` reports `COULD NOT CHECK` and blocks the commit. |
| `ffmpeg`, `ffprobe` | demo-video | the engine of the `demo-video` skill: mixing the voice, subtitles and the AI label into the video, measuring it | `check` and `build` report that they cannot run (exit 3); no video is made. Only whoever installs `--pack demo-video` needs them. |
| `go` | go | `go-lint-gate`, `go-imports-gate` (`go mod tidy -diff`) | `go-lint-gate` and `go-imports-gate` report `COULD NOT CHECK` at Stop; nothing was checked. |
| `gofmt` | go | `gofmt-check` after every edit | `gofmt-check` blocks with `COULD NOT CHECK`. |
| `golangci-lint` | go | `go-lint-gate` | `go-lint-gate` reports `COULD NOT CHECK` at Stop; nothing was linted. |
| `npx` | node | `node-imports-gate` (knip) | `node-imports-gate` reports `COULD NOT CHECK` at Stop; nothing was checked. |
| `node` | node | the test gate `lighthouse gate node` | `lighthouse gate node` reports `COULD NOT CHECK` (exit 3); with 3 in `unchecked_exit_codes` the gate reports the commit as not tested. |
| `npm` | node | the web checks of `lighthouse gate node` (`npm run …`) | As for `node`. |
| `node` and `npm` (complexity) | node | `node-complexity-gate`: measures with its own pinned eslint, installed once into the lighthouse cache directory (`$XDG_CACHE_HOME/lighthouse` when that is an absolute path, else `~/.cache/lighthouse`, under `node-measure/`) with `npm ci --include=dev --ignore-scripts`; needs no eslint or `npm ci` in your repo | `node-complexity-gate` reports `COULD NOT CHECK` at Stop, with the reason (no `node`, no `npm`, install failed); nothing was measured. |
| `osv-scanner` | go, python, node, expo | `vuln-scan`, the scan for vulnerable dependencies | The scan reports `COULD NOT CHECK`; no dependency was checked. |
| `pwsh` | powershell | `powershell-lint-check` runs PSScriptAnalyzer in it | `powershell-lint-check` blocks with `COULD NOT CHECK` on every `.ps1` or `.psm1` file you edit. |
| `PSScriptAnalyzer` (PowerShell module) | powershell | the rules of `powershell-lint-check` | As for `pwsh`. Install it with `Install-Module PSScriptAnalyzer -Scope CurrentUser -Force` (or `-Scope AllUsers`, which needs admin rights); the hook sees either. |
| `curl` | shell | the first download of the pinned `shellcheck`, verified with sha256sum or shasum | No download. Without a `shellcheck` on your `PATH`, the `shell-lint-check` hook blocks with `COULD NOT CHECK` on every shell script you edit. |
| `tar` | shell | unpacking that download | As for `curl`. |
| `xz` | shell | unpacking that download | As for `curl`. |

`init` reports a missing tool as `missing dependency: <tool> (needed by: …)` and goes on.

### Install the core tools

One row per tool that a package names. Linux gives the Debian or Ubuntu command first (`apt`),
then Fedora (`dnf`); Windows is PowerShell. `init` reports only the tools that the chosen level
and packages need, as `missing dependency: <tool> (needed by: …)`: install those, not the whole
table.

| Tool | Linux | macOS | Windows |
|---|---|---|---|
| `git` | `sudo apt install git` · `sudo dnf install git` | `brew install git` | `winget install --id Git.Git` |
| `gh` | `sudo dnf install gh`; Debian or Ubuntu: the apt block below the table | `brew install gh` | `winget install --id GitHub.cli` |
| `jq` | `sudo apt install jq` · `sudo dnf install jq` | `brew install jq` | `winget install --id jqlang.jq` |
| `gitleaks` | [gitleaks 8.30.1](https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1), `gitleaks_8.30.1_linux_x64.tar.gz` | [gitleaks 8.30.1](https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1), `gitleaks_8.30.1_darwin_arm64.tar.gz` (Intel: `darwin_x64`) | [gitleaks 8.30.1](https://github.com/gitleaks/gitleaks/releases/tag/v8.30.1), `gitleaks_8.30.1_windows_x64.zip` |
| `osv-scanner` | [osv-scanner 2.7.1](https://github.com/google/osv-scanner/releases/tag/v2.7.1), `osv-scanner_linux_amd64` | [osv-scanner 2.7.1](https://github.com/google/osv-scanner/releases/tag/v2.7.1), `osv-scanner_darwin_arm64` (Intel: `darwin_amd64`) | [osv-scanner 2.7.1](https://github.com/google/osv-scanner/releases/tag/v2.7.1), `osv-scanner_windows_amd64.exe` |
| `superpowers` | [Superpowers README](https://github.com/obra/superpowers) (a Claude Code plugin) | [Superpowers README](https://github.com/obra/superpowers) | [Superpowers README](https://github.com/obra/superpowers) |
| `codex` | `npm install -g @openai/codex` | `npm install -g @openai/codex` | `npm install -g @openai/codex` |
| `roborev` | [roborev](https://github.com/roborev-dev/roborev) | [roborev](https://github.com/roborev-dev/roborev) | [roborev](https://github.com/roborev-dev/roborev) |
| `python3` | `sudo apt install python3` · `sudo dnf install python3` | `brew install python@3.12` | `winget install Python.Python.3.12`, then see [Windows: python3 opens the Microsoft Store](#windows-python3-opens-the-microsoft-store) |
| `tomllib` | comes with Python 3.11+: `uv python install 3.11` | comes with Python 3.11+: `brew install python@3.12` | comes with Python 3.11+: `winget install Python.Python.3.12` |
| `uv` | [uv installation](https://docs.astral.sh/uv/getting-started/installation/) | `brew install uv` | `winget install --id astral-sh.uv` |
| `go` | [go.dev/doc/install](https://go.dev/doc/install) | `brew install go` | `winget install --id GoLang.Go` |
| `gofmt` | comes with `go`: [go.dev/doc/install](https://go.dev/doc/install) | comes with `go`: `brew install go` | comes with `go`: `winget install --id GoLang.Go` |
| `golangci-lint` | [golangci-lint install](https://golangci-lint.run/welcome/install/) | `brew install golangci-lint` | [golangci-lint install](https://golangci-lint.run/welcome/install/) |
| `node` | `sudo apt install nodejs npm` · `sudo dnf install nodejs npm` | `brew install node` | `winget install --id OpenJS.NodeJS.LTS` |
| `npm` | `sudo apt install npm` · `sudo dnf install nodejs npm` | comes with `node`: `brew install node` | comes with `node`: `winget install --id OpenJS.NodeJS.LTS` |
| `npx` | comes with `npm`: `sudo apt install npm` · `sudo dnf install nodejs npm` | comes with `node`: `brew install node` | comes with `node`: `winget install --id OpenJS.NodeJS.LTS` |
| `pwsh` | [PowerShell on Linux](https://learn.microsoft.com/powershell/scripting/install/installing-powershell-on-linux) | `brew install --cask powershell` | `winget install --id Microsoft.PowerShell` |
| `PSScriptAnalyzer` | `pwsh -Command "Install-Module PSScriptAnalyzer -Scope CurrentUser -Force"` | `pwsh -Command "Install-Module PSScriptAnalyzer -Scope CurrentUser -Force"` | `Install-Module PSScriptAnalyzer -Scope CurrentUser -Force` (in `pwsh`) |
| `curl` | `sudo apt install curl` · `sudo dnf install curl` | comes with macOS; `brew install curl` | comes with Git for Windows: `winget install --id Git.Git` |
| `tar` | `sudo apt install tar` · `sudo dnf install tar` | comes with macOS (`tar --version`) | comes with Git for Windows: `winget install --id Git.Git` |
| `xz` | `sudo apt install xz-utils` · `sudo dnf install xz` | `brew install xz` | comes with Git for Windows: `winget install --id Git.Git` |
| `ffmpeg` | `sudo apt install ffmpeg` · [ffmpeg.org/download](https://ffmpeg.org/download.html) | `brew install ffmpeg` | `winget install --id Gyan.FFmpeg` |
| `ffprobe` | comes with `ffmpeg`: `sudo apt install ffmpeg` | comes with `ffmpeg`: `brew install ffmpeg` | comes with `ffmpeg`: `winget install --id Gyan.FFmpeg` |

`gitleaks` and `osv-scanner` must be exactly the pinned version: another version makes the scan
report `COULD NOT CHECK`, so a package manager that installs the newest one is not enough.
Download the asset for your OS from the release page, check it against the checksums file on that
page, and put the binary on your `PATH` (`~/.local/bin`). Use the release binary, not a
`go install` build: such a build can print another version, which the scan rejects.

The `python` package needs Python 3.11 or newer: check with `python3 --version`. A distribution
with an older `python3` can use [`uv`](https://docs.astral.sh/uv/getting-started/installation/):
`uv python install 3.11`.

#### Windows: python3 opens the Microsoft Store

On a fresh Windows, `python3` exists but is a stub that opens the Microsoft Store; the hooks then
fail as if Python were missing. Install Python with `winget install Python.Python.3.12`, then turn
off the stub: Settings, *Apps*, *Advanced app settings*, *App execution aliases*, switch off
`python3.exe` and `python.exe` (*App Installer*). Open a new Git Bash and check
`python3 --version`. When `python3` is then not found at all, the installer gave only `python`:
copy `python.exe` to `python3.exe` in the same directory (`where python` in PowerShell shows it).

#### gh on Debian or Ubuntu

The `gh` of the distribution is often too old; use the official GitHub CLI apt source:

```bash
sudo apt update && sudo apt install -y git jq
(type -p wget >/dev/null || (sudo apt update && sudo apt install wget -y)) \
	&& sudo mkdir -p -m 755 /etc/apt/keyrings \
	&& out=$(mktemp) && wget -nv -O$out https://cli.github.com/packages/githubcli-archive-keyring.gpg \
	&& cat $out | sudo tee /etc/apt/keyrings/githubcli-archive-keyring.gpg > /dev/null \
	&& sudo chmod go+r /etc/apt/keyrings/githubcli-archive-keyring.gpg \
	&& sudo mkdir -p -m 755 /etc/apt/sources.list.d \
	&& echo "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" | sudo tee /etc/apt/sources.list.d/github-cli.list > /dev/null \
	&& sudo apt update \
	&& sudo apt install gh -y
```

## Install

Rather have your agent do it? Paste this sentence into Claude Code, Codex or OpenCode, in your
repository:

```text
Read https://corneeldh.github.io/lighthouse/agents/install.md and install lighthouse in this repo.
```

The agent follows [the agent guide](https://corneeldh.github.io/lighthouse/agents/install.md): it
asks before it installs or writes anything. To install by hand, read on.

Download the binary for your platform from the latest release and check it against
`SHA256SUMS` before it lands in `~/.local/bin`. For Linux on amd64, paste this block in one go;
it stops at the first step that fails:

```bash
cd "$(mktemp -d)" &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/lighthouse_linux_amd64 &&
curl -fsSLO https://github.com/CorneeldH/lighthouse/releases/latest/download/SHA256SUMS &&
sha256sum --check --ignore-missing SHA256SUMS &&
chmod +x lighthouse_linux_amd64 &&
mkdir -p ~/.local/bin && mv lighthouse_linux_amd64 ~/.local/bin/lighthouse &&
~/.local/bin/lighthouse version
```

Not on your `PATH` yet? Add `export PATH="$HOME/.local/bin:$PATH"` to your shell profile. The
other platforms are on the site, <https://corneeldh.github.io/lighthouse/install.html>; the details
are in [install.md](install.md#download-a-release-binary). On Windows, read [Windows](#windows)
first: the hooks need Git Bash. Or install with Go:

```bash
go install github.com/CorneeldH/lighthouse/cmd/lighthouse@latest
```

`@latest` resolves to the newest tag; put a tag such as `@v0.1.6` there to pin one. The binary
lands in `$(go env GOPATH)/bin` (usually `~/go/bin`); set `GOBIN=~/.local/bin` to keep it with the
release binary. Make sure that directory is on your `PATH`.

Install a tag, not `main`. A build from `main` or from a clone reports version `dev`, and
`lighthouse init` writes that version into `.lighthouse/manifest.toml`.

## Run lighthouse init

In the root of your own repository:

```bash
cd path/to/your-repo
lighthouse init
```

`init` names the packages it picked, prints a diff per file it would write, and asks
`Apply these changes? [y/N]`. Nothing is written until you answer `y`. It reports a missing tool
and goes on (see [Requirements](#requirements)).

- `lighthouse init --yes` approves every change without asking, for CI or an agent. Without a
  terminal the question reads empty stdin, which counts as no: nothing is written and `init`
  exits 1.
- `lighthouse init --upgrade` replaces what an earlier `init` installed. A second `init`
  without `--upgrade` refuses. A unit you changed locally makes the whole run refuse, and nothing
  is written, unless you add `--force`.
- `lighthouse init --local` installs without a trace in `git status`: the lighthouse block goes
  to `CLAUDE.local.md`, the hooks to `.claude/settings.local.json`, and everything else is
  excluded through `.git/info/exclude`. It writes no workflows, seeds or forge settings, refuses
  with `--labels`, `--create-labels` or `--direction`, and does not convert a normal install.
  Not yet covered: new linked worktrees, Codex and OpenCode. See
  [local mode](architecture/init.md).
- `lighthouse init --upgrade --audit` also shows the agent-audit summary that the first `init`
  shows after it wrote: conflicts between your hooks and permissions and lighthouse's, and
  project hooks that may do what a lighthouse hook does. It changes nothing; see
  [Agent audit](agent-audit.md).
- `lighthouse init --forge-host <host>` tells `init` that your `origin` remote is on a
  self-hosted GitLab, so it proposes `[forge]` with `kind = "gitlab"` and `host`.
- `lighthouse init --pack python` adds a package, `lighthouse init --no-pack shell` leaves one
  out. Both work later with `--upgrade`, and both repeat.
- `lighthouse init --labels` also proposes a label taxonomy, with `[labels]` and `[paths] labels`
  in `lighthouse.toml`, in the same diff and under the same approval. `--create-labels`, only
  with `--labels`, then creates the missing labels on the forge (GitHub or GitLab) and asks nothing more: the
  flag is the approval, also when there is nothing to apply (`No changes.`). With the taxonomy already
  on disk it asks no diff question either and leaves a pending upgrade diff unwritten.
- `lighthouse init --direction` also seeds the optional direction documents (strategy, tenets, one
  file per area label) where they are missing; see [Direction documents](richting.md).

What `init` writes, all of it on the diff first:

- `.claude/skills/lighthouse-<name>/` and `.agents/skills/lighthouse-<name>/`: the skills, for
  Claude Code and for Codex and OpenCode.
- `.claude/agents/lighthouse-<name>.md`: the agents the skills dispatch.
- `.claude/hooks/lighthouse/`: the hooks, registered in `.claude/settings.json` next to your own
  entries, with the permissions they need.
- `.lighthouse/scripts/`: the scripts of a language package (`shell`, `python`) that its
  skills and the test gate run; `.lighthouse/headings.toml`: the headings the skills write
  and read.
- `.lighthouse/manifest.toml`: what was installed, at which version.
- `AGENTS.md`: a managed block with the chain rules, one per package that has rules. Your own
  text stays. `CLAUDE.md` gets the line `@AGENTS.md` only when neither file exists yet. Claude
  Code reads the rules through that line: if you already have a `CLAUDE.md`, or only an
  `AGENTS.md`, add `@AGENTS.md` to `CLAUDE.md` yourself.
- `.github/pull_request_template.md` (on GitLab: `.gitlab/merge_request_templates/Default.md`) and `.github/workflows/lighthouse-<name>.yml` (not on GitLab).
- `.github/dependabot.yml`, one block per ecosystem found, only when the file does not exist; see
  [Dependabot](dependabot.md).
- In a public GitHub repo, `.github/workflows/lighthouse-dependency-review.yml` and the free
  security settings (Dependabot, CodeQL default setup) that are off, set only after your `y`; see
  [GitHub security](security.md).
- `lighthouse.toml`: the keys that are missing, see below. Existing keys stay as they are.

Each of these places except `.github/dependabot.yml` (the map lists only what `init` keeps in its manifest) and the GitHub security settings (settings on GitHub, not places in the repo), and whether `init` adds it or edits a file of yours, is on [the repo map](site/repo.html) (also online: [Your repo after init](https://corneeldh.github.io/lighthouse/repo.html)).

On a machine with Tailscale, the first `init` also offers to write
`~/.config/lighthouse/host.toml`; `--yes` writes it without asking. Without Tailscale you see
`warning: host.toml not proposed: tailscale ip unavailable; lighthouse works without host.toml.
For the gate_* keys (memory brake, slots) write it by hand: see "A host.toml without Tailscale" in
the lighthouse getting-started guide`: the section under "Your setup".

## Your setup

The path above holds everywhere; below is only what differs per setup.

### Linux server

Claude Code runs on the server: install the binary, the tools and Claude Code there. Work over
SSH, or in VS Code with Remote - SSH (VS Code Remote). The hooks run on the server too. What the
server must provide is in [host-assumptions.md](host-assumptions.md).

### Windows

**Native, in Git Bash.** Lighthouse runs natively on Windows: Claude Code runs the hooks in Git Bash, and every core hook
passes there, the test gate included (measured by `windows-measure.yml`). What you need:

- [Git for Windows](https://gitforwindows.org/). Without it, Claude Code runs the hooks in
  PowerShell, where they do not work.
- `lighthouse_windows_amd64.exe` from the Windows tab on the site, saved as `lighthouse.exe` in
  `%USERPROFILE%\.local\bin` (the Windows form of `~/.local/bin`), a folder on your user `PATH`.
  Restart Claude Code after you change the `PATH`.
- Run `lighthouse init` in Git Bash.

`lighthouse serve` and the controller do not run natively on Windows; neither does the `shell`
package, whose pinned `shellcheck` download has no Windows build.

**WSL.** Install Claude Code and lighthouse inside WSL, with the Linux block, and keep the
repository in the WSL file system.

**Claude Code on your Linux server.** Open the server over SSH or VS Code Remote and follow
[Linux server](#linux-server). Nothing of lighthouse is needed on the laptop then.

### Without Tailscale, kenn-forge or dispatcher

The chain works without Tailscale, kenn-forge, a dispatcher and a `host.toml`: `init` reports
`host.toml not proposed` and goes on. For the manual chain you need no `lighthouse serve` or
`tick`.

#### A host.toml without Tailscale

The chain works without a `host.toml`. You only need one for the `gate_*` keys (memory brake,
slots) or `[usage]`. On a plain Linux server, this is enough:

```toml
[host]
name = "server"
gate_slots = 2
gate_min_mem_available_gb = 4
```

`gate_slice` asks for a systemd slice, and the `gate_min_*` keys only measure on Linux. All keys
are in [test-gate.md](test-gate.md).

Run `lighthouse init --upgrade` in every repository on this host first; a repository on an older
pack may still reject a `host.toml` without `tailscale_ip`, and then its test gate blocks every
commit.

On a host without Tailscale that is the controller host, set `controller = true` (a TOML boolean) in
`[host]`: `host-check` then answers without measuring an address. `controller = false` says it is
not the controller host. Without the key the old rule holds: a `tailscale_ip` that is bound on this
machine. An older reader ignores `controller` and falls back to `tailscale_ip`.

## Remove lighthouse

```bash
lighthouse uninstall
```

`uninstall` removes what `init` installed, as listed in `.lighthouse/manifest.toml`. It prints a
diff per file and asks `Remove lighthouse? [y/N]`; nothing is removed until you answer `y`.

- `lighthouse uninstall --yes` approves without asking. Without a terminal the question reads
  empty stdin, which counts as no: nothing is removed and `uninstall` exits 1.
- A unit you changed locally makes the whole run refuse, and nothing is removed, unless you add
  `--force`.

What `init` created is undone: files it created are removed, and the sections and keys it added to
`AGENTS.md`, `.gitattributes` and `.claude/settings.json` are taken out again. `CLAUDE.md` is only
removed when `init` created it; `init` never edits an existing one. A `lighthouse.toml` that
already existed stays, with a `left:` line: `init` may have added keys to it, and `uninstall` does
not know which. A file that holds other content than what `init` put there stays, and the closing
report on stderr says so with a `kept:` or `left:` line.

What stays, each with a line in that report:

- the labels file and the direction documents `init --labels` and `--direction` seeded: they are
  your project files after seeding;
- `.lighthouse/run` and other runtime directories under `.lighthouse/`;
- the labels on the forge, `~/.config/lighthouse/host.toml` and the lighthouse binary
  (`not touched:`).

Two things to know:

- `.claude/settings.json` is written back in the canonical layout of `init`, so a hand-made
  layout (indentation, key order) does not return byte for byte; the JSON content is the same.
- A file without a final newline, or with an empty last line, does not return byte for byte
  either.

An install from before this version has no record of what `init` created. `uninstall` removes the
units of the manifest, and you remove `lighthouse.toml` and the rest yourself. The same holds for
what an `init --upgrade` with an older binary creates: that binary does not record it, so it stays.

The report ends with a `note:` line: a running Claude Code session keeps its hooks until it
restarts. The summary on stdout reads `Changed N file(s).`, which counts the files removed and the
files edited.

## Configure lighthouse.toml

`init` proposes `[project] language`, and `[forge]` from your `origin` remote when it is on
GitHub or GitLab. Only the `python` package proposes a test gate. Until you set `[test_gate] command`,
`commit-test-gate` passes every commit with `no test command configured, nothing was tested`. The gate also runs `lighthouse imports check` on the files of the commit, with or without a test command; see [the test gate](test-gate.md#de-importcheck).
Every key and what reads it is on [the configuration map](site/config.html) (also online:
[The configuration](https://corneeldh.github.io/lighthouse/config.html)).
Check the file, and set your test gate:

```toml
[project]
language = "en"

[forge]
kind = "github"
repo = "your-name/your-repo"

[test_gate]
command = "<your test command>"
```

| Key | What it does |
|---|---|
| `project.language` | The language of your artefacts: issues, PRs, comments, commit messages. `nl` or `en`; default `en`. With `nl`, `init` also sets `"language": "dutch"` in `.claude/settings.json`, so Claude Code replies in Dutch; a `language` already there stays, with a warning. |
| `project.code_language` | Set it to `en` to keep names, comments and file names in English while artefacts follow `project.language`. |
| `project.code_language_paths` | The globs that `project.code_language` covers. |
| `forge.kind` | `github` or `gitlab`; default `github`. |
| `forge.repo` | `owner/name` on GitHub, `group/subgroup/name` on GitLab. |
| `forge.host` | The hostname of a self-hosted GitLab. `lighthouse init --forge-host <host>` writes it. |
| `forge.default_branch` | The branch nothing lands on directly; default `main`. |
| `test_gate.command` | What `commit-test-gate` runs before every commit. An empty `command = ""` turns the gate off. The `python` package sets `python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q`. |
| `paths.specs`, `paths.plans` | Where specs and plans go. `lighthouse init` sets them to `.lighthouse/work/specs` and `.lighthouse/work/plans` (git-ignored work files); without the keys the built-in defaults `docs/developer/planning/specs` and `docs/developer/planning/plans` apply (a repo that never upgraded). |
| `worktree.root` | The folder the worktrees live in; default `.claude/worktrees`. Relative, it is read from the main checkout; absolute (a leading `/`, a drive such as `C:/`), it may lie outside the repository, also in a path with spaces. See [Where the worktrees live](#where-the-worktrees-live). |
| `forge.board` | Optional: a GitHub Project board the skills move issues on. |
| `forge.status` | `board` (default) or `labels`. With `labels` the status of an issue is a label and there is no board: see [Labelstatus instead of a board](#labelstatus-instead-of-a-board). |

The `[policy]` keys (`policy.source`, `policy.ref`) refer to a shared policy repo: see [policy.md](policy.md).

`[forge.board]` is not in the example. When you add it, it needs `project_number`, `project_id`,
`status_field_id`, and `status_options` with an option ID for each of `To do`, `In progress`
and `Done`. `On hold` is no longer needed: parking is the `blocked_issue` label on `Controller`.
See [Opt-in: the board](install.md#opt-in-the-board) for how to look up the IDs.

### Labelstatus instead of a board

If you have no GitHub Project board and want none, set `status = "labels"` under `[forge]`. The
status of an issue is then a *labelstatus* (see the [glossary](woordenlijst.md)): one label per
issue, never two. `lighthouse tick` runs without `[forge.board]`.

```toml
[forge]
kind = "github"
repo = "your-name/your-repo"
status = "labels"
```

The names default to `to-do`, `in-progress` and `controller`, from `labels.status_todo`,
`labels.status_in_progress` and `labels.status_controller` in `[labels]`; they map to the board
statuses `To do`, `In progress` and `Controller`. An issue that is closed counts as `Done`, and
the tick removes its status label. A repo with both `status = "labels"` and a `[forge.board]` table
is a configuration error, and the tick does not serve it. Create the labels once with
`lighthouse init --create-labels`. In label mode there is no priority band: the order comes from
the milestone rank and the blockers.

### Where the worktrees live

`[worktree] root` sets the folder the hooks, the worktree audit and the skills use for worktrees;
without it, that is `.claude/worktrees` in the main checkout.

```toml
[worktree]
root = "../lighthouse-worktrees"   # relative to the main checkout, or absolute
```

- A relative `root` is resolved against the main checkout, never the cwd, so it reads the same from
  a worktree. An absolute `root` is used as it is and may lie outside the repository.
- A `root` outside the repository needs nothing in `.gitignore`. A relative `root` inside it other
  than `.claude/worktrees` (say `.wt`) must go into your `.gitignore` or `.git/info/exclude`
  yourself; lighthouse only knows the default.
- Keep the repository and the worktree root out of a folder a sync client manages (Dropbox,
  OneDrive, iCloud Drive, Google Drive): such a client corrupts a `.git` directory and the worktrees.
  `lighthouse init` warns when the main checkout or the resolved root lies in one; it never blocks.
- The local dispatch adapter ignores `worktree.root`; see [Lokaal](workplace.md#lokaal).

Every other key, with its type and default, is in `schema` and `defaults` of
[`internal/config/config.go`](../internal/config/config.go). A key with a wrong type or value is
an error that names the file and the key. `lighthouse config <key>` prints the value a skill
reads, its default included.

## Your first issue

The chain runs from an issue to a merged PR. Each step names what you type, what you see, and
which hook can step in. Run the skills in Claude Code, in your repository.
To see it as a map, open [The loop](https://corneeldh.github.io/lighthouse/loop.html).
In a clone of the lighthouse repository, run `go run ./tools/servedir docs/site` from its
root and open [the local copy](site/loop.html) at `http://localhost:8000/loop.html`.
What happens within one turn, which skill joins in and which hook steps in, is on
[the session map](https://corneeldh.github.io/lighthouse/session.html), and locally at
[site/session.html](site/session.html).

1. **Write the issue.** Type `/lighthouse-write-issue` and describe the change. You get an issue
   on GitHub with acceptance criteria, in `project.language`.
2. **Start on it.** Type `/lighthouse-start-issue <nr>`. You see a worktree under
   the worktree root (`.claude/worktrees/` unless `[worktree] root` says otherwise) on a branch `issue-<nr>-<slug>`, and one route line:
   `#<nr> Gate <n>[a|b|c]: <route> — <reason>`. Gate `4a` builds directly. Gate `4b` writes a
   plan first and gate `4c` a spec first; both end in a handoff, a start command for a fresh
   session.
3. **Build in the worktree.** `commit-test-gate` runs your `[test_gate] command` before every
   `git commit`; a red run blocks the commit. `main-commit-gate` blocks a commit or push on
   `main`, also through `git -C <path>` or a preceding `cd`. `worktree-check` blocks a write into
   the main checkout on `main` from `standard` on (on `light` it warns).
4. **Open the PR.** Type `/lighthouse-write-pr`. It checks each acceptance criterion on the
   branch and writes the PR body with `Refs #N` and an Evidence table of the proven criteria.
   `pr-create-gate` blocks a `gh pr create` whose body lacks `Closes #N` with evidence,
   `Refs #N — <reason>` or `No issue: <reason>`. `[pr_gate] issue` sets how strict it is:
   `optional` (default) allows `No issue:`, `required` demands an issue, `evidence` also demands
   an Evidence table for `Refs`.
5. **After the merge.** Type `/lighthouse-close-issue <nr>`. The issue is still open: the skill
   runs the Evidence table of the merged PR on the default branch and closes the issue with that
   evidence, or leaves it open with what is missing.

The hooks run only in Claude Code. In Codex and OpenCode the skills and `AGENTS.md` are there,
but no hook is: check the branch yourself before a commit, and run your `[test_gate] command`.
