# Ontwerp: installatiegids voor de opzet van de tweede gebruiker (#252)

Klein ontwerp. Het werkt §5 en §7 van de
[M3-spec](2026-11-07-m3-tweede-omgeving-design.md) uit voor de stand van nu.

## Doel

De tweede gebruiker van M3 installeert lighthouse zelf op GitHub, met een Linux-server en een
Windows-laptop, zonder Tailscale, kenn-forge of dispatcher. Dat gaat met de twee bestaande
gidsen, zonder hulp van Corneel buiten wat als issue terugkomt. Geen derde gids.

- Voor mensen: [`docs/getting-started.md`](../../../getting-started.md).
- Voor agents: [`docs/site/agents/install.md`](../../../site/agents/install.md).

## Wat er sinds de M3-spec veranderd is

- **Native Windows werkt.** #90 is gemerged: beide gidsen beschrijven Git Bash, met WSL als
  alternatief. Alleen [`docs/install.md`](../../../install.md) zegt nog dat de Windows-route niet
  bewezen is.
- **Lighthouse zelf heeft geen Python nodig.** Alle hooks zitten in de Go-binary. Python 3.11 en
  `uv` zijn alleen nodig voor het pakket `python`. Het AC "Python, `gh`, `jq` en `uv` per OS"
  komt van vóór de port.
- **De labelroute van #95 staat al in de agentgids** (`--labels`, `--create-labels`, stdin één
  `y`). Hier hoeft die alleen nagelopen te worden tegen `lighthouse init --help`.
- **De sectie over `host.toml` zonder Tailscale staat al in getting-started.** Ze noemt een oudere
  kopie van `config.py`; die kopie bestaat in de pack niet meer.

## Doelen

1. Beide gidsen krijgen één gedeeld installatiepad en daarna een sectie **Your setup** met drie
   korte subsecties. Die noemen alleen wat afwijkt:
   - **Linux server** (Claude Code op de server);
   - **Windows laptop**, met drie routes naast elkaar: native Git Bash, WSL, en via SSH of VS Code
     Remote naar de server. De laatste verwijst naar de Linux-serversectie;
   - **Without Tailscale, kenn-forge or dispatcher**: de keten werkt zonder `host.toml`. Daarna
     het voorbeeld met `gate_*` voor een Linux-server en de waarschuwing over compatibiliteit.
2. Per OS (Linux, macOS, Windows) staan de install-commando's voor wat `core` vraagt: `git`, `gh`
   en `jq`. Voor het pakket `python` staat er één minimale regel: `uv`, en Python via
   `uv python install 3.11`. Andere pakketten verwijzen naar de Requirements-tabel.
3. Getting-started linkt naar [`docs/host-assumptions.md`](../../../host-assumptions.md).
   `docs/install.md` heeft die link al.
4. Er is één map voor een gedownloade binary: `~/.local/bin`, in alle docs en units.
   `docs/install.md` zegt apart dat `go install` in `$(go env GOPATH)/bin` landt, en noemt
   `GOBIN=~/.local/bin` voor wie één map wil.
5. `docs/install.md` zegt niet meer dat de Windows-route niet bewezen is.

## Niet-doelen

- Geen derde gids, en geen gids per opzet van begin tot eind.
- Geen codewijziging in `internal/` of `pack/`, dus geen dogfood-upgrade.
- Geen dispatcher, `tick` of `serve` voor de tweede gebruiker (no-go van de milestone). De units
  gaan alleen mee om de map gelijk te houden.
- Geen macOS-werk buiten de install-commando's: macOS hoort bij "Product".

## Aanpakken

| Aanpak | Afweging | Gekozen |
|---|---|---|
| Eén gedeeld pad met korte secties per opzet | Geen dubbele tekst; de koppen- en binary-pins in de tests blijven heel; de lezer springt tussen secties | **ja** (Corneel) |
| Drie volledige losse secties | Eén pad per lezer; alles staat er drie keer en de doc-tests moeten mee | nee |

Windows: drie routes naast elkaar (Corneel). Zolang de sessies van de tweede gebruiker niet
gekozen hebben, staan alle drie er. Native en WSL staan er al.

Bouwroute: één PR met atomaire commits. Twee PR's leveren niets op, want de gidsen verwijzen naar
de nieuwe map.

## Besluiten

- **Units** *(mijn keuze, geen bezwaar)*: alle drie de systemd-units gaan naar
  `%h/.local/bin`. Dat zijn `lighthouse.service`, `lighthouse-tick.service` en
  `lighthouse-upgrade.service`, inclusief `ReadWritePaths`; anders faalt `self-update` onder
  `ProtectHome=read-only`. Hun commentaar "where the install guide puts the binary" gaat mee.
- **Overige vermeldingen** *(mijn keuze)*: de launchd-plist, `docs/site/install.html`,
  `docs/triage.md`, `docs/secret-scan.md`, `docs/tick.md` en de rest van `docs/install.md` gaan
  mee. Nergens wijst "waar de gids de binary zet" dan naar een oude map. De fixtures onder
  `ci/changelog/testdata/` blijven zoals ze zijn.
- **Python** (Corneel): minimaal. Geen eigen sectie, alleen één regel voor het pakket `python`.
- **Issue-body**: het AC over Python en `uv` wordt "per OS `git`, `gh`, `jq`; Python en `uv`
  alleen voor het pakket `python`".

## Aan de builder

- **Install-commando's per OS.** Kies de pakketbron: apt/dnf, brew of winget. Het commando moet
  `gh` uit de officiële bron halen waar de distributie een oude versie heeft.
- **De compatibiliteitswaarschuwing.** Herformuleer haar zonder `config.py`: een repo met een
  oudere pack weigert een `host.toml` zonder `tailscale_ip`. Toets de werkelijke leesregel in
  `internal/config/host.go`. Blijkt er geen oudere lezer meer te bestaan die weigert, houd dan
  alleen de upgrade-volgorde.
- **Volledigheid van `gate_*`.** Houd het voorbeeld-`host.toml` bij `gate_slots` en
  `gate_min_mem_available_gb`. Noem `gate_slice` en zet de volledige set in
  [`docs/test-gate.md`](../../../test-gate.md).
- **Doc-pins.** Draai `internal/repopins/docs_test.go`, `e2e/gettingstarted_test.go` en
  `docs/site/test/`. Een nieuwe pin is welkom voor de sectie **Your setup** en voor `~/.local/bin`
  in `docs/install.md`.
- **Changelog.** Voeg een fragment `changelog.d/issue-252-installatiegids.md` toe, met de
  compatibiliteitswaarschuwing erin (M3-spec §2).

## Klaar als

De AC van #252 zijn op de branch aantoonbaar: koppen, commando's, map, link en labelroute. Het
laatste AC ("installeert zonder hulp") bewijst pas de DoD-run van de milestone (M3-spec §6).
