# Demo-video

Het pack `demo-video` maakt een demovideo die iemand zonder voorkennis kan volgen: een Nederlandse
stem van ElevenLabs, ondertitels in het Nederlands en het Engels (aparte sporen, nooit ingebrand) en
een AI-label van het eerste tot het laatste beeld. Alle tekst staat in `story.md`; `record.py`
bedient alleen de browser. De skill `lighthouse-demo-video` loopt de zeven stappen af, de engine in
`.lighthouse/scripts/demo_video/` controleert de regels.

## Installeren

```bash
lighthouse init --pack demo-video
```

Het pack heeft `uv`, `ffmpeg` en `ffprobe` nodig (zie [getting-started.md](getting-started.md)). Chromium
van Playwright is nodig voor het opnemen; de engine toont de installatieopdracht en de skill vraagt
eerst toestemming. De skill staat op elk niveau aan; zie [levels.md](levels.md).

## Gebruik

Elke opdracht is één aanroep van de engine, vanaf de root van de repository:

```bash
uv run --script .lighthouse/scripts/demo_video/demo_video.py <opdracht> <videomap>
```

| Opdracht | Doet |
|---|---|
| `check` | Controleert `story.md` en `record.py` |
| `voice` | Maakt de stem; `--estimate` toont alleen de kosten |
| `voices` | Toont de stemmen van het account: naam, soort en ID, gescheiden door tabs |
| `record` | Neemt de delen op; `--part <sleutel>` (herhaalbaar) neemt één deel opnieuw op |
| `build` | Monteert alles naar `output/`; `--silent` maakt een video zonder stem |
| `verify` | Controleert het resultaat tegen de regels |
| `scan` | Zoekt de ElevenLabs-sleutel in alle bestanden van de videomap |

Een opdracht slaat over wat nog actueel is. Exit 0 is goed, 1 afgekeurd, 2 verkeerd gebruik en 3 kon
niet draaien. Het bestandsformaat van het verhaal staat in
[story-format.md](../pack/demo-video/skills/demo-video/references/story-format.md).

## De ElevenLabs-sleutel

De sleutel is nooit configuratie. `voice` leest `ELEVENLABS_API_KEY`, anders het bestand
`~/.config/lighthouse/elevenlabs.env` (regel `ELEVENLABS_API_KEY=...`). Dat bestand moet
modus 0600 hebben: kunnen groep of anderen erbij, dan weigert `voice`. De sleutel wordt niet
getoond, niet weggeschreven en niet doorgegeven; staat hij toch in een geschreven bestand, dan
wordt dat bestand verwijderd en faalt de opdracht.

`scan` is de controle vóór oplevering: staat de sleutel in een bestand van de videomap, dan geeft het de
bestanden en exit 1. Is er helemaal geen sleutel (regel `geen sleutel ingesteld, niets te scannen`), dan is het exit 2
en kan de oplevering doorgaan (stille video). Bij een onbruikbaar sleutelbestand of een sleutel
korter dan 8 tekens (regel `geen bruikbare sleutel`) is het ook exit 2, maar dan bestaat er een
sleutel die niet is gescand: herstel eerst de sleutel. Ontbreekt `output/` of is een bestand niet
te lezen, dan exit 3.

Instellingen in `lighthouse.toml`: `demo_video.dir` (standaard `demo-videos`), `demo_video.voice`,
`demo_video.voice_id` en `demo_video.model_id`.

### De stem kiezen

De standaardstem is Bart. `voices` toont welke stemmen het account heeft en `voice` meldt met een
regel `stem: <naam> (<id>)` welke het gebruikt. Een stem op naam opzoeken vraagt een sleutel met het
ElevenLabs-recht `voices_read`; heeft de sleutel dat niet, dan is het exit 3. Alleen een naam heeft
dat recht nodig: Bart en een ID van 20 tekens werken zonder.

Een stem leg je vast in `lighthouse.toml`, als naam of als ID:

```toml
[demo_video]
voice = "<naam>"
# of
voice_id = "<id>"
```

`voice` wint van `voice_id`. Is een naam onbekend of dubbelzinnig, dan stopt `voice` met exit 1, somt
de kandidaten op als `naam (soort) — id` en besteedt geen credits. Zet dan de ID in `voice` (een ID vraagt geen `voices_read`); `voice_id` helpt alleen als `voice` weg is. Een gekloonde stem hoort bij één
account en is daarom niet de standaard van het pack: elke repo kiest de zijne.

## Delen

Een video is een map `<demo_video.dir>/<YYMMDD_onderwerp>/`. Een type `platform` toont na de titel
en aan het begin van elk deel een overzichtsschema; een type `application` niet. In `output/` staan
de `.mp4`, de ondertitelbestanden, `index.html` (de kijkpagina) en `report.md`. Wat er gepubliceerd
wordt en hoe, staat in [publishing.md](../pack/demo-video/skills/demo-video/references/publishing.md);
de skill publiceert nooit uit zichzelf.

## Terugval

Elke terugval heeft een naam en komt in de uitvoer en in `report.md`; de engine kiest er nooit stil
een. Zonder sleutel maakt `voice` de stand "stil, geen sleutel" en eindigt met exit 0; `build` maakt
dan een video zonder stem met ondertitels. Een weigering of storing van ElevenLabs (401, 402, 403,
429, 5xx, geen verbinding) is exit 3 en laat de al gemaakte audio in de cache. Een sleutel zonder `voices_read` geeft bij een stemnaam ook exit 3, een onbekende of dubbelzinnige naam exit 1. De volledige tabel
met alle gevallen staat in [fallbacks.md](../pack/demo-video/skills/demo-video/references/fallbacks.md).

## Veroudering

Een opname hoort bij een hash van `record.py`, de stappen en duur van het deel en de versie van de
engine. Verandert een van die dingen, dan is de opname verouderd en stopt `build` met
`draai record --part <sleutel>`.

- Een pack-upgrade die de engine verandert, verandert de engineversie: de eerste `build` erna vraagt
  om `record`.
- Veranderen de duren (bijvoorbeeld doordat `voice` na een stille run met een sleutel de echte duren
  meet), dan nemen de geraakte delen opnieuw op.
- Het kader wordt alleen tegen het venster van 1280 bij 720 gecontroleerd. Een element dat een
  scrollcontainer afknipt, komt door de controle; kijk daarom zelf naar de beelden in
  `output/frames/`.

## Bewijs en echte omgeving

De stille testrun (`tests/pack/demo_video/test_end_to_end.py`) bewaart zijn resultaat als bewijs
wanneer de omgevingsvariabele `DEMO_VIDEO_EVIDENCE_DIR` is gezet: de `.mp4`, de `.srt`, drie beelden
(`frame-begin.png`, `frame-midden.png`, `frame-einde.png`) en `summary.md` met duur en aantal
ondertitels. In CI (job `pack-python` van `ci.yml`) staat die map als artefact `demo-video-evidence`,
14 dagen bewaard. De test `test_real_environment.py` neemt een stille video op tegen een echte
omgeving: `lighthouse serve` van deze checkout, met `data: real` en `build --silent`. Er wordt niets
gepubliceerd.

## Platformen

De tests draaien op Linux (`ci.yml`) en macOS (`macos.yml`). Windows wordt niet getest.

## Herkomst

De ontwerpen voor het schema, de ondertiteltijden en de montage komen uit `ceferonl/polder`
(MPL-2.0; de rechthebbende heeft ze onder de licentie van lighthouse vrijgegeven). `pack/SOURCES.toml`
noemt per overgenomen bestand de repo, de commit en het pad. Het AI-label is voor lighthouse getekend.
