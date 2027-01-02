---
area: init
summary: "lighthouse init and --upgrade: installs the packs into a repo against a manifest, and uninstall takes them out again."
packages:
  - internal/agentaudit
  - internal/agentsview
  - internal/agentsmd
  - internal/config
  - internal/created
  - internal/deps
  - internal/hostconfig
  - internal/initcmd
  - internal/labelmigrate
  - internal/labels
  - internal/localinstall
  - internal/manifest
  - internal/otelenv
  - internal/packs
  - internal/policy
  - internal/projectconfig
  - internal/reconcile
  - internal/settings
  - internal/versionskew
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
| [internal/agentsview](../../internal/agentsview) | Package agentsview knows the optional agentsview integration: how to recognise a running instance and the paths of its API and pages. |
| [internal/config](../../internal/config) | Package config reads lighthouse.toml and host.toml. |
| [internal/created](../../internal/created) | Package created records what `lighthouse init` created outside the manifest units, in .lighthouse/created.toml, so `lighthouse uninstall` can undo exactly that. |
| [internal/deps](../../internal/deps) | Package deps checks the tools a package needs (spec, init punt 1). |
| [internal/hostconfig](../../internal/hostconfig) | Package hostconfig locates host.toml, the per-host settings file outside the repository. |
| [internal/initcmd](../../internal/initcmd) | Package initcmd runs `lighthouse init` and `lighthouse init --upgrade`: load the packages, decide per unit against the manifest, show a diff per file, ask, write. |
| [internal/labelmigrate](../../internal/labelmigrate) | Package labelmigrate migrates a repository from the labels needs_mind and needs_hands to needs_session and needs_action, by renaming them in place on the forge. |
| [internal/labels](../../internal/labels) | Package labels creates the labels of the taxonomy file on the forge (GitHub or GitLab), or prints the commands that would. |
| [internal/localinstall](../../internal/localinstall) | Package localinstall knows the files of a local install (`lighthouse init --local`, #1065): lighthouse keeps git status clean there, so it writes the hook registrations and the instruction blocks to the files Claude Code reads but git does not track. |
| [internal/manifest](../../internal/manifest) | Package manifest reads and writes .lighthouse/manifest.toml, the source of truth for what `lighthouse init` installed (spec, Versiemarker en manifest). |
| [internal/otelenv](../../internal/otelenv) | Package otelenv holds the pure logic of the OTel block that init writes: the environment of the user settings, the one every contributor of a repo shares, and the merge of the user's own resource attributes. |
| [internal/packs](../../internal/packs) | Package packs turns a package directory into units: the files, the managed block in AGENTS.md and the hook registrations that `lighthouse init` installs. |
| [internal/policy](../../internal/policy) | Package policy resolves a policy source (a git repository plus a path in it) pinned to a commit ref. |
| [internal/projectconfig](../../internal/projectconfig) | Package projectconfig fills in lighthouse.toml without rewriting it (spec, init punt 2). |
| [internal/reconcile](../../internal/reconcile) | Package reconcile decides, per unit, what `lighthouse init` does with it: compare the desired content (the package), the current content (the repo) and the hash recorded in the manifest. |
| [internal/settings](../../internal/settings) | Package settings merges the hook registrations of the lighthouse packages into .claude/settings.json (spec, init punt 5), and the "language" that follows from the language of the project. |
| [internal/versionskew](../../internal/versionskew) | Package versionskew compares the lighthouse version a repository was last upgraded to with the version of the running binary. |
| [pack](../../pack) | Package pack carries the lighthouse packages inside the binary (spec, decision 2). |
| [pack/core/skills/upgrade](../../pack/core/skills/upgrade) | Use when this repo should move to the lighthouse version that is installed or newest — "upgrade lighthouse", "bring this repo to the new lighthouse", "update the lighthouse pack", /lighthouse-upgrade. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [meta](meta.md), [product](product.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [meta](meta.md), [packs](packs.md), [product](product.md), [server](server.md), [settings](settings.md), [usage](usage.md)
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

`--upgrade` rewrites a `[test_gate] command` that is exactly `uv run pytest -q` to
`python3 .lighthouse/scripts/gate_python.py -- uv run pytest -q` when `gate_python.py` is installed
(`rewriteGateDefault`, `internal/initcmd/gatecommand.go`); any other command stays literal.

`internal/policy` resolves `[policy] source` and `ref`: a git repository plus path (`github:owner/repo[/path]`, `file:///dir[#path]`, `<url-or-absolute-dir>[#path]`; a relative path, a leading `-` and `<helper>::` are refused) and a full commit sha, fetched per sha into `<state>/lighthouse/policy/<sha>-<hash8>/` and checked for a `policy.toml` with `format = 1`. `ref` moves only on purpose: an interactive `--upgrade` proposes it, `--policy-update` does it, `--yes` alone never. See [policy.md](../policy.md).

## Main flows

- **Loading the packs.** The packs are embedded in the binary by the package at the repo root
  (`pack`). `internal/packs` turns a pack directory into units: files, the managed block and the
  hook registrations; `internal/deps` checks the tools a pack needs.
- **Deciding per unit.** `internal/reconcile` compares the desired content, the content in the
  repo and the hash in the manifest (`internal/manifest`) and decides: write, keep, remove or
  conflict. A conflict refuses the whole run unless `--force` is given.
- **Writing.** `internal/initcmd` shows a diff per file, asks, and writes. Shared files get a
  surgical edit instead of a copy: `internal/agentsmd` edits only the managed block of `AGENTS.md`,
  `internal/settings` merges the hook registrations into `.claude/settings.json`, and
  `internal/projectconfig` appends the missing tables of `lighthouse.toml` without rewriting it.
  `internal/created` records what init created outside the units, so that uninstall can undo it.
- **Superpowers plugin.** `internal/settings` sets `enabledPlugins."superpowers@superpowers-dev"` to `true` in `.claude/settings.json`; an existing value stays. Init installs no plugin.
- **Auto-mode dialog.** `internal/settings` sets `skillOverrides."auto-mode-setup"` to `"off"` so a headless controller run never opens its dialog (#1196); why: [workplace.md](../workplace.md).
- **Work files.** Next to the rules of the worktree root, init plans the `.gitignore` rule
  `/.lighthouse/work/` and, in `lighthouse.toml`, `paths.specs = ".lighthouse/work/specs"` and
  `paths.plans = ".lighthouse/work/plans"` (`internal/projectconfig`). Only init writes them: the
  defaults of the config readers stay the old docs folders, and a `paths.*` the repo already sets
  is never overwritten. Git decides whether a rule is needed (`git check-ignore`), and uninstall
  removes the rule init added.
- **Headings.** `pack/core/headings.toml` carries each protocol kind's heading in both languages. The `triage_estimate*` keys (#1227, among them `triage_estimate_invalid`) label the estimate line of the triage comment ([dispatcher.md](dispatcher.md)). `reason_sensitive_refs` labels a run Returned because a forge write was refused by the sensitive-refs check, `internal/dispatch/decide_sensitiverefs_test.go:TestRefusedWriteReturnsIssueWithFixedReason`.
- **Labels.** `internal/labels` creates the labels of the taxonomy on GitHub or GitLab;
  `internal/labelmigrate` moves a repo off the old human labels.
- **Configuration.** `internal/config` reads `lighthouse.toml` (with the UI evidence keys
  `evidence.ui_*`, [ui-evidence.md](../ui-evidence.md)) and `host.toml`; `internal/hostconfig`
  finds `host.toml` outside the repository. `[dispatch] memory_max_gb` (non-negative, `0` or absent: no limit) is the memory limit of a run's unit (`dispatch.MemoryMaxGB`). `scratch_tmpdir` of a profile (`Profile.ScratchTmpdir`, default false, refused next to `node`) says that its target takes `CLAUDE_CODE_TMPDIR` in the carrier ([tick.md](../tick.md#scratchpads-van-claude-code)). `[dispatch.question_judge]` (`hostconfig.QuestionJudge`: `settings`, a Claude settings file, and `env`, the variables the judge may see) is optional; without it the `question` decision point cannot use `agent` ([tick.md](../tick.md#dispatchquestion_judge)). `[dispatch.judges.<point>]` (`hostconfig.Dispatch.Judges`, points in `hostconfig.JudgePoints`: `question`, `resume`, `adopt`, `permission`, `design`, `ci-rerun`) gives one point its own judge; `Dispatch.JudgeOf` falls back on `question_judge` ([tick.md](../tick.md#dispatchjudgespunt)).
- **Unknown keys and version skew.** The strict readers (`config.Load` and `internal/repoconfig` for `lighthouse.toml`, the complexity reader for `complexity-baseline.toml`, through `config.UnknownKeyError`) refuse a key the binary does not know, with rc 2. `internal/versionskew` compares the version in `.lighthouse/manifest.toml` with the binary version, and the error has four branches: equal, and `dev` or any version that is not a release tag (not comparable), count as no skew, so the key is a typo (`<file>: unknown key <key>`); a repo older than the binary is a typo too; only a repo newer than the binary gives the one version message, `lighthouse self-update`.
  - Tables that another reader owns (`controller`, `experiment`, `map`, `pins`, `schedule`, `vuln_scan`) are skipped by `config.Load`; of those only `controller.triage`, `schedule`, `experiment` and `map` are checked by their own strict reader, so `controller` (the rest), `pins` and `vuln_scan` are not strictly checked yet (known follow-up). The free-form tables (`components`, the option tables) are not checked. `config.RemovedKeys` lists the keys that left the schema; a key with a `Hint` names its own cleanup route, any other is removed by `init --upgrade` (`projectconfig.RemoveKeys`), which reports each key. `init` reads with `config.LoadTolerant`, so a repo with a stale key can still be upgraded.
- **agentsview.** `internal/agentsview` pings agentsview (`GET /api/ping`) and is the Session API client of `telemetry collect` for Codex and OpenCode (#793, [telemetry-bronnen](../telemetry-bronnen.md)), and reads the health grade and friction counts of a closed session as score records (#832, [scores](../scores.md#de-scores-agentsview-832)). The first init offers it through `offerAgentsview` (default `http://127.0.0.1:8080`, or `--agentsview-url`) and writes `[agentsview]` plus `[dispatch] transcript_url` into `host.toml`; a no writes `enabled = false`. `init --upgrade` asks nothing, at most one note naming the two lines.
- **OTel-collector.** `offerOtelCollector` (`internal/initcmd/otelcollector.go`) follows `offerAgentsview`: one question without an `[otel_collector]` table (a no writes `enabled = false`, an empty answer nothing). A yes writes the table, `[telemetry] otel_dir`, `otelcol.yaml` (0600, `internal/otelcollector`) and the systemd user unit; it shows the enable command and the `settings.json` line (`showOtelHints`, also when the environment block below is on), never a header value. `--yes` forwards nothing, `--upgrade` only notes. See [install](../install.md#otel-collector-en-fan-out).
- **OTel environment.** `offerOtelEnv` (`internal/initcmd/otelenv.go`) runs in `finishOffers` after `offerOtelCollector`, not in `planSettings`: it needs the answer about the collector, the `forward` decision and the user's `host.toml`, none of which exist while the settings plan is built, and it must not make the content of a tracked file depend on who runs init. It does nothing without an enabled `[otel_collector]`. Claude Code ignores the telemetry keys in project and local settings (only off values apply), so the keys are split over three files: `otelenv.UserEnv` (the six harness-ignored keys) goes to the user settings (`CLAUDE_CONFIG_DIR` or `~/.claude`, `userTarget`), `otelenv.SharedEnv` (`OTEL_RESOURCE_ATTRIBUTES` with `lighthouse.repo=<repo>`, identical for everyone) to `.claude/settings.json`, and the merged personal attributes of the user to the personal settings file (`settings.local.json`), only when git ignores it.
  - The user file is shared by all the user's repos, so it is written only after an interactive `y` (`claudeEnvChosen`) or with stored `claude_env = true`; `--yes` never writes it and only notes what is missing, `--upgrade` asks nothing, adds no key and maintains it only for `claude_env = true`. A differing value is never overwritten: `kept:` shows current and wanted (userinfo redacted, header values never printed). Every key written gets a fingerprint in `[otel_blocks]` of `created.toml`, the user keys as `user:settings.json#NAME` (no home path, file not in `created.Files`); a user record counts only where this user's file still holds the fingerprint, and a record of a personal file absent from the checkout is a colleague's and stays.
  - `uninstall` (`revertOtelBlocks`, `planUserOtel`) removes project keys that still match their fingerprint and user keys only with a match and `claude_env = true` (`userOptedIn`), prints an all-repos note, never deletes the user file and keeps the rest with `kept:`. `--yes` never accepts the forward suggestion. Codex skips `otel` in project-local config, so nothing is written for it. See [install](../install.md#omgeving-voor-interactieve-sessies).
- **Audit after install.** `internal/agentaudit` inventories the agentic configuration and reports overlap; the first init runs it (`COULD NOT CHECK` for `plugin:superpowers` without its marketplace).
- **Levels.** `internal/initcmd/levels.go` resolves `level` plus the `[components]` overrides into
  `.lighthouse/components.toml`, a file unit of the `core` pack. A component set to `off` is not
  installed and the hooks only read that file; `init --upgrade --level <name>` switches. The
  runtime side of the stands is in [core](core.md). The `[prevents]` table of a `levels.toml` is
  read at runtime only; init writes nothing of it to `components.toml`.
- **Required tools per level.** `levelRequires` (`internal/initcmd/select.go`) drops the units whose component is `off` from every requirement, so `gitleaks` (`requires.toml`: `gitleaks = ["secret-scan"]`) is missing on `standard` and `strict`, not on `light`, `internal/initcmd/select_test.go`. `reportAfterWrite` warns about the `[test_gate] command` only when its `testGate` stand (`commit-test-gate`) is not `off`.
- **Advice for an ignored directory.** For a `dir/` rule `ignoreFix` calls `dirIgnoreAdvice`: git cannot re-include below an ignored directory with a bare `!<path>`, so it prints `!.claude/`, `.claude/*`, then `!.claude/<entry>` per installed entry, and `git check-ignore -q` is then silent (`-v` still prints the matching rule), `internal/initcmd/initcmd_test.go:TestWarnIgnoredAdviceSilencesCheckIgnore`.
- **Guide against the levels.** `internal/repopins/docs_test.go` ties `docs/site/agents/install.md` to the code: `TestAgentGuideAsksNothingTheLevelTurnsOff`, `TestAgentGuideNamesEveryRequiredTool` and `TestEveryRequiredToolHasInstallPerOS`. The workflow `guide-init` runs the guide's init steps on Linux and in Git Bash on Windows in a repo that ignores `.claude/` (`ci/guide-init.sh`, [product](product.md)). The site shows the guide of the latest release (`ci/guidepin`, [releasing](../releasing.md)); `guide-init` still tests the guide on `main` and on a PR, where it is changed.
- **Worktree-only run.** `Options.WorktreeOnly` writes nothing outside the worktree (no shared git
  dir, `host.toml`, labels or forge settings); `internal/settingspr` uses it. See [server](server.md).
- **Local mode.** `init --local` (`[init] local`, read by [localinstall](../../internal/localinstall)) keeps `git status` empty: the core block goes to CLAUDE.local.md (with `@AGENTS.md` when only AGENTS.md exists), the hooks to settings.local.json, a `# lighthouse:begin/end` block to `<git-common-dir>/info/exclude`; no workflows, seeds, ignore files or forge security settings; it refuses tracked targets, `--labels`, `--direction` and a normal install, and uninstall undoes it (also when lighthouse.toml is gone: created.toml records the exclude lines). A new linked worktree has none of the ignored files: `init` there (seedWorktree, `internal/initcmd/local.go`) copies lighthouse.toml, the manifest and created.toml byte for byte from the checkout with a local install, runs as an `--upgrade`, and treats a unit the manifest lists but the worktree lacks as a replace, not a conflict (a block edited by hand stays one); the exclude block is in the common git dir already.
  - `lighthouse-start-issue` runs `lighthouse init --upgrade --yes` in a new worktree without lighthouse.toml. Not yet: Codex, OpenCode. Term: [glossary](../woordenlijst.md).
- **Files outside the units.** Init seeds `.github/dependabot.yml` (one block per ecosystem it
  finds), the labels file (`--labels`) and the direction documents (`--direction`) once, adds the
  `.gitattributes` rules, and proposes `~/.config/lighthouse/host.toml` only when `tailscale ip -4`
  answers. Uninstall leaves the seeded files, the host file and the labels on the forge in place
  and reports them. An existing seeded file is reported as `<kind>: <path> present`, the direction
  documents as one line (`direction: 3 documents present`); `[init] dependabot = false` declines
  the seeding, also over an existing file, `internal/initcmd/dependabot_test.go:TestInitDependabotOffLeavesExistingFile`,
  `internal/initcmd/direction_test.go:TestUpgradeNoChangesIsQuiet`. `--upgrade` never edits an existing strategy: one that lacks the *deliberately open* heading gets one line, `direction: <path> lacks ## <heading>; see docs/richting.md`.
- **Sensitive-refs seed.** With `sensitive-refs` named `on` in `[components]` (off at every level), init seeds `.sensitive-refs.toml` once like `.gitleaks.toml` (an existing file is the project's), keeps the `sensitive-refs` call in the pre-push block (`secretscan.Render`) and installs the workflow, `internal/initcmd/prepushhook_test.go`.
- **Glossary template.** On `standard` and `strict` (component `glossary`; off on `light`) init seeds `pack/core/templates/glossary.md` at `[paths] glossary`. It is
  `Pack.GlossaryTemplate`, not a manifest unit: a unit would conflict on every `--upgrade` once the file is filled in. An existing file is the project's, never overwritten, not even with `--force`.
  The sha256 goes to `seeds` in `.lighthouse/created.toml`; uninstall removes the file only while it has that content, else it reports `kept:`. A repo with its glossary elsewhere also gets the
  default file on `init --upgrade`, unless it sets `[paths] glossary` or turns the component off. The core block of `AGENTS.md` points agents at `lighthouse config paths.glossary` (here [woordenlijst.md](../woordenlijst.md)).
- **Imports baseline.** A first init records the undeclared imports of the language packs (not node) in the imports-baseline file, so the gates skip pre-init debt; a failing checker never changes the exit code. [levels.md](../levels.md#the-imports-gate-and-its-baseline).
- **Checks after writing.** Init runs the agent audit (first init or `--audit`),
  `lighthouse check-hooks` and the lint check; they write to stderr and never change the exit code, also when `check-hooks` gives 3,
  `internal/cli/checkhooks_test.go:TestCheckHooksFailureKeepsInitExit`.
- **Security settings.** In a public GitHub repo init adds `lighthouse-dependency-review.yml` and
  proposes Dependabot alerts, security updates and CodeQL default setup in the same diff, under the
  same approval. `[security] github` in `lighthouse.toml` lists what a repo wants; an empty list
  switches it off and init then does not read the forge.
- **Packs behind the binary.** The tick (not init) opens one rolling issue per repo when the
  manifest on the default branch is at least a minor behind the binary (`dev` is never behind), on
  `To do`; the upgrade itself runs through `/lighthouse-upgrade`.
- **Upgrading a repo.** The `upgrade` skill runs `init --upgrade` in a worktree and commits only what it wrote.
- **The voluntary pack `demo-video`.** `init --pack demo-video` installs the skill `demo-video` and its Python engine under `.lighthouse/scripts/` (folder `demo_video`) (script owner `base`, tracked in the manifest like any file unit); no other pack proposes it (`proposed_when: only with --pack demo-video`). The keys `demo_video.dir`, `demo_video.voice`, `demo_video.voice_id` (`voice` wins; a name is looked up with the key's `voices_read` right, Bart and an ID need none) and `demo_video.model_id` live in `internal/config`; the ElevenLabs key itself is never config: it comes from `ELEVENLABS_API_KEY`. The engine command `scan` checks every file of the video folder for that key before delivery (exit 1 when found, 2 when there is no usable key, 3 when it could not read).
- **Unknown-key check and `[question_rights]` (#877).** `internal/config` knows the table `[question_rights]` of `lighthouse.toml`, so a binary with the table in its schema does not stop on it as an unknown key; its values are read by `internal/questionright`.

## Invariants

- A script that a pack installs under `.lighthouse/scripts/` is lighthouse's, replaced by `init --upgrade`; it is no code of
  the repo. `pack/python` therefore ships `scripts/ruff.toml` next to it, tracked in the manifest like any file unit, so
  `uninstall` removes it, `internal/packs/core_test.go`.
- `review.security_paths` is a known `lighthouse.toml` key (a list of globs, with a default that
  covers hooks, workflows and auth, token, secret and credential files); a config without it still
  resolves to that default, `tests/pack/fixtures/config/defaults/expect.json` and
  `internal/config/parity_test.go:TestParityWithConfigPy`.
- A second `--upgrade` right after the first changes nothing,
  `internal/initcmd/initcmd_test.go:TestUpgradeRightAfterInitIsEmpty` and
  `internal/initcmd/dependabot_test.go:TestSecondUpgradeNoChanges`.
- A locally edited unit refuses the upgrade instead of being overwritten,
  `internal/initcmd/initcmd_test.go:TestUpgradeRefusesLocalEdit`.
- A missing file that git ignores is no local change: an ignored file never reaches a commit, so a
  fresh worktree lacks it (such as `.agents/skills/` when the repo ignores `.agents`). `--upgrade`
  writes it again instead of refusing; a missing file git does not ignore stays a conflict (deleted
  on purpose). The ignore warning names the way out: remove the rule or add a `!` exception,
  `internal/initcmd/initcmd_test.go:TestUpgradeRewritesMissingIgnoredUnit` and
  `internal/initcmd/initcmd_test.go:TestUpgradeRefusesMissingTrackedUnit`.
- A file that differs from what lighthouse wrote only in `\r\n` counts as untouched, so `--upgrade`
  rewrites it with LF without `--force`; a lone `\r` still conflicts,
  `internal/reconcile/reconcile_test.go:TestDecideCRLFOnlyIsUntouched`,
  `internal/reconcile/reconcile_test.go:TestDecideLoneCRStaysConflict` and
  `internal/initcmd/initcmd_test.go:TestUpgradeRepairsCRLFHookWithoutForce`.
- Init only appends to `.gitattributes` (`*.sh eol=lf`, and the hooks directory unless a line
  already sets `eol=lf` for it) and never removes a rule,
  `internal/initcmd/gitattributes_test.go:TestEnsureGitattributes`.
- An upgrade never deletes outside the repository, and keeps project files,
  `internal/initcmd/initcmd_test.go:TestUpgradeNeverDeletesOutsideTheRepo` and
  `internal/initcmd/initcmd_test.go:TestUpgradeCleanupKeepsProjectFiles`.
- Init changes only the inside of its own block in `AGENTS.md`,
  `internal/agentsmd/agentsmd_test.go:TestSetReplacesOnlyInside`.
- Merging the hook registrations is idempotent,
  `internal/settings/settings_test.go:TestApplyIsIdempotent`.
- Filling in `lighthouse.toml` keeps everything that was there, and a second init keeps an existing
  `paths.specs` and `paths.plans` and writes the ignore rule once,
  `internal/projectconfig/projectconfig_test.go:TestAppendKeepsEverything`,
  `internal/initcmd/gitignore_test.go:TestInitKeepsExistingPathsValues` and
  `internal/initcmd/gitignore_test.go:TestInitIsIdempotent`.
- A local install never writes or changes a tracked path, and uninstall of it leaves them byte-identical, `internal/initcmd/local_test.go:TestUninstallLocalLeavesTrackedFiles`, `internal/initcmd/local_test.go:TestUninstallLocalWithoutConfigStaysLocal` and `internal/initcmd/roundtrip_property_test.go:TestPropertyLocalRoundTrip`.
- Init writes the work paths and the ignore rule on a fresh repo,
  `internal/initcmd/gitignore_test.go:TestInitSetsWorkPathsAndIgnoreRule`.
- The manifest is written deterministically,
  `internal/manifest/manifest_test.go:TestEncodeIsDeterministic`.
- Uninstall after init gives back the repo with its own content; it refuses a locally edited
  unit without `--force` and then writes nothing,
  `internal/initcmd/uninstall_test.go:TestUninstallRoundTripWithOwnContent` and
  `internal/initcmd/uninstall_test.go:TestUninstallRefusesLocalEdit`.
- Uninstall removes `manifest.toml` and `created.toml` last, so a run that fails halfway can be
  repeated, `internal/initcmd/uninstall_test.go:TestUninstallLastTwoPathsAndResume`.
- Uninstall undoes only what init recorded in `.lighthouse/created.toml`; without it, it removes
  the units and reports the rest instead of guessing. The record only grows,
  `internal/initcmd/uninstall_test.go:TestUninstallWithoutCreatedToml` and
  `internal/created/created_test.go:TestMergeOnlyGrows`.
- Init sets GitHub security settings only after a typed `y`, never under `--yes`, and only turns
  settings on; a failed write is a warning. A private or internal repo gets nothing, and an
  installed `lighthouse-dependency-review.yml` is removed,
  `internal/initcmd/security_init_test.go:TestSecurityInitYesWritesFilesButSetsNoSetting`,
  `internal/initcmd/security_init_test.go:TestSecurityInitOtherFailureGoesOn` and
  `internal/initcmd/security_init_test.go:TestSecurityInitPrivateRemovesInstalledUnit`.
- The hook check init runs after writing prints to stderr and is quiet (one summary line), so stdout stays `No changes.`
  and that is the last line; the audit reads only, `internal/initcmd/initcmd_test.go:TestCheckHooksRunsOnNoChanges`,
  `internal/agentaudit/run_test.go:TestRunWritesNothing` and [init-report.md](../init-report.md). The note for a `paths.specs` or `paths.plans` that git tracks (`warnTrackedWorkPaths`) goes there too.
- The word budget of the instruction blocks is a warning: init still writes above the ceiling,
  `internal/initcmd/budget_test.go:TestBudgetWarnsOverCeilingAndStillWrites`.
- A repo whose `lighthouse.toml` has no `level` behaves as `strict`, and `--upgrade` does not write
  the key by itself, `internal/initcmd/levels_test.go:TestInitRepoWithoutLevelActsAsStrict` and
  `internal/initcmd/levels_test.go:TestUpgradeWithoutLevelDoesNotWriteIt`.
- A level never changes `permissions.allow`,
  `internal/initcmd/levels_test.go:TestLevelsNeverChangePermissions`.
- `worktree-check` is on the `blocking` list at `standard` and `strict`, not at `light`,
  `internal/initcmd/levels_test.go:TestBlockingHoldsWorktreeCheckFromStandard`.
- `filterOnFailureUnits` runs after `filterBlockingUnits` in `applyLevels`: a hook entry keeps `"onFailure": "block"` only when its
  stand is `on` and the level does not make it warn only (`levels.WarnsOnly`, as `worktree-check` at `light`); otherwise init strips
  it. A level switch or `--upgrade` adds or removes the field in `.claude/settings.json`,
  `internal/initcmd/levels_test.go:TestOnFailureSwitchRoundTrip` and `TestUpgradeAddsOnFailureToExistingInstall`. Claude Code blocks on it
  from **2.1.295** (default hook timeout 600 s).
- `worktree-check` reads its level from the session's `components.toml`, and a missing one counts
  as strict, `internal/hooks/worktreecheck_test.go:TestWorktreeCheckWithoutComponentsFileBlocks`;
  what the hook blocks and leaves free is a [core](core.md) invariant.
- `config.Load` checks only the shape of `level` and `[components]`; an unknown name is an error
  only in init, so a gate never fails on a name,
  `internal/config/config_test.go:TestUnknownLevelNameIsNotAnError` and
  `internal/initcmd/levels_test.go:TestUnknownLevelNamesTheValidOnes`.
- Files init seeds once (`.github/dependabot.yml`, the labels file, the direction documents) are never overwritten, also not with `--force`, `internal/initcmd/dependabot_test.go:TestUpgradeLeavesExistingDependabot` and `internal/initcmd/direction_test.go:TestUpgradeNeverOverwritesLocalEdits`.
- Labels on the forge are created only with `--create-labels`, and that flag is the approval,
  `internal/initcmd/labels_test.go:TestLabelsDefaultSyncUsesLabelsPackage`,
  `internal/initcmd/labels_test.go:TestCreateLabelsDefaultSyncCreates` and
  `internal/initcmd/labels_test.go:TestCreateLabelsSkipsUpgradeDiffQuestion`; in label mode (`[forge] status = "labels"`) it adds the status labels, `internal/labels/labels_test.go:TestSyncCreatesMissingStatusLabels`.
- The `upgrade` skill stops on `refused:` and never forces a conflict,
  `internal/packcontract/upgrade_test.go:TestUpgradeNeverForcesAConflict`.
- A workflow that is not installed because a `ci.bot_*` key is missing says where to read about it
  (`docs/install.md`, section "Opt-in: the unblock lane"); any other missing key gets no pointer,
  `internal/initcmd/initcmd_test.go:TestInitNotInstalledNamesUnblockSection` and
  `internal/initcmd/initcmd_test.go:TestInitNotInstalledOtherKeyHasNoHint`.
- For every level and every random set of component overrides (seed 856, ten sets per level),
  `init` followed by `init --upgrade` says `No changes.`, and `init` followed by `uninstall`
  restores the tree, with or without own project content. A `lighthouse.toml` that existed before
  `init` stays outside this round trip: init adds keys to it and uninstall leaves it,
  `internal/initcmd/roundtrip_property_test.go:TestPropertyInitRoundTrip`.
- `config.Parse` never panics on any `lighthouse.toml` text and returns a non-nil `Config` when it
  accepts one; `host.toml` and the host config loaders are outside this fuzz test,
  `internal/config/fuzz_test.go:FuzzParse` (a short fuzz run in CI, job `go-fuzz`, see
  [meta](meta.md)).

## Where to start reading

- `internal/initcmd/initcmd.go`: the run from loading to writing.
- `internal/reconcile/reconcile.go`: the decision per unit.
- `internal/packs/packs.go`: what a unit is.

## Rejected approaches

- A plugin (Claude Code, Codex or OpenCode; direction doc, N1): three formats and install routes, per user or host so a clone, CI or controller run lacks it, and it writes no repo files (`AGENTS.md` block, workflows, `lighthouse.toml`).
- An automatic upgrade of a repo; `/lighthouse-upgrade` always starts by hand (N2).
- Changing the defaults of `paths.specs` and `paths.plans` in the readers: a repo that never upgraded keeps its committed specs; only `init --upgrade` moves it.
- Registering hooks in exec form (no shell) to avoid Git Bash on Windows: `run.sh` blocks fail-closed when the binary is missing and one shell-form registration serves every platform.
- Uninstall as its own package or `init --remove`: it is a mode of `internal/initcmd`, so reconcile, the conflict gate and the diff exist once.
- Removing what init wrote by recognising patterns: it would hit the project's own lines, so init records what it created.
- Keeping that record in the manifest: `manifest.Read` rejects unknown keys, so `.lighthouse/created.toml` is a separate file.
- CodeQL as an advanced workflow unit: init turns on default setup, so there is no workflow to bump.
- Dependabot alerts and the other security settings on a private repo: the local scanner per language pack is the one source there, and dependency review and CodeQL need Advanced Security.
- Installing every component and reading its stand at runtime: `off` means not installed, while the shell hooks of the language packs only know `off` and `on`.
- An own CLI around the binary to fetch the policy: `init` owns the git calls and the cache already.
- Guessing the policy from the git remote: a remote names no policy repo; the user or `host.toml` gives the source.
- An environment variable for the policy source: invisible in the repo; `[policy]` is committed and reviewable.
- A tick that opens the upgrade PR itself: that would skip the checks of `/lighthouse-upgrade`.
- An upgrade skill that fetches a tag or installs a binary itself: a binary only comes from `lighthouse self-update`.

## Known pitfalls

- A binary older than the manifest, or a `dev` build, gives no sensible comparison: the `upgrade` skill stops and the tick stays silent.
- `init` rewrites `.claude/settings.json` through `orderedjson`, so non-canonical formatting is lost; the round-trip tests compare JSON content, not bytes.
- A piped `y` (`echo y | lighthouse init`) is a typed answer and sets the GitHub security settings with the admin token of the user; init cannot tell a terminal from a pipe.
- Hook scripts with CRLF line endings fail open (a `run.sh` with CRLF does not start). Git for Windows checks files out as CRLF, which is why reconcile ignores CRLF and init adds the
  `.gitattributes` rules. `lighthouse check-hooks` skips binary files (a NUL byte) and files that
  `git check-ignore` names (such as `__pycache__/*.pyc`): `\r\n` is plain data there.
- On native Windows without Git Bash a `sh` hook silently blocks nothing; `lighthouse check-hooks` is the check for that (see [core](core.md)).
