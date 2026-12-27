---
type: fixed
---
`lighthouse init --upgrade` weigert niet meer op een ontbrekend bestand dat git negeert, zoals `.agents/skills/` in een verse worktree: het bestand wordt opnieuw geschreven. De waarschuwing over genegeerde bestanden noemt nu wat je eraan kunt doen.
