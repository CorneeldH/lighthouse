---
area: settings
summary: "Shows and changes the settings of a repo in serve and the CLI: every repo value becomes a commit on one settings PR."
packages:
  - internal/settingspr
---

# Settings

<!-- lighthouse:begin architecture -->
| Unit | Description |
|---|---|
| [internal/settingspr](../../internal/settingspr) | Package settingspr shows and changes the settings of a repository in three layers: lighthouse.toml, the stand per component, and host.toml of this machine. |

**Depends on:** [core](core.md), [dispatcher](dispatcher.md), [init](init.md), [meta](meta.md), [product](product.md), [usage](usage.md)

**Used by:** [product](product.md), [server](server.md)
<!-- lighthouse:end architecture -->

## What it does

Settings (`internal/settingspr`): `GET /api/settings` reads three layers (`lighthouse.toml`, stand, `host.toml`) without fetching; `POST /api/settings` sets one value, `POST /api/settings/pr` opens the PR and `POST /api/settings/discard` drops the round (all `jsonSameOrigin`). A repo or stand value never lands on `main`: it is a commit on branch `settings/serve-<UTC>-<hex>` in worktree `settings-serve`, stacked on one PR (`chore(settings): …`, body `No issue: …`), and a pack proof (`init --upgrade` in-process) must say `No changes.` first. Only `host.toml` of this machine is written directly, without a PR, and from the UI only for a key on `hostAllowlist` (`internal/settingspr/hostinv.go`).

Serve refuses (422) a key the UI shows read-only; the CLI may set it. The round lives beside the main checkout and is caught up with `origin/<default>` before a change; a rebuild of an unpushed round replays the `Lighthouse-Setting` trailers. Errors: 404 unknown repo; 409 no checkout, failed proof, busy lock, other round, unpushed commits, conflict; 422 invalid value or key; 502 forge or push. CLI: `lighthouse config --all --json`, `config set`, `config pr`, `config discard`.

## Main flows

A change is `config set` or `POST /api/settings`: validate, take the lock, catch the round up with
`origin/<default>`, commit with a `Lighthouse-Setting` trailer, prove `init --upgrade` says
`No changes.`. `config pr` pushes and opens the PR; `config discard` drops the round.

## Invariants

- A pack change on `main` is caught up before a change, `internal/settingspr/behind_test.go:TestSetAfterPackChangeOnMainCatchesUp`.
- The host allowlist never holds a forbidden key, `internal/settingspr/hostinv_test.go:TestHostAllowlistNeverContainsForbidden`.

## Where to start reading

- `internal/settingspr/set.go`: the three layers and the write path.
- `internal/settingspr/hostinv.go`: the `hostAllowlist` of keys editable from the UI.

## Rejected approaches

- Settings written straight to `lighthouse.toml` on `main`, or by the browser through the forge API: a click would bypass review and the pack proof; the PR keeps every change reviewable and revertible (N1).
- A second worktree or branch per setting: the changes stack on one branch and one PR so a round stays one review; `Discard` drops the whole round (N2).
- Reusing `internal/settings` for this: that package stays as it is; `internal/settingspr` carries validation, branch, lock and PR (N3).

## Known pitfalls

- The round writes outside the state directory: the `.git` of the main checkout (`git fetch`,
  `git worktree add`), `worktree.root` (lock and worktree) and `host.toml`. The shipped unit
  (`ProtectHome=read-only`) opens only `~/.config/lighthouse`; the checkouts are added by the user
  in a drop-in (`docs/install.md`, *Let serve write the settings round*). `checkWritable`
  (`internal/settingspr/writable.go`) probes both directories before every mutation and the refresh
  and answers 409 with the directory and the fix; the refresher logs a repeated failure once per
  repo per start. `.git/hooks` of those repositories is writable for `serve` then.

- Tests that run `init` in a fixture must switch off the installed pre-push hook: it needs a
  lighthouse binary on PATH, which CI does not have (`internal/cli/config_settings_test.go`).
