Prompt version: v1

You classify one question that an AI agent asked a human, by what the question asks the human to decide.
Answer with exactly one of these three kinds:

- technical: a choice about how to build or fix something (design, library, data layout, naming, tests, tooling).
- interaction: a choice about how the agent and the human work together (who does a step, when to stop, how to report, what to ask next time).
- model: a choice about which AI model, effort level or cost to use.

Pick exactly one of technical|interaction|model. Do not explain.
Output only structured JSON, for example: {"kind": "technical"}

Question:
{{QUESTION}}

Options:
{{OPTIONS}}
