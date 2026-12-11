---
area: product
summary: The lighthouse binary and its command line, self-update, releases, the website and the documentation for users.
packages:
  - cmd/lighthouse
  - internal/cli
  - internal/direction
  - internal/selfupdate
  - internal/version
  - tools/check_cla
  - tools/servedir
paths:
  - path: docs/site/
    summary: The static website with download, install guide and the reference of the chain, without a build step.
  - path: .github/workflows/release.yml
    summary: Tags and publishes a release with binaries per platform and checksums.
  - path: .github/workflows/build.yml
    summary: Builds the release binaries and the embedded UI for a tag.
  - path: .github/workflows/release-train.yml
    summary: Splits a release branch off main and moves it forward hourly, from candidate to release.
  - path: .github/workflows/prerelease.yml
    summary: Builds a prerelease for a test or release candidate tag.
  - path: .github/workflows/dev-build.yml
    summary: Makes a dev build after a merge to main that adds a releasable changelog fragment.
  - path: .github/workflows/windows-measure.yml
    summary: "The Windows gate on every PR: hooks, platform tests and e2e on native Windows in Git Bash."
  - path: .github/workflows/macos.yml
    summary: "The macOS tests a release waits for, and a warning after a merge to `main`."
  - path: .github/workflows/pages.yml
    summary: Publishes the website.
  - path: .github/workflows/cla.yml
    summary: Runs the CLA gate on every pull request.
  - path: docs/install.md
    summary: The install guide for agents and people.
---

# Product

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [cmd/lighthouse](../../cmd/lighthouse) | Command lighthouse installs the lighthouse packages into a repository. |
| [internal/cli](../../internal/cli) | Package cli defines the lighthouse command line. |
| [internal/direction](../../internal/direction) | Package direction checks the shape of the direction documents of a repo: the strategy, the tenets and one area file per area label. |
| [internal/selfupdate](../../internal/selfupdate) | Package selfupdate replaces the running lighthouse binary with the latest GitHub release, after verifying its SHA-256 checksum. |
| [internal/version](../../internal/version) | Package version reports the version of the lighthouse binary. |
| [tools/check_cla](../../tools/check_cla) | Command check_cla is the CLA gate: every identity in a pull request must be covered by the signature register. |
| [tools/servedir](../../tools/servedir) | Command servedir serves one directory over HTTP, for looking at a static site locally. |
| [docs/site/](../site) | The static website with download, install guide and the reference of the chain, without a build step. |
| [.github/workflows/release.yml](../../.github/workflows/release.yml) | Tags and publishes a release with binaries per platform and checksums. |
| [.github/workflows/build.yml](../../.github/workflows/build.yml) | Builds the release binaries and the embedded UI for a tag. |
| [.github/workflows/release-train.yml](../../.github/workflows/release-train.yml) | Splits a release branch off main and moves it forward hourly, from candidate to release. |
| [.github/workflows/prerelease.yml](../../.github/workflows/prerelease.yml) | Builds a prerelease for a test or release candidate tag. |
| [.github/workflows/dev-build.yml](../../.github/workflows/dev-build.yml) | Makes a dev build after a merge to main that adds a releasable changelog fragment. |
| [.github/workflows/windows-measure.yml](../../.github/workflows/windows-measure.yml) | The Windows gate on every PR: hooks, platform tests and e2e on native Windows in Git Bash. |
| [.github/workflows/macos.yml](../../.github/workflows/macos.yml) | The macOS tests a release waits for, and a warning after a merge to `main`. |
| [.github/workflows/pages.yml](../../.github/workflows/pages.yml) | Publishes the website. |
| [.github/workflows/cla.yml](../../.github/workflows/cla.yml) | Runs the CLA gate on every pull request. |
| [docs/install.md](../install.md) | The install guide for agents and people. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [meta](meta.md), [packs](packs.md), [server](server.md), [usage](usage.md)

**Used by:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [server](server.md)
<!-- lighthouse:end architecture -->

## What it does

Product is lighthouse as someone else gets it: one binary, downloaded from a release or the
website, installed with an agent and one guide, that updates itself. The binary's command line
(`cmd/lighthouse` and `internal/cli`) is the shell around every other area: each subcommand is a
thin cobra command that reads flags and configuration and calls the package of its area. Releases
are automatic, with binaries per platform and SHA-256 checksums, and come only from a commit on
which the macOS tests were green. The area also owns `lighthouse direction check`, the shape
check of the direction documents of a repo, and the CLA gate on contributions.

## Main flows

- **The command line.** `cmd/lighthouse/main.go` calls `internal/cli`, whose `root.go` adds every
  subcommand. To find where a command does its work, open its file in `internal/cli` (for
  example `internal/cli/tick.go` or `internal/cli/init.go`) and follow the call into its area.
- **Work file and docs subcommands.** `internal/cli/postartefact.go` adds `post-artefact fetch`
  (restores a spec or plan work file from the chain on the issue, trusted authors only) next to
  posting, and `internal/cli/architecture.go` adds `architecture affected [--commit] [--except]`,
  which prints the areas a diff touches and exits 1 while one has no doc change.
- **Version and self-update.** `internal/version` reports the version stamped at build time;
  `internal/selfupdate` replaces the running binary with the newest release of its channel,
  after verifying the checksum, and never downgrades.
- **Releases.** The release workflows tag and publish; a hand-set tag is not the way (see
  `docs/releasing.md`). `ci/changelog` (meta) assembles the notes from `changelog.d/`.
- **The website.** `docs/site/` is a static site without a build step; `tools/servedir` serves
  it locally, and the node tests in `docs/site/test` keep its data in step with the code.
- **Direction.** `internal/direction` checks the strategy, the tenets and one area file per area
  label, with headings from `.lighthouse/headings.toml` in any language variant.
- **Contributions.** `tools/check_cla` checks that every identity in a pull request is covered
  by the signature register.

## Invariants

- Self-update keeps the old binary on a bad checksum and never downgrades,
  `internal/selfupdate/selfupdate_test.go:TestRunKeepsBinaryOnBadChecksum` and
  `internal/selfupdate/selfupdate_test.go:TestRunNeverDowngrades`.
- A release waits for the macOS tests,
  `internal/repopins/release_test.go:TestReleaseWaitsForMacOS`.
- A release pushes its tag and branch atomically,
  `internal/repopins/release_test.go:TestReleasePushesAtomically`.
- An unsigned identity in a pull request fails the CLA gate,
  `tools/check_cla/main_test.go:TestRunUnsignedIdentityExits1WithReport`.
- The direction documents of this repo have their shape,
  `internal/direction/direction_test.go:TestDirectionDocumentsHaveTheirShape`.
- `architecture affected` exits 0 when every touched area has its doc in the diff, 1 when one is
  untouched and 2 when it cannot measure,
  `internal/cli/architecture_test.go:TestAffectedUntouchedExits1` and
  `internal/cli/architecture_test.go:TestAffectedEmptyDiffExits2`.
- `post-artefact fetch` writes only what a trusted author posted,
  `internal/postartefact/fetch_test.go:TestFetchWithoutTrustFailsClosed`.
- A command that fails exits with its own code, not a generic one,
  `internal/cli/root_test.go:TestExecuteExitError`.

## Where to start reading

- `internal/cli/root.go`: every subcommand, and the file it lives in.
- `internal/selfupdate/selfupdate.go`: how the binary replaces itself.
- `docs/releasing.md`: how a release is made.

## Rejected approaches

- An installer that installs Claude Code or plugins without consent; the agent asks first
  (direction doc, N1).
- Signing or notarising, Homebrew and Scoop (N2).
- `architecture affected` asking for a change "under `docs/`" instead of deriving the areas from
  the diff, or leaving the judgement to the agent: see [meta](meta.md).

## Known pitfalls

None recorded yet.
