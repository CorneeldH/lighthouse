# Pattern: navigation

## When

Moving between the top-level views of `lighthouse serve` (the tabs), between views inside a tab
(segments such as the Priorities views), and into a detail page that must be linkable.

## How

- **Tabs** for the top-level sections, within the range UI-18 allows. Each tab is a pill
  (`rounded-full`); the active tab is tonal (`surface-container-high` with `on-surface`), the others
  are text in `on-surface-variant`. Use `role="tablist"`, `role="tab"` and `aria-selected`. The
  active tab is always visible, so the reader always knows where they are.
- **Segments** for a choice of view inside a tab: tonal buttons in a row, the selected one
  `primary` with `on-primary`.
- **States** follow UI-11: hover, `focus-visible` with `--focus-ring`, selected. A selected tab
  changes more than its colour.
- **Deep links** live in the URL hash so a view survives a reload and can be shared:
  `#priorities`, `#telemetry`, `#telemetry/trajectory/<id>`. A detail page has a visible way back
  to its list, and the hash changes with it.
- No hamburger menu on desktop; the tabs fit.
- Every tab, segment and back link meets the target size of UI-13.

## Example from lighthouse

`Tabs.tsx` owns the hash: `fromHash` picks the tab, `telemetryRoute` reads
`#telemetry/trajectory/<id>`, and `useHashTab` writes the hash back with `history.replaceState`.
`TrajectoryList.tsx` links each row to its detail, and `TrajectoryDetail.tsx` has a button back to
`#telemetry`. The tabs still carry a yellow underline; they become tonal pills in the migration.
The segment buttons in `priorities/Toolbar.tsx` become tonal with a `primary` selection.

## Rules touched

UI-11, UI-12, UI-13, UI-18.

Sources: Material 3 navigation and tabs, the navigation guidance in the CEDA skill
`ontwerper-digitaal-product`; in our own words.
