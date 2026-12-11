---
type: fixed
---
The Windows job `tests-platform` no longer fails with `go: unlinkat …\cli.test.exe: Access is denied` after all tests passed: the helper child of the detached-start test lived 3s past its test and locked the test binary whenever `go test` ended sooner. The child now lives until the test releases it, and the test waits until it is reaped.
