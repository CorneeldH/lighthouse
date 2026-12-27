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
