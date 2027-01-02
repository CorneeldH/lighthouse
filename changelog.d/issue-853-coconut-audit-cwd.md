---
type: fixed
---
De geplande job `coconut-audit` faalde met `repository root not found: not a git repository` wanneer de controller buiten een repo draaide: de transcriptmap van de audit kwam uit de werkmap in plaats van uit de repo die de job bedient. Nu volgt ze die repo.
