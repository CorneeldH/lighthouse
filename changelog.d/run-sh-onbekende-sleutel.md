---
type: fixed
---
`run.sh` retries a hook with `lighthouse` on the PATH when the checkout binary stops on a key of `lighthouse.toml` it does not know, as after a merge of main before the rebuild. When the PATH binary does not know the key either, the hook still blocks, and the message names the binary, the key and the way out (`.lighthouse/bin/use-path`).
