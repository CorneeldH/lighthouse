# Policy

Een policy is een gedeelde map met regels in een eigen git-repository. Een repo verwijst ernaar met
een bron en een vaste commit; lighthouse haalt die commit op en controleert hem. Zie de
[woordenlijst](woordenlijst.md) voor de termen en [architectuur van init](architecture/init.md) voor
de opzet.

## `[policy]` in `lighthouse.toml`

```toml
[policy]
source = "github:acme/policy"
ref = "0123456789abcdef0123456789abcdef01234567"
```

- `source`: waar de policy staat.
- `ref`: de volledige commit-sha (40 kleine hexadecimale tekens). Een branch of korte sha is geen `ref`.

De laag telt alleen met beide sleutels; met één van de twee blijft ze uit. Een machine kan een bron
voorstellen voor elke repo zonder eigen `[policy]`: `[policy] source` in `host.toml`. Bij een eerste
`init` stelt `init` die bron voor, op de nieuwste commit.

## Bronformaat

| Vorm | Betekenis |
|---|---|
| `github:owner/repo` | De root van `https://github.com/owner/repo.git`. |
| `github:owner/repo/pad/in/repo` | Een submap van die repository. |
| `file:///map#pad` | Een lokale repository op een absoluut pad, met optioneel een submap na `#`. |
| `<url-of-map>#pad` | Een git-URL (`https://…`, `ssh://…`, `git@host:pad`) of een absolute lokale map, met optioneel een submap na `#`. |

Een relatief lokaal pad wordt geweigerd, net als een bron die met `-` begint of een
transporthelper (`<helper>::`). Git haalt alleen op over `file`, `git`, `http`, `https` en `ssh`.
Het pad moet binnen de repository blijven (geen `..`) en een echte map zijn: lighthouse checkt de
policy uit zonder symlinks, dus een pad door een symlink is geen map.

## `policy.toml`

De policy-map heeft een `policy.toml` in de root:

```toml
format = 1
```

Andere `format`-waarden worden geweigerd. Onbekende sleutels en tabellen worden genegeerd. Submappen
van de policy zijn gereserveerd voor latere versies; deze versie leest ze niet.

## Verwijzen met `--policy`

- Nieuwe repo: `lighthouse init --policy <bron>`.
- Bestaande repo: `lighthouse init --upgrade --policy <bron>`.

`--policy` zet altijd `source` en de nieuwste `ref` van die bron.

## De ref opschuiven

Zonder `--policy` blijft `source` staan en beslist de run over `ref`:

- interactief stelt `init --upgrade` de nieuwste commit voor;
- `--policy-update` schuift `ref` zonder vraag naar de nieuwste commit;
- `--yes` zonder `--policy-update` schuift `ref` nooit op.

Is de bron niet bereikbaar, dan blijft `ref` staan, met een melding. Een diff die alleen de
`ref`-regel opschuift is dus geen fout bij de controle `No changes.` van `/lighthouse-upgrade`.

## Cache

Elke commit staat onder `<state>/lighthouse/policy/<sha>-<hash8>/`, met `<state>` de
`XDG_STATE_HOME` (of `$HOME/.local/state`) en `<hash8>` de eerste acht tekens van de hash van bron
en pad. Een map die er al staat is een cache-treffer en kost geen git-aanroep; een nieuwe sha wordt
ondiep opgehaald zonder `.git`.

## Foutgedrag

`init` faalt, zonder de repo te wijzigen, wanneer:

- de bron niet te parsen is (leeg, geen `owner/repo`, relatief lokaal pad, pad buiten de repository);
- de commit niet in de cache staat en ophalen mislukt;
- het pad geen map in de repository is;
- `policy.toml` ontbreekt, ongeldig is of een ander `format` heeft dan 1;
- er geen absolute `XDG_STATE_HOME` of `HOME` is voor de cache.

Een `[policy] source` in `host.toml` die niet te parsen of niet bereikbaar is, is geen fout: `init`
stelt hem dan niet voor en meldt dat.
