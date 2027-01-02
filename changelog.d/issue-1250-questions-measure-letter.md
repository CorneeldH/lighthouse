---
type: fixed
---
`lighthouse questions measure` now counts a letter with an explanation (`a) yes, because …`, `**a)** …`, `a: …`) as that option, and lists an answer that is recognisably an agent's (a `<sub>session <uuid>` footer or the Claude Code attribution line) apart as `agent_answer`: it counts as no choice of a human and gives no score (#1250).
