---
type: fixed
---
The prompts, schemas and SKILL.md of `lighthouse-review-spec` and `lighthouse-review-plan` now ask for a review report in `review_markdown` instead of reasoning, and the Opus dispatch asks for `model=<your exact model ID>` instead of the ID from its system prompt, so Anthropic's safeguards no longer stop the Opus reviewer with `[reasoning_extraction]`.
