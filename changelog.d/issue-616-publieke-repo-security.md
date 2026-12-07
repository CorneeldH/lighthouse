---
type: added
---
In a public GitHub repository `lighthouse init` proposes the free GitHub security on the same diff and approval as the files: the workflow `lighthouse-dependency-review.yml` and the settings Dependabot alerts, Dependabot security updates and CodeQL default setup that are off, set only after a typed `y` and never under `--yes`. A private repository gets nothing, with one line why; `[security] github` in `lighthouse.toml` turns a part off for good (#616).
