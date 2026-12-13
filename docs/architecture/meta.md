---
area: meta
summary: "This repo as a fast loop for agents: CI and its domains, the dogfood checks, test helpers and docs for contributors."
packages:
  - ci/changelog
  - ci/domains
  - ci/loop_roadmap
  - e2e
  - internal/architecture
  - internal/kpi
  - internal/maps
  - internal/pins/...
  - internal/repopins
  - internal/stubbin
  - internal/testpath
paths:
  - path: .github/workflows/ci.yml
    summary: CI per domain (Go, web, pack-python), with the dogfood check that init --upgrade says No changes.
  - path: .github/workflows/loop-roadmap.yml
    summary: Keeps the roadmap layer of the loop map in step with the issues labelled loop.
  - path: .github/workflows/pins.yml
    summary: The upstream-pins lane, weekly and by hand.
  - path: .github/workflows/lighthouse-dependency-review.yml
    summary: The installed copy of the pack/core dependency review, running on this repo.
  - path: .github/workflows/lighthouse-unblock-dependents.yml
    summary: The installed copy of the pack/core unblock lane, running on this repo.
  - path: .github/workflows/lighthouse-go-complexity.yml
    summary: The installed copy of the pack/go complexity workflow, running on this repo.
  - path: .github/workflows/lighthouse-node-complexity.yml
    summary: The installed copy of the pack/node complexity workflow, running on this repo.
  - path: ci/
    summary: The shell and text checks CI runs next to the Go domains (literal lists, no-python, platform tests, tagging).
  - path: docs/developer/
    summary: "Docs for who works on lighthouse: labels, direction, planning (specs and plans) and the process report."
    affects: false
  - path: changelog.d/
    summary: One changelog fragment per PR, assembled into the release notes.
    affects: false
---

# Meta

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [ci/changelog](../../ci/changelog) | Command changelog parses changelog fragments in `changelog.d/*.md` and checks that a PR adds one. |
| [ci/domains](../../ci/domains) | Command domains sorts changed paths into the domains web, pack-python and go, for the jobs of CI. |
| [ci/loop_roadmap](../../ci/loop_roadmap) | Command loop_roadmap checks that the roadmap layer of the loop map matches the issues labelled `loop`. |
| [e2e](../../e2e) | Package e2e proves the DoD of M0 (a) on a fresh repository: `lighthouse init --yes` installs main-commit-gate, the command registered in .claude/settings.json (`run.sh main-commit-gate`, which runs the lighthouse on the PATH: the binary built here) blocks a commit on main, and `lighthouse init --upgrade` right after gives an empty diff. |
| [internal/architecture](../../internal/architecture) | Package architecture generates and checks the architecture docs: one system doc and one doc per area, whose code-derived parts come from the code itself. |
| [internal/kpi](../../internal/kpi) | Package kpi measures how well the lighthouse-start-issue and lighthouse-fix-pr skills behave, from the Claude Code session transcripts on disk. |
| [internal/maps](../../internal/maps) | Package maps checks and generates the catalog of a repo and the views that refer to it. |
| [internal/pins](../../internal/pins) | Package pins holds what the pin checks share about SKILL.md files. |
| [internal/pins/lane](../../internal/pins/lane) | Package lane renders and recognises the issues and draft pull requests the upstream-pins lane writes. |
| [internal/repopins](../../internal/repopins) | Package repopins holds tests that pin files of this repository against each other: workflows, instruction files, the pack sources and the docs. |
| [internal/stubbin](../../internal/stubbin) | Package stubbin writes fake executables (a stub git, codex, ...) that tests put on the PATH. |
| [internal/testpath](../../internal/testpath) | Package testpath holds helpers for tests that need an absolute path or a home directory that behaves the same on every platform. |
| [.github/workflows/ci.yml](../../.github/workflows/ci.yml) | CI per domain (Go, web, pack-python), with the dogfood check that init --upgrade says No changes. |
| [.github/workflows/loop-roadmap.yml](../../.github/workflows/loop-roadmap.yml) | Keeps the roadmap layer of the loop map in step with the issues labelled loop. |
| [.github/workflows/pins.yml](../../.github/workflows/pins.yml) | The upstream-pins lane, weekly and by hand. |
| [.github/workflows/lighthouse-dependency-review.yml](../../.github/workflows/lighthouse-dependency-review.yml) | The installed copy of the pack/core dependency review, running on this repo. |
| [.github/workflows/lighthouse-unblock-dependents.yml](../../.github/workflows/lighthouse-unblock-dependents.yml) | The installed copy of the pack/core unblock lane, running on this repo. |
| [.github/workflows/lighthouse-go-complexity.yml](../../.github/workflows/lighthouse-go-complexity.yml) | The installed copy of the pack/go complexity workflow, running on this repo. |
| [.github/workflows/lighthouse-node-complexity.yml](../../.github/workflows/lighthouse-node-complexity.yml) | The installed copy of the pack/node complexity workflow, running on this repo. |
| [ci/](../../ci) | The shell and text checks CI runs next to the Go domains (literal lists, no-python, platform tests, tagging). |
| [docs/developer/](../developer) | Docs for who works on lighthouse: labels, direction, planning (specs and plans) and the process report. |
| [changelog.d/](../../changelog.d) | One changelog fragment per PR, assembled into the release notes. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md)

**Used by:** [dispatcher](dispatcher.md), [init](init.md), [product](product.md)
<!-- lighthouse:end architecture -->

## What it does

Meta is this repository itself, as the fastest loop for agents and as dogfood. Agents compile,
test and read here far more often than a person, so CI runs only the jobs whose domain a change
touches, and a test stays only when a production change can make it fail. Lighthouse runs its
own `pack/core`: a change to what `init` writes comes with the installed copy, and CI requires
`init --upgrade` to say `No changes.`. The area also holds the tools that keep the repo honest
about itself: changelog fragments, pins of what lighthouse took over from other projects, tests
that pin files of the repo against each other, and the architecture docs you are reading.

## Main flows

- **CI per domain.** `ci/domains` sorts the changed paths of a PR into the domains web,
  pack-python and go; `.github/workflows/ci.yml` starts only the jobs of the touched domains.
- **Changelog and release notes.** Every PR adds a fragment to `changelog.d/`; `ci/changelog`
  checks that, assembles the notes and drives the release train.
- **Loop map.** `ci/loop_roadmap` checks that the roadmap layer of the loop map
  (`docs/site/data/loop.json`) matches the issues labelled `loop`.
- **Pins.** `internal/pins` loads the `[pins.*]` of `lighthouse.toml` and measures each pin
  upstream and locally; `internal/pins/lane` writes the draft PR or issue the weekly lane asks
  for (a draft PR for a behind skill, file, plugin or tool; an issue for a conflict or an error).
- **Pinned files.** `internal/repopins` is a test-only package that pins workflows, instruction
  files, pack sources and docs of this repo against each other.
- **Architecture docs.** `internal/architecture` generates the blocks of these docs and
  checks the docs against the code (`lighthouse architecture generate` and `check`).
- **Test support.** `internal/stubbin` writes fake executables for the PATH of a test,
  `internal/testpath` gives absolute paths and home directories that behave the same on every
  platform, and `e2e` (build tag `e2e`) proves the built binary end to end.
- **Measuring the skills.** `internal/kpi` measures how `start-issue` and `fix-pr` behave, from
  the session transcripts on disk.

- **Work files and living docs.** A spec or plan is a work file in `.lighthouse/work/{specs,plans}/`
  (git ignores it, `init --upgrade` writes the rule and `paths.specs`/`paths.plans`) and never
  lands in a commit. `lighthouse post-artefact` posts it after every review round as a new version
  of a comment chain on the issue; the issue is the archive, the file the workplace, and
  `post-artefact fetch` restores the file from the chain. What stays true after the merge goes to
  `docs/architecture/<area>.md` in the same PR as the code, and `write-pr` checks that with
  `lighthouse architecture affected`. The old specs and plans in `docs/developer/planning/` stay
  until the eight area issues and the closing issue of milestone 24 have processed them.

## Invariants

- Every changed path lands in its CI domain, and no Go code reads a path that the go domain
  leaves out, `ci/domains/domains_test.go:TestClassify` and
  `ci/domains/sources_test.go:TestGoSourcesDoNotReadNotGoPaths`.
- A fresh repo gets main-commit-gate, and it blocks a commit on main,
  `e2e/e2e_test.go:TestFreshRepoBlocksCommitOnMain`.
- The CI changelog check exempts only Dependabot's own PR,
  `internal/repopins/changelogjob_test.go:TestCIChangelogExemptsOnlyDependabotsOwnPR`.
- Measuring a pin never runs upstream hooks,
  `internal/pins/gitupstream_test.go:TestMeasureSource_neverRunsUpstreamHooks`.
- The architecture docs match a fresh generation and pass the check on a clean fixture,
  `internal/architecture/generate_test.go:TestGenerateIdempotent` and
  `internal/architecture/check_test.go:TestCheckClean`.
- A spec or plan chain is read only from comments of an author that `dispatch.Trust` accepts
  (`[dispatch] answer_permissions`), also for the work file the dispatcher restores,
  `internal/postartefact/fetch_test.go:TestFetchWithoutTrustFailsClosed`.
- A work file is told from a tracked file by `git check-ignore`, not by its folder,
  `internal/review/record_test.go:TestStartIgnoredDocNeedsNoCommit`.
- The installed copy of the pack equals what `init --upgrade` writes; a CI step in
  `.github/workflows/ci.yml` checks it, not a test (no test yet).

## Where to start reading

- `.github/workflows/ci.yml`: what runs on a PR, and when.
- `ci/domains/domains.go`: which path belongs to which domain.
- `docs/developer/labels.md`: the areas and the other label axes.

## Rejected approaches

- Direction or status in always-loaded context (`AGENTS.md`, `CLAUDE.md`) (direction doc, N1).
- Faster CI by testing less or by paid runners (N3).
- The issue comment as the source of a spec or plan: it needs a fetch before every edit, and a
  local edit without a post is lost silently. Keeping both by hand drifts apart.
- The id of the issue comment or a hash of the content as the key between work file and trajectory:
  the id exists only after the post, the hash changes with every edit. The key stays issue number,
  kind and attempt, in the name `<date>-issue-<n>-<slug>[-design].md`.
- "The diff touches something under `docs/`" as the docs check: a changelog fragment already
  satisfies it. `architecture affected` derives the areas from the diff, and only the agent's own
  judgement is not enough.
- Processing all 300+ old specs and plans in #622, or deleting `docs/developer/planning/` without
  processing: the first has no reviewer for the hand-over, the second loses the rejected approaches.

## Known pitfalls

None recorded yet.
