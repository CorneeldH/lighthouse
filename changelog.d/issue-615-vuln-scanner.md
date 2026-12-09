---
type: added
---
On `standard` and `strict`, every push and every PR that adds a known vulnerable dependency now stops: `lighthouse vuln-scan` runs the pinned osv-scanner 2.7.1 from the `pre-push` block and from a new `lighthouse-vuln-scan.yml` workflow, on the lockfiles the go, python, node and expo packs declare, and blocks only advisories the base did not have. Without osv-scanner, with another version or without osv.dev, a push that touches a lockfile or manifest stops with `COULD NOT CHECK`; an advisory without a fix can be accepted in `[vuln_scan]` of `lighthouse.toml` on the default branch (see `docs/vuln-scan.md`, #615).
