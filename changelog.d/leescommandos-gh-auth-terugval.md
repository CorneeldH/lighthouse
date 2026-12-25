---
type: fixed
---
De leescommando's `inbox`, `questions`, `returned` en `priorities` tonen de issues nu ook zonder `GH_TOKEN` als `gh` is ingelogd: ze vallen terug op `gh auth token` (glab bij GitLab), en de melding noemt `gh auth login`. `tick` en `serve` veranderen niet. Ook de melding van `ask`, `forge` en `board-start` noemt nu `gh auth login`.
