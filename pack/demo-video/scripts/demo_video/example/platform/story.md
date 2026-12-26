---
title: Van formulier naar dashboard
title_en: From form to dashboard
summary: Een wijziging in de fictieve HR-bron komt vanzelf in het dashboard, ook na een storing.
summary_en: A change in the fictional HR source reaches the dashboard by itself, even after an outage.
type: platform
data: fictional
overview: form "Formulier" (n8n) -> db "Database" (Postgres) -> dash "Dashboard" (Superset)
---

## form: Het formulier

### form-open
nl: HR opent het formulier van een fictieve medewerker.
en: HR opens the form of a fictional employee.

### form-save
nl: We zetten de fte op 0,6 en slaan het formulier op.
en: We set the FTE to 0.6 and save the form.
frame: saved | opgeslagen: fte 0,6

## db: De database

### fte-before
nl: De fte van deze fictieve medewerker is nu 0,6.
en: The FTE of this fictional employee is now 0.6.
frame: fte-cell | fte is nu 0,6

## dash: Het dashboard

### link-down-notice
kind: fault-notice
nl: Nu laten we bewust de koppeling naar het dashboard uitvallen.
en: Now we make the link to the dashboard fail on purpose.

### link-down
kind: fault
nl: Het dashboard meldt dat de gegevens niet zijn bijgewerkt.
en: The dashboard reports that the data has not been updated.
frame: error | koppeling uit

### link-restored
kind: recovery
nl: Na herstel toont het dashboard ook een fte van 0,6.
en: After recovery the dashboard also shows an FTE of 0.6.
frame: dash-fte | fte 0,6
