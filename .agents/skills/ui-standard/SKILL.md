---
name: ui-standard
description: Use when writing or changing anything under `web/src` — components, styles, tokens, tabs of the `lighthouse serve` UI — and when designing or planning UI, before a file is open. Points to `web/DESIGN.md` (rules UI-01 … UI-31) and the pattern for the task, and carries a KPI table whose every row is a command, plus the rule that UI work is not done without screenshots in both themes. NOTE — not for Go under `internal/` (use lighthouse-go-standard instead) and not for what a good test is (use lighthouse-test-standard instead).
metadata:
  origin: own
  source: "#901"
---

# Writing UI in this repository

## Domain

The web UI that `lighthouse serve` ships: everything under `web/src` — React components, the
styles in `web/src/styles/`, Tailwind classes, tokens — and the end-to-end tests under `web/e2e`.
Also applies when no file is open yet: while brainstorming or planning a screen, a tab or a
component, when you decide which layout, which pattern and which meaning colour it gets. That is
why this is a skill and not a rule.

Out of scope: Go (`lighthouse-go-standard`), and the test norms themselves
(`lighthouse-test-standard`; this skill only names the UI commands).

This file carries the procedure and the measurement. The rules and the token roles live in
`web/DESIGN.md`; this skill never repeats a rule, a threshold or a token value.

## Before the first edit

1. Read `web/DESIGN.md`: the principles, the six meanings, the role pairs and the rule table
   (UI-01 … UI-31).
2. Read the pattern for your task in `web/design/patterns/`: `loading`, `empty-and-error`,
   `navigation`, `layout`, `cards-and-lists`, `buttons-and-states`, `color-meaning` or `data`.
   More than one applies more often than not.
3. A colour comes from a token in `web/src/styles/tokens.css` (UI-01), as do the radius and the
   motion durations; radius and spacing stay on the scale (UI-08). A value that is missing there
   is a new token, in both themes (UI-07), not a literal in a component.

## KPIs

Every row is a command that runs in this repository.

| Norm | Command | Target |
|---|---|---|
| Lint, with the UI rules | `npm --prefix web run lint` | rc 0 (`ui/no-loose-style`, UI-01, UI-08 and UI-09, is an error; `jsx-a11y`, UI-24) |
| Tokens and contrast | `npm --prefix web test` | rc 0 |
| Themes, contrast in the browser, clipped text, font | `npm --prefix web run e2e` (with `LIGHTHOUSE_BIN`) | rc 0 |
| Accessibility: axe with WCAG tags, keyboard round, 320 px and text spacing | `npm --prefix web run e2e` (with `LIGHTHOUSE_BIN`) | rc 0 |
| Screenshots in both themes | `node web/e2e/screenshot.mjs …` | viewed, in light and in dark |

Rows 3 and 4 run against a built binary, not the Vite dev server: build the SPA
(`npm --prefix web run build`), then the binary into a directory outside the repository, and pass
its path as `LIGHTHOUSE_BIN`. `web/README.md` (*End-to-end tests*) has the commands.

Row 5 needs a running `lighthouse serve`; `web/README.md` (*Screenshot*) has the arguments and the `ui-<tab>-<theme>.png` names. Look at
every picture yourself (read the PNG): a screenshot nobody looked at measures nothing. Where the
script cannot render a theme yet, say that the screenshot of that theme was not measurable from
here; do not present the other theme as covering it.

## Non-negotiable

- **Not done without screenshots in both themes.** Every screen you changed, once in light and once
  in dark, viewed. ✅ "tab Telemetry, light and dark, viewed: nothing clipped" · ❌ "looks fine in
  light".
- **Keyboard round before "done".** Walk through every screen you changed with the keyboard only
  (Tab, Shift+Tab, Enter, Space, Esc) and note per element: reachable, operable, focus visible.
  Where there is no browser, report it as *not measurable from here*.
- **A rule id in every message.** A lint, vitest or Playwright check you add cites its id
  (`[UI-05]`) and names no threshold that is not in `web/DESIGN.md`. A new rule goes into the table
  of `web/DESIGN.md` first.
- **Three outcomes, not two**: passed, failed, and *not measurable from here* — no browser, no
  binary, no running server. ✅ "e2e not measurable: no chromium installed" · ❌ leaving the row
  out.

## Reporting done

Before you say done, run every KPI row, also those you think you did not touch. Report per row the
command as it ran, the outcome (passed, failed, or not measurable from here) and, for rows 3 to 5,
the themes covered. A row left out of the report reads as passed. Leave none out.
