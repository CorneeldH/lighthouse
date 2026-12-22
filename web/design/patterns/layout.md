# Pattern: layout

## When

Every time you build a screen or a tab, before placing a single panel. Pick a canonical layout
first; the content goes into it.

## How

**Scaffold.** Every screen has the same frame: the header bar (`surface-container-low`, wordmark
with the `brand-mark` dot, theme toggle), the tab bar, then the body on `surface`. Content regions
in the body sit on `surface-raised` or on a surface level, separated by `outline-variant` or by
space on the 4/8 px grid, never by shadows (UI-09).

**The three canonical layouts** (UI-19):

- **List-detail.** A list of items and the detail of one of them. On a wide screen they may sit
  side by side; on a narrow one, or when the detail is large, the detail is its own view with a
  deep link and a way back. The selected item stays visible in the list.
- **Supporting pane.** One main area with the work, and a narrower pane beside it that helps with
  that work (context, counts, what waits). The main area leads; the pane never holds the primary
  action.
- **Feed.** A single column of independent items in time or priority order, each readable on its
  own.

A screen that fits none of these says why in its component comment.

**Widths.** All tabs share one content width `W` (`max-w-[1280px]`, 1232 px of content after the
`p-6` padding), set once on `<main>` in `App.tsx`. The header must not jump when the reader
switches tab, so no tab sets a `max-w-*` of its own on its outer element; inside `W` a layout
picks its own columns and keeps text lines readable. No text may run out of its box or the
viewport at the viewports of UI-20 (1280, 1366, 1440 and 1920 px); `web/e2e/width.e2e.ts`
measures the shared width (UI-19).

## Example from lighthouse

- **Trajectories** (Telemetry tab) is list-detail: `TrajectoryList.tsx` is the list,
  `TrajectoryDetail.tsx` the detail at `#telemetry/trajectory/<id>`, with a link back to the list.
- **Bij mij**, the personal tab of the milestone *Serve als werkblad*, is a supporting pane: the
  work that waits for the reader is the main area, and a pane beside it holds the context that
  helps decide what comes first. It is planned and not in `web/src` yet; build it on this layout.
- The **Inbox** tab is two stacks above a closed strip, in the shared width `W` (`App.tsx`); the **Controller** blocks are the strip. Other tabs are feeds of panels in the shared width `W` (`App.tsx`), ordered by urgency.

## Rules touched

UI-09, UI-18, UI-19, UI-20, UI-22.

Sources: the canonical layouts of Material 3 (list-detail, supporting pane, feed), the layout
guidance in the CEDA skill `ontwerper-digitaal-product`; in our own words.
