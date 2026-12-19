# Lore bouwde veel autonomie en gooide het meeste weer weg: wat lighthouse ervan leert

[Lore](https://github.com/re-cinq/lore) is de software factory van re:cinq. Het is een platform voor organisaties: TypeScript op Kubernetes, met Postgres en pgvector en een aparte workflow-engine, [Floor](https://github.com/re-cinq/floor). Lore lost hetzelfde probleem op als lighthouse: agents zonder toezicht laten werken, van issue tot merge, binnen vaste regels. Het doet dat in een bijna tegengestelde vorm. Lighthouse is één binary die de regels in de repo zelf zet; Lore is een centraal platform. De les zit vooral in de geschiedenis van Lore. Tussen april en augustus 2026 bouwde re:cinq veel autonomie: een *Dark Factory*, een escalatielijn en two-key approval. Op 2 oktober gooiden ze het meeste daarvan weg, omdat niemand het gebruikte. Autonomie kwam terug als een smalle lus op GitHub-regels. Drie conclusies voor lighthouse. **De flow als data** is het sterkste idee om over te nemen; Floor is daarvoor een tweede bron naast Archon (#811). **Geheugen** organiseert lighthouse anders, niet minder: in de artefacten zelf. Lore's eigen metingen wijzen die kant op. **Wat over meer repo's tegelijk gaat**, hoort bij lighthouse enterprise (#969). Op één punt kiest lighthouse bewust anders: groen merget zichzelf, en een organisatie die strenger wil, regelt dat in config.

## Bronnen en methode

- Het blog [Lore and what we see inside customer software factories](https://re-cinq.com/blog/lore-inside-customer-software-factories) (12 november 2026), en de pagina's waar het naar verwijst. Dat zijn het eerste Lore-blog ([april](https://re-cinq.com/blog/lore-recinqs-sw-agent-factory)), [Running AI agents at scale](https://re-cinq.com/blog/running-ai-agents-at-scale-beyond-the-terminal) (oktober), het [uitgewerkte voorbeeld](https://re-cinq.com/blog/software-factory-example-part-1) (december), [Claude Code review](https://re-cinq.com/blog/claude-code-review), [stage 6 van de adoptieladder](https://re-cinq.com/ai-adoption-ladder/stage-6) en [spec-driven development](https://re-cinq.com/topics/spec-driven-development).
- De broncode van `re-cinq/lore` (5095 commits, maart tot december 2026) en `re-cinq/floor` (vanaf september 2026), gelezen op 2026-12-19. Dat zijn de ADR's, `graveyard/`, de status van de specs, `CLAUDE.md` en `docs/decisions.md` van Floor.

Een kanttekening vooraf: **het blog loopt achter op de code.** Het blog van november presenteert escalatie, two-person approval en trust-niveaus als features. In de code is de escalatielijn op 1 oktober verwijderd, two-key approval is retired, en de trust-ladder werkt in de praktijk met twee treden. Waar blog en code verschillen, volgt dit rapport de code.

## Hoe de mening van re:cinq veranderde

| Wanneer | Wat | Bron |
|---|---|---|
| april 2026 | Lore is een context- en geheugenlaag via MCP. Geheugen veranderde "how we work more than the context tools did". Er is review met één herstelronde, en een team moet "nee" kunnen zeggen. | blog april |
| april 2026 | De *Dark Factory* is ontworpen: mensgates worden uitzonderingen die je uitzet, met auto-merge op een allowlist van paden. | `adrs/ADR-016` |
| juli 2026 | Agents draaien als Kubernetes-jobs, niet meer in het serviceproces, dat erdoor uithongerde. Verouderde docs gaan naar `graveyard/`, omdat ze "polluting context assembly" waren. | blog oktober, `graveyard/README.md` |
| september 2026 | De nachtelijke herindexering had vier nachten gefaald, "and nothing noticed — because nothing depended on it any more". De engine wordt herschreven als Floor, een eigen repo. | `adrs/ADR-019`, `adrs/ADR-049` |
| 2 oktober 2026 | De oude engine is verwijderd, met de Dark Factory, de escalatielijn, detectie van gaten en drift, en fork-rerun. Over de Dark Factory: "no repository ever had the block set, and no auto-merge decision was ever recorded". Over de escalatielijn: "had never run in production". | `adrs/ADR-016`, `adrs/ADR-049` |
| oktober 2026 | Autonomie komt terug op GitHub-regels. Een aparte GitHub App approvet, en een PR merget pas na 24 uur. Paden onder CODEOWNERS blijven voor een mens. In één weekend gingen 23 PR's erin "without a human click". | `adrs/ADR-051` |
| oktober–november 2026 | Kennis verhuist naar Utopia, dat uit de artefacten leest. Utopia scoort 0,86 tegen 0,57 voor Lore's eigen opslag, op 60 agentvragen. | `docs/building-lore/context-store-comparison.md` |
| november 2026 | Feiten in het geheugen verouderen en krijgen een betrouwbaarheid: geheugenproblemen tonen zich "only after months". Het lokale takenprogramma is verwijderd, omdat niemand het gebruikte. | blog november, `specs/local-task-runner` |
| december 2026 | In het uitgewerkte voorbeeld keurt Claude het plan goed namens de gebruiker. De mensgate lekte. | blog december |

Twee patronen lopen erdoorheen. **Wat niemand aanzet, sterft:** de grote ontwerpen werden niet gebruikt en kostten onderhoud. **Eigen mechanisme maakt plaats voor iets bestaands:** de eigen two-key approval werd CODEOWNERS met branch protection, verborgen hooks werden zichtbare stations, en Langfuse werd OpenTelemetry.

## Lessen per thema

| Thema | Lore | Lighthouse nu | Oordeel |
|---|---|---|---|
| Flow als data | Floor: geversioneerde graaf van stations (`agent`, `service`, `human`). Elke cyclus heeft een rem (`iteration_max`, `unattended_max` of een mens). | Flow in skill-proza, hooks en `protocol.Classify` | overnemen als ontwerpinput: #811 |
| Merge | Wacht 24 uur. "A review is always a comment… A person decides." | `tick` merget groen zelf (#294) | anders, bewust; zie hieronder |
| Geheugen | Aparte database met veroudering, daarna verschuiving naar Utopia | Levende docs, issueketens, reflect (#723) | eigen route houden; zie hieronder |
| Experimenten | Eén station los in Floor Studio, met herhalingen en een LLM-beoordelaar | Hele trajecten, met protocol vooraf (#388, #643) | aanvullend; zie hieronder |
| Telemetrie | OTel-counters registreerden maandenlang niets. Naar het dashboard keek niemand. Gemini-kosten stonden ongeveer drie keer te hoog. | Milestone *Scores* en *Registratie* | les meenemen in M27 en M28 |
| Review door een ander model | Gemini reviewt Claude | Codex reviewt spec en plan | gelijk |
| Uitvoering | Agent zonder git-credentials; een aparte container pusht | Workflow-pusher, milestone *Isolatie* | bevestiging |
| Over meer repo's | Repo-packs over org-defaults, kennis over repo's heen, audit met twee identiteiten | Eén repo | lighthouse enterprise (#969) |

### Merge: groen merget zichzelf, enterprise mag strenger

Lighthouse volgt hier *Impatient Programming*: groen merget zichzelf, en dat "only works when green means something". Uit die bron blijkt ook dat goedkeuringen de uitkomst "almost never" veranderden. Lore's eigen cijfers ondersteunen dat. Van de 821 uur tussen het openen en mergen van 23 PR's was 57% wachten op de merge, "mostly the 24 hour minimum age". De AI werkte 5% van die tijd (`docs/building-lore/implementation-loop-cost-reduction.md`).

Een organisatie mag strenger kiezen, bijvoorbeeld met een mens bij bepaalde paden of een minimale wachttijd. Dat hoort niet als uitzondering in de code, maar als instelling van het beslispunt (#811). De policylaag (#969) kan die instelling `mandatory` maken.

### Geheugen: lighthouse heeft het, op een andere plek

Lore bewaart geheugen in een aparte database. Feiten hebben een halfwaardetijd, een betrouwbaarheid en een conflictregel. Een Stop-hook legt elke sessie vast. Dat is nodig, omdat niemand die feiten reviewt.

Lighthouse bewaart geheugen in de artefacten zelf:

- de levende architectuurdocs, bijgewerkt in dezelfde PR als de code (milestone *Levende docs*);
- de versieketen van spec en plan in de comments van het issue;
- de woordenlijst;
- de bevindingen in `lighthouse.db`, die #723 omzet in een test, hook, instructie of doc.

Veroudering vangt lighthouse via review en checks, niet via een halfwaardetijd. Lore's eigen problemen wijzen dezelfde kant op. Een index waar niets van afhing, faalde ongemerkt. Utopia, dat uit docs, git, issues en PR's leest, scoorde beter dan de eigen opslag.

**Utopia zelf** ([deeplethe/utopia](https://github.com/deeplethe/utopia)) past niet bij lighthouse:

- Het is een server met accounts, Postgres en modelendpoints. Dat botst met `strategie/S3`, geen tweede database naast `lighthouse.db` ([strategie](../strategie.md)).
- Het inlezen kost veel tokens: 19.000 tot 48.000 tokens per document, volgens de eigen release notes.
- Het staat nog op v0.1, als release candidate.

Wat lighthouse wel meeneemt, is de observatie: lezen uit de artefacten wint van een tweede opslag. Kennis over repo's heen is een kandidaat voor enterprise.

### Experimenten: per station naast per traject

Floor test één station los, met varianten, herhalingen en een LLM-beoordelaar. Resultaten worden opgeslagen per hash van de stationversie. Floor koos dat bewust boven hele runs, die "harder to keep, reproduce and trust" zijn. Lighthouse meet hele trajecten op echte uitkomsten: herstel na merge, mensvragen en kosten. Dat is betrouwbaarder, maar traag: 20 trajecten of 8 weken in #643.

De twee vullen elkaar aan. Een losse stap opnieuw draaien kan een snelle voorselectie zijn, bijvoorbeeld een planreview op een bevroren plan. Pas daarna volgt de variant op echt werk. Een automatische winnaar volgt daar niet uit: `strategie/S6` sluit automatische promotie uit.

## Wat lighthouse niet overneemt

- **Spec-zinnen gekoppeld aan tests, met een drift-job.** Een spec moet later iets anders kunnen zeggen zonder dat dat een fout is. Re:cinq noemt drift-detectie zelf "the least mature part of the workflow". Lore verwijderde zijn eigen detectie van gaten en drift op 2 oktober.
- **Een trust-ladder per repo.** Na 3 gemergede agent-PR's gaat een repo-instelling één trede omhoog (`apps/stations/src/work/lib/trust-ladder.ts`). Er bestaat geen code die het niveau weer verlaagt, en in de praktijk werken er nog twee treden. Een automatische promotie botst met `strategie/S6`. De levels en standen van lighthouse doen hetzelfde, met een mens die kiest.
- **ESLint-baselines die alleen krimpen.** Dat is dezelfde ratel als de complexiteitsbaseline van lighthouse. Er valt niets nieuws over te nemen.
- **Een eigen geheugendatabase en Utopia**, om de redenen hierboven.

## Wat naar lighthouse enterprise gaat

| Onderdeel bij Lore | Waarom enterprise |
|---|---|
| Repo-packs `.lore/agents\|skills\|lines` over de defaults van de organisatie | Zelfde gelaagdheid als #969. Een onderdeel vervangen, wat Lore toestaat, staat op de roadmap van enterprise. |
| Kennis over repo's heen (Utopia) | Vraagt een server en gaat over meer dan één repo |
| Audit met twee identiteiten: een aparte GitHub App die approvet, plus trailers op elke commit | Een eis van de organisatie, niet van de motor |
| Kosten centraal, meerdere clusters | Vraagt een platform |
| Les "build one factory": vijf agent-opstellingen geven vijf eilanden | Het argument voor de policylaag zelf |
| Les "answer the role question": leg vóór de bouw uit wat de factory met banen doet | Adoptie in een organisatie |

## Vervolg

- #811 is bijgewerkt met Floor als tweede bron. Het issue begint nu met een brede zoektocht naar opties, en de merge krijgt er een instelling per beslispunt.
- #969 heeft een comment met de vergelijking.
- Nog open: een controle welke open issues en milestones bij lighthouse enterprise horen.
