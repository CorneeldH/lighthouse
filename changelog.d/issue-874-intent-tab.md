---
type: changed
---
The *Priorities* tab of `lighthouse serve` is now *Intent* (`#priorities` redirects) and shows one repo at a time. On top, the panel *Course* shows the product strategy and the areas of that repo from its checkout, with links to the files when HEAD is on `origin/<default branch>` and the file is tracked and unchanged; without direction documents it says how to turn them on. New command `lighthouse direction show [--json]` and endpoint `GET /api/direction` give the same data (#874).
