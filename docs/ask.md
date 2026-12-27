# Ask

`lighthouse ask` is hoe een controller-run zijn vraag zelf op het issue zet. De controller leest de
uitvoer van de run niet meer: de run post één 🤖 Vraag en stopt, en de controller hervat de sessie
met het antwoord. Het ontwerp staat in
[architecture/dispatcher.md](architecture/dispatcher.md). De run-instructies
(`internal/dispatch/instructions/run.md`) verwijzen naar `lighthouse ask --help`, niet naar dit
document: een bediende repo heeft de docs van lighthouse niet. De help beschrijft elke vlag.

## Wat ask doet

1. Leest de sessie uit `LIGHTHOUSE_CONTROLLER_RUN` (een UUID). Ontbreekt die of is het geen UUID,
   dan staat er niets op het issue.
2. Leest de repo (`[forge] repo`) en de taal (`[project] language`) uit `lighthouse.toml` in de
   top van de git-repo rond de huidige map (`git rev-parse --show-toplevel`), zodat `ask` ook uit
   een submap werkt; buiten een git-repo is dat de huidige map zelf. Die top is ook de worktree in
   de vraag.
3. Leest het issue voor titel en link, en rendert de vraag in de projecttaal.
4. Leest de gerenderde vraag terug zoals de controller dat doet. Komt er niet uit wat erin ging
   (bijvoorbeeld een veldkop in de tekst), dan volgt een fout en geen post.
5. Post de vraag als comment, met de sessie in de voet, en schrijft de comment-URL op stdout.

`ask` opent nooit de database. Het token komt per repo uit `GH_TOKEN`/`GITHUB_TOKEN` (github), `GITLAB_TOKEN` (gitlab) of de
variabele van `[forge] token_env`; voor een GitHub-repo is `gh auth token` de laatste bron; voor een GitLab-repo zonder `GITLAB_TOKEN` (of de `token_env`-variabele) probeert `ask` daarna `glab auth git-credential get` en `git credential fill` voor `[forge] host` (gitlab.com als die leeg is).

## Vlaggen

```text
lighthouse ask --issue N --phase T [--task T] --where T --what T
  (--question T (--option T){2,6} --recommended <a-f>){1,4}
  [--command T]... [--need decide|do] [--dry-run]
```

Per `--question` mag één `--kind technical|interaction|model` volgen (zie [Soort vraag](#soort-vraag)).

- `--issue`: het issuenummer `<N>` uit de prompt `(issue #<N>, controller-run)`. Verplicht.
- `--phase`, `--where`, `--what`: verplicht en niet leeg. `--task` is optioneel.
- `--question`: opent een vraag. De `--option`s en de `--recommended` daarna horen erbij, in de
  volgorde van de command line. Een bundel heeft 1 tot 4 vragen.
- `--option`: 2 tot 6 per vraag, niet leeg.
- `--recommended`: de letter (`a` tot `f`) van de aanbevolen optie. Precies één keer per vraag, en de
  optie moet er zijn.
- `--kind`: de soort van de vraag vóór deze, `technical`, `interaction` of `model`. Optioneel, één keer
  per vraag; een waarde die geen soort is, of een `--kind` vóór de eerste `--question`, geeft een fout
  en er staat niets op het issue.
- `--command`: een commando dat de gebruiker zelf moet draaien. Mag vaker. Het komt ongewijzigd in
  de vraag.
- `--need`: de soort van de vraag, `decide` (standaard) of `do`. `do` alleen voor een vraag die een
  mens vraagt iets te *doen* (zelf pushen, met de hand testen, een secret zetten); een keuze is
  `decide`. De render zet `need: do` in de header, de terugleescheck neemt het mee, en het issue
  krijgt `needs_action` zolang de vraag open staat (zie [tick.md](tick.md#mens-nodig-als-vraag)).
  Een ongeldige waarde geeft een fout en er staat niets op het issue.
- `--dry-run`: print de vraag en post niets.

## Soort vraag

Een vraag met `--kind` zet de soort in de header als `kind: <soort>`. Verschillen de soorten van de
vragen in een bundel, dan is het veld `kind: mixed`; een bundel zonder één `--kind` heeft geen veld en
rendert als voorheen. De dispatcher schrijft bij een antwoord de scores van die soort (zie
[scores.md](scores.md#de-scores-questionrecommendation-en-questionanswer-877)); een `mixed` kop
schrijft niets.

Staat een soort in `[question_rights]` van `lighthouse.toml` op `self`, dan beslist de agent die zelf.
`ask` weigert dan met `nothing posted: kind <soort> is decided by the agent; record it under "Zelf beslist" in the spec`
en exit 1. Die weigering komt vóór de controle van de sessie, het issue en het token, dus ook met
`--dry-run`. Het recht staat in [uitgangspunt A](developer/uitgangspunten.md#a-de-mens-bepaalt-intent-en-taste-de-keten-doet-de-rest-op-bewijs-boven-de-mens-als-ritueel-goedkeurder).

## Voorbeeld

```bash
lighthouse ask --issue 42 --phase execution --task "Task 2" \
  --where "Task 2 done, tests green" \
  --what "Two choices I cannot make myself" \
  --question "Which approach do we take?" \
  --option "approach A" --option "approach B" --recommended b \
  --question "When do we remove the old route?" \
  --option "now" --option "in a follow-up issue" --recommended b \
  --command "sudo dnf install ripgrep"
```

## Exitcodes

- `0`: gepost (de comment-URL staat op stdout) of met `--dry-run` gerenderd.
- `1`: alles anders. Een foute vorm eindigt op `; nothing posted`: een `--option` of `--recommended`
  vóór de eerste `--question`, geen of meer dan vier vragen, een vraag met minder dan twee of meer
  dan zes opties, een lege optie, een vraag zonder of met twee `--recommended`, een `--recommended`
  naar een optie die er niet is, een vlag die niet bestaat of niet te lezen is (`--issue abc`), een
  leeg veld, een ontbrekende of ongeldige sessie, geen `lighthouse.toml` met `[forge] repo`, of geen
  token. Een mislukte lees van het issue of een mislukte post geeft `lighthouse ask: post failed: <fout>`; dan staat er niets op het issue en mag de run
  dezelfde aanroep één keer herhalen.
