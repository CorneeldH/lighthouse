# Design system of the lighthouse web UI

This file holds the principles and the rules of the UI that `lighthouse serve` ships. Every rule
has a fixed id; a lint message, a vitest failure or a Playwright failure cites that id (`[UI-05]`).
Token values live in one place, [`src/styles/tokens.css`](src/styles/tokens.css); this file names
tokens and roles but never repeats a value. How to apply the rules to one kind of screen part is in
the [patterns](#patterns).

Read this file and the pattern for your task before you write anything under `web/src`.

## Principles

- **One system.** Lighthouse now, paia later. The dialect is warm paper, pastel meanings and a sans
  with a serif voice.
- **Light and dark are both first class.** Neither theme is derived from the other; every screen
  must read equally well in both, and the tests run in both.
- **Calm.** Minimal like Material, warm like paper in light and charcoal in dark, a little quirky.
- **Colour only where it means something.** The six meanings below are the only colours with a
  message. Everything else is surface, ink and outline.
- **A group's meaning is a mark, not a fill.** A stack such as *Doen* shows its meaning with a small
  dot or an inked title, never with a tinted panel. That keeps light and dark on equal footing.
- **No decoration without a reason.** No shapes, illustrations or colour fields that do no work. An
  empty state may carry an icon, not an illustration.
- **Depth from surface levels, not shadows.** Shadows only for what floats above the page: popover,
  dialog, menu.
- **A panel or card separates by its surface, not by a border.** It sits on `surface-raised` (or a
  container level) against the page; `outline-variant` is for the lines inside it, such as rows and
  table rules. A card inside a panel takes `surface`, a recess in the raised panel, as the Priorities
  cards do.
- **Type.** Geist for all UI text (weights 400, 500 and 600). Fraunces italic is a second voice: part
  of a heading or a quotation: at most once per screen, and then in a heading, weight 400 italic.
- **Shape.** The existing `--radius` with its derived steps; pill for buttons and tabs. Spacing on a
  4/8 px grid. Motion through `--duration-short`, `--duration-medium` and `--easing-standard`.
  Figures in tables use tabular numerals.
- **Buttons.** Filled (`primary`) for the one main action of a view, tonal
  (`surface-container-high`) for the rest, text buttons for side matters.
- **Every rule is measured.** A rule without a measurement gets ignored; the table below says what
  checks each one.

## Names and metaphor

The direction of the UI (spec on issue 869, version 2). The human decides three things, one column
each: **intent** (which way), **taste** (how) and **context** (available, in the right measure). Each
column runs from strategic to execution, and an agent does the execution.

Four tabs are the target. Today the UI has *Inbox*, *Intent*, *Telemetry* and *Steer*; of the four
target names only *Intent* exists.

| Tab | Cells | The question it answers at a glance |
|---|---|---|
| **Progress** (landing) | intent × execution | What do I have to push through now, and what first? |
| **Intent** | intent × strategic and tactical | Where are we going, and is the order right? |
| **Taste** | taste × all three | How do we want it, and does the machinery enforce that? |
| **Context** | context × all three | Does the agent have what it needs, no more and no less? |

The matrix:

| | Intent | Taste | Context |
|---|---|---|---|
| **Strategic** | product strategy: what we do, deliberately not, deliberately open; areas | taste strategy (does not exist yet); tenets | context strategy (does not exist yet): longer term, own tenets |
| **Tactical** | milestones in rank order, backlog | standards: own (such as this file) and adopted (the pinned packs) | the design of the context: structure, context files explained graphically, conclusions from reflect and telemetry research |
| **Execution** | issues, specs, progress of runs | the system: per component stand, log and catch; settings | telemetry: what a session did, which skills and tool calls it had, where context was missing or can be pruned |

Next to the names stands one metaphor, from the tower itself. It gives each tab a verb for what the
human does there, and each layer within a tab its name:

| Tab | Verb | Strategic | Tactical | Execution |
|---|---|---|---|---|
| Progress | *Ship*: deliver work, the ships that pass the tower | — | — | *Watch*: the keeper's watch |
| Intent | *Guide*: the light shows the way | *Course*: the heading | milestones | (in Progress) |
| Taste | *Tune*: adjust, precisely | tenets | *Lens*: the Fresnel lens shapes the light as standards shape the work | *Clockwork*: the mechanism that turned the light, the machinery |
| Context | *Tend*: keep the light burning, refill and trim the wick | context strategy | *Beam*: how far and where the light reaches | *Log*: the keeper's logbook |

**The rule.** A layer gets its name from the metaphor; a tab gets the name of its column, so that one
vocabulary runs from the strategy to the UI. The landing tab is the exception: *Progress*, the
progress of product development. UI text is English.

## Files and roles

Each file has one role. Who needs another file reads it and copies nothing from it.

| File | Role | Never copies |
|---|---|---|
| [`src/styles/tokens.css`](src/styles/tokens.css) | the only source of the colour, surface, radius, motion and focus tokens, light and dark side by side, with the measured contrast as a comment (spacing is a rule in this file, not a token; type sizes sit beside the Tailwind scale as the three steps under [Type steps](#type-steps)) | — |
| [`src/index.css`](src/index.css) | maps tokens onto Tailwind (`@theme inline`) and onto the shadcn variables whose name differs (`--background: var(--surface)`); a shadcn name equal to a token is not redefined. Also holds the base styles, with the font family (`--font-sans`) and a few fixed values (the focus outline offset, the reduced-motion spinner) | values: only `var(--…)` |
| `DESIGN.md` (this file) | principles and the rule table; points to tokens and patterns | token values |
| [`design/patterns/*.md`](design/patterns/) | one pattern per file, read per task | token values, rules from this file |
| skill `ui-standard` | when UI is written: which files to read, the KPI table | rules or tokens |
| tests and lint | measure the rules and cite the rule id in their message | thresholds that are not in this file |
| new HTML mockups | load `tokens.css` with a `<link>` | colour values |

`tokens.css` holds only custom properties and the theme selectors, no Tailwind directives, so a
mockup (or paia later) can load it on its own.

## Theme

`data-theme="light|dark"` on `<html>` (the toggle in the header) overrides
`prefers-color-scheme`. Every colour token is written once as `light-dark(<light>, <dark>)`, so a
missing dark value shows at a glance and UI-07 makes it fail.

## Tokens and meanings

Roles follow Material 3: surfaces in levels (`surface`, `surface-container-low`,
`surface-container`, `surface-container-high`, `surface-raised` for cards and tables), text *on* a
surface (`on-surface`, `on-surface-variant`), lines (`outline-variant` to separate, `outline` for an
input border), action (`primary` / `on-primary`, `link`: text ink, always underlined; inside a panel
with a meaning the `-mark` of that meaning, except `error`), `focus-ring`, and `brand-mark` (the dot
in the logo).

### The six meanings

Each meaning has a `-container` (background of a label), an `on-…-container` (the text on it) and a
`-mark` (a dot or an inked title). A meaning is never colour alone: text or a named icon always goes
with it.

| Meaning | Use |
|---|---|
| `act` | needs hands: the *Doen* stack, a question that waits for an answer |
| `think` | needs a mind: the *Denken* stack |
| `done` | finished, succeeded, machine healthy |
| `wait` | blocked, waiting, nearly used up, stale |
| `error` | failure, brake fault, destructive action |
| `neutral` | has a state but asks for no attention: not measured, not started, a count |

`error` is red on purpose: orange is already `act`, and a product needs its own colour for failure
and for destructive actions. There are no further roles; what does not fit in these six is
`neutral` or takes a meaning from the six. The state-by-state mapping of the existing UI is in
[`design/patterns/color-meaning.md`](design/patterns/color-meaning.md).

**Fallback rule** for a state that is not mapped: a count or a label that calls for nothing is
`neutral`; a label that asks for an action takes the meaning of that action; a series in a chart
or bar takes a data colour.

### Data colours

`--data-1` … `--data-8` are for series in charts and other data: blue, orange, green and pink, each
full and as a lighter mix. After eight the series repeats. They are only for data, never for UI
surfaces. A data hue may equal a meaning hue: data is a full fill with its name beside it, meaning
is a pastel label with text, and that keeps them apart (UI-02, UI-21).

Milestones in *Priorities* do not take `--data-1` … `--data-8` but `--ms-<family>-<tint>`: four
families of three tints. The family is the repo, by its place in the served repos (the fixed
configuration order); the tint is the milestone number (`tint = number % 3 + 1`). A milestone keeps its
colour whatever the filter or the other milestones are. Tints repeat every three milestone
numbers, so two milestones of a repo can share a colour (and families repeat past four repos);
the milestone name beside each swatch is the legend. The colour says
nothing about priority.

A block on *Priorities* where a person is at turn (*needs session*, *needs action*) is a light
shape in both themes: `--human-surface` with `--on-human-surface` for its number, white in light and
an off-white in dark. *Needs action* sets its number in `.human-pill` (a dot when the block is too
narrow): the light value of the milestone's `--ms-*` colour, mixed 80% with `--human-pill-shade`
(black), with `--on-human-pill` (white) on it. The 20% black is what lets a white number reach
4.5:1 (UI-05) on every milestone colour: unmixed, white on the lightest tints (`--ms-<family>-3`)
reaches only 3.8 to 4.0:1, and the dark values are pastel and too light for white
text. After the mix the weakest tint (`--ms-2-3`) reaches 4.5:1. The pill and the dot are pinned to the light scheme, so a dark
page does not switch them.

A *to do* or *active* block of an issue that lies with the controller (status Controller, a live run
or a place in the waiting list) has a 2px solid `--on-surface` border, in both themes: no new
token, and `--on-surface` reaches 3:1 (UI-06) on every surface a block sits on. The border is
`box-border`, so it takes room from the inside and the number does not move. Other states and the
outside blockers left of the bar never have it. The legend lists `needs session · to do · active ·
needs action · done | blocked by issue · blocked external · dated | with controller`. A blockade
is two strokes over the shape, one meaning per side: `> ` on the left for a blocked issue, ` <` on
the right for something external, both for both; a dated blockade adds a clock left of the number
(in the widest Milestones bar mode, in the Backlog and the outside column, or alone on a 14px
block), and a dated block with a blocked issue shows `> <` without the clock. *Needs action* never shows a sign. A clicked item lights the issues of
that kind. A block with a sign is 20px wider (49 and 56px for three and four digits); the
bar tries that first and falls back to the plain width. The *with controller* item comes last (a to
do block with the border, tooltip `The controller is working on this or will start it by itself`),
exists only while an issue of a loaded repo lies with the controller, and lights those issues.

### Role pairs

The list of role pairs that must reach contrast (text pairs for UI-05, the non-text pairs for
UI-06, the data colours for UI-21) lives in one place, the `PAIRS` list in
[`src/styles/tokens.test.ts`](src/styles/tokens.test.ts). Add a pair there when you introduce a new
combination of foreground and background.

## Rules

**error** blocks: lint or a test goes red. **warning** must be looked at in review. UI-01, UI-08 and UI-09 are errors in lint: they are one rule (`ui/no-loose-style`) with one severity, so UI-09 is an error too. UI-24 is a separate lint error, through `jsx-a11y`.

| Id | Rule | Measurable criterion | Checked by | Severity |
|---|---|---|---|---|
| UI-01 | Colour only through tokens | no hex, `rgb`, `hsl` or `oklch` literal, no arbitrary colour class (`bg-[…]`) and no Tailwind palette class in `web/src`, outside tests and `tokens.css` | lint | error |
| UI-02 | A meaning colour only for its meaning | every use of a meaning token matches the mapping in [`color-meaning.md`](design/patterns/color-meaning.md) | review | warning |
| UI-03 | A group's meaning is a mark, not a fill | no meaning `-container` as the background of a section or panel | review | warning |
| UI-04 | Never colour alone | every coloured label carries text, or an icon with an accessible name | review (axe covers part) | warning |
| UI-05 | Text contrast | ≥ 4.5:1, or ≥ 3:1 from 18.66px bold / 24px, for every role pair, in both themes | vitest (token pairs) and Playwright with axe | error |
| UI-06 | Non-text contrast | ≥ 3:1 in both themes for: `outline` on `surface` and on `surface-raised` (input border), `focus-ring` on every surface, and every filled meter segment on the meter track (`surface-container-high`) | vitest | error |
| UI-07 | Every token has both themes and every reference exists | no token with only a light value; every `var(--x)` without fallback in `web/src/**/*.{css,ts,tsx}` points to a defined token (a Tailwind theme class and the `bg-(--x)` shorthand point to one by convention: not checked yet). Runtime variables a component sets itself (`--ms-color`) are on an allow list in the test, with name and reason | vitest (token themes and `var()` references); review (Tailwind theme classes and the `bg-(--x)` shorthand: not checked yet) | error |
| UI-08 | Radius and spacing from the scale | no arbitrary `rounded-[…]`, `p-[…]` or `gap-[…]` | lint | error |
| UI-09 | Depth from surface levels | no `shadow-*` outside popover, dialog and menu | lint | error |
| UI-10 | Fonts | the rendered font is Geist (and Fraunces where intended); Fraunces at most once per heading | Playwright (rendered font), review | error / warning |
| UI-11 | States | every interactive element has the states of its type, and a state changes at least two things (for example colour and border). Button: hover, `focus-visible`, pressed, disabled. Tab and segment: hover, `focus-visible`, selected. Link: hover, `focus-visible`. Input and select: `focus-visible`, disabled, invalid | review, vitest (the focus token exists) | warning |
| UI-12 | Focus | an own `--focus-ring`, 2px, never colour alone | vitest | error |
| UI-13 | Target size | buttons, tabs, inputs and switches ≥ 24px; ≥ 44px under `@media (pointer: coarse)`. The exceptions are listed by name under [Exceptions to UI-13](#exceptions-to-ui-13) | Playwright measures the listed element types with a mouse (desktop project) and with touch (a project with `hasTouch` and a coarse pointer); review for the exceptions | error |
| UI-14 | Motion | a `prefers-reduced-motion` block exists; spinners keep turning, slowly (`animation-duration: 1.5s` under reduced motion) | vitest | error |
| UI-15 | Loading | under 1s nothing; 1–10s a skeleton or spinner; over 10s progress and a way to cancel; `aria-busy` on the region | review, tests per component | warning |
| UI-16 | Empty and error | never a blank area: empty says what belongs here and the next step; an error says what went wrong and the next step, never only "Something went wrong" | per panel and tab a vitest test (next to the existing `*.test.tsx`) that renders the empty and the error case and checks the text and the next step | error |
| UI-17 | Cards | one card is one thing; no cards for a homogeneous list or a ranking (use a list or a table) | review | warning |
| UI-18 | Navigation | the current place is always visible; no hamburger on desktop; tabs for 2–9 sections | review | warning |
| UI-19 | Layout | a screen follows a canonical layout (list-detail, supporting pane, feed) or says why not; every tab shares one content width, so the header does not shift between tabs | review, Playwright | warning |
| UI-20 | No clipped or overflowing text | at 1280×800, 1366×768, 1440×900 and 1920×1080, in both themes: no text runs horizontally or vertically out of its element or the viewport. Deliberate clipping only with `truncate` or `line-clamp` and the full text in `title` or the accessible name; reflow at 320 px and text spacing are UI-28 and UI-29 | Playwright | error |
| UI-21 | Data colours | only in charts and series, always with a legend or label; ≥ 3:1 against the background | review, vitest | warning |
| UI-22 | No decoration | no shape, illustration or colour field without a function | review | warning |
| UI-23 | Automated accessibility audit (WCAG 4.1.2, 1.1.1, 1.3.1) | axe with tags `wcag2a`, `wcag2aa`, `wcag21a`, `wcag21aa`, `wcag22aa`: zero violations per tab and theme; `color-contrast` (UI-05) and `target-size` (UI-13, with the named exceptions for the milestone blocks) are measured there and filtered by axe | Playwright | error |
| UI-24 | Native or operable | every interactive element is a native element or has a role plus keyboard handling (2.1.1, 4.1.2); `img` has `alt` | lint (`jsx-a11y`) | error |
| UI-25 | Keyboard reach | every visible, non-disabled interactive element is reachable with Tab and there is no keyboard trap (2.1.1, 2.1.2, 2.4.3); operability with Enter/Space follows from UI-24 (native element or role plus keyboard handling) and from the review step in `ui-standard` | Playwright | error |
| UI-26 | Visible focus | a focused element has a visible focus indicator (no `outline: none` without a replacement) and is not covered by a fixed or sticky element or a popover (2.4.7, 2.4.11) | Playwright | error |
| UI-27 | Live regions | a region that changes live has `aria-live` or `role="status"` (4.1.3); named regions: the refresh indicator in the header, the runs lists (the *Machine* strip follows with issue 869); a region that ticks every minute (age) does not. Runs lists announce through the status element of their count (title and count), never through the list, because rows carry a minute ticker; a swap that keeps the count the same is not announced (accepted limit) | vitest | error |
| UI-28 | Reflow at 320 px | no horizontal scrolling or clipped text at 320 CSS px wide, measured at 320×800 (1.4.10) | Playwright (same detector as UI-20) | error |
| UI-29 | Text spacing | with the text-spacing CSS of WCAG 1.4.12, no text runs out of its element or the viewport | Playwright | error |
| UI-30 | Cognitive and semantic review | 1.3.1 beyond what axe sees, 2.5.7, 3.2.6 and meaningful text: not automatically testable | review | warning |
| UI-31 | Many filter options: a dropdown | a multi-select filter with more than 5 options is a dropdown: a trigger that names the filter and says how much is on (`All (n)`, `k of n`, `None`; the *Repos* filter also names what is on, `2 of 6: a/x, a/y`), and a menu with *Select all*, *Select none* and a checkbox item per option. Up to 5 options it is a row of filter chips. Every multi-select filter goes through `MultiFilter` in [`src/components/filter.tsx`](src/components/filter.tsx), which makes the switch | vitest | error |

### Type steps

Beside the Tailwind scale, `src/index.css` (`@theme inline`) names three sizes, so no
`text-[…]` is needed:

- `text-2xs` (10px): dense labels, such as block numbers, toolbar headings and small marks such as the cycle label.
- `text-compact` (13px): the title line of a card or node, between `text-xs` and `text-sm`.
- `text-stat` (22px): the one large figure of a row, such as a milestone percentage.

### Exceptions to UI-13

These targets may be smaller than the UI-13 minimum (following the exceptions of WCAG 2.5.8):

- **A link in running text**, such as an issue link inside a sentence.
- **The blocks in the milestone bar** (Priorities): each block has an equivalent, larger target
  next to it, because the same open issue is a card in the Status view.
- **A target with enough free space around it** that a pointer of the UI-13 size centred on it
  touches no other target. Name such a target here before you rely on this exception.

## Patterns

One file per pattern, each with *when*, *how* (tokens and shadcn components), *example from
lighthouse* and *rules touched*:

- [Loading](design/patterns/loading.md)
- [Empty and error](design/patterns/empty-and-error.md)
- [Navigation](design/patterns/navigation.md)
- [Layout](design/patterns/layout.md)
- [Cards and lists](design/patterns/cards-and-lists.md)
- [Buttons and states](design/patterns/buttons-and-states.md)
- [Colour as meaning](design/patterns/color-meaning.md)
- [Data in tables and charts](design/patterns/data.md)

## Sources

Written in our own words; these sources shaped it and are not quoted:

- [Material 3](https://m3.material.io/): colour roles, surface levels, interaction states,
  canonical layouts.
- The CEDA skills `ontwerper-digitaal-product` (pattern rules) and cedapress (a rule table with
  ids, one role per file), and onderwijsdata-chat (CSS tests on contrast in both themes).
- The Npuls publication *Toekomstverkenning Leven Lang Leren Digitaal* (warm paper, a sans with a
  serif voice) and the pastel meaning colours.
- [WCAG 2.2](https://www.w3.org/TR/WCAG22/): contrast (1.4.3, 1.4.11) and target size (2.5.8), plus 1.1.1, 1.3.1, 2.1.1, 2.1.2, 2.4.3, 2.4.7, 2.4.11, 2.5.7, 3.2.6, 4.1.2, 4.1.3, 1.4.10 and 1.4.12 for UI-23 to UI-30.
