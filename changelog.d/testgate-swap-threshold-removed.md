---
type: changed
---
De testgate wacht niet meer op vrije swap: `host.gate_min_swap_free_gb` vervalt. Een `host.toml` die de sleutel nog heeft, geeft één melding en wordt niet geblokkeerd; `gate_min_mem_available_gb` werkt als voorheen (#1254).
