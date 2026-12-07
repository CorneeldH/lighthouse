# route-issue: herstelopdracht bij label missing — implementatieplan

> **Voor agentic workers:** VERPLICHTE SUB-SKILL: gebruik superpowers:subagent-driven-development (aanbevolen) of superpowers:executing-plans om dit plan taak voor taak uit te voeren. Stappen gebruiken checkbox-syntax (`- [ ]`).

**Doel:** De herstelopdracht bij **label missing** in `route-issue` zet `labels.blocked_issue` en haalt `labels.blocked_external` in dezelfde edit weg, zodat er op de wacht-as ten hoogste één label staat.

**Aanpak:** Eerst een rode contracttest in `internal/packcontract`, dan de tekst in `pack/core/skills/route-issue/SKILL.md`, dan `init --upgrade` voor de geïnstalleerde kopieën. De vorm volgt `write-issue` 3e stap 4 (`--add-label "$BLOCKED" --remove-label "$EXTERNAL"`).

**Tech stack:** Go-tests (`internal/packcontract`), skill-markdown in `pack/core`.

**Spec:** geen; de acceptatiecriteria van issue #670 leggen het HOE vast.

## Globale randvoorwaarden

- Artefacten zijn Nederlands; instructietekst in skills is Engels.
- Wijziging onder `pack/` vraagt `init --upgrade` en een commit van de geïnstalleerde kopie (`.claude/skills/`, `.agents/skills/`); CI eist `No changes.`
- Elke PR voegt een fragment toe aan `changelog.d/`.
- Voor een commit: `[test_gate] command` en `lighthouse imports check`.

## Review Focus

- De test moet falen op de oude tekst (alleen `--add-label`): de assertion eist ook `--remove-label` in dezelfde opdracht.
- Skill-tekst mag niet twee edits voorschrijven; één `lighthouse forge issue edit`.

---

### Taak 1: herstelopdracht met `--remove-label`

**Bestanden:**
- Test: `internal/packcontract/issueflow_test.go` (nieuwe test onder `TestRouteIssueNeedsMindWithBlockadeAndNarrowSpec`, ca. regel 796)
- Wijzig: `pack/core/skills/route-issue/SKILL.md:127`
- Wijzig (gegenereerd): `.claude/skills/lighthouse-route-issue/SKILL.md`, `.agents/skills/lighthouse-route-issue/SKILL.md`
- Nieuw: `changelog.d/route-issue-label-missing-remove-external.md`

**Interfaces:** gebruikt `variants(t, routeIssue)`, `section`, `flat`, `wantAll` uit `internal/packcontract/helpers_test.go`.

- [ ] **Stap 1: schrijf de falende test**

`TestRouteIssueLabelMissingRepairDropsExternal`, met boven de test een classificatiecommentaar ("Classification: fails when …"). Per variant: `para := flat(section(t, body, "**Without that label, but with an open blocker", "`labels.needs_mind` with a blockade"))` (alleen die alinea: `labels.blocked_external` staat elders in Gate 0 al, dus een brede sectie kan niet falen), dan `wantAll(t, para, "**label missing**", `BLOCKED=$(lighthouse config labels.blocked_issue) || exit 2 EXTERNAL=$(lighthouse config labels.blocked_external) || exit 2 lighthouse forge issue edit <nr> --add-label "$BLOCKED" --remove-label "$EXTERNAL"`)`. Patroon: `writeissue_test.go:50-51`.

- [ ] **Stap 2: bevestig rood**

Run: `go test ./internal/packcontract -run TestRouteIssueLabelMissingRepairDropsExternal`
Verwacht: FAIL, de gezochte zin ontbreekt.

- [ ] **Stap 3: pas `pack/core/skills/route-issue/SKILL.md` aan (alinea "Without that label, but with an open blocker")**

Vervang de herstelopdracht `lighthouse forge issue edit <nr> --add-label <labels.blocked_issue>` door de vorm met `BLOCKED=$(lighthouse config labels.blocked_issue) || exit 2`, `EXTERNAL=$(lighthouse config labels.blocked_external) || exit 2` en `lighthouse forge issue edit <nr> --add-label "$BLOCKED" --remove-label "$EXTERNAL"`, met één zin waarom (op de wacht-as staat ten hoogste één label; `labels.blocked_issue` wint van `labels.blocked_external`). Noem `lighthouse state label <nr> blocked_issue` niet tenzij de zin dat vraagt; de test eist alleen de edit-vorm.

- [ ] **Stap 4: bevestig groen**

Run: `go test ./internal/packcontract`
Verwacht: PASS, ook de bestaande test op `issueflow_test.go:793`.

- [ ] **Stap 5: commit test en skill**

```bash
git add internal/packcontract/issueflow_test.go pack/core/skills/route-issue/SKILL.md
git commit -m "fix(route-issue): herstelopdracht bij label missing haalt blocked_external weg (#670)"
```

### Taak 2: geïnstalleerde kopie en changelog

- [ ] **Stap 1: draai de upgrade met verborgen token**

Run: `env -u GITHUB_TOKEN -u GH_TOKEN GH_CONFIG_DIR=$(mktemp -d) go run ./cmd/lighthouse init --upgrade --yes </dev/null` (`--yes` is nodig: zonder leest `init` EOF als afwijzing en schrijft niets).
Verwacht in `git status`: `.claude/skills/lighthouse-route-issue/SKILL.md`, `.agents/skills/lighthouse-route-issue/SKILL.md` en `.lighthouse/manifest.toml` (de sha256 van beide kopieën wijzigt mee).

- [ ] **Stap 2: changelog-fragment**

`changelog.d/route-issue-label-missing-remove-external.md` met frontmatter `type: fixed` (formaat als `changelog.d/agent-audit-english-headings.md`), één Engelse zin: the repair command for **label missing** in `route-issue` now also removes `labels.blocked_external`.

- [ ] **Stap 3: verifieer en commit**

Run: `go test ./internal/packcontract && lighthouse imports check` en `go run ./cmd/lighthouse init --upgrade` (zelfde omgeving als stap 1, zonder `--yes`) geeft `No changes.`

```bash
git add .claude .agents .lighthouse changelog.d
git commit -m "chore(pack): geïnstalleerde route-issue-kopie en changelog (#670)"
git status --porcelain   # moet leeg zijn
```
