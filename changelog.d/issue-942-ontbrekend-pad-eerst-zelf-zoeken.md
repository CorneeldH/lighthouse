---
type: fixed
---
Een sessie die om een pad vraagt dat niet bestaat, krijgt eerst zelf een antwoord in plaats van een 🤖 Vraag aan de mens. De dispatcher zoekt het pad in de worktree van de run (op de staart van het pad) en hervat de sessie met het ene treffer, de lijst van treffers of de opdracht zelf te zoeken. Pas een tweede ontbrekend pad in dezelfde run vraagt de mens. Een run op een node meet geen treffers en krijgt altijd de opdracht zelf te zoeken. De review-skills noemen hun eigen bestanden daarnaast met paden vanaf de reporoot, zodat het pad uit #906 niet meer ontbreekt.
