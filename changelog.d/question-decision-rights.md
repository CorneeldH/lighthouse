---
type: added
---
`lighthouse.toml` accepts a `[question_rights]` table that sets per question kind (`technical`, `interaction`, `model`) whether the human is asked (`ask`, the default) or the agent decides itself (`self`). `lighthouse questions measure` measures how often the recommended choice wins per kind (transcripts and controller questions; counts only, `--write-scores` records the scores), and `lighthouse questions rights` prints the effective right per kind.
