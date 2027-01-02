---
type: added
---
The direction check knows columns. A direction point can carry `*Column: intent|taste|context*` (`*Kolom: ...*` in Dutch); once any point has one, every point needs exactly one. The strategy gets a *deliberately open* section with `O<n>` points, and `[paths] taste_strategy` and `context_strategy` name a taste and a context strategy. `init --upgrade` never edits an existing strategy and prints a line when it lacks the new heading. See `docs/richting.md`.
