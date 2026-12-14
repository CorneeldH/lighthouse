# CLI eerst: elke handeling van lighthouse als CLI-commando

Richtingsspec, geen implementatie. Herkomst: de brainstorm van
[#579](https://github.com/CorneeldH/lighthouse/issues/579), waar de gebruiker stelde: "een cli voor
alles van lighthouse is noodzakelijk, de UI moet daarop draaien".

## Intent

Een agent bedient lighthouse via de terminal. Wat alleen in de UI van `lighthouse serve` kan, bestaat
voor een agent niet. Daarom heeft elke handeling van lighthouse een CLI-commando, en toont de UI
niets en doet ze niets wat de CLI niet ook kan.

Achtergrond: de talk [software-for-agentic-age](https://github.com/IndrajeetPatil/software-for-agentic-age)
noemt wat een CLI voor agents bruikbaar maakt (gestructureerde uitvoer, nooit blokkeren op invoer,
betekenisvolle exitcodes, stabiele velden). Die talk legt de API onder de CLI; lighthouse doet dat
niet (zie *Benaderingen*).

## Doelen

- Elke API-operatie van `serve` heeft een CLI-commando dat dezelfde JSON geeft.
- Een check in CI bewaakt die pariteit: een nieuwe API-operatie zonder CLI-commando faalt, tenzij
  ze met een reden op de lijst van uitzonderingen staat.
- Het principe staat als uitgangspunt H in [uitgangspunten.md](../../uitgangspunten.md).

## Niet-doelen

- De kwaliteit van alle CLI-commando's voor agents (`--json` overal, exitcodes, foutmeldingen). Dat
  wordt een apart issue: eerst een inventaris, dan verbetering.
- De node-API onder `/api/node/`: machine-tot-machine tussen nodes, geen UI.
- Een gedeelde cache tussen `serve` en de CLI.

## Anti-doelen

- Een CLI die een draaiende `serve` nodig heeft.
- Een subprocess per verzoek: `serve` roept de CLI niet aan.
- Twee codepaden voor één handeling die uit elkaar kunnen lopen (uitgangspunt E).

## Inventaris (2026-12-08)

De operaties uit `web/openapi.json` tegenover de CLI:

| Operatie | Endpoint | CLI-tegenhanger |
| --- | --- | --- |
| `get-health` | `GET /api/health` | `lighthouse version` (uitzondering, zie onder) |
| `get-usage` | `GET /api/usage` | gedeeltelijk: `usage codex` print JSON, het Claude-venster niet |
| `get-questions` | `GET /api/questions` | geen; `gather <repo>` en `state show <nr>` geven ruwe of losse delen |
| `get-returned` | `GET /api/returned` | geen |
| `get-runs` | `GET /api/runs` | geen; `trajectory <issue>` per issue |
| `get-cleanup` | `GET /api/cleanup` | geen; `worktree-audit` leest een andere bron |
| `get-priorities` | `GET /api/priorities` | geen |
| `post-milestone-ranks` | `POST /api/priorities/milestone-ranks` | geen; `forge milestone` kent alleen create, edit, list en view |
| `get-telemetry-components` | `GET /api/telemetry/components` | `telemetry components` |
| `get-telemetry-coverage` | `GET /api/telemetry/coverage` | `telemetry coverage` |
| `get-telemetry-timeline` | `GET /api/telemetry/timeline` | `telemetry timeline` |
| `get-telemetry-trajectories` | `GET /api/telemetry/trajectories` | `telemetry trajectories` |
| `get-telemetry-trajectory` | `GET /api/telemetry/trajectories/{id}` | `telemetry trajectories <id>` |
| `get-latest-comment` | `GET /api/latest-comment` | geen (uitzondering, zie onder) |

Zeven van de veertien operaties missen een volledige tegenhanger (de vijf telemetry-operaties kregen er een met #769). Het ontwerp van #579 past het
principe al toe: `lighthouse scheduled seen` en `POST /api/scheduled/seen` delen één Go-functie.

## Benaderingen

1. **Gedeelde Go-functie (gekozen).** Elke handeling is een functie in een `internal/`-package. Het
   CLI-commando en het HTTP-endpoint zijn allebei dunne schillen om die functie en geven hetzelfde
   type als JSON. De UI praat alleen met de API, zoals nu. API en CLI zijn gelijkwaardig: geen van
   beide staat boven de ander.
2. **Subprocess (afgewezen).** `serve` voert per verzoek `lighthouse <cmd> --json` uit. De CLI is dan
   letterlijk de enige weg, maar elk verzoek kost een proces, en dat proces deelt de refresher-cache
   van `serve` niet: elke verversing leest de forge opnieuw.
3. **HTTP-API als basis, CLI als client (afgewezen).** Het model van de talk. Dan werkt de CLI alleen
   met een draaiende `serve`, en dat is een anti-doel.

## Besluiten

- **De CLI leest vers.** `serve` houdt zijn refresher-cache in geheugen. Een CLI-commando dat de forge
  leest (questions, returned, priorities), leest die zelf, ook al duurt dat een paar seconden. Dat
  past bij de crux van [server](../../areas/server.md): geen verouderde data tonen. Een gedeelde cache
  komt pas als het echt traag blijkt (uitgangspunt G).
- **Dezelfde JSON.** Commando en endpoint geven hetzelfde Go-type terug. Velden zijn gelijk; de CLI
  voegt geen velden toe en laat er geen weg.
- **Uitzonderingen met reden.** Buiten de pariteit vallen `get-health` (dekking door
  `lighthouse version`) en `get-latest-comment` (een redirect voor links in de UI, geen gegevens).
  Elke uitzondering staat in de lijst van de check, met haar reden.
- **Uitgangspunt H, na E.** "Elke handeling als CLI-commando boven een handeling die alleen de UI
  kent". Het staat na E (één bron) en boven F en G: bij een conflict met "weinig onderdelen" wint de
  pariteit. De plek is voorlopig en kan later omhoog.
- **N3 van de server-area.** Het schrijven van de milestone-rang mag in de UI blijven, maar krijgt een
  CLI-tegenhanger; [server](../../areas/server.md) N3 zegt dat nu.

## Issues

1. **Pariteitscheck.** Een test die elke operatie uit de OpenAPI-beschrijving koppelt aan een
   CLI-commando of aan een uitzondering met reden, en faalt op een operatie zonder koppeling. De
   bekende gaten staan bij de start als tijdelijke uitzondering, elk met het issue dat ze dicht.
2. **`runs` en `cleanup`** als CLI-commando (bron: `lighthouse.db`).
3. **`questions` en `returned`** als CLI-commando (bron: de forge, vers gelezen).
4. **`priorities` en de milestone-rang**: een leescommando en een schrijfcommando.
5. **De vijf telemetry-operaties** als CLI-commando's.
6. **Het Claude-venster van `usage`** als JSON, gelijk aan `get-usage`.
7. **De CLI voor agents**: een inventaris van alle commando's tegen de checklist (gestructureerde
   uitvoer, nooit blokkeren op invoer, betekenisvolle exitcodes, foutmeldingen die de volgende stap
   noemen, stabiele velden), daarna verbetering.

Issues 2 tot en met 6 halen elk hun regel uit de lijst van tijdelijke uitzonderingen van issue 1.

## Aan de bouwer

- Namen en plek van de nieuwe commando's, en of ze onder één groep vallen.
- Hoe de check commando en operatie koppelt: een tabel van operation-ID naar commandopad die tegen de
  cobra-boom wordt gecontroleerd ligt voor de hand; `web/openapi.json` is al de bron van de
  operaties.
- Hoe de gelijkheid van de JSON wordt getest per paar.
