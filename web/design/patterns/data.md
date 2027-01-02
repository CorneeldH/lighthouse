# Pattern: data in tables and charts

## When

Numbers, measurements and series: telemetry tables, usage meters, run progress, KPIs with a
comparison, the milestone bar and the timeline. Which chart to choose for which question is out of
scope here.

## How

**Tables.**

- A real `<table>` with `<th scope="col">`; sortable columns put `aria-sort` on the header and a
  button inside it.
- Figures use `font-variant-numeric: tabular-nums` (Tailwind `tabular-nums`) and align right, so
  digits line up; text aligns left.
- A missing value is written out ("not measured"), never an empty cell or a zero that is not one.
- Rows are separated by `outline-variant`; the table sits on `surface-raised`. No zebra fills in a
  meaning colour.
- Long values (issue titles, repo names, 40-character SHAs) clip with `truncate` and keep the full
  text in `title`, or wrap (UI-20).

**Meters.** One meter is one quantity. The filled part is a mark colour, the track is
`surface-container-high`, and every filled segment meets UI-06 against the track. The quantity is
also written as text (a number, a step name, or `title`), so the meter is never colour alone
(UI-04).

**KPIs with a comparison.** Show the value, the unit and what it is compared with ("this week vs.
last week"). A change that needs attention may carry a meaning label with words; the number itself
stays in `on-surface`.

**Series.** Milestones follow the milestone rule in
[`DESIGN.md`](../../DESIGN.md#data-colours) (`--ms-<family>-<tint>`: repo and milestone number,
not priority). Other series use `--data-1` … `--data-8` in order. Always put a legend or a label
beside the series (UI-21). Data colours never fill UI surfaces.

## Example from lighthouse

`telemetry/TrajectoryList.tsx` is a sortable table with `aria-sort` and "not measured" for a missing
cost. The progress of a run in `RunRow.tsx` is one meter of segments whose label sits in `title` and
`aria-label` (`role="img"`); in the migration its segments move to `done-mark`, `on-surface-variant`
and the track. `telemetry/ComparisonBlock.tsx` compares groups (with and without a review) with
their counts written out, and `telemetry/TimelineView.tsx` draws series that take data colours with
their names as the legend.

## Rules touched

UI-04, UI-05, UI-06, UI-20, UI-21.

Sources: Material 3 data visualisation and progress indicators, the table guidance in the CEDA
skill `ontwerper-digitaal-product`; in our own words.
