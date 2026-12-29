---
type: fixed
---
On a new host `lighthouse review-run` now writes `gpt-6.3-astra` as the reviewer model in `~/.codex-specreview/config.toml`, because Codex refuses `gpt-5.6-sol` with a ChatGPT account. An existing `config.toml` is left as it is: if it still names `gpt-5.6-sol`, change its `model` line yourself.
