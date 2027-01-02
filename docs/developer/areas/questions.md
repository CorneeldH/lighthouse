# Area: questions

*Kolom: intent*

## Crux

Meten hoe vaak de aanbevolen keuze van een vraag wint, per soort vraag, en per soort vastleggen wie
beslist: de mens (`ask`) of de agent zelf (`self`). Een sub-vraag wordt nooit twee keer gescoord.

## Leidend beleid

- Een onbekende of ongeldige soort in `[question_rights]` geldt als `ask`
  ([#877](https://github.com/CorneeldH/lighthouse/issues/877)).
- Een foutmelding noemt alleen de bestandsnaam van een transcript, nooit het pad of de projectmap
  ([#877](https://github.com/CorneeldH/lighthouse/issues/877)).

## Bewust niet

- **N1** De beslisrecht per aanroep aan het model laten: het is een repo-instelling per soort, zodat de
  gemeten winstkans beslist en geen gok ([#877](https://github.com/CorneeldH/lighthouse/issues/877)).
