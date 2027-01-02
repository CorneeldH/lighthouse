---
type: internal
---
`web/src/lib/queries.test.tsx` unmounts its hooks after every test. Before, hooks left mounted kept polling, and now and then one updated React after jsdom was gone: every test passed, but the run exited 1 with `window is not defined`.
