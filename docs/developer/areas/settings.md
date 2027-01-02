# Area: settings

*Kolom: context*

## Crux

Instellingen van een repo bekijken en wijzigen vanuit serve en de CLI. Een klik op een instelling
mag nooit langs de review: elke repo-waarde wordt een commit op één instellingen-PR, bewezen met
`init --upgrade`, en alleen `host.toml` van deze machine schrijft direct.

## Leidend beleid

- Een waarde van `lighthouse.toml` of een stand landt nooit op `main`, alleen via de instellingen-PR
  ([#873](https://github.com/CorneeldH/lighthouse/issues/873)).
- Serve weigert een sleutel die de UI alleen-lezen toont; de CLI, die als mens draait, mag hem zetten
  ([#873](https://github.com/CorneeldH/lighthouse/issues/873)).

## Bewust niet

- **N1** Instellingen rechtstreeks naar `main` of via de forge-API vanuit de browser: een klik zou de
  review en het pakketbewijs omzeilen ([#873](https://github.com/CorneeldH/lighthouse/issues/873)).
- **N2** Een eigen worktree of branch per instelling: de wijzigingen stapelen op één branch en één PR
  ([#873](https://github.com/CorneeldH/lighthouse/issues/873)).
- **N3** `internal/settings` hergebruiken: dat pakket blijft zoals het is
  ([#873](https://github.com/CorneeldH/lighthouse/issues/873)).
