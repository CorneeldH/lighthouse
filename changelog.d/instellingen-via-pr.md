---
type: added
---
`lighthouse serve` shows and changes settings in three layers (`lighthouse.toml`, stand, `host.toml`) in the *Steer* tab. A change in `lighthouse.toml` becomes a branch `settings/serve-*` and one stacked PR instead of a direct write; the CLI counterpart is `lighthouse config --all --json` and `lighthouse config set|pr|discard`. The `[controller]` check of the configuration is stricter and a load error now shows in the UI. The PR of a settings round needs no changelog fragment.
