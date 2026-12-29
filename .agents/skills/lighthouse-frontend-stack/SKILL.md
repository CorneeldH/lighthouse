---
name: lighthouse-frontend-stack
description: Use when starting a new frontend or web app in a repository, or choosing its framework, router, data fetching, UI library, package manager or linter, before the first file or scaffold command. Also when deciding where state belongs or how such a frontend calls the backend. NOT for converting an existing frontend to another stack, and not for what a good test is (use lighthouse-test-standard).
metadata:
  lighthouse: "node@dev"
  origin: own
  source: "#1303"
---

# A new frontend

## Domain

The stack for a frontend that does not exist yet, and the rules that come with it.

In a repository that already has a frontend, the stack that is there wins, also for a new page or
package next to it. Do not propose a conversion. An explicit choice of the user wins as well.

Not here:

- How the UI looks. Follow the design system of the repository when it has one (a `DESIGN.md`, a
  tokens file, or a UI skill of its own such as `ui-standard`). This skill contains none.
- What a good test is: `lighthouse-test-standard`, if installed.

## The stack

| Part | Choice |
|---|---|
| Base | React, TypeScript, Vite |
| Routing | TanStack Router |
| Server data | TanStack Query |
| UI | shadcn/ui with Tailwind |
| Package manager | pnpm |
| Lint and format | Biome, pinned to an exact version |
| Boundary | The frontend reaches the backend only through an API; with Python that is FastAPI with OpenAPI |

Look up the current setup steps in the documentation of each tool; do not scaffold from memory.

## Where state belongs

| State | Place |
|---|---|
| Data from the server | TanStack Query. Never copied into `useState` or a store |
| A view someone can share or reload: filter, sort, page, tab, selected item | The URL, as validated search params of TanStack Router |
| Everything else: an open menu, a draft input | Local, in the component that uses it |

Add a global store only when a case fits none of these rows, and say which case.

## The API client

The OpenAPI contract is the only source of the types and calls to the backend.

1. The backend writes its contract to `openapi.json`. FastAPI: dump `app.openapi()` as JSON.
2. `@hey-api/openapi-ts`, pinned to an exact version, generates `src/client` from it, with the
   plugin `@tanstack/react-query`.
3. One package script, `api:generate`, runs both steps. Commit `openapi.json` and `src/client`.

Nobody edits `src/client` by hand: change the backend and generate again. Where the backend lives
in another repository, the frontend vendors or fetches the contract into `openapi.json` instead of
the backend writing it. Exclude `openapi.json` and the directory `src/client` from Biome: both are
generated, and Biome would reformat the JSON dump and turn the `api:generate` KPI permanently red.
Exclude the other generated files the stack writes as well (`routeTree.gen.ts` of TanStack Router,
and the shadcn/ui output in `src/components/ui` unless it passes `biome ci`). Do not write a
`fetch` call or a response type next to the client.

## KPIs

Run each row from the frontend directory, after the commit. Every target is rc 0.

| Norm | Command | Target |
|---|---|---|
| The lockfile matches the manifest | `pnpm install --frozen-lockfile` | rc 0 |
| Types are sound | `pnpm exec tsc -b` | rc 0 |
| Lint and format are clean | `pnpm exec biome ci .` | rc 0 |
| The API client is current | `pnpm run api:generate && git ls-files --error-unmatch openapi.json src/client >/dev/null && s=$(git status --porcelain -- openapi.json src/client) && test -z "$s"` | rc 0 |
| Every import is declared | `lighthouse imports check` | rc 0 |
| It builds | `pnpm run build` | rc 0 |

In a repository with another stack these rows do not apply; run its own commands.
