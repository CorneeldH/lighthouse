
## Brainstorm run without a human

This run is a brainstorm for decision point `design`. No human is in the session, so the rule
"Never `superpowers:brainstorming`" above does not apply here: this run does the brainstorm.

- Start from the design questions of the triage comment at gate 4c of `lighthouse-start-issue`
  or of the handoff, and work through them.
  When there are none, derive them yourself from the issue first.
- Never `AskUserQuestion`: nobody answers it. Every question to the human goes through
  `lighthouse ask`.
- Write the spec as a version chain: post each version of it with `lighthouse post-artefact`.
- Run `/lighthouse-review-spec` on the spec and process its findings.
- Before the plan, the spec needs approval. Post one 🤖 Vraag with `lighthouse ask`: the spec
  (link to the version chain), the open points, and the options *approve* (recommended) and
  *change*. Stop after it, without a further tool call. This question is mandatory.
- After approval, end with the handoff `next: /superpowers:writing-plans`.
