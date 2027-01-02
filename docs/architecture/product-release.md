---
area: product
---

# Product: install, release and site

Part of the [product](product.md) area: the version and self-update, the release workflows, the website and the install page.

## Main flows

- **Version and self-update.** `internal/version` reports the build-time version and reads `vcs.revision` and `vcs.modified` from the build info;
  `lighthouse version` adds `ui: <commit> (<status>)`, the commit and status (`ok`, `stale`, `unknown`, `release`) of the embedded UI from `internal/web`. `internal/selfupdate`
  replaces the binary with the newest release of its channel (checksum verified, no downgrade).
  `--channel release|dev` stores it in `~/.config/lighthouse/channel`: `release` reads `/releases/latest`,
  `dev` the highest semver of the release list (drafts skipped). The new binary then runs hidden
  `self-update --check-repos`: a `repo <dir> does not load: <error>` line per failing `[dispatch] repos` entry (exit 0).
- **Releases.** The release workflows tag and publish; a hand-set tag is not the way (see `docs/releasing.md`). `ci/changelog` (meta) assembles the notes from `changelog.d/`.
- **The website.** `docs/site/` is a static site (HTML, CSS, ES modules; no build step, framework or external library), published by `pages.yml`, with `agents/install.md` taken from the latest release (`ci/guidepin`, `docs/releasing.md`). One component, `docs/site/map.js`,
  draws the maps from hand-written JSON in `docs/site/data/`. The node tests
  (`node --test "docs/site/test/*.test.mjs"`) compare that JSON with `pack/`, `hooks.json`,
  `config.py`, `build.yml` and `internal/initcmd/testdata/places.golden`, so a map cannot go stale
  silently; run them after touching `docs/site/` (a reader listed for a key, a skill too, must name it in its text). `tools/servedir` serves it locally.
- **The install page.** `docs/site/install.html` leads with a block per platform that downloads the binary and `SHA256SUMS` from `releases/latest/download/`, verifies the checksum and only
  then moves the binary to `~/.local/bin`. `docs/site/platform.js` picks the platform;
  `docs/site/download.js` opens that block and fills the release label.

## Invariants

- Self-update keeps the old binary on a bad checksum and never downgrades,
  `internal/selfupdate/selfupdate_test.go:TestRunKeepsBinaryOnBadChecksum` and
  `internal/selfupdate/selfupdate_test.go:TestRunNeverDowngrades`.
- A release waits for the macOS tests, `internal/repopins/release_test.go:TestReleaseWaitsForMacOS`, and pushes its tag and
  branch atomically, `internal/repopins/release_test.go:TestReleasePushesAtomically`.
- `self-update` skips only the literal version `dev`, refuses native Windows, sends the GitHub token to the API only
  (never to the asset and checksum downloads) and replaces the target of a symlink, not the link,
  `internal/selfupdate/selfupdate_test.go:TestRunSkipsDevBuild`, `internal/selfupdate/selfupdate_test.go:TestRunRejectsWindows`,
  `internal/selfupdate/selfupdate_test.go:TestRunSendsTokenToAPIOnlyNotToDownloads` and
  `internal/selfupdate/selfupdate_test.go:TestRunReplacesSymlinkTarget`.
- Only a workflow makes a tag, and only the train decides when: `release.yml` has no `push` or `schedule` trigger, so a
  release comes from a merged release PR on a `release/vX.Y` branch,
  `internal/repopins/releasetrain_test.go:TestReleaseHasNoPushOrScheduleTrigger`.
- The sync of `CHANGELOG.md` to `main` pushes as the App `paia-bot`, the only entry in the bypass list of the
  ruleset of `main`, and the train hands over its key by name, `internal/repopins/releasetrain_test.go:TestReleaseSyncPushesAsTheBypassApp`;
  it stays a job of its own after the tag, `internal/repopins/releasetrain_test.go:TestReleaseSyncIsSeparateStep`.
- The release logic always comes from `main`, also on a release branch,
  `internal/repopins/releasetrain_test.go:TestTrainChecksOutLogicFromMain`; a release is refused when something
  was merged after the soak, `internal/repopins/releasetrain_test.go:TestReleaseRefusesWhenParentIsNotTheRCSource`.
- A fragment an earlier release shipped is never released again, whatever the merge order; the source is git, not
  `CHANGELOG.md`, `ci/changelog/released_test.go:TestReleasedFragmentIsNotRereleased`.
- The tag carries the built UI (`internal/web/dist`), built in a read-only job: no job that holds
  a write token runs `npm`, and a retry never rebuilds,
  `internal/repopins/release_test.go:TestWritingJobsRunNoNPM` and
  `internal/repopins/release_test.go:TestReleaseRetryDoesNotRebuild`; publishing needs the
  `go-install` job, `internal/repopins/release_test.go:TestPublishNeedsGoInstall`.
- `contents: write` sits only in the jobs that tag or publish, and no workflow interpolates an expression in a `run:`
  script, `internal/repopins/release_test.go:TestWritePermissionOnlyWhereNeeded` and
  `internal/repopins/release_test.go:TestNoInputsInRunScripts`.
- A manual `prerelease.yml` run makes `-test.N` tags only, so it never touches the dev and rc numbering,
  `internal/repopins/release_test.go:TestPrereleaseManualRunMakesTestTagsOnly`.
- The binary lives in `~/.local/bin` in every unit and guide, and the upgrade unit names that directory where it runs,
  `internal/repopins/binarydir_test.go:TestUpgradeUnitWritesWhereItRuns`.
- The agent install guide (`docs/site/agents/install.md`) is held to the code: every `--flag`
  exists in `init`, and the failure messages and `No changes.` are the ones `init` prints,
  `internal/repopins/docs_test.go:TestAgentGuideInitFlagsExist` and
  `internal/repopins/docs_test.go:TestAgentGuideFailureMessagesArePrinted`.
- `docs/install.md` has a section per opt-in (roborev, unblock lane, board), and the "not installed" message of `init` names the unblock one, `internal/repopins/docs_test.go:TestInstallHasUnblockLaneSection`;
  its agentsview section names the Codex and OpenCode sources (#1085, order: [server.md](server.md)), `internal/repopins/docs_test.go:TestInstallNamesAgentsviewSources`.
- The `check-hooks` table of `docs/install.md` explains a `timed out` line: run it again, a busy machine or slow disk can cause it, a reinstall does not help; the line itself is the one `check-hooks` prints,
  `internal/repopins/docs_test.go:TestInstallExplainsCheckHooksTimedOut`.
- One `y` on stdin approves the `init` diff and leaves `host.toml` unwritten,
  `internal/initcmd/initcmd_test.go:TestOneApprovalLineSkipsHostTOML`.
- The install blocks check the checksum before the binary is moved or run, chain every step with
  `&&` and pipe nothing to a shell,
  `docs/site/test/download.test.mjs` (test "checksum comes before the binary is used"); the page works
  without JS, `docs/site/test/download.test.mjs` (test "install page works without JS").
- The release assets the site links are exactly the assets `build.yml` builds, plus `SHA256SUMS`,
  `docs/site/test/download.test.mjs` (test "site assets are the built assets").
- Site JS writes data only through `textContent` and attributes, never HTML,
  `docs/site/test/pages.test.mjs` (test "component never writes html from data").
- Every local `.js` and `.css` reference carries the `?v=<hash>` of the site, so an old cache
  never mixes a new page with an old module,
  `docs/site/test/assets.test.mjs` (test "every local asset carries the site version").
