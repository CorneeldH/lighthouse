---
type: added
---
`[init] dependabot = false` in `lighthouse.toml` wijst het zaaien van `.github/dependabot.yml` af, ook bij `init --upgrade`; `init` meldt dan `dependabot: skipped by lighthouse.toml`.
