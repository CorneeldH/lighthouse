---
type: added
---
The web UI of `lighthouse serve` now has a design system as its foundation: one source for the design tokens (`web/src/styles/tokens.css`), a rulebook `web/DESIGN.md` (UI-01 to UI-22) with patterns per task, and the `ui-standard` skill that loads before UI work. The lint rules for loose styles only warn for now; they become errors later.
