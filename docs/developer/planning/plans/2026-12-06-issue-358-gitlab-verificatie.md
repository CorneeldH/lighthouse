# Verificatierun GitLab-keten op text-analysis — plan (#358)

> **Voor de uitvoerder:** interactief uitvoeren met superpowers:executing-plans, in een sessie
> die de maintainer volgt. Geen subagents: elke taak schrijft op een echte server van collega's.
> Stappen gebruiken checkboxen (`- [ ]`).

**Doel:** één echt issue van CEDA text-analysis gaat op `git.sdp.surf.nl` via de handmatige
keten tot een Draft-MR, met de hooks actief. Elk acceptatiecriterium van #358 wordt aangetoond of
wordt een defect-issue.

**Architectuur:** geen codewijziging in lighthouse. De run gebeurt in een clone van
text-analysis naast deze repo. Branch `lighthouse-init` draagt de init, de issue-branch staat
daarbovenop, en één Draft-MR gaat naar `main`. Bevindingen komen als comment op #358 en als
issues in deze repo.

**Tech stack:** `lighthouse` (binary uit `main` of een release), GitLab REST v4 en GraphQL,
Claude Code met de hooks van `lighthouse init`.

**Spec:** [`2026-12-06-issue-358-gitlab-verificatie-design.md`](../specs/2026-12-06-issue-358-gitlab-verificatie-design.md)

## Algemene voorwaarden

- Host `git.sdp.surf.nl`, self-hosted, betaalde tier. In `lighthouse.toml`:
  `[forge] kind = "gitlab"`, `host = "git.sdp.surf.nl"`, `repo` = het volledige groepspad.
- Token: `GITLAB_TOKEN`, een personal access token met scope `api`. Zet het nooit in een
  bestand, een commit of een comment.
- Clone: `/home/corneel/repositories/text-analysis`.
- `main` van text-analysis blijft onaangeraakt. Niemand merget. De MR-titel begint met
  `Draft: `, want `lighthouse forge pr create` heeft geen `--draft`.
- Geen dispatcher, geen controller, geen `tick` op text-analysis. Zet text-analysis dus niet in
  `~/.config/lighthouse/host.toml`.
- Een defect repareer je niet in deze run: het wordt een issue in deze repo
  (`/lighthouse-write-issue`).
- Elke handmatige omweg die de keten zelf hoort te doen, is een bevinding (anti-doel van de spec).

## Aandachtspunten bij de review

- **Een oudere GitLab-versie dan 19.4.** Een 404 of een veld dat ontbreekt in een antwoord is
  een bevinding met het verzoek en het antwoord erbij, geen reden om de run te stoppen.
- **Statussen ontbreken in de lifecycle van `surf-internal`.** `board-start` moet dan
  `board: skipped` of een foutmelding geven die de status en *Settings → Work items → Statuses*
  noemt (taak 3), nooit een stille mislukking.
- **Een repo met subgroepen.** Het pad `surf-internal/npuls/ceda/<repo>` moet in elke
  `lighthouse forge`-aanroep URL-gecodeerd goed gaan. Een 404 op een pad met slashes is een
  defect.
- **De gate op `--help`.** `pr-create-gate` blokkeert `lighthouse forge pr create --help` al op
  GitHub (gezien op 2026-12-06 bij het schrijven van dit plan). Dat is een eigen defect-issue
  (taak 6), los van GitLab.
- **De token in de uitvoer.** Geen enkel commando in de run mag de token tonen. Kijk na elke
  foutmelding of de URL of de header erin staat.

---

### Taak 1: Voorwaarden en clone

**Bestanden:** geen in deze repo. Clone in `/home/corneel/repositories/text-analysis`.

- [ ] **Stap 1: Pad van de repo vaststellen.** Vraag de maintainer om het volledige groepspad van
  text-analysis, of lees het van de projectpagina. Verwacht: `surf-internal/npuls/ceda/<naam>`.
- [ ] **Stap 2: Token beschikbaar.** De maintainer zet `GITLAB_TOKEN` in de omgeving van de
  sessie. Controleer met `printenv GITLAB_TOKEN >/dev/null && echo gezet`. Verwacht: `gezet`.
- [ ] **Stap 3: Clone.** Gebruik
  `git clone https://git.sdp.surf.nl/<pad>.git /home/corneel/repositories/text-analysis`, of
  de SSH-URL als de maintainer die gebruikt. Verwacht: een checkout op de default branch.
- [ ] **Stap 4: Versie en tier noteren.** Draai in de clone, na taak 2 stap 2 (eerst moet
  `lighthouse.toml` er zijn), `lighthouse forge api version`. Noteer `version` en `revision`
  voor de comment van taak 6. Noteer de tier van de groep: vraag het de maintainer of lees het bij
  *Settings → Billing*.

### Taak 2: `lighthouse init` op `lighthouse-init`

**Bestanden (in text-analysis):** wat `init` schrijft, waaronder `lighthouse.toml`,
`AGENTS.md`, `CLAUDE.md`, `.claude/settings.json`, `.claude/hooks/lighthouse/`,
`.claude/skills/`, `.agents/skills/`.

- [ ] **Stap 1: Branch.** `git -C /home/corneel/repositories/text-analysis switch -c lighthouse-init`.
- [ ] **Stap 2: Init.** Draai in de clone `lighthouse init --forge-host git.sdp.surf.nl --labels`.
  Lees de diff en controleer dat `[forge]` `kind = "gitlab"`, `host = "git.sdp.surf.nl"` en het
  volledige `repo`-pad heeft. Keur goed. Herkent `init` de remote niet zonder handwerk, dan is dat
  een bevinding.
- [ ] **Stap 3: Labels.** Als de diff `[labels]` voorstelt, draai dan
  `lighthouse init --upgrade --labels --create-labels`. Verwacht: de ontbrekende labels staan op
  het project. Controleer met `lighthouse forge label list`.
- [ ] **Stap 4: `[project] language`.** Zet die op wat de repo gebruikt (vraag het de
  maintainer). Dit bepaalt de taal van MR-body en comments.
- [ ] **Stap 5: Lees-rooktest.** `lighthouse forge issue list` geeft JSON met de open issues van
  text-analysis. `lighthouse forge milestone list` geeft de milestones. Een fout hier is een
  bevinding en stopt de run, want alles erna leunt erop.
- [ ] **Stap 6: Commit en push.** `git add -A`, dan
  `git commit -m "chore: lighthouse init (GitLab-verificatie, lighthouse#358)"`, dan
  `git push -u origin lighthouse-init`. De commit loopt via de hooks die net zijn geïnstalleerd.
  Noteer wat ze melden.

### Taak 3: Issue kiezen en de blocker-relatie

**Bestanden:** geen. Dit schrijft op de issues van text-analysis.

- [ ] **Stap 1: Issue kiezen.** Kies samen met de maintainer uit `lighthouse forge issue list` één
  klein, echt open issue dat in één sessie past. Noteer het nummer als `<nr>`.
- [ ] **Stap 2: Blocker-relatie.** Controleer met `lighthouse forge issue blockers <x>` op een paar
  issues of er een `is_blocked_by`-link bestaat. Is er geen, kies dan met de maintainer twee echte
  issues waarvan het ene het andere inhoudelijk blokkeert, en draai
  `lighthouse forge issue block <geblokkeerd> --by <blokkerend>`. Verwacht: `blockers <geblokkeerd>`
  geeft daarna `<blokkerend>` met `state: open`. Een geweigerde `block` op een betaalde tier is een
  defect.
- [ ] **Stap 3: Board (optioneel).** Heeft de maintainer rechten op de statussen van
  `surf-internal`, en staan *To do*, *In progress* en *Done* in de lifecycle? Voeg dan
  `[forge.board]` toe via `lighthouse init --upgrade` of met de hand volgens
  [`docs/install.md`](../../../install.md), *A GitLab repository*, en commit dat op
  `lighthouse-init`. Zo niet: sla over, en de keten meldt `board: skipped`.

### Taak 4: De keten van `start-issue` tot het werk

**Bestanden:** wat het issue vraagt, in text-analysis.

- [ ] **Stap 1: Sessie.** Start Claude Code in `/home/corneel/repositories/text-analysis`, op
  `lighthouse-init`. Verwacht: de SessionStart-hooks draaien zonder `COULD NOT CHECK`.
- [ ] **Stap 2: Start.** `/lighthouse-start-issue <nr>`. Noteer de lees-aanroep, de drie assen,
  de regel *al gedaan?*, de `board:`-regel en de poortregel.
- [ ] **Stap 3: Worktree vanaf `lighthouse-init`.** De skill branchet vanaf
  `origin/<default branch>`, waar lighthouse niet staat. Laat de worktree eenmalig vanaf
  `origin/lighthouse-init` vertrekken: `git worktree add .claude/worktrees/issue-<nr>-<slug> -b
  issue-<nr>-<slug> origin/lighthouse-init`. Noteer dit als bevinding (omweg).
- [ ] **Stap 4: Route uitvoeren.** Voer de gerapporteerde route uit tot het werk af is en
  gecommit. Elke commit laat de `commit-test-gate` draaien; noteer wat hij meldt.

### Taak 5: MR via `/lighthouse-write-pr`, met de gates

**Bestanden:** een body-bestand in de scratchpad van de sessie, niet in de repo.

- [ ] **Stap 1: Push.** `git push -u origin issue-<nr>-<slug>`.
- [ ] **Stap 2: Gate negatief.** Schrijf een body zonder geldige vorm (bijvoorbeeld alleen
  `Werk aan het issue.`) en draai
  `lighthouse forge pr create --title "Draft: <titel>" --body-file <pad> --base main`.
  Verwacht: `pr-create-gate` blokkeert met `BLOCKED`. Komt hij door, dan is dat een defect. Sluit
  de MR dan met de hand.
- [ ] **Stap 3: Body via de skill.** `/lighthouse-write-pr <nr>`. Verwacht: een body met
  `Closes #<nr>` en `### Evidence #<nr>`, of met `Refs #<nr> — <reden>`.
- [ ] **Stap 4: Evidence.** `lighthouse evidence run --issue <nr> --body-file <pad> --cwd
  <worktree> --before-pr`. Verwacht: elke rij draait. Een rij die een `lighthouse forge`-leesvorm
  gebruikt, moet op GitLab slagen. Een `gh`-aanroep in de rijen is een defect.
- [ ] **Stap 5: MR aanmaken.** Draai `lighthouse forge pr create --title "Draft: <titel>"
  --body-file <pad> --base main`. Verwacht: de gate laat hem door, de MR staat als Draft en heeft
  `main` als target. Hij bevat de init-commit en het werk.

### Taak 6: Prioritering in `lighthouse serve`, verslag en defecten

**Bestanden:** `<scratchpad>/host.toml`, `<scratchpad>/serve.db`. In deze repo: de
defect-issues, en een `changelog.d/`-fragment voor de PR van deze branch.

- [ ] **Stap 1: Eigen host.toml.** Schrijf `<scratchpad>/host.toml` met alleen:

  ```toml
  [dispatch]
  repos = ["/home/corneel/repositories/text-analysis"]
  ```

  Weigert `serve` deze vorm (bijvoorbeeld omdat `workplace` verplicht is), vul dan het minimum
  aan dat de foutmelding noemt, en noteer dat.
- [ ] **Stap 2: Serve.** Draai `LIGHTHOUSE_HOST_TOML=<scratchpad>/host.toml lighthouse serve --db
  <scratchpad>/serve.db --addr 127.0.0.1:8128` en open `http://127.0.0.1:8128`, tabblad
  Prioritering. Verwacht: de open issues van text-analysis, de milestones met het aantal open en
  gesloten, en de relatie uit taak 3 stap 2 als `blocked_by`. Maak een schermafbeelding. Stop
  daarna `serve`.
- [ ] **Stap 3: Comment op #358.** Schrijf hem in het Nederlands, met
  `lighthouse forge issue comment 358 --body-file <pad>`, vanuit deze repo. Inhoud: de link naar de
  MR, de tier, de versie uit taak 1 stap 4, *self-hosted (`git.sdp.surf.nl`)*, en per
  acceptatiecriterium aangetoond of het defect-issue.
- [ ] **Stap 4: Defect-issues.** Maak per bevinding die een defect is een issue in deze repo met
  `/lighthouse-write-issue`: wat er gebeurde, het commando, en de uitvoer zonder token. Daaronder
  valt ook de gate op `--help`. Een omweg die bedoeld gedrag is, wordt geen issue maar een zin in
  de comment.
- [ ] **Stap 5: PR van deze branch.** Voeg `changelog.d/issue-358-gitlab-verificatie.md` toe
  (frontmatter `type: changed`, één Engelse zin, zoals de andere fragmenten). Maak
  de PR van `issue-358-gitlab-verificatie` (spec en plan) met `/lighthouse-write-pr 358`. Met alle
  criteria aangetoond: `Closes #358` met Evidence. Anders: `Refs #358 — <welke criteria open, met
  de defect-issues>`.
- [ ] **Stap 6: Milestone.** Zijn alle criteria aangetoond, dan is het eerste DoD-punt van
  milestone GitLab-forge afvinkbaar. Meld het de maintainer; vink het niet zelf aan.
