# Pattern: buttons and states

## When

Any element the reader can act on: buttons, tabs, segments, links, inputs, selects, switches.

## How

**Three button weights.**

- **Filled** (`primary` with `on-primary`) for the one main action of a view. At most one per view.
- **Tonal** (`surface-container-high` with `on-surface`) for the other actions, such as refresh.
- **Text** (no fill, `on-surface` or `link`) for side matters: "show more", a back link.
- A destructive action uses the `error` meaning and says what it destroys.
- Buttons are pills (`rounded-full`) and meet the target size of UI-13.

**States** (UI-11). Each type has its own set, and a state always changes at least two things:

| Type | States |
|---|---|
| button | hover, `focus-visible`, pressed, disabled |
| tab, segment | hover, `focus-visible`, selected |
| link | hover, `focus-visible` |
| input, select | `focus-visible`, disabled, invalid |

- Hover and pressed shift the surface one level (for example `surface-container` to
  `surface-container-high`) and may add an underline or a border.
- `focus-visible` draws the `--focus-ring` outline (UI-12) with an offset, on top of whatever else
  changes. Never remove the outline without a replacement.
- Disabled lowers the emphasis of both text and fill and sets the `disabled` attribute, so it is not
  colour alone.
- Invalid uses the `error` meaning on the border and a message in words under the field.
- Transitions use `--duration-short` and `--easing-standard`.

## Example from lighthouse

The refresh button in `Header.tsx` is the main action of the header; in the new chrome it becomes
tonal, because refreshing is not the main thing a reader does. `ThemeToggle.tsx` becomes a tonal
icon button with `on-surface`. `priorities/Toolbar.tsx` gives each kind of control its own look,
so a reader tells them apart without reading: the view is a tab with a `primary` underline, the
sort order a filled `primary` segment in an outlined track, a repo or milestone a filter chip
(`rounded-md`, outlined when off, tonal with a check when on). Each group carries its name as a
visible heading.

## Rules touched

UI-04, UI-11, UI-12, UI-13, UI-14.

Sources: Material 3 buttons and interaction states, the CEDA skill `ontwerper-digitaal-product`,
WCAG 2.2 focus visibility and target size; in our own words.
