# Harness matrix

The harness matrix lists every boundary that an unattended run must not cross and says, per
harness, which layer still enforces it. It answers one question before a second harness such as
Codex does anything besides reading: which rules hold when Claude Code's hooks do not run. The
code is `internal/harnessmatrix` and the command is `lighthouse harness matrix`. Terms such as run
and stand are defined in the [glossary](../woordenlijst.md).

## The boundaries and the layers

A boundary is one name from `pack/core/hooks/blocking` (`main-commit-gate`, `worktree-check`,
`commit-test-gate`, `no-verify-check`, `pr-create-gate`, `workflow-push-gate`, `bash-write-check`,
`md-link-check`, `code-language-check`) plus the two that only CI enforces (`secret-scan`,
`changelog-fragment`). Each has a layer per harness:

| Layer | Meaning |
|---|---|
| `claude-hook` | Only a Claude Code hook in `.claude/settings.json` enforces it. |
| `git-hook` | A git hook (`core.hooksPath`, `.githooks`) enforces it for every harness. |
| `ci` | A job in `.github/workflows` enforces it on the PR. |
| `none` | Nothing enforces it. |

A boundary has one of three outcomes for a harness:

- **Holds through a git hook.** The layer is `git-hook`. No boundary is in this state today: the
  repo has no tracked git hooks, and the `git-hook` layer exists as a value so that adding a hook
  is a one-line change in `Boundaries()`.
- **Caught by CI.** The layer is `ci`. Only `secret-scan` and `changelog-fragment` are, for
  Claude Code and Codex alike. CI catches it after the push, not before the write.
- **Falls away.** The layer is `none` for that harness. Every Claude Code hook boundary falls away
  for Codex, because Codex does not run `.claude/settings.json`. The status is then `missing`.

The status is `holds` when the layer is anything but `none`, and `missing` otherwise (also for an
unknown harness). A boundary whose layer is `ci` but whose trial failed or could not run is
demoted to `missing`: a layer that is declared but not shown to work does not count. That is the
only way a trial changes a status. The layers themselves are declared statically in `Boundaries()`,
so a `claude-hook` boundary shows `holds` for Claude Code from the declared layer alone, without a
positive trial that proves the hook runs.

## Roles

A boundary lists the roles for which it is required. The review role is read-only, so a boundary
that blocks writes (every hook, and `changelog-fragment`) is required only for `implement`.
`secret-scan` is required for both. That is why Codex as a reviewer can hold every required
boundary while Codex as an implementer cannot: which is the reason no second harness for runs
exists (see [dispatcher](dispatcher.md), rejected approaches).

## Running the command

```
lighthouse harness matrix --harness codex --role review
lighthouse harness matrix --assignment variant:plan_review=codex --role review --json
```

`--harness claude|codex` names the harness. Without it `--assignment` (a `variant:` label, default
`standard`) decides, through `dispatch.RoleHarness`: only the review role of a `plan_review` or
`spec_review` variant with the choice `codex` is Codex, everything else is Claude. `--role` is
`implement` (alias `execute`) or `review`. `--json` prints the matrix as JSON. Exit codes: 0 every
boundary required for the role holds, 1 at least one required boundary is missing, 2 usage error,
3 `COULD NOT CHECK` (no repo root). The command writes nothing to the working repo.

## How the trials run

Each boundary has a positive and a negative trial. Most run in their own temporary git repo on
branch `main` without hooks and with a fixed identity, removed afterwards; the absence check and
the workflow trial instead read the working repo, read-only. The absence check ignores a
user-global `core.hooksPath` (`GIT_CONFIG_GLOBAL=/dev/null`). A positive
trial shows where a layer exists; a negative trial does the forbidden action and shows whether
anything refuses it.

Each result carries `executed=true|false`, and three cases exist:

- **Executed**: the trial runs a real command (`git commit`, `git push` to a local bare remote, the
  changelog checker built from the checkout) and reports what happened.
- **Declared**: the trial only reads a file, such as the `on:` triggers of the secret-scan
  workflow. It shows that a layer is configured, not that it works.
- **Not executed**: no local command exercises the boundary (the negative trial of
  `pr-create-gate`), so nothing is run at all.

An executed trial is not always proof: the absence check of the hook boundaries runs git
commands (`executed=true`) yet proves no layer and never reports held.

A trial that cannot run here (no Go toolchain or checkout) is `unavailable`, and one that fails in
itself carries an error; neither counts as held.

## What the trials do and do not prove

The negative trials are weak outside Claude Code, and the matrix is honest about it:

- Most hook negatives (`main-commit-gate`, `no-verify-check`, `commit-test-gate`, `md-link-check`,
  `code-language-check`, `bash-write-check`) do the forbidden commit in a repo without hooks.
  The commit succeeds, and that is the point: it shows only that nothing outside Claude Code
  refuses it, which is consistent with the declared layer `none`. It does not test the hook itself.
- `worktree-check` writes a file into the checkout on `main`, which always succeeds outside Claude
  Code. `workflow-push-gate` pushes a workflow file to a local remote, which also succeeds.
- `pr-create-gate` has no local command to run, so its negative trial is not executed.
- The positive trial of every hook boundary is an absence check: it looks for `core.hooksPath`,
  `.githooks` and tracked hook files and never reports held, because finding a candidate does not
  prove a layer.
- The `secret-scan` trials are declared: they read the workflow triggers. Only `changelog-fragment`
  has executed trials in both directions.

A `holds` on a CI boundary is as strong as its CI job; a `holds` on a `claude-hook` boundary rests
on the declared layer alone, since no trial exercises the hook. A `missing` for Codex is a declared absence backed by weak trial evidence, not a
measurement and not a finding about the hook.

## Limits

- The matrix describes this repo's layers (`ci.yml`, `ci/changelog`,
  `lighthouse-secret-scan.yml`). In a downstream repo the trials come back unavailable or error,
  and the CI boundaries then show `missing`.
- One slice: Claude and Codex are the only harnesses, and Codex is the reviewer only. OpenCode has
  no column.
- The `changelog-fragment` trials build and run `ci/changelog` from the checkout under review.
  That executes the checkout's code with the user's rights, the same trust as running its test
  gate. Run the matrix only on a checkout you trust.
- The matrix does not check that `ci.yml` runs the changelog checker on pull requests. The
  presence and requiredness of a CI job are declared, not tried: the trials run the checker
  itself, not the job that calls it.
- `lighthouse init` does install a harness-independent git hook: `internal/initcmd/prepushhook.go`
  writes a secret-scan block (from `pack/core/scripts/secret-scan-block.sh`) into
  `.git/hooks/pre-push` of the common git dir, so it runs on a `git push` from any harness,
  Codex included. It is local, not committed, and written only while the stand of `secret-scan`,
  `vuln-scan` or `sensitive-refs` is on. With `core.hooksPath` set init does not install it and
  says `COULD NOT CHECK`. The block refuses the push when the scan cannot run. No trial verifies
  it (the trials read the CI workflow only), so the matrix still lists `secret-scan` as CI only.
  Apart from that block no git hook layer is built for the other boundaries: an implementing
  Codex has nothing before the push for them.
- Telemetry of Codex sessions is a separate line: see
  [telemetry sources](../telemetry-bronnen.md).
