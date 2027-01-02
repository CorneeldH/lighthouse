# Levende docs in een bestaande repo

Een spec of plan is een werkbestand in `.lighthouse/work/{specs,plans}/`: git negeert het en het
komt in geen commit. Wat na de merge waar blijft, staat in `docs/architecture/<gebied>.md`, in
dezelfde PR als de code. De workflow `lighthouse-architecture-check.yml` bewaakt dat op elke PR
en elke push naar de default branch met `lighthouse architecture check`; de stand
`architecture-check` staat op `light` uit en op `standard` en `strict` aan (zie [levels](levels.md)).

## Een oude map weigeren: `[paths] retired`

`[paths] retired` is een lijst mappen die niet meer terug mogen komen. `lighthouse architecture check` weigert elk bestand dat git volgt onder zo'n map, ook in een repo
zonder `go.mod`, zodra `[paths] architecture` staat.
`init` meldt op stderr een `paths.specs` of `paths.plans` die git nog volgt.

## Stappen voor een bestaande repo

1. Zet `paths.specs` en `paths.plans` om naar `.lighthouse/work/specs` en `.lighthouse/work/plans`.
2. Zet `paths.architecture` op de map met de gebiedsdocumenten.
3. Schrijf de gebiedsdocumenten (`lighthouse architecture generate` geeft het geraamte).
4. Verwerk de oude specs en plannen in die gebiedsdocumenten.
5. Zet de oude map in `paths.retired`, zodat `lighthouse architecture check` hem blijft weigeren.

## De lengtelimiet en een volle doc splitsen

`lighthouse architecture check` telt woorden, geen regels. Een doc mag hoogstens 1000 woorden
hebben (het systeemdoc), 5000 (een gebiedsdoc of deeldoc) of 7500 (`core`). Daarnaast mag een
alinea hoogstens 150 woorden hebben. Tabellen, codeblokken, de front matter en het gegenereerde
blok tellen nergens mee. Een lijstitem en een
genest lijstitem zijn elk een eigen alinea.

De melding vraagt het doc in te korten of te splitsen, en de alinea in twee te delen. Een doc
wordt alleen korter door tekst te verplaatsen of dubbele en verouderde tekst te schrappen, niet
door alinea's samen te voegen. Een doc splitsen:

1. Kies een onderwerp dat als blok uit het gebiedsdoc te halen is.
2. Maak `docs/architecture/<gebied>-<onderwerp>.md` met front matter `area: <gebied>` en verder
   geen sleutels.
3. Verplaats de tekst naar het deeldoc.
4. Link vanuit het hoofddoc naar het deeldoc; het hoofddoc blijft de ingang.
5. Voeg het pad van het deeldoc toe aan `except` van `[[map.cover]]` (kind `area`) in
   `lighthouse.toml`, anders wordt het een verplicht catalogus-id `area:<gebied>-<onderwerp>`.
6. Draai `go run ./cmd/lighthouse architecture check` (of `lighthouse architecture check`).

In een andere repo dan lighthouse zelf geeft een overschrijding in deze release een waarschuwing
(`warning:` op stderr) en geen fout.
