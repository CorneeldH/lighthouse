---
area: init
summary: "lighthouse init and --upgrade: installs the packs into a repo against a manifest, and uninstall takes them out again."
packages:
  - internal/agentaudit
  - internal/agentsmd
  - internal/config
  - internal/created
  - internal/deps
  - internal/hostconfig
  - internal/initcmd
  - internal/labelmigrate
  - internal/labels
  - internal/manifest
  - internal/packs
  - internal/projectconfig
  - internal/reconcile
  - internal/settings
  - pack
skills:
  - pack/core/skills/upgrade
---

# Init

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/agentaudit](../../internal/agentaudit) | Package agentaudit inventories the agentic configuration of a repository, its user and its plugins, and reports conflicts, overlap with lighthouse hooks and the always-loaded skill surface. |
| [internal/agentsmd](../../internal/agentsmd) | Package agentsmd edits the managed blocks in AGENTS.md (spec, init punt 4). |
| [internal/config](../../internal/config) | Package config reads lighthouse.toml and host.toml. |
| [internal/created](../../internal/created) | Package created records what `lighthouse init` created outside the manifest units, in .lighthouse/created.toml, so `lighthouse uninstall` can undo exactly that. |
| [internal/deps](../../internal/deps) | Package deps checks the tools a package needs (spec, init punt 1). |
| [internal/hostconfig](../../internal/hostconfig) | Package hostconfig locates host.toml, the per-host settings file outside the repository. |
| [internal/initcmd](../../internal/initcmd) | Package initcmd runs `lighthouse init` and `lighthouse init --upgrade`: load the packages, decide per unit against the manifest, show a diff per file, ask, write. |
| [internal/labelmigrate](../../internal/labelmigrate) | Package labelmigrate migrates a repository from the labels needs_mind and needs_hands to needs_session and needs_action, by renaming them in place on the forge. |
| [internal/labels](../../internal/labels) | Package labels creates the labels of the taxonomy file on the forge (GitHub or GitLab), or prints the commands that would. |
| [internal/manifest](../../internal/manifest) | Package manifest reads and writes .lighthouse/manifest.toml, the source of truth for what `lighthouse init` installed (spec, Versiemarker en manifest). |
| [internal/packs](../../internal/packs) | Package packs turns a package directory into units: the files, the managed block in AGENTS.md and the hook registrations that `lighthouse init` installs. |
| [internal/projectconfig](../../internal/projectconfig) | Package projectconfig fills in lighthouse.toml without rewriting it (spec, init punt 2). |
| [internal/reconcile](../../internal/reconcile) | Package reconcile decides, per unit, what `lighthouse init` does with it: compare the desired content (the package), the current content (the repo) and the hash recorded in the manifest. |
| [internal/settings](../../internal/settings) | Package settings merges the hook registrations of the lighthouse packages into .claude/settings.json (spec, init punt 5), and the "language" that follows from the language of the project. |
| [pack](../../pack) | Package pack carries the lighthouse packages inside the binary (spec, decision 2). |
| [pack/core/skills/upgrade](../../pack/core/skills/upgrade) | Use when this repo should move to the lighthouse version that is installed or newest — "upgrade lighthouse", "bring this repo to the new lighthouse", "update the lighthouse pack", /lighthouse-upgrade. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [meta](meta.md), [product](product.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [meta](meta.md), [packs](packs.md), [product](product.md), [usage](usage.md)
<!-- lighthouse:end architecture -->

## What it does

`lighthouse init` writes lighthouse into a repository that is not lighthouse's own: skills, hooks,
workflows, a managed block in `AGENTS.md`, hook registrations in `.claude/settings.json` and the
missing keys of `lighthouse.toml`. `--upgrade` brings an installed repo to the packs of the
binary, and `lighthouse uninstall` removes exactly what init wrote. The manifest in
`.lighthouse/manifest.toml` is the source of truth: it records the hash of every unit init
installed, so a local change is a conflict and never disappears silently. Nothing is written
without approval or `--yes`. Init also holds the configuration readers the rest of the binary
uses (`lighthouse.toml`, `host.toml`).

## Main flows

- **Loading the packs.** The packs are embedded in the binary by the package at the repo root
  (`pack`). `internal/packs` turns a pack directory into units: files, the managed block and the
  hook registrations; `internal/deps` checks the tools a pack needs.
- **Deciding per unit.** `internal/reconcile` compares the desired content, the content in the
  repo and the hash in the manifest (`internal/manifest`) and decides: write, keep, remove or
  conflict. A conflict refuses the whole run unless `--force` is given.
- **Writing.** `internal/initcmd` shows a diff per file, asks, and writes. Shared files get a
  surgical edit instead of a copy: `internal/agentsmd` edits only the managed block of
  `AGENTS.md`, `internal/settings` merges the hook registrations into `.claude/settings.json`,
  and `internal/projectconfig` appends the missing tables of `lighthouse.toml` without rewriting
  it. `internal/created` records what init created outside the units, so that uninstall can undo
  it.
- **Work files.** Next to the rules of the worktree root, init plans the `.gitignore` rule
  `/.lighthouse/work/` and, in `lighthouse.toml`, `paths.specs = ".lighthouse/work/specs"` and
  `paths.plans = ".lighthouse/work/plans"` (`internal/projectconfig`). Only init writes them: the
  defaults of the config readers stay the old docs folders, and a `paths.*` the repo already sets
  is never overwritten. Git decides whether a rule is needed (`git check-ignore`), and uninstall
  removes the rule init added.
- **Labels.** `internal/labels` creates the labels of the taxonomy on GitHub or GitLab;
  `internal/labelmigrate` moves a repo off the old human labels.
- **Configuration.** `internal/config` reads `lighthouse.toml` and `host.toml`;
  `internal/hostconfig` finds `host.toml` outside the repository.
- **Audit after install.** `internal/agentaudit` inventories the agentic configuration of the
  repo, its user and its plugins, and reports overlap with what lighthouse installed; the first
  init runs it.
- **Upgrading a repo.** The `upgrade` skill runs `init --upgrade` in a worktree and commits only
  what it wrote.

## Invariants

- A second `--upgrade` right after the first changes nothing,
  `internal/initcmd/initcmd_test.go:TestUpgradeRightAfterInitIsEmpty` and
  `internal/initcmd/dependabot_test.go:TestSecondUpgradeNoChanges`.
- A locally edited unit refuses the upgrade instead of being overwritten,
  `internal/initcmd/initcmd_test.go:TestUpgradeRefusesLocalEdit`.
- An upgrade never deletes outside the repository, and keeps project files,
  `internal/initcmd/initcmd_test.go:TestUpgradeNeverDeletesOutsideTheRepo` and
  `internal/initcmd/initcmd_test.go:TestUpgradeCleanupKeepsProjectFiles`.
- Init changes only the inside of its own block in `AGENTS.md`,
  `internal/agentsmd/agentsmd_test.go:TestSetReplacesOnlyInside`.
- Merging the hook registrations is idempotent,
  `internal/settings/settings_test.go:TestApplyIsIdempotent`.
- Filling in `lighthouse.toml` keeps everything that was there,
  `internal/projectconfig/projectconfig_test.go:TestAppendKeepsEverything`.
- Uninstall after init gives back the repo with its own content,
  `internal/initcmd/uninstall_test.go:TestUninstallRoundTripWithOwnContent`.
- A second init keeps an existing `paths.specs` and `paths.plans`, and the ignore rule is written
  once, `internal/initcmd/gitignore_test.go:TestInitKeepsExistingPathsValues` and
  `internal/initcmd/gitignore_test.go:TestInitIsIdempotent`.
- Init writes the work paths and the ignore rule on a fresh repo,
  `internal/initcmd/gitignore_test.go:TestInitSetsWorkPathsAndIgnoreRule`.
- The manifest is written deterministically,
  `internal/manifest/manifest_test.go:TestEncodeIsDeterministic`.

## Where to start reading

- `internal/initcmd/initcmd.go`: the run from loading to writing.
- `internal/reconcile/reconcile.go`: the decision per unit.
- `internal/packs/packs.go`: what a unit is.

## Rejected approaches

- A Claude Code plugin: init copies, so that Codex and OpenCode get the skills too (direction
  doc, N1).
- An automatic upgrade of a repo; `/lighthouse-upgrade` always starts by hand (N2).
- Changing the defaults of `paths.specs` and `paths.plans` in the config readers: a repo that
  never upgraded keeps its committed specs working; only `init --upgrade` moves a repo to the work
  directory.

## Known pitfalls

None recorded yet.
