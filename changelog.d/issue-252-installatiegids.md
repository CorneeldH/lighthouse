---
type: changed
---
The guides now describe three setups, and the binary is in `~/.local/bin` everywhere; if you already run the systemd units with `~/go/bin`, move the binary or adjust `ExecStart`. Run `lighthouse init --upgrade` in every repo on the host first, and only then use a `host.toml` without `tailscale_ip`. (#252)
