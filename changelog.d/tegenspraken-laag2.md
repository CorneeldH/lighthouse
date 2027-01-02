---
type: added
---
De geplande job `issue-contradictions` leest wekelijks de open issues met een model en meldt tegenspraken die de vaste regels niet zien (een ontbrekende relatie, tegengestelde eisen, een issue dat een ander vervangt, een dubbel) in één beslisissue, met een letterlijk citaat per issue dat tegen de forge is gecontroleerd. De job draait alleen als een issue veranderde, schrijft niets anders dan het beslisissue, en een afgewezen kandidaat komt pas terug als een van zijn issues verandert.
