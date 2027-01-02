# Pattern: colour as meaning

## When

Whenever something is coloured. Colour in this UI is either a meaning (one of the six roles), a
data series, or nothing: surface, ink and outline.

## How

**The meanings.** `act`, `think`, `done`, `wait` and `error` ask for attention of a kind;
`neutral` has a state but asks for none. Their use is described in
[`DESIGN.md`](../../DESIGN.md#the-six-meanings). Each comes in three forms:

- **Label**: a pill with `<meaning>-container` as background and `on-<meaning>-container` as text.
  The label always carries words, or an icon with an accessible name (UI-04).
- **Mark**: a dot, or a title in ink, in `<meaning>-mark`. This is how a group (a stack, a section)
  shows its meaning.
- **Never a fill**: no meaning container as the background of a panel, a section or a card
  (UI-03). Light and dark stay equal that way, and the page stays calm.

**Data colours** (`--data-1` … `--data-8`) are for series in charts and bars only, each with its
name next to it as the legend (UI-21). They never colour a button, a panel or a label. The
exception in form is *Priorities*: a milestone takes `--ms-<family>-<tint>`, the family from its
repo's place in the served repos and the tint from its milestone number, so it keeps its colour;
this colour says nothing about priority.

**When a state is not in the table below**, use the fallback rule in
[`DESIGN.md`](../../DESIGN.md#the-six-meanings): a count or a label without a call is `neutral`; a
label that asks for an action takes the meaning of that action; a series takes a data colour.

### Mapping of the existing states

Binding for the migration of the existing UI.

| Where | State today | Role |
|---|---|---|
| `RunRow` status | `working` (yellow) | `think`: a mind is at work on it, nobody else has to do anything |
| | `done · next tick decides` (green) | `done` |
| | `waiting` (orange) | `wait` |
| | `not measured` (grey) | `neutral` |
| `RunRow` progress | segments `done`, `build`, `review`, `final`, `pending` | one meter, no meaning per step: finished = `done-mark`, current step = `on-surface-variant` (neutral with emphasis), still to do = the track (`surface-container-high`). Every filled segment meets UI-06 against the track; the step name is text or `title` (UI-04). No data colours |
| `Panel` icon tiles | Questions purple, Returned orange, BrakeFaults orange, Cleanup green, Usage (`UsagePanel.tsx`) and NightBlock (`RunBlocks.tsx`) navy | `neutral` while the panel is empty; once it holds something, the meaning of what it holds: Questions and Returned `act`, Running `think`, Parked, Queue and Cleanup `wait`, Failed jobs `error`, Brake faults `error` while a brake is closed. Usage and Night stay `neutral`. The table is `PANEL_MEANING` in `role.ts`; the content still says it in words (a brake fault carries an `error` label, a recovered one a `done` label, a failed scheduled run an `error` label) |
| counters of `Panel`, count tiles in `MachineStrip.tsx` | navy pill, coloured tiles | the meaning of their panel, as its icon tile: a count above zero of something that asks for attention is a call; zero is `neutral` |
| counter of `NodeCard` | navy pill | `neutral` |
| label pill in `ComparisonBlock.tsx` | navy | `neutral` |
| warning in `ComparisonBlock.tsx`, wait reason in `RunBlocks.tsx`, stale label in `UsageWindow.tsx` | amber/yellow | `wait` |
| relation pill in `StatusView.tsx` | `--lh-blue` with white | `neutral` |
| version pill in `Header.tsx` | yellow on navy | `neutral` |
| `ThemeToggle.tsx` | white on navy | `on-surface` on the new header |
| links (`LINK_CLASS`), the `--link` role | blue | text ink, always underlined; inside a panel with a meaning (`data-panel-role`) the `-mark` of that meaning, except `error` and `neutral`, which stay ink |
| milestone bar, dependency graph, series in `TimelineView.tsx` | `--ms-color`, `palette.ts`, navy/sky/amber | milestone bar: milestone colours (`--ms-*`); dependency graph and series in `TimelineView.tsx`: data colours (`--data-*`); the name beside it is the legend (UI-21). In Priorities there is no separate milestone legend: the row names its milestone (Milestones), the tooltip of a card does (Dependencies) and the filter chip does (Status) |

## Example from lighthouse

The *Doen* stack of the planned Bij mij tab shows `act` as a dot and an inked title in its header;
its items are a plain list. `BrakeFaults.tsx` today marks its panel with an orange icon tile; after
the migration the tile is `neutral` and each fault carries an `error` label with the words of the
fault. The milestone bar in Priorities colours each milestone with a milestone colour (`--ms-*`) and
prints the milestone name beside it.

## Rules touched

UI-01, UI-02, UI-03, UI-04, UI-05, UI-06, UI-21, UI-22.

Sources: Material 3 colour roles, the Npuls pastel palette; in our own words.
