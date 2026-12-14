---
type: changed
---
`worktree-check` blokkeert vanaf het niveau `standard` een `Edit` of `Write` in de main checkout op de default branch; `.claude/allow-main` is de uitweg en `light` waarschuwt zoals voorheen. De blokkade geldt voor de main checkout van de repo van de sessie; de main checkout van een andere repo op `main` geeft alleen een waarschuwing.
