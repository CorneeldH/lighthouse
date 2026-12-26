---
type: added
---
`lighthouse.toml` accepts a `[question_rights]` table that sets per question kind (`technical`, `interaction`, `model`) whether the human is asked (`ask`, the default) or the agent decides itself (`self`). `lighthouse questions measure` measures how often the recommended choice wins per kind (transcripts and controller questions; counts only, `--write-scores` records the scores), and `lighthouse questions rights` prints the effective right per kind.

`lighthouse ask --kind technical|interaction|model` (per `--question`) records the kind of a question in the header of the 🤖 Question. When `[question_rights]` sets that kind to `self`, ask posts nothing and exits 1: the agent decides it itself and records it under "Zelf beslist" in the spec. A question without `--kind` renders as before.

The `start-issue` skill hands `superpowers:brainstorming` this right: it reads `lighthouse questions rights`, decides a `self` kind itself under the fixed spec section "Zelf beslist" with a reason per choice, and asks the human for an `ask` kind.
