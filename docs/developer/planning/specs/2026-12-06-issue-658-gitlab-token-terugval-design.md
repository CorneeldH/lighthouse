# GitLab-token met terugval (#658)

Issue: [#658](https://github.com/CorneeldH/lighthouse/issues/658). Milestone: GitLab-forge.

## Waarom

Op GitLab leest lighthouse het token alleen uit `GITLAB_TOKEN` of de variabele van
`[forge] token_env`. Een Claude Code-sessie uit de VS Code-extensie of op een Remote-SSH-server
start niet uit een interactieve bash, dus een export in `~/.bashrc` bereikt haar en haar hooks
niet: elke `lighthouse forge`-aanroep stopt met exit 2. Op GitHub werkt dezelfde opzet wel, via
de terugval op `gh auth token`. Deze wijziging geeft GitLab een terugval van dezelfde soort.

Dit herroept bewust één zin uit de spec van #258
([`2026-11-08-forge-interface-design.md`](2026-11-08-forge-interface-design.md)): "De
`gh auth token`-terugval in `internal/cli/ask.go` blijft alleen voor GitHub."

## Doelen

- Zonder token in de omgeving vindt lighthouse een GitLab-token via `glab` of via een git
  credential helper, voor de host van de repo.
- De terugval werkt op beide plekken die nu `kind == "github"` checken: de opener
  (`internal/cli/forges.go`, `forRepo`) en de PR-body-gate (`internal/prbody/gate.go`,
  `forgeIssue`), zodat ook `pr-create-gate` op GitLab een token heeft.
- De foutmelding zonder token noemt de terugval.

## Niet-doelen

- Geen nieuwe weg naar het token voor de agent van een geplande run: `forge.TokenVarNames` en
  [`docs/workplace.md`](../../../workplace.md) blijven zoals ze zijn.
- Geen terugval in processen die nu geen `ghToken` zetten (tick, serve, pusher, run, gather).
- Geen wijziging aan de `gh auth token`-terugval voor GitHub, behalve een eventuele hernoeming
  van het veld.
- Geen `git credential fill` voor GitHub.

## Anti-doelen

- Een terugval die een prompt opent (terminal, VS Code-askpass, GCM-venster): een hook of
  headless sessie hangt dan.
- Een terugval die board-start merkbaar vertraagt: die mag nooit blokkeren.

## Aanpak

Overwogen:

- **A. Alleen `git credential fill`.** Werkt met elke helper die git gebruikt, zonder `glab`.
- **B. Alleen `glab`.** Lijkt het meest op `gh`, maar maakt `glab` een afhankelijkheid.
- **C. Eerst `glab`, dan `git credential fill`.** Dekt beide opzetten.

Gekozen: **C** (keus van de gebruiker).

Voor de `glab`-stap is uit de bron van glab gelezen (`internal/commands/auth/`):

- Er bestaat geen `glab auth token`.
- `glab auth status --hostname H --show-token` geeft het token alleen in een tekstregel op
  stderr, en doet eerst een API-aanroep met een tijdslimiet van 30 s. Valt af.
- `glab auth credential-helper` geeft JSON, maar eindigt met exit 0, ook bij een fout.
- **`glab auth git-credential get`** is de helper die git zelf aanroept: invoer en uitvoer in
  het git-credential-protocol (`protocol=`, `host=` in; `password=` uit). Gekozen: dezelfde
  parser als voor `git credential fill`.

Beide `glab`-commando's zijn verborgen en hebben geen stabiliteitsbelofte. Dat risico is
opgevangen: elke fout geeft `""`, en de keten valt door naar `git credential fill`.

## Ontwerp

**Volgorde.** `GITLAB_TOKEN` of `token_env` (ongewijzigd) → `glab auth git-credential get` →
`git credential fill`. Ontbreekt `glab` in `PATH`, dan slaat de keten die stap over. Een stap
die geen niet-lege `password=` geeft, levert `""`.

**Invoer.** Op stdin, voor beide commando's:

```text
protocol=https
host=<host>

```

`<host>` is `[forge] host`, of `forge.DefaultGitLabHost` (`gitlab.com`) als die leeg is.

**Geen prompts.** De omgeving van beide commando's krijgt `GIT_TERMINAL_PROMPT=0`,
`GIT_ASKPASS=`, `SSH_ASKPASS=` en `GCM_INTERACTIVE=never`. stdin is de invoer hierboven, geen
tty.

**Tijdslimiet.** Samen 5 s voor de hele keten (zoals `ghAuthTimeout`), niet 5 s per stap. Na
de limiet `""`, met `WaitDelay` zoals in `ghAuthTokenWithin`.

**Naad.** Het veld `ghToken func() string` van `forgeOpener` wordt een generieke terugval met
de kind en de host als argumenten. Voor `github` blijft die `gh auth token`; voor `gitlab` is
het de keten hierboven. De processen die nu `ghToken` zetten, zetten de nieuwe terugval; geen
andere. De PR-body-gate krijgt dezelfde keten via zijn eigen `Env`-naad.

**`token_env`.** Is die gezet maar leeg, dan volgt dezelfde terugval, zoals nu op GitHub.

**Foutmelding.** Zonder token na de keten:

```text
no GitLab token: set GITLAB_TOKEN, or log in with glab auth login or a git credential helper for <host>
```

Met `token_env` staat de naam van die variabele in plaats van `GITLAB_TOKEN`.

## Tests en bewijs

- De tests die nu "geen terugval voor GitLab" vastleggen draaien om (`forges_test.go`,
  `ask_test.go`, `postartefact_test.go`, `worktreeaudit_test.go`, `prbody/tools_test.go`);
  de tests op de foutmelding volgen de nieuwe tekst.
- Nieuwe tests met `stubbin` voor `glab` en `git`: token uit `glab`; `glab` zonder token valt
  door naar `git`; `glab` niet in `PATH`; beide leeg geeft de `TokenError`; een stub die blijft
  hangen stopt binnen de tijdslimiet; de stub ziet de prompt-variabelen leeg of `0`.
- Meting bij de bouw, niet in het project: uitvoer en exitcode van
  `glab auth git-credential get` zonder login, met een glab-binary in de scratchpad. Uitkomst in
  de PR.

## Aan de bouwer

- De naam van de generieke terugval en waar de gedeelde helper woont (`internal/forge` of
  `internal/cli`), zolang de PR-body-gate hem kan gebruiken zonder `internal/cli` te importeren.
- Welke docs een zin krijgen: `docs/install.md`, `docs/ask.md` en de andere plekken die de
  tokenbronnen noemen.
- Een fragment in `changelog.d/`.
