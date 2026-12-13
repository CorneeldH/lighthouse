# Pattern: loading

## When

Whenever a region waits for data it does not have yet: a panel on first load, a tab that fetches
its view, a table that refetches after a filter change.

## How

- Follow the time bands of UI-15 in [`DESIGN.md`](../../DESIGN.md#rules): show nothing for a short
  wait, a placeholder for a medium one, and progress with a way to cancel for a long one. Do not
  flash a spinner for a fetch that is usually quick.
- Prefer a skeleton shaped like the content that will arrive (rows of a table, lines of a list)
  over a generic spinner: the layout does not jump when the data lands. Draw skeleton blocks on
  `surface-container` or `surface-container-high`, never in a meaning colour.
- Put `aria-busy="true"` on the region while it loads and drop it when the content is there. A
  status message that must be read out goes in an `aria-live="polite"` region; do not make a
  constantly changing value live (the controller age in `ControllerSection.tsx` is deliberately
  not live).
- Animate only with `--duration-medium` and `--easing-standard`; under `prefers-reduced-motion`
  a skeleton stops shimmering and a spinner turns slowly instead of stopping (UI-14).
- Keep data that is already on screen while a refetch runs, and mark the region busy, rather than
  blanking it.

## Example from lighthouse

`Panel.tsx` takes a `loading` flag and today renders the text "Loading…" inside the card; the
telemetry `TrajectoryList.tsx` does the same while a query is pending or shows placeholder data.
Both are where a content-shaped skeleton and `aria-busy` belong.

## Rules touched

UI-14, UI-15, UI-16 (a finished load with no data is an empty state, not a blank area), UI-22.

Sources: Material 3 progress indicators, the loading guidance in the CEDA skill
`ontwerper-digitaal-product`; in our own words.
