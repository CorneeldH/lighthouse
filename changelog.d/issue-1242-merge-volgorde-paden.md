---
type: fixed
---
De tick mergt een groene PR die een pad uit `[merge] ordered_paths` raakt (voor deze repo `internal/store/migrations/`) niet meer als `main` daar een bestand kreeg dat de branch mist: de PR gaat naar een fix-pr-run met `reason_pr_order` als oorzaak, die niet meetelt voor het maximum van drie. Twee zulke PR's in één tick mergen niet allebei, ook niet via de workflow-pusher. Kan de tick de paden niet meten, dan mergt hij niet en meldt `COULD NOT CHECK`. Zie `docs/tick.md`.
