---
type: added
---
`lighthouse init` installs a `lighthouse-go-complexity.yml` workflow with the pack `go` and a `lighthouse-node-complexity.yml` workflow with the pack `node`, which run `lighthouse complexity check` in CI (the Node one after `npm ci` in each root that the new `lighthouse complexity roots` prints) (#762).
