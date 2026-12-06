---
type: added
---
De controller post een 🤖 Vraag met `need: hands` (velden `need`, `reason`, `restart`) in plaats van een Teruggegeven bij een reden die alleen een handeling van een mens vraagt (permissie, PR in draft, eigen werk, ontbrekende skill, pusher uit), en een Teruggegeven die geen mens nodig heeft wordt eerst onderzocht door een read-only onderzoeksrun (regel `investigate`) die het werk hervat met een Handoff, of het issue met een 🤖 Onderzocht en een label aan een mens geeft (docs/tick.md, #546).
