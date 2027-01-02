---
type: fixed
---
`lighthouse serve` under the shipped systemd unit can refresh and change the settings round again. The unit opens `~/.config/lighthouse` (for `host.toml`), and `docs/install.md` explains in *Let serve write the settings round* how a drop-in opens the checkouts of your repositories. When a checkout is not writable for `serve`, the settings endpoints answer 409 naming the directory and the fix, and the journal carries the message once per repository per start instead of every 5 minutes.
