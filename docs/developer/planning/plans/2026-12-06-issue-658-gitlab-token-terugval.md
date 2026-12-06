# GitLab-token met terugval — implementatieplan

> **Voor agents:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development
> (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen
> gebruiken checkboxes (`- [ ]`).

**Doel:** zonder `GITLAB_TOKEN` in de omgeving vindt lighthouse een GitLab-token via
`glab auth git-credential get` of `git credential fill`.

**Architectuur:** één keten in `internal/forge` (`GitLabCredentialToken`), aangeroepen vanuit
de twee naden die nu alleen GitHub een terugval geven: `forgeOpener.forRepo` in `internal/cli`
en `forgeIssue` in `internal/prbody`. Het GitHub-veld `ghToken func() string` wordt een
generieke terugval per kind en host.

**Tech stack:** Go, `os/exec`, `internal/stubbin` voor nep-binaries in tests.

**Spec:** [2026-12-06-issue-658-gitlab-token-terugval-design.md](../specs/2026-12-06-issue-658-gitlab-token-terugval-design.md)

## Globale eisen

- Volgorde: `GITLAB_TOKEN`/`token_env` → `glab auth git-credential get` → `git credential fill`.
- Invoer op stdin, voor beide: `protocol=https\nhost=<host>\n\n`; `<host>` is `[forge] host`,
  leeg is `forge.DefaultGitLabHost`.
- Omgeving van beide commando's: `os.Environ()` plus `GIT_TERMINAL_PROMPT=0`, `GIT_ASKPASS=`,
  `SSH_ASKPASS=`, `GCM_INTERACTIVE=never`. Git krijgt daarnaast `-c core.askPass=` en
  `-c credential.interactive=never`.
- Tijdslimiet: samen 5 s voor de hele keten (`forge.CredentialTimeout = 5 * time.Second`),
  `cmd.WaitDelay = time.Second`.
- Elke fout (niet in `PATH`, exit ≠ 0, geen `password=`, tijdslimiet) geeft `""`.
- Foutmelding na een lege keten:
  `no GitLab token: set GITLAB_TOKEN, or log in with glab auth login or a git credential helper for <host>`
  (met `token_env` die naam in plaats van `GITLAB_TOKEN`).
- Alleen de processen die nu `ghToken` zetten, krijgen de terugval. `forge.TokenVarNames` blijft
  ongewijzigd.
- Code, namen en commentaar in het Engels; docs volgen de taal van het bestand.
- Voor elke commit: `[test_gate] command` (de hook doet dat) en `lighthouse imports check`.

## Review-focus

1. **Een helper die een prompt opent** (VS Code-askpass, GCM): de stub moet zien dat
   `GIT_ASKPASS` en `SSH_ASKPASS` leeg zijn, `GIT_TERMINAL_PROMPT=0` en `GCM_INTERACTIVE=never`
   staan, en dat git `-c core.askPass=` krijgt. Test in taak 1.
2. **Een `glab` die blijft hangen** eet de hele 5 s op; `git` mag dan niet nog eens 5 s
   krijgen. Test in taak 1 (één context voor de hele keten).
3. **Uitvoer met `password=` maar leeg, of met spaties/`\r\n`.** Leeg telt als geen token;
   `\r` wordt weggehaald. Test in taak 1.
4. **Een token in de omgeving gaat altijd voor**: de keten draait dan niet. Test in taak 2
   (de terugval mag niet aangeroepen worden).
5. **Een tick, serve of pusher** krijgt geen terugval en houdt de oude melding zonder
   "or log in with". Test in taak 2 bewijst dat een nil `tokenFallback` de oude melding geeft;
   dat die openers het veld niet zetten volgt uit de code (alleen de interactieve commando's
   zetten het).

---

### Taak 1: de keten in `internal/forge`

**Bestanden:**
- Maak: `internal/forge/credential.go`
- Wijzig: `internal/forge/token.go` (`TokenError` krijgt `Host`)
- Test: `internal/forge/credential_test.go`, `internal/forge/token_test.go`

**Interfaces:**
- Levert:
  - `const CredentialTimeout = 5 * time.Second`
  - `func GitLabCredentialToken(ctx context.Context, host string) string`: `host == ""` is
    `DefaultGitLabHost`; eerst `glab auth git-credential get`, dan
    `git -c core.askPass= -c credential.interactive=never credential fill`; de eerste
    niet-lege `password=` wint.
  - `func credentialPassword(out string) string`: de waarde van de laatste `password=`-regel,
    `TrimSpace`, `""` als die ontbreekt.
  - `TokenError.Host string`: gezet door een naad die een terugval probeerde. Met
    `Kind == "gitlab"` en `Host != ""` voegt `Error()` toe:
    `", or log in with glab auth login or a git credential helper for " + Host`.

- [ ] **Stap 1: schrijf de falende tests**

In `credential_test.go`, elk met `stubbin.RequirePOSIX` waar een script nodig is,
`stubbin.Only(t, dir, "sleep", "cat")` zodat de echte `glab`/`git` niet meedoen maar `sleep` en
`cat` wel bereikbaar blijven (`stubbin.Alone` zet `PATH` op alleen de stubmap: dan falen de
stubs met 127 en bewijst geen test iets), en
`ctx, cancel := context.WithTimeout(context.Background(), CredentialTimeout)`:

- `TestCredentialPassword`: tabel. `"protocol=https\nhost=h\nusername=oauth2\npassword=tok\n"`
  → `"tok"`; `"password=tok\r\n"` → `"tok"`; `"password=\n"` → `""`; `"username=u\n"` → `""`.
- `TestGitLabCredentialTokenFromGlab`: `glab`-stub schrijft `password=from-glab`; `git`-stub
  schrijft `password=from-git` → `"from-glab"`.
- `TestGitLabCredentialTokenFallsThroughToGit`: `glab`-stub exit 1 zonder uitvoer → `"from-git"`.
- `TestGitLabCredentialTokenWithoutGlab`: alleen een `git`-stub → `"from-git"`. Zet in elke test
  zonder `glab`-stub toch een `glab`-stub die `exit 127` doet: `Only` laat de map van `sleep`
  (op Linux `/usr/bin`) op `PATH`, en daar kan een echte, ingelogde `glab` staan.
- `TestGitLabCredentialTokenNone`: beide stubs exit 1 → `""`.
- `TestGitLabCredentialTokenInputAndEnv`: `git`-stub (`MakeScript`) schrijft `$@`, stdin en
  `GIT_TERMINAL_PROMPT=$GIT_TERMINAL_PROMPT GIT_ASKPASS=[$GIT_ASKPASS] SSH_ASKPASS=[$SSH_ASKPASS] GCM_INTERACTIVE=$GCM_INTERACTIVE`
  naar een bestand; de test zet vooraf `t.Setenv("GIT_ASKPASS", "/vscode/askpass.sh")` en
  `t.Setenv("SSH_ASKPASS", "/x")`, roept met `host = ""` aan en eist: argumenten
  `-c core.askPass= -c credential.interactive=never credential fill`, stdin
  `protocol=https\nhost=gitlab.com\n\n`, `GIT_TERMINAL_PROMPT=0 GIT_ASKPASS=[] SSH_ASKPASS=[] GCM_INTERACTIVE=never`.
  Dezelfde vorm voor de `glab`-stub: argumenten `auth git-credential get`, met
  `host = "git.example.org"`.
- `TestGitLabCredentialTokenSharesOneDeadline`: `glab`-stub `: > <marker-glab>; exec sleep 10`,
  `git`-stub `: > <marker-git>; exec sleep 10`, ctx met 300 ms → `""` binnen 3 s. Eis ook dat
  `marker-glab` bestaat (de stub draaide echt) en dat `marker-git` niet bestaat of, bij een
  overgebleven resttijd, dat de totale tijd onder 3 s blijft: één context voor de keten.

In `token_test.go`, `TestTokenErrorText` uitbreiden:
`&TokenError{Kind: "gitlab", Vars: []string{"GITLAB_TOKEN"}, Host: "gitlab.com"}` →
`no GitLab token: set GITLAB_TOKEN, or log in with glab auth login or a git credential helper for gitlab.com`;
met `Host` op een GitHub-fout verandert de tekst niet.

- [ ] **Stap 2: draai ze en zie ze falen**

Run: `go test ./internal/forge/ -run 'Credential|TokenErrorText'`
Verwacht: FAIL, `undefined: GitLabCredentialToken`.

- [ ] **Stap 3: implementeer `credential.go` en `TokenError.Host`**

Eén hulpfunctie `runCredential(ctx context.Context, stdin, name string, args ...string) string`
met `exec.CommandContext`, `cmd.Stdin = strings.NewReader(stdin)`, `cmd.Env` zoals in de
globale eisen, `cmd.WaitDelay = time.Second`, `cmd.Output()`; fout → `""`, anders
`credentialPassword`. Beide stappen delen de `ctx` van de aanroeper.

- [ ] **Stap 4: draai de tests**

Run: `go test -race ./internal/forge/`
Verwacht: PASS.

- [ ] **Stap 5: commit**

```bash
git add internal/forge/credential.go internal/forge/credential_test.go internal/forge/token.go internal/forge/token_test.go
git commit -m "feat(forge): GitLab-token via glab of git credential fill (#658)"
```

### Taak 2: de opener in `internal/cli`

**Bestanden:**
- Wijzig: `internal/cli/forges.go`, `internal/cli/ask.go`, `forgecmd.go`, `forge_label.go`,
  `postartefact.go`, `worktreeaudit.go`, `report.go`, `trajectory.go`,
  `measure_recovery.go`, `boardstart.go` (commentaar)
- Test: `forges_test.go`, `ask_test.go`, `forgecmd_test.go`, `forge_label_test.go`,
  `postartefact_test.go`, `worktreeaudit_test.go`, `boardstart_test.go`, `state_test.go`,
  `report_test.go`

**Interfaces:**
- Gebruikt: `forge.GitLabCredentialToken`, `forge.CredentialTimeout`, `TokenError.Host`.
- Levert:
  - veld `forgeOpener.tokenFallback func(ctx context.Context, kind, host string) string`
    (vervangt `ghToken`; nil is geen terugval);
  - `func forgeTokenFallback(ctx context.Context, kind, host string) string`: `github` →
    `ghAuthToken()`; `gitlab` → `forge.GitLabCredentialToken` onder
    `context.WithTimeout(ctx, forge.CredentialTimeout)`; anders `""`;
  - de env-velden `GhToken func() string` in `askEnv`, `reportEnv`, `trajectoryEnv`,
    `measureRecoveryEnv` worden `TokenFallback func(ctx context.Context, kind, host string) string`,
    standaard `forgeTokenFallback`.

`ghAuthToken`, `ghAuthTokenWithin` en het gebruik in `releases.go` blijven zoals ze zijn.

- [ ] **Stap 1: pas de tests aan zodat ze falen**

- `forges_test.go` `TestOpenerTokenPerKind`: het tabelveld wordt `fallback func(ctx context.Context, kind, host string) string`.
  De rij `"gitlab token_env unset, ask"` verwacht nu `want: "asked"`. Nieuwe rijen:
  `"gitlab none, ask empty"` (`Host: "git.example.org"`) →
  `wantErr: "no GitLab token: set WORK, or log in with glab auth login or a git credential helper for git.example.org"`;
  `"gitlab no fallback"` (fallback nil) → `wantErr: "no GitLab token: set WORK"`;
  `"gitlab env wins"` (`WORK` gezet, fallback roept `t.Error`) → het token uit `WORK`.
  Eén rij controleert dat de fallback `kind == "gitlab"` en `host == "git.example.org"` krijgt.
- `ask_test.go`: `TestAskGhTokenOnlyForGitHub` wordt `TestAskTokenFallbackForGitLab`. De
  ask-fixture heeft geen GitLab-naad (`askEnv.ForgeURL` is alleen GitHub) en er komt geen
  productieveld bij: test `askOpener`/`newForgeOpener` direct met `o.gitlabURL = srv.URL()` van
  `internal/forge/gitlabtest` (patroon `serve_test.go:906`), `tokenFallback` geeft `"x"` voor
  `kind "gitlab"`, en assert dat de fake dat token ontving. Nooit een echt verzoek naar
  `gitlab.com`.
- `postartefact_test.go:231`, `worktreeaudit_test.go:160`: laat deze tests ongewijzigd (de
  fixture zet `GITLAB_TOKEN`, dus de omgeving wint en de `t.Error` van de terugval blijft
  terecht), op de signatuur na. Het geval "terugval levert het token" staat in
  `TestOpenerTokenPerKind` en in de ask-test, met `GITLAB_TOKEN` leeg.
- `forgecmd_test.go:326`: assert `o.tokenFallback != nil`.
- Overige `o.ghToken = func() string {…}` en `GhToken:` in tests: mechanisch naar de nieuwe
  signatuur.

- [ ] **Stap 2: draai ze en zie ze falen**

Run: `go test ./internal/cli/ -run 'OpenerToken|AskTokenFallback|PostArtefact|WorktreeAudit'`
Verwacht: FAIL (compileerfout op `tokenFallback`).

- [ ] **Stap 3: implementeer**

`forRepo`: met een `*TokenError` en `o.tokenFallback != nil` roep
`o.tokenFallback(ctx, te.Kind, repo.Host)` aan; leeg en `te.Kind == "gitlab"` → zet
`te.Host = cmp.Or(repo.Host, forge.DefaultGitLabHost)`. De setters zetten
`o.tokenFallback = forgeTokenFallback` (of het env-veld). Werk de commentaren bij die
"GitHub only" zeggen (`forges.go:22`, `forges.go:56`, `ask.go` `askOpener`,
`boardstart.go:18`).

- [ ] **Stap 4: draai de tests**

Run: `go test -race ./internal/cli/`
Verwacht: PASS.

- [ ] **Stap 5: commit**

```bash
git add internal/cli
git commit -m "feat(cli): terugval voor een GitLab-token in de opener (#658)"
```

### Taak 3: de PR-body-gate in `internal/prbody`

**Bestanden:**
- Wijzig: `internal/prbody/gate.go`
- Test: `internal/prbody/tools_test.go`

**Interfaces:**
- Gebruikt: `forge.GitLabCredentialToken`, `forge.CredentialTimeout`, `TokenError.Host`.
- Levert: veld `Env.GitLabToken func(ctx context.Context, host string) string`; nil is
  `forge.GitLabCredentialToken`. `forgeIssue` krijgt die functie als extra parameter, en
  `DefaultEnv` en `Env.issue()` geven hem door.

- [ ] **Stap 1: pas de test aan zodat hij faalt**

In `TestFetchACCountTokenMissingPassesLoudly` wordt de GitLab-rij:
`Env{GH: ghUsed, GitLabToken: func(context.Context, string) string { return "" }}` →
`fetched{0, false, "no GitLab token: set GITLAB_TOKEN, or log in with glab auth login or a git credential helper for gitlab.com"}`
(`gh` blijft verboden voor GitLab). Nieuwe test `TestFetchACCountGitLabTokenFallback`:
`GitLabToken` geeft `"tok"` voor host `"gitlab.com"` → `forge.Open` krijgt dat token; volg het
patroon van de `gh auth token`-rij in `TestFetchACCount…`, maar zonder netwerk: er is geen
GitLab-naad in `forgeIssue`, dus de spy `GitLabToken` noteert `host` en geeft `"tok"`, en de
context is al geannuleerd, zodat het verzoek niet vertrekt. Roep `forgeIssue` direct aan met die geannuleerde ctx en assert: de spy is één keer met
`"gitlab.com"` aangeroepen, `errors.Is(err, context.Canceled)` en niet
`forge not configured` (een vergeten `Token = t` in de eigen `forge.Config` van `forgeIssue`
geeft dan rood). Het pad in `forgeIssue` is niet dat van `forgeOpener`, dus de ask-test van
taak 2 dekt dit niet.
Nieuwe test `TestFetchACCountGitLabChainUsesDeadline`: `GitLabToken` wacht tot `ctx.Done()` en
geeft `""` → de melding is de `no GitLab token: … or log in with …` en niet `timeout after 5 s`.

- [ ] **Stap 2: draai hem en zie hem falen**

Run: `go test ./internal/prbody/ -run 'FetchACCount'`
Verwacht: FAIL.

- [ ] **Stap 3: implementeer**

In `fetchACCount` (`form.go`-kant: `gate.go:143`): de keten deelt de 5 s van `issueCtx`, dus een
hangende `glab` laat `issueCtx.Err() != nil` waar worden vóór de `TokenError`. Zet de
`errors.As(err, &te)`-case vóór de `issueCtx.Err()`-case, zodat een `TokenError` altijd wint.
In `forgeIssue`: bij `te.Kind == "gitlab"` roep `gitlabToken` aan onder
`context.WithTimeout(ctx, forge.CredentialTimeout)` met `repo.Host`; leeg → zet `te.Host`
zoals in taak 2.

- [ ] **Stap 4: draai de tests**

Run: `go test -race ./internal/prbody/`
Verwacht: PASS.

- [ ] **Stap 5: commit**

```bash
git add internal/prbody
git commit -m "feat(prbody): terugval voor een GitLab-token in pr-create-gate (#658)"
```

### Taak 4: docs, pack, changelog en de meting met echte glab

**Bestanden:**
- Wijzig: `docs/install.md:290-304`, `docs/ask.md:23-24`, `docs/site/agents/install.md:95`,
  `pack/core/skills/forge/gitlab.md:4`, en `docs/tick.md`, `docs/triage.md`,
  `docs/getting-started.md` alleen als de zin daar over een proces met terugval gaat
- Maak: `changelog.d/issue-658-gitlab-token-terugval.md`
- Geïnstalleerde kopieën na `init --upgrade` (`.claude/skills/lighthouse-forge/gitlab.md` en
  `.agents/skills/lighthouse-forge/gitlab.md`, beide getrackt)

- [ ] **Stap 1: meet de echte `glab`**

Download een glab-release in de scratchpad (niet in het project), en draai met een lege
`GLAB_CONFIG_DIR`:
`printf 'protocol=https\nhost=gitlab.com\n\n' | glab auth git-credential get; echo rc=$?`.
Zet ook `GITLAB_TOKEN` en andere glab-token-variabelen uit de omgeving. Noteer uitvoer en
exitcode; kan de release niet worden gedownload (geen netwerk), noteer dan in de PR-rij
`niet gemeten: <reden>` en ga door. Verwacht: geen `password=`, exit ≠ 0 of lege uitvoer. Wijkt het
af (bijvoorbeeld een prompt of een hang), stop dan en meld het: dat raakt taak 1.

- [ ] **Stap 2: docs en pack**

Eén zin per plek, in de taal van het bestand: zonder `GITLAB_TOKEN` probeert lighthouse
`glab auth git-credential get` en daarna `git credential fill` voor `[forge] host`, alleen in
de interactieve commando's en hooks, niet in tick, serve of de workflow-pusher. De agent van een geplande run krijgt geen tokenvariabele, maar vindt op een lokale werkplek via zijn eigen `lighthouse`-aanroepen alsnog een token, zoals met `gh auth token`.

- [ ] **Stap 3: changelog-fragment**

```markdown
---
type: changed
---
On GitLab, lighthouse now finds a token without `GITLAB_TOKEN` in the environment: it asks `glab auth git-credential get`, then `git credential fill` for the `[forge] host`, as it asks `gh auth token` on GitHub.
```

- [ ] **Stap 4: dogfood**

Run: `go run ./cmd/lighthouse init --upgrade && go run ./cmd/lighthouse init --upgrade`
Verwacht: de tweede run zegt `No changes.`

- [ ] **Stap 5: commit**

```bash
git add docs pack changelog.d .claude .agents
git commit -m "docs(forge): terugval voor het GitLab-token beschreven (#658)"
```

De meting uit stap 1 gaat als tabelrij in de PR-body.
