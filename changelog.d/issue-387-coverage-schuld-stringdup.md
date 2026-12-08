---
type: changed
---
Een bestaande `quality-baseline.toml` met uitsluitingen als kale string, of zonder sectie `[duplication]`, is rood tot hij is bijgewerkt (de melding zegt hoe): een coverage-uitsluiting is nu `{ path, issue }` met een open schuldissue, en de teller `repeated_strings` is verplicht. Een uitsluiting vraagt in CI een forge-token (`GH_TOKEN` en `permissions: issues: read`).
