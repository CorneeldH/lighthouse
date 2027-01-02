# Security Policy

## Reporting a vulnerability

Do not open a public issue for a suspected vulnerability. Report it privately through
GitHub: open the `Security` tab of the repository and choose `Report a vulnerability`
(<https://github.com/CorneeldH/lighthouse/security/advisories/new>).

If that is not possible for you, email corneel@cefero.nl instead.

Please include what you found, how to reproduce it, the output of `lighthouse version`,
and your operating system and harness (Claude Code, Codex or OpenCode).

Expect a first response within seven days. There is no bug bounty and no SLA beyond
that: one maintainer, best effort.

## Scope

In scope:

- the `lighthouse` binary: `init`, `usage` and `serve`;
- what `lighthouse init` installs into a repository: hooks, skills, agents, helper
  scripts and the managed block in `AGENTS.md`;
- the CI workflows of this repository.

The hooks run shell and Python inside your repository with your own permissions, on
every tool call of your coding agent. A finding where a hook runs something it should
not, writes outside the repository, or can be steered by file content it reads is in
scope.

## Supported versions

Only the latest release receives security fixes, and so does the tip of `main`, which is
not a release. Older releases get no fix: update with `lighthouse self-update`.

A fix that is not urgent ships with the next milestone release, after seven days on the
dev channel; see [the release policy](docs/releasing.md) for how releases work.

A vulnerability that is in the binary (reachable according to `govulncheck`) or in the
files `lighthouse init` installs, and that is high or critical, is being exploited, leaks
secrets or executes code, goes out as a patch release. Everything else goes out with the
regular release. See [A security fix](docs/releasing.md#a-security-fix) for the route.

## What is deliberately not hardened

`lighthouse serve` listens on `127.0.0.1:8127` and has no authentication layer. That is
a design choice for a single user on their own machine or private network. Binding it to
a public interface with `--addr` is out of scope for this policy.
