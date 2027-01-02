# Releasing

Lighthouse releases itself, but not on every merge. A release follows the daily cut (a UTC day
with releasable fragments), after its code has run for seven days on the dev channel. Workflows pick the versions, write
`CHANGELOG.md`, tag and build the binaries. Every tag is made by a workflow: dev and release
candidate tags by `dev-build.yml` and `release-train.yml` (through `prerelease.yml`), release tags
by `release.yml`, test tags by hand through `prerelease.yml` (see
[Testing the build](#testing-the-build)). Never create a `vX.Y.Z` tag by hand.

## Channels

| Channel | Tags | Who |
| --- | --- | --- |
| `release` (the default) | `vX.Y.Z` | everyone |
| `dev` | `vX.Y.Z-dev.N`, `vX.Y.Z-rc.N` and `vX.Y.Z` | the maintainer's own repositories, and anyone who wants to test along |

`lighthouse self-update --channel dev` stores the dev channel in `~/.config/lighthouse/channel`;
`--channel release` goes back, and `lighthouse channel` prints the current one. Without a stored
choice the channel is `release`. Switching from `dev` to `release` never downgrades: you stay on
your higher dev version until a release catches up. Dev releases are never deleted, because
`manifest.toml` of a repository names the binary version that its workflows download.

The tags sort by semver: `v0.28.0-dev.5 < v0.28.0-rc.1 < v0.28.0 < v0.29.0-dev.1`. `X.Y.Z` of a
dev tag is the version of the next minor release line: the minor after the highest open
`release/vX.Y` branch, or after the last release when no branch is open. This rule is unchanged under
the daily calver lines below: the base is the minor after the highest line, so with `release/v0.270104` open it
is `v0.270105.0-dev.N`. A release branch is open
until its `vX.Y.0` tag exists. `N` is one above the highest existing `N` for that `X.Y.Z` and
suffix. A test build from `prerelease.yml` is `vX.Y.Z-test.N` and counts apart.

## Versions

Versions are `vMAJOR.MINOR.PATCH`. "User-visible" means the `lighthouse` binary and everything
`lighthouse init` writes into a repository (skills, agents, hooks, settings).

| Release | Version |
| --- | --- |
| The daily release of a UTC day | minor of the line `0.JJMMDD`: `v0.JJMMDD.0` (also for a breaking change under 0.x) |
| A critical fix on a released line | the next patch of that line: `v0.JJMMDD.1`, `v0.JJMMDD.2`, … |
| A breaking change from 1.0 on | major, chosen by hand when the branch is cut |

Only the dispatch of the split picks a major. A major bump to v2 or higher also needs the module
path in `go.mod` to end in `/v2` (Go semantic import versioning). Without it Go ignores the tag
when it stamps the build, and the binary reports `dev` instead of the version.

### The number

A day release is `v0.JJMMDD.PATCH`. `JJMMDD` is the year, month and day of the cut in UTC, as one
number: 4 January 2027 is `v0.270104.0`. One line, `v0.2653`, was cut before the train went daily;
its number is ISO week 53 of 2026. The versions
stay semver-ordered: `v0.270104.0` is above `v0.2653.0`, `v0.28.0` and every existing dev tag (later dev tags follow the base in [Channels](#channels)), which
`v2027.x` would not be (Go wants a `/vN` module path). Going back to a shorter number, such as a week,
is therefore not possible under `v0`. `split` refuses a day version that is not higher than the
highest existing `vX.Y.Z` tag or release branch. So a major release (`v1.0.0`) ends the v0 calver
train: minor day splits are refused after it, so `split` then exits 1 on every hourly run (that job is red, `plan` still runs) until the train is moved on by hand.

### Breaking changes

A breaking change is not a version bump under 0.x; it shows in the changelog. A `changed` or
`removed` fragment for it starts with `Breaking:` and the changelog section shows it that way. This
is a convention of the docs: no check enforces it.

## The flow

```text
main ──merge──merge──merge──(first run of the UTC day)──merge──merge──…
        │      │      │                  │
     dev.1  dev.2  dev.3                 └─ release/v0.270104 ── rc.1 ──(7 days)── release PR ──merge── v0.270104.0
                                                                │
                                       fix: PR on main, cherry-pick PR to release/v0.270104 ── rc.2 (clock restarts)
```

1. **Dev build.** A push to `main` that adds at least one fragment of type `added`, `changed`,
   `fixed` or `removed` makes `vX.Y.Z-dev.N` (`dev-build.yml`, which calls `prerelease.yml`). A
   merge with only `internal` fragments makes none. All dev builds share one concurrency group, so
   two merges close together never get the same tag.
2. **Cutting the branch.** The `release-train` workflow runs `split` every hour (`17 * * * *`).
   In the first run of a UTC day that has releasable fragments it cuts `release/v0.JJMMDD` off
   `main` and tags `v0.JJMMDD.0-rc.1`. That is the first run with fragments, not only the one after midnight. A day
   without releasable fragments gets no branch and the run says why; a second run on the same
   day cuts nothing (`already cut today`). What is `fresh` is counted against the union of
   all open release branches that no newer release has superseded. Each day gets its own branch;
   an older branch whose day is not released before a newer one is, is superseded: it gets no
   more rc or release, and an open release PR on it is closed. There is no milestone condition:
   closing a milestone starts nothing. The `release-train` dispatch with `action: split` stays for a hand
   cut, with a choice of `minor` or `major` (`minor` at most once per day). A failing `split` (a bad fragment, say) makes that
   hourly run red, but `plan` still runs.
3. **Soak.** The maintainer's repositories run the dev channel. It picks the highest version, so
   after the first merge following the cut that is `vX.Y+1.0-dev.N` (the base of the dev tags, see
   [Channels](#channels)), not the rc itself: `main`
   holds the rc, so whoever soaks `main` soaks the rc too. A bug is fixed by a PR on `main` (with a
   `fixed` fragment) and then a cherry-pick PR to `release/vX.Y`. The merge of that PR makes the
   next rc and the seven days start again.
4. **Release PR.** Every hour the train looks at each release branch; each branch has its own
   soak, so the branch of a new day runs next to the ones still in their soak. When its newest rc is seven
   days old and no release PR is open, it opens one on `release/vX.Y`: `chore(release): vX.Y.0`,
   with the new `CHANGELOG.md` section and the removal of the released fragments. A new rc closes
   an open release PR. So does another release that is tagged after the PR was made: the next run opens the
   PR again without the fragments that release shipped, and the soak does not restart. If you close it yourself without merging, no new one opens until there is a
   new rc. A fragment that an earlier release shipped is not taken again: `ci/changelog` reads
   which fragments the `chore(release): vX.Y.Z` commits behind the `vX.Y.Z` tags removed, from git.
5. **Release.** Merge the release PR. The next run of the train sees a tip that is a
   `chore(release)` commit without a tag and calls `release.yml`: the macOS gate on that commit,
   the `dist` commit, the tag `vX.Y.0` and `build.yml`. For `vX.Y.0` the workflow refuses the tag
   when the parent of the release commit is not the parent of the `dist` commit of the newest rc
   (`vX.Y.0-rc.N^`): then something was merged after the soak. A patch release has no rc and no
   such check.
6. **Sync to `main`.** A step of its own after the tag, with its own retry. It puts the section of
   the tag into `CHANGELOG.md` on `main` and removes there the fragments the release commit removed.
   Fragments for the next release stay. If `main` is already up to date it changes nothing.
   An older release branch that is not released yet becomes superseded once a newer line is
   released: the train takes no more action on it. Nothing is deleted.

The logic always runs from the workflows and the `ci/changelog` code of `main`, also for what
happens on a release branch. A push to `release/*` triggers nothing; the frozen copy of the
workflows on a release branch is never used.

## A critical fix

A fix that cannot wait for the next daily release ships alone:

1. The fix lands on `main` by a PR with a `fixed` fragment, so every branch
   cut after that merge holds it. The branches already in their soak do not.
2. A cherry-pick PR takes the commit, fragment included, to the release branch of the last release
   (`release/v0.JJMMDD`).
3. After that merge the train opens a patch release PR at once, `chore(release): vX.Y.Z+1` (`v0.JJMMDD.1`, then `.2`, …), with no
   seven days of waiting. Merge it, and the release follows as in step 5.
4. The sync then removes the fragment on `main` and puts the patch section into `CHANGELOG.md`, so
   the next daily release does not name the fix again.
5. Up to seven other branches are in their soak, all cut before the fix. **Never merge the release PR
   of a branch that lacks the fix**: its version is higher, so it would bring the bug back. No check
   stops you. Either let those branches lapse (the first release cut after the fix supersedes them), or
   bring the fix to a branch by a cherry-pick PR, which restarts the seven days of that branch.

## A security fix

A vulnerability ships as an urgent fix when it is in the binary (reachable according to
`govulncheck`) or in files that `lighthouse init` installs, and it is high or critical, is being
exploited, leaks secrets or runs code. Every other vulnerability is a plain `fixed` fix and ships
with the next daily release, after seven days on the dev channel. A `security` fragment type
follows with #1307; until then the fragment is `fixed`. Only the latest release gets fixes.

1. **Report comes in.** Through *Security → Report a vulnerability* on GitHub, or by e-mail as
   `SECURITY.md` says. Answer within seven days.
2. **Assess and classify.** Run `govulncheck ./...` to see whether the code is reachable, and
   apply the rule above. The outcome is urgent or not, plus a severity:
   `critical`, `high`, `medium` or `low`.
3. **Draft advisory.** `lighthouse forge advisory create --title <T> --body-file <F> --severity <critical|high|medium|low>`
   prints the id and the URL. The token needs the right to manage security advisories; the command
   never falls back to an issue. Alternative: the button *New draft security advisory*.
4. **Prepare in private.** On the advisory page use *Start a temporary private fork* (or
   `gh api -X POST repos/{owner}/{repo}/security-advisories/<GHSA-id>/forks`). The fork runs no
   Actions, so run `[test_gate] command` from `lighthouse.toml`, `lighthouse imports check` and
   `govulncheck ./...` locally before the merge, and say so in the PR.
5. **Merge.** Merge the PR from the private fork into `main` with a `fixed` fragment (see
   [Changelog fragments](#changelog-fragments)). The required checks never come on that PR, because
   the fork runs no Actions. If GitHub refuses the merge for that reason, follow
   [In an emergency](#in-an-emergency).
   Word the fragment and the PR without disclosing the vulnerability until the advisory is
   published. A fix that is not urgent skips steps 6 and 7: it goes out with the next daily
   release, the advisory stays a draft until then, and you continue at step 8 after that release.
6. **Urgent: patch.** Open a cherry-pick PR to `release/v0.JJMMDD` of the latest release, as in
   [A critical fix](#a-critical-fix), step 2, with the fragment. After that merge the train
   opens the patch release PR with no seven days of waiting, on its hourly run. The dispatch
   brings it forward:
   `gh workflow run release-train.yml -f action=reconcile -f branch=release/v0.JJMMDD`. It opens the
   PR only when the branch has a commit the last release tag lacks and a fragment of a releasable
   type that no release shipped yet.
7. **Urgent: release.** Merge the patch release PR `chore(release): v0.JJMMDD.PATCH` on
   `release/v0.JJMMDD`. The train then tags and builds on its next run; to start it at once, dispatch
   `gh workflow run release-train.yml -f action=release -f branch=release/v0.JJMMDD`. The branches still
   in their soak lack the fix: [A critical fix](#a-critical-fix), step 5, says what to do with them.
8. **Publish the advisory.** After the release, use the button *Publish advisory*, or
   `gh api -X PATCH repos/{owner}/{repo}/security-advisories/<GHSA-id> -f state=published`. Name
   the patched version.

Without a `release/v0.JJMMDD` branch for the latest release, step 6 cannot run: the fix travels
through `main` with the next release, and the advisory stays a draft until that release is
published. The maintainer may then cut a branch from the latest tag by hand; the hourly run and
the dispatch find any `release/v0.JJMMDD` branch on origin. `split` is not for this: it cuts a new
line. Never create a `v0.JJMMDD.PATCH` tag by hand.

## The macOS gate

A PR to `release/*` runs `macos.yml` (one job on `macos-latest`: the platform-sensitive Go tests of
`ci/platform-tests.sh`, the e2e tests and `pack-python`), so you see the result before you merge a
release PR. `macos.yml` also runs after a merge to `main`, where a red run is a warning. The hard gate is
in `release.yml`: no tag without a green `macos` run on the merged commit. Dev and rc builds do not
wait for macOS. A pull request to `main` runs no macOS job (#337).

- macOS is red: no tag; the branch stays as it is. Choose *Re-run failed jobs* on the run, or start
  the release again (see [Recovering a step](#recovering-a-step)).
- To test a branch on macOS before its merge, run `macos.yml` by hand (`workflow_dispatch`) on
  that branch.

## Changelog fragments

Every PR adds a fragment to `changelog.d/`. A fragment is a markdown file with one `type:` line
between two `---` lines, then one to three sentences for a user, in English:

```markdown
---
type: fixed
---
`lighthouse init` no longer fails on a repository without a `docs/` directory.
```

The types:

- `added`: new behaviour a user can use.
- `changed`: existing behaviour that works differently now.
- `fixed`: a defect that no longer occurs.
- `removed`: behaviour that is gone.
- `internal`: what a user does not notice (developer docs, tests, CI). It stays out of the
  release notes and never starts a dev build.

The file is `changelog.d/<branch>.md`, a `/` in the branch name becoming `-`. A second fragment
on the same branch, or a name an open fragment already holds, takes `-2`, `-3` and so on:
`<branch>-2.md`. The marker `changelog.d/.lighthouse` switches the convention on; it is never
removed and never parsed. `/lighthouse-write-pr` writes the fragment when the marker is there.

CI checks every PR: it needs at least one fragment added by the PR (an edited or renamed old
fragment does not count), and every fragment must parse. Windows line endings and a BOM are
accepted; a missing closing `---`, empty text, an unknown key or two `type:` lines fail with the
path in the message.

Two kinds of PR need no fragment, and the check says so in one line:

- the release PR of the release train: a branch `release-bot/*` of this repository, titled
  `chore(release): vX.Y.Z`;
- a Dependabot PR: a branch `dependabot/*` of this repository, opened by `dependabot[bot]`. A
  dependency bump is `internal` and would never reach the release notes.

A PR from a fork, or from another author, on a branch with one of these names still needs a
fragment.

## The release commit

The release PR is squash-merged, so the tip of the release branch is the commit
`chore(release): vX.Y.Z (#N)` (C1) with `CHANGELOG.md` and the removal of the released fragments.
`release.yml` adds a second commit on top of it with the built web UI (`internal/web/dist`), so
that `go install` of the tag serves the UI. The tag points at that second commit (C2), which no
branch ever gets. The workflow pushes the tag together with the unchanged tip of the branch in one
atomic push: if the branch moved in the meantime, nothing lands. A refused push is retried, three
times at most. The only direct pushes of the bots are the tags and the sync to `main`. The sync
pushes as the App `paia-bot`, which may go around [the ruleset of main](#the-ruleset-of-main).

## The ruleset of main

GitHub itself refuses a change to `main` that does not come from a squash-merged PR with green
checks, and it refuses a force-push and the removal of `main`. The ruleset is
[`.github/rulesets/main.json`](../.github/rulesets/main.json), in the form of the GitHub API.

- **Required checks.** `ci-ok` (one job that judges every job of `ci.yml`, with a secret scan of every
  commit of the PR), `cla` and `dependency-review`. No review is required, and the branch does not
  have to be up to date with `main`.
- **Who may go around it.** Only the App `paia-bot`, for the sync of `CHANGELOG.md`. So every
  workflow that holds the key of that App can push to `main` too. The maintainer is not on the list,
  because the controller and its agents work with the same account.
- **What it does not stop.** It stops accidents. Whoever holds an admin token can switch it off, and
  that includes an agent with the token of the maintainer. A token without admin rights for runs is #1367.

`go run ./ci/ruleset check` compares GitHub with the file: one line per difference. The workflow
`ruleset-check.yml` runs it every Monday and by hand, and is red when the ruleset is off, gone or
changed, or when it could not read it (`COULD NOT CHECK`). That run does not see the bypass list,
which GitHub shows only to an admin, and its log says so. A `check` with an admin token does compare it.

`go run ./ci/ruleset apply` makes the ruleset on GitHub equal to the file and reads it back. Only the
maintainer runs it, with an admin token, from an up-to-date `main`; no workflow has that right.

**Changing a required check.** When a PR renames a required check, change the file in that PR, and
run `apply` from that branch right before the merge. Without that, the PR waits for a check that
never comes. Other open PRs then need an update with `main`.

### In an emergency

1. Switch the ruleset off in *Settings → Rules*.
2. Do what is needed.
3. Run `go run ./ci/ruleset apply`, which switches it on again.
4. Run `go run ./ci/ruleset check`. It must say `matches`.

If you forget step 3, `ruleset-check.yml` turns red within a week.

## Recovering a step

- **The merged release PR got no tag** (macOS red, the job died). Choose *Re-run failed jobs* on the
  run, or run the `release` workflow by hand (`workflow_dispatch`) from `main` with `branch:
  release/vX.Y`. It repeats steps 5 and 6 on the tip of that branch. The train skips a branch whose
  tip is a `chore(release)` commit without a tag calls `release.yml` again every hour, so
  the missing tag is made by the next run, and the train never opens a second release PR there.
  The dispatch with action `release` of `release-train` does the same on the spot.
- **The tag exists but the build failed.** Run the `build` workflow by hand (`workflow_dispatch`)
  with that tag. It builds the five binaries again. If the GitHub release exists, it uploads the
  files with `--clobber`; otherwise it creates the release. The notes of an existing release stay
  as they are; to change them, edit the release notes on GitHub by hand. The run still needs a
  `CHANGELOG.md` section for the tag, and for a non-prerelease tag it fails without one.
- **The sync to `main` failed.** The tag stays. Run the `release` workflow again with the branch:
  the tag exists, so it makes no new one and only the sync runs. A `main` that is already up to
  date stays as it is. The train also tries again every hour, and each attempt first runs the macOS
  tests and the UI build, so do not leave it failing. If the ruleset refuses the push, run
  `go run ./ci/ruleset check` with an admin token and look at the bypass list.
- **The `web` check of `build` fails on a tag that is already pushed** (its `dist` is missing or does
  not match `web/`): fix the cause, then release a new patch version. Never move or re-set the
  tag, also not when `build` later runs again and its output differs, for instance because of a
  newer runner image. Running `build` again only works for tags made with the `dist` commit.
- **The train warns that a branch is blocked.** A fix was merged into `release/vX.Y` after the
  newest rc and before the release PR, so the parent of the release commit is not the source of
  the rc. `release.yml` refuses that tag, and the train does not retry it. Revert the release commit
  on the branch by hand (a PR to `release/vX.Y`); the fixed fragment is still there, so the next rc
  and release PR follow.
- **A patch PR is closed by the train** when a second fix lands on the branch while it is open; it
  opens a new one with both fixes at once. A patch PR you close yourself stays closed until the next
  commit lands on the branch.
- **Merging `main` into the release branch conflicts** when a new rc is cut. The run fails with the
  conflict named; merge `main` into the branch by hand, and the next run tags the rc.

## The install guide

The install guide of the site (`docs/site/agents/install.md`) follows the latest release, not `main`.
When `release.yml` has finished `build`, its job `pages` dispatches `pages.yml`, which reads the tag of
`releases/latest`, checks out `release/vX.Y` of that tag and lays its guide over the site, with the
line `> This guide is for lighthouse vX.Y.Z.` under the title (`ci/guidepin`). A tag pushed with
`GITHUB_TOKEN` starts no push workflow, so the dispatch is what switches the guide after a release. A push
to `main` that touches `docs/site/` deploys the site again with the guide of the same release.
`guide-init.yml` still tests the guide on `main` and on a PR, where it is changed.

- **The guide on the site is wrong.** Fix it first by a PR to `main`, then by a PR to `release/vX.Y`,
  then run the `pages` workflow by hand (`workflow_dispatch`) from `main`. A push to `release/*` starts
  nothing, and the `github-pages` environment only accepts `main`. Make no new release for this.
  A fix PR that changes the guide on the release branch shows on the site only after that dispatch
  (or after the next release).
- **The site still shows the previous guide after a release.** The `pages` job of `release.yml` runs
  only when that run tags a release; a rerun of `build.yml` alone, or of `release.yml` for a tag that
  exists, starts no `pages` run. Dispatch `pages` by hand from `main`.
- **The guide comes from the tip of `release/vX.Y`, not from the tag.** A guide change on the branch for
  the next patch shows on the site after the next deploy, with the version line of the previous release.
- **"Latest" is GitHub's rule.** A patch on an older line (say v0.27.5 after v0.28.0) becomes
  `releases/latest` by itself, because `gh release create` in `build.yml` has no `--latest`; the guide
  then goes back to that line. This is a known limitation; `build.yml` is not changed for it.
- **The `pages` run of a release and a push run share the concurrency group `pages`.** A waiting run is
  replaced by a newer one. That does no harm: the newer run also reads `releases/latest`.
- **The branch pattern `release/vX.Y`** is written in five places: `ci/guidepin` (`BranchOf`), the
  `grep` in `release.yml`, the `grep` in `release-train.yml`, `branchRe` in `ci/changelog/nextver.go`
  and the `Sprintf` in `ci/changelog/split.go`. Change them together.

## Moving to this policy

At the moment these workflows become active, the open fragments on `main` stay where they are. The
first dev tag is `vX.Y.Z-dev.1` with `X.Y.Z` the minor after the last release, and those fragments
go with the first daily release.

## Testing the build

To test `build.yml` without a release, run the `prerelease` workflow (`workflow_dispatch`), from
the branch you want to test. Leave the tag empty: the workflow counts the next `vX.Y.Z-test.N`
itself, so the test build never touches the numbering of the dev builds or the release candidates.
A tag you type must be a `-test.N` tag too: `-dev` and `-rc` tags belong to the workflows. It
builds the UI, adds the `dist` commit and pushes the tag. The build needs no `CHANGELOG.md` section for it: the release gets a
fixed note and `--prerelease`. Delete it afterwards with
`gh release delete <tag> --cleanup-tag --yes`. A prerelease tag pushed by hand has no `dist`, so
`build.yml` fails on it.

## Upgrading

1. Download the new binary (see [Installing the server](install.md#download-a-release-binary))
   and replace the old one. `lighthouse-upgrade.timer` does this when it is on (see
   [Upgrade automatically](install.md#upgrade-automatically)).
2. If you run lighthouse as a user service, restart it: `systemctl --user restart lighthouse`.
   The timer restarts it after a replacement (see
   [Upgrade automatically](install.md#upgrade-automatically)).
3. A repository whose installed pack is a minor or more behind the binary gets an upgrade issue
   from the tick (see [Pakketachterstand](tick.md#pakketachterstand)). Drag it to `Controller`, or
   run `/lighthouse-upgrade` yourself in the repository: it runs `lighthouse init --upgrade` in a
   worktree, checks it, and commits only what it changed. By hand: `lighthouse init --upgrade`,
   then commit the installed copy and send it as a PR.
