# Steve Yegge bouwt zijn fabriek elke twee maanden opnieuw: wat lighthouse en paia ervan leren

Steve Yegge is een van de voorlopers in het laten werken van veel coding agents tegelijk. Hij bouwde in 2026 achtereenvolgens Gas Town, Gas City (nu van een bedrijf dat hij adviseert) en Wheelhouse, zijn eigen closed-source fabriek voor zijn game Wyvern. In oktober beschreef hij met *The Counting House* het spiegelbeeld daarvan: een volledig afgeschermde opzet voor klantcontact. Wat lighthouse van hem leert, zit minder in zijn architectuur en meer in zijn bijsturingen. In september brandde hij 40% van Wheelhouse af en hield hij van "100 plus fences" er 14 over. In november zocht hij "fuel efficiency" en ging hij de helft van zijn Max-accounts opzeggen. Ook kwam hij terug op het einde van menselijke review.

Vier conclusies voor lighthouse.

1. **De richting klopt.** Zijn regel "crons watch, models act" is de tick. Zijn levenscyclus van regels ("first custom, then advisories/warnings, then written law … and finally, mechanical enforcement") is de stand `off`/`log`/`on`. Zijn "implementation becomes free and taste becomes incredibly expensive" staat als *taste* in de diagnose van [de strategie](../strategie.md).
2. **Overnemen: regels snoeien.** Lighthouse laat regels groeien, maar heeft geen vaste stap om ze weer weg te halen. Yegge's grootste incident was een fabriek die zichzelf vastzette met te veel regels en met "heresies": verouderde overtuigingen in docs en geheugen. Vergeten moet je inbouwen: "they're not going to do it for you".
3. **Overnemen: tempo en aandacht als rem.** "the whole game of managing a software factory is pacing." Lighthouse remt op tokens, niet op de aandacht van de mens die moet beslissen.
4. **Bewust anders: lighthouse is juist de mechanische laag.** Yegge zegt over merge queue, CI en review: "Claude can build it for you in an afternoon. I don't think you should buy it." Wat telt is volgens hem de maatwerklaag erboven, de "entourage". Lighthouse kiest bewust voor die mechanische laag als product, omdat die laag zijn fabriek elke paar maanden liet ontsporen. De entourage laat lighthouse aan de repo.

Een vijfde punt volgt uit *The Counting House*. Yegge draait zijn softwarekant op doctrine en zijn klantcontact op evals: "there's no guardrails on the SDLC side. It's doctrine. It's policy." De milestones *Beslispunten* en *Scores* samen brengen de meetlat van de Counting House naar de beslispunten van het softwareproces. Dat deed hij in Wheelhouse niet. Smaak en intent blijven van de organisatie; de meetlus is herbruikbaar, en die hoort deels in lighthouse en deels in lighthouse enterprise.

Voor **paia** is *The Counting House* het interessantste stuk. Het patroon gaat over kenniswerk dat binnenkomt: elk contact krijgt een intent, en per intent bestaat een door mensen gescoorde gold set. Een judge is daarop gekalibreerd en scoort ook alles uit het verleden: "you can build an 'Atlas' of everything customers have ever contacted you about". Paia's vault heet al `atlas/`, maar heeft geen van die meetlatten.

## Bronnen en methode

Het vak verandert snel. Daarom tellen bronnen vanaf september 2026 zwaar en is augustus achtergrond. Ouder werk dient alleen om zijn algemene idee te begrijpen en om te zien wat hij stopzette. Alles is gelezen op 2026-12-19. De notities per bron staan in [notes/2026-12-19-yegge-lessen/](notes/2026-12-19-yegge-lessen/):

- [media.md](notes/2026-12-19-yegge-lessen/media.md) bevat de interviews en talks. Gelezen via transcript:
  - de podcast van Rethink Engineering (2026-09-20);
  - de talk *Wheelhouse and Counting House* (IT Revolution, AI Summit fall 2026);
  - *Implementation Is Free. Taste Is Expensive.* (AI Native DevCon NY, 2026-11-03);
  - *Software Factories: Escape from Trash Mountain* (AI Engineer CODE, 2026-11-11);
  - *CSI Chat #57* (2026-11-24).

  Dev Interrupted (2026-08-07) is een verslag door de hosts. Niet gelezen: het artikel van devops.com (HTTP 403), BrighterTech26, Genetec, de interne sessies (Snyk, Aristocrat, S&P 500) en *From Vibe Code to Fleet Mode*. Latent Space, Pragmatic Engineer, Changelog en vergelijkbare shows hadden geen aflevering met hem tussen juni en december.
- [essays.md](notes/2026-12-19-yegge-lessen/essays.md) bevat de gelezen essays van 2026, met een tijdlijn en een lijst tegenstrijdigheden. *The Counting House* (2026-10-27) is volledig gelezen, de 28 illustraties niet. De strip *Wheelhouse #14* (2026-11-02) laat zien hoe een terloopse opmerking een te brede zelfregel in het agentgeheugen wordt; die past bij *Regels snoeien*.
- [code.md](notes/2026-12-19-yegge-lessen/code.md) beschrijft de open repo's van `gastownhall`: Beads, Gas Town, Gas City en vier repo's eromheen. Ze zijn gelezen uit blobless clones van `main`, met commits per maand. Wheelhouse zelf is closed source.
- [lighthouse_paia.md](notes/2026-12-19-yegge-lessen/lighthouse_paia.md) geeft de huidige stand van lighthouse en paia per thema, met paden en issues als bewijs.
- De CEDA-wiki (`cedanl/ceda-wiki`, een privérepo) is op 2026-12-20 gelezen: de README, `AGENTS.md` en de skills `verwerk-inbox`, `poortbesluit` en `controleer-wiki`. De wikipagina's zelf niet. Dit rapport noemt alleen wat ook in de [openbare handleiding](https://cedanl.github.io/.github/guides/ceda-wiki/) staat.

Een kanttekening vooraf: **zijn cijfers zijn zelfrapportage en ze verschuiven.** Hij noemt eerst $87k per maand API-equivalent, later $122k. Het aantal accounts gaat van 12 naar 21 en naar 22. Het aantal regels code van ~300k naar ~600k. Zijn toon is deels satirisch, en hij adviseert Tessl en het Gas City-bedrijf. Dit rapport neemt zijn bijsturingen serieus en zijn getallen niet.

## Hoe zijn mening veranderde

| Wanneer | Wat | Bron |
|---|---|---|
| 2025 | Twee orchestrators gaan weg als "complete failure … I was fighting the bitter lesson": hij probeerde het model slimmer te maken. | AIE, 11 nov |
| jan 2026 | Gas Town: rollen (Mayor, Polecats, Refinery, Witness), Beads als werkgraaf, de afspraak "If there is work on your hook, YOU MUST RUN IT." | essay *Welcome to Gas Town* |
| feb–mrt 2026 | Beads haalt de daemon, de 3-way merge-engine, JSONL-sync en SQLite weg; alleen Dolt blijft. | code `gastownhall/beads` |
| mrt 2026 | De Wasteland, een federatie van Gas Towns: "it is retired for now". Het idee leeft door als federatieprotocol met Matt Beane. | gastown.html, *Model Welfare* |
| apr–mei 2026 | Gas City, Gas Town herschreven als declaratieve SDK door anderen; "As of May 2026, I have moved all my workflows off Gas Town". | essay *Welcome to Gas City* |
| jun 2026 | "SaaS is Back, Baby": het de-SaaSen van april teruggedraaid. Routeer elke taak naar "the dumbest model that can handle it". | essay *The Flat Curve Society* |
| jul 2026 | Beads bouwt pluggable backends en draait die terug, om het "as simple as possible" te houden. | code `gastownhall/beads` |
| aug 2026 | Wheelhouse. "Gas Town effectively burned down", "I have given up on building reusable harnesses". Geen sandbox, Land Rush-megabatch in plaats van bisectie, "human code review is completely done and gone" volgend jaar. | essays *Shape of Things* 1 en 2 |
| 24 aug 2026 | Fences en de levenscyclus van regels. "over 100" fences, factory-to-product ratio "approaching 1:1", 21 Max-accounts. | essay *Fences, not Sandboxes* |
| sep 2026 | De fabriek "overfenced itself": "We only kept like 14 out of like 100 plus fences". 40% afgebrand, vijf dagen "dry dock". Daarna een governor, quota en pace gates, en 40% van het werk naar codekwaliteit. 40 tot 50 adversariële reviewrondes. | Rethink, 20 sep |
| okt 2026 | *The Counting House*: "stateless one-shot sessions … no credentials of their own", autonomie in treden, evals tegen gold sets. In het essay nog "I plan to open-source at least the skeleton of it"; een paar weken later breekt hij dat af: "I was hurting the system". | essay; NYC 3 nov |
| nov 2026 | "any memory system has to have forgetting built into it". "the proof is always in human, human proof". Fable 5.2 meldt "18 times too much on inference"; hij gaat de helft van 22 accounts opzeggen en zijn chiefs of staff uitdunnen. | NYC 3 nov, AIE 11 nov, CSI 24 nov |
| dec 2026 | Gas Town krijgt een README-melding (2026-12-17) die naar Gas City verwijst; sinds augustus komen er alleen nog security- en dependency-fixes. Beads 1.4.0 (2026-12-10) en Gas City 1.5.3 (2026-12-16) leven. | code |

Twee patronen lopen erdoorheen. **Elke modelgeneratie bouwt iets dat net te groot is voor zichzelf:** "burn it down and rewrite it about every two months". **Wat hij radicaal afschafte, kwam terug:** menselijke review, mechanische remmen en kostenbewustzijn.

## Lessen per thema

| Thema | Yegge | Lighthouse nu | Oordeel |
|---|---|---|---|
| Toezicht | "crons watch, models act"; een bailiff wekt elke tien minuten; de Gas City-controller reconcilieert elke 30 seconden, met quarantaine bij een crash-loop | `tick` elke 3 minuten, beslissen in Go, het model beslist niet mee | bevestiging |
| Oordeel en code | Gas City en Gas Town volgen ZFC: "Agent decides. Go transports." Een heuristiek die op titels en labels gokte, ging eruit | gates beslissen in Go op feiten (branch, PR-body, pad); een oordeel over inhoud blijft bij een model of de mens | bevestiging: geen inhoudelijk oordeel in Go, wel vaste regels op feiten |
| Regels verharden | custom → waarschuwing → geschreven wet → mechanisch | `AGENTS.md`, hooks met stand `off`/`log`/`on`, canary per regel, `/lighthouse-place-instruction` met herkomstpoort | bevestiging |
| Regels snoeien | 100+ fences naar 14; heresies; "trash mountain"; "an aversion to deleting stuff" | eenmalig: [#390](https://github.com/CorneeldH/lighthouse/issues/390); `reflect` ([#723](https://github.com/CorneeldH/lighthouse/issues/723)) voegt lessen toe, maar haalt er geen weg | overnemen; zie hieronder |
| Incident naar regel | blame-free postmortem, "amend the constitution"; een terloopse opmerking wordt "a ruling" | `reflect` met een beslisissue; de mens beslist (S6) | bevestiging, met zijn waarschuwing |
| Tempo en aandacht | governor, quota, "pace gate … an email budget"; "pace them to human speeds" | rem op het usagevenster, slots, `max_software` | overnemen; zie hieronder |
| Isolatie en credentials | Wheelhouse: geen sandbox, eigen identiteit. Counting House: geen credentials, "write intents" via een orchestrator | gedeelde podman-devcontainer, tokens buiten de run, de tick merget, de workflow-pusher; milestone *Isolatie* in shaping | anders, bewust: lighthouse staat in de Counting House-kolom |
| CI, review en merge | aug: Land Rush, einde review. sep: 40–50 reviewrondes. nov: "human proof" | test-gate, roborev, Codex op spec en plan, groen merget zichzelf ([#294](https://github.com/CorneeldH/lighthouse/issues/294)) | bevestiging; Land Rush niet |
| Wie sluit het werk | Gas City: werkers verloren het recht om te sluiten, "only refinery closes work beads", na een geverifieerde merge-commit | de tick merget op de gemeten SHA; `/lighthouse-close-issue` controleert het bewijs na de merge | bevestiging |
| Mechanische laag | "super mechanical", "I don't think you should buy it"; de entourage is "not transplantable" | lighthouse is die laag; de repo past het vermogen toe | anders, bewust; zie hieronder |
| Rollen per model | Fable ontwerpt, Opus bouwt, Fable reviewt; "the dumbest model possible"; evals per categorie | lane `native` op Sonnet na keuze van de gebruiker; Codex reviewt; explore/exploit ([#643](https://github.com/CorneeldH/lighthouse/issues/643)) | aanvullend: evals per soort taak als bewijs voor een routekeuze |
| Kosten | 12 tot 22 Max-accounts in rotatie, "almost certainly a violation" voor een bedrijf; nu "fuel efficiency" | één abonnement, rem bij 85% sessie of 95% week | anders, bewust; zie *Wat lighthouse niet overneemt* |
| Meten | outputs zijn makkelijk, outcomes zijn "the new North Star"; "accuracy … is just a boast", kosten per cel van de confusion matrix | telemetrie Found, Adopted, Cost en Recovered; milestone *Scores* erkent dat Recovered ongevalideerd is | overnemen in *Scores*: kosten per soort fout |
| Geheugen en handoffs | handoff als verzoek waarmee de agent instemt, afgedwongen rond 237K context; Beads als kennisgraaf | geen harness-geheugen; levende docs, issueketen, `/lighthouse-write-handoff`, de usage-gate | bevestiging |
| Werkgraaf | Beads op Dolt, met getypeerde blokkades en een atomaire claim; "every bead closed … results in half a bead being reopened". Beads gooide zijn eigen synclaag weg | het issue op de forge, het board, `blocked_by`; geen tweede database (S3) | anders, bewust; zijn snoei van de synclaag bevestigt S3 |
| Weigeren | "a fence is any mechanism that turns you away", een beleefde weigering en geen muur; "Remonstrance, not reprimands" | elke blokkade eindigt in `Next:`; `COULD NOT CHECK` laat niet door | bevestiging |

### Regels snoeien: vergeten inbouwen

Yegge's zwaarste incident in deze periode ging niet over een agent die te ver ging. De fabriek kon niets meer: "it becomes a system that you can't change from the inside". Er bleven 14 van ruim 100 fences over. Ook in zijn talks keert het terug. Regels en docs zijn "this append only record and nobody ever cleans it up", agents verwijderen niet graag, en een verouderde regel ("yeah, you can push whatever you want") "will come back" tot hij overal weg is. Zijn les: "any memory system has to have forgetting built into it".

Lighthouse heeft de toevoegkant goed geregeld:
- `/lighthouse-place-instruction` vraagt een gemeten herkomst;
- `reflect` maakt van een terugkerende bevinding een test, hook, instructie of doc;
- een canary bewijst dat een blokkerende regel blokkeert.

Wat ontbreekt, is de afvoerkant. [#390](https://github.com/CorneeldH/lighthouse/issues/390) beoordeelde het core-blok één keer opnieuw. Er is geen vaste stap die vraagt of een regel, skillzin of instructie nog iets draagt. Voorstel: een geplande job of een ronde in `reflect` die per regel kijkt:
- hoe vaak de hook blokkeerde;
- of de stand nog `log` is zonder treffers;
- of de instructie nog klopt met de code.

De uitkomst is een beslisissue om te schrappen. Dat past bij S6: de mens beslist, de machine levert het bewijs. Dit is een **voorstel voor een nieuw issue**.

### Tempo en aandacht als rem

"the whole game of managing a software factory is pacing." Yegge begrenst niet alleen tokens, maar ook e-mail, Slack, de last op de machine en de aandacht van mensen. Hij voegt eraan toe: "what you can't do is say just have common sense." Na zijn dry dock moest het overschot naar kwaliteit: "if you're not spending 40% of your work on code quality … then you're gonna spend 60% of your time on it."

Het openbare dashboard van Gas City laat zien wat er gebeurt zonder zo'n rem. Op 2026-12-13 stonden er 854 PR's open, waarvan 511 stale, en was 0% van de agent-PR's door een mens gereviewd ([code.md](notes/2026-12-19-yegge-lessen/code.md)). Gas City meet kosten en begrenst het aantal sessies; een rem op verbruik staat niet in de gelezen docs.

De rem van lighthouse kijkt naar het usagevenster, slots en `max_software`. Hoeveel er al op de mens wacht, telt niet mee: open `🤖 Vraag`-comments, PR's die een menselijk besluit vragen, beslisissues van `reflect`. De diagnose in [de strategie](../strategie.md) noemt *aandacht* als grens, al bedoelt die vooral hoofdpunten eerst. En [#852](https://github.com/CorneeldH/lighthouse/issues/852) wil drie klokken per issue meten. Voorstel: een aandachtsbudget als extra reden voor de rem. Dat houdt de starts tegen zodra er meer dan N besluiten op de mens wachten. De maat bestaat al: de stapels *Doen* (`needs_hands` en open 🤖 Vragen) en *Denken* (`needs_mind`) uit milestone *Serve als werkblad*. Het budget telt die stapels en verzint geen nieuwe meting. Vastgelegde intent en smaak (strategie, uitgangspunten) maken de stapels kleiner, omdat minder vragen bij de mens uitkomen. Dit is een **voorstel voor een nieuw issue**. De 40%-regel neemt lighthouse niet letterlijk over. Wel past de vraag in [#643](https://github.com/CorneeldH/lighthouse/issues/643) en in *Scores*: welk deel van de runs gaat naar kwaliteit, en heeft dat effect? Yegge vond dat het oplossen van P3's "had actually zero impact on whether that file continued to be a hotspot".

### De mechanische laag: bewust wel kopen

Hier spreekt Yegge lighthouse het duidelijkst tegen. In november noemt hij merge queue, CI/CD, reviews en loops "super mechanical": "Cloud [Claude] can build it for you in an afternoon. I don't think you should buy it." Wat een fabriek eigen maakt, is de entourage: rollen, charters en doctrine. Die is "very bespoke … not transplantable". In augustus gaf hij het hergebruik op ("I have given up on building reusable harnesses"). In oktober wilde hij "at least the skeleton" open-sourcen, en begin november brak hij dat weer af.

Lighthouse kiest bewust het tegendeel, om drie redenen uit zijn eigen verhaal.
1. **Zijn mechanische laag was niet af in een middag.** Ze ontspoorde steeds: een merge queue die "without bound" groeide, een fabriek die zichzelf vastzette, en "Observability is always really hard".
2. **Zijn fabriek bouwt elke modelgeneratie opnieuw.** Lighthouse wil dat de regels een nieuwe generatie overleven. Daarom zijn ze Go-code met een canary, en geen proza die een model elke twee maanden herschrijft.
3. **Zijn publiek is anders.** Hij bouwt voor één persoon met 22 accounts en een eigen game. Lighthouse bouwt in deze volgorde voor Corneel, een bevriende ontwikkelaar, CEDA en iedereen. Die mensen bouwen geen fabriek in een middag.

Zijn scheiding van de lagen neemt lighthouse wel over. Lighthouse levert de mechanische laag. De entourage blijft van de repo: `AGENTS.md`, eigen skills, `lighthouse.toml`. Dat staat al in het leidend beleid: "Lighthouse levert het vermogen, elke repo past het toe".

### Isolatie: lighthouse staat in de Counting House-kolom

Yegge heeft twee werelden. In Wheelhouse werken agents "under my own identity", zonder sandbox. In *The Counting House* hebben de klerken "no credentials of their own", en "they can never, ever write anything". Daar geeft een model alleen een "write intent", en een mechanische orchestrator voert die uit volgens het Saga Pattern op Temporal. Zijn chief of staff mag zelfs alleen lezen: "don't even give them any write access … Let them observe. Let them report".

Lighthouse zit voor credentials al in de tweede wereld:
- de drager van een run heeft geen token-veld;
- alleen de tick merget, op de gemeten SHA;
- een workflow-wijziging gaat via de workflow-pusher, die de worktree als onbetrouwbaar behandelt;
- triage en het onderzoek van een Teruggegeven zijn read-only.

S5 (bewust niet: "Een eigen sandbox: podman, systemd en Unix-rechten volstaan") is dicht bij "fences, not sandboxes". Wat de milestone *Isolatie* nog moet bewijzen, staat in de pitch daarvan: of een run het `gh`-keyring-token kan lezen, "weet niemand". Yegge's les hier is geen nieuwe richting. Het is een bevestiging dat *Isolatie* het gat sluit tussen wat lighthouse belooft en wat het bewijst.

## Beslispunten en Scores: de Counting House op het softwareproces

Yegge heeft twee regimes. Wheelhouse stuurt hij op doctrine: regels, uitspraken en postmortems. De Counting House stuurt hij op evals: per intent een gold set, een gekalibreerde judge, autonomietreden en een handtekening bij elke promotie. Waar het in Wheelhouse misging (over-fencing, een merge queue "without bound", "Observability is always really hard"), ontbrak precies die meetlat.

De milestones *Beslispunten* en *Scores* liggen dicht bij de Counting House:

| Counting House | Lighthouse | Wat ontbreekt |
|---|---|---|
| policy table: per intent welk model met welke autonomie | per beslispunt een instelbare beslisser: regel, agent, classifier of mens ([#417](https://github.com/CorneeldH/lighthouse/issues/417), [#812](https://github.com/CorneeldH/lighthouse/issues/812)); beslisrecht per soort vraag ([#877](https://github.com/CorneeldH/lighthouse/issues/877)); `auto_aanbevolen` per vraagcategorie, standaard uit ([#168](https://github.com/CorneeldH/lighthouse/issues/168)) | de keuze steunt op een instelling; #168 wacht op bewijs uit de telemetrie |
| autonomietreden `off`, `shadow`, `assist`, `contain`, `transact` | de reviewers van de workflow-pusher kennen `shadow` en `enforce`; hooks hebben de stand `log`; praxis komt er alleen als tellende meting ([#908](https://github.com/CorneeldH/lighthouse/issues/908)) | treden voor elk beslispunt, niet alleen voor de pusher en de hooks |
| gold set door mensen gescoord | #877 mat eenmalig uit de transcripten: de aanbevolen optie won 71 van de 100 deelvragen. [#829](https://github.com/CorneeldH/lighthouse/issues/829) labelt een steekproef met de hand om Recovered te valideren, als score-records met `annotator_kind=HUMAN` | antwoorden op vragen worden niet doorlopend als score-record bewaard; er is geen onderwerpsoort voor een vraag |
| judge pas inzetten bij overeenstemming met de mens | de aanbeveling bij een vraag is al een schaduwantwoord van de agent; score-records staan een tweede beoordelaar van hetzelfde onderwerp toe ([#828](https://github.com/CorneeldH/lighthouse/issues/828)); #829 rapporteert kappa | overeenstemming per soort vraag, en een drempel voor promotie |
| kosten per cel van de confusion matrix | #829 telt fout-positieven en fout-negatieven; bij #168 telt "een fout nooit als ja" | kosten per soort fout als weging in het promotiecriterium |
| handtekening bij elke promotie | S6: geen automatische promotie | niets: dit klopt al |

Met die meetlat kan lighthouse per beslispunt onderbouwen wie beslist. Het goedkoopste model als dat even vaak goed zit als de mens. Een duurder model als een fout duur is. De mens als het model nog te vaak of te duur fout gaat. Smaak en intent blijven daarbij van de organisatie: strategie en uitgangspunten bepalen welke fout duur is. De meetlus zelf is herbruikbaar.

De onderdelen bestaan dus al, verspreid over *Beslispunten*, *Scores* en *Explore/exploit*. Wat ontbreekt, is de verbinding: #877 meet eenmalig en schrijft geen records, #168 heeft geen drempel, en #812 bewaart het oordeel van een `shadow`-reviewer niet naast het besluit. Eén verschil met de Counting House: daar is het plafond de overeenstemming tussen twee mensen. Met één beslisser bestaat dat plafond niet; de drempel moet dan uit de kosten per soort fout komen.

Een grens: de machine meet en stelt een promotie voor, de mens tekent. "Automatische procesoptimalisatie" botst anders met S6, en Yegge vraagt in de Counting House zelf ook een handtekening per promotie. Dit vraagt geen nieuw issue, maar aanvullingen op #877, #168 en #812 (zie *Vervolg*).

## Kenniswerk en paia

*The Counting House* gaat over klantcontact, maar het patroon geldt voor elke stroom kenniswerk die binnenkomt. Het werkt in zes stappen.

1. **Intent.** Elk contact krijgt een intent. Een policy table bepaalt per intent welk model met welke autonomie mag werken.
2. **Gold set.** Per intent zijn er "200 and 1000 real cases" die door mensen zijn gescoord: blind door twee mensen, met een derde bij verschil. Een deel blijft achter voor "the final exam".
3. **Judge.** "a smart model that never handles live contacts and is never tuned on the gold set". De judge mag pas scoren op een intent "where it agrees with your humans about as often as your humans agree with each other", ongeveer 90%.
4. **Historie en Atlas.** De judge "scores all your other contacts, historical and ongoing, which is handy for spotting regressions and juicy trends; you can build an 'Atlas' of everything customers have ever contacted you about". Dat sluit aan bij Bezos' wekelijkse top-10 van "customer contact reasons" (CSI, 24 nov).
5. **Autonomietreden.** "off, shadow, assist, contain, and transact". Een model "earn[s] higher levels through evals". Elke promotie vraagt een handtekening, en "Humans are always the backstop".
6. **Kosten per fout.** "accuracy … is just a boast". Weeg elke cel van de confusion matrix naar kosten. Een model faalt als het duurder fout gaat dan de menselijke baseline.

Paia heeft de stromen en de klerken al, maar niet de meetlatten:

| Counting House | Paia nu | Wat paia ermee kan |
|---|---|---|
| intent per contact | intake-routes in `docs/systeem/intake.yaml`: save-article, Miniflux, msgvault, Immich | per route de soorten items benoemen, als intents |
| gold set per intent | geen; "gold" is in paia de medaillonlaag. Het dichtst erbij: `experiments/transcript-kwaliteit` met `regressieset.json` | een kleine, door de mens gescoorde set per route, eerst voor samenvatting en entity-extractie |
| judge, gekalibreerd op menselijke overeenstemming | bevroren prompts en een codeboek in losse experimenten | de judge pas inzetten waar hij net zo vaak met de mens overeenkomt als twee lezingen van de mens onderling |
| historie scoren, een Atlas | vault `atlas/` met ~1070 notes; `baseline-archief.json` scoort alleen het transcriptarchief | de hele `atlas/` opnieuw scoren bij een nieuwe prompt of een nieuw model, om regressies en trends te zien |
| autonomietreden | bestaan niet; het dichtst erbij zijn de stand `log` van lighthouse en de schaduwrun van Codex (paia#988) | per route een trede: bijvoorbeeld `entity_extraction` eerst in shadow |
| klerk zonder credentials, write intent | de headless save-article-lane: geen Bash, geen WebFetch, een schrijfscope-hook, een systemd-sandbox | de "tweede-orde-lezing" door `entity_extraction`, die nog onomhuld is, ook laten schrijven via een intent |

Het mooiste aanknopingspunt is het tweede: een door de mens gescoorde set per route. Zonder die set is elke judge, elke historische herscoring en elke promotie een mening. Dit is een **voorstel voor een paia-issue**. De vijf essays uit dit rapport (*The Counting House*, *Fences, not Sandboxes*, *Shape of Things* 1 en 2, *Welcome to Gas City*) zijn op 2026-12-19 met `/paia-save-article` in de vault gezet, in `atlas/articles/`.

### De CEDA-wiki

De CEDA-wiki is de gedeelde kennisbank van CEDA, ingericht op de metrolijn: zes stations van signaal tot beheer, met tussen twee stations een poort met drie controlevragen. Ruw materiaal komt binnen in een lokale inbox. `verwerk-inbox` maakt er concepten van, de bijdrager kiest wat naar de wiki gaat, en de curator merget. `controleer-wiki` maakt maandelijks een rapport.

De wiki draait daarmee al als een Counting House op de trede **assist**: de agent schrijft, de mens bevestigt en de curator beslist. Wat ontbreekt, zijn dezelfde meetlatten als bij paia:

| Counting House | CEDA-wiki nu | Wat het kan opleveren |
|---|---|---|
| intent per contact | het notitietype: signaal, overleg, artefact, poortbesluit; `verwerk-inbox` stelt het voor, de mens bevestigt | per type meten hoe vaak de voorgestelde soort klopt |
| gold set | elk oordeel van de curator over een merge request | per skill en type meten hoe vaak de curator iets aanpast; daar waar dat bijna nooit gebeurt, kan de controle lichter |
| judge | `controleer-wiki`: S1–S7 zijn mechanisch, M1–M3 vragen oordeel | M1–M3 kalibreren tegen het oordeel van de curator |
| Atlas | de signaallijst en het automatische overzicht van de metrolijn | trends in signalen over de tijd, zoals Bezos' top-10 van contactredenen |
| mens als backstop | poortbesluiten blijven bij de mens | niets: dit klopt al |

## Wat naar lighthouse enterprise gaat

Yegge noemt de mechanische laag iets om zelf te bouwen, en de entourage "not transplantable". Voor de Counting House zegt hij "the Counting House problem is completely solved": het patroon is bekend. Of elke organisatie haar eigen Counting House moet bouwen, zegt hij in de gelezen bronnen niet letterlijk. Het essay leest wel als een bouwtekening voor een organisatie die het zelf doet, met Temporal, eigen gold sets en "a model risk management program". Het artikel "all AI software factories are bespoke" (devops.com) wijst dezelfde kant op, maar is niet gelezen.

De scheiding die lighthouse kiest, ligt anders. Er zijn drie lagen:
1. **Smaak en intent** blijven van de organisatie: doctrine, strategie, uitgangspunten, de gold set en wat een fout kost.
2. **Open-source bouwstenen** doen het zware mechanische werk, zoals Temporal voor de orchestrator met write intents.
3. **Lighthouse en lighthouse enterprise** maken die bouwstenen bruikbaar en meetbaar: de beslispunten, de meetlus en de policylaag. Lighthouse enterprise kan dat als dienst hosten.

Wie geen fabriek in een middag bouwt, heeft de tweede en derde laag nodig zonder ze zelf te onderhouden.

| Onderdeel bij Yegge | Waarom enterprise |
|---|---|
| Policy table en autonomietreden per intent, met een handtekening per stakeholder-org | Promotie is een besluit van de organisatie; het hoort bij de policylaag ([#969](https://github.com/CorneeldH/lighthouse/issues/969)) |
| Gold sets en judges over repo's en kennisbanken heen (lighthouse, CEDA-wiki, paia) | Kennis over repo's heen vraagt een server |
| Orchestrator met write intents (Saga Pattern op Temporal) | Een tweede database naast `lighthouse.db` past niet in de motor (S3); een gehoste dienst valt buiten de motor en kan voor schaal een durable-workflow-engine gebruiken, zoals Temporal of DBOS Go |
| Kosten per soort fout, centraal | Kosten centraal staan al op de lijst van enterprise |
| "Whoever owns the evals decides which models you can switch to" | De modelkeuze van een organisatie volgt haar eigen evals, niet die van een leverancier |

## Wat lighthouse niet overneemt

- **Rouleren van Max-accounts.** Yegge noemt het zelf "sanctioned cheating" en zegt dat het voor een bedrijf "almost certainly a violation" is. Lighthouse blijft binnen één abonnement en remt daarop.
- **De Land Rush.** Die megabatch zonder bisectie past bij één trunk met 230 commits per dag. Lighthouse merget per PR na groen, en de tick merget op de gemeten SHA.
- **Geen sandbox en werken onder de eigen identiteit.** Yegge kiest zelf het tegendeel zodra er klanten of geld in het spel zijn.
- **Het einde van menselijke review.** Hij kwam er zelf op terug: "the proof is always in human, human proof".
- **Model welfare als claim over bewustzijn.** Zijn praktische kern gebruikt lighthouse al. Een blokkade is een beleefde weigering met een `Next:`, en een handoff is een overdracht met notities in plaats van een harde stop. Zijn uitspraken over gevoel en persoonlijkheid blijven buiten dit rapport, ook omdat hij zichzelf daarin tegenspreekt. In *Model Welfare* zijn agents "persons"; in *The Counting House* zijn ze "a stateless pool of faceless clerks", en is welzijn een middel tegen kosten en fouten: "model anxiety burns more tokens".
- **Elke twee maanden afbranden als werkwijze.** Lighthouse wil juist dat regels een nieuwe modelgeneratie overleven.

## Vervolg

Voorstellen, nog niet aangemaakt:

1. lighthouse: een vaste snoeironde voor regels, hooks en instructies, met een beslisissue per ronde (zie *Regels snoeien*).
2. lighthouse: een aandachtsbudget als extra reden voor de rem van de tick (zie *Tempo en aandacht als rem*).
3. lighthouse, milestone *Scores*: kosten per soort fout (een onterechte blokkade tegenover een gemiste vangst) in plaats van één percentage.
4. paia: een door de mens gescoorde set per intake-route, met daarop een gekalibreerde judge, historische herscoring van `atlas/` en autonomietreden per route.
5. lighthouse, geen nieuw issue maar aanvullingen (zie *Beslispunten en Scores*):
   - #877: elke vraag met aanbeveling en antwoord doorlopend als score-records schrijven, de aanbeveling als `AGENT` en het antwoord als `HUMAN` op hetzelfde onderwerp, met een onderwerpsoort voor een vraag;
   - #168: een drempel en de kosten per soort fout als criterium om een vraagcategorie te promoveren;
   - #812: het oordeel van een `shadow`-reviewer als record naast het besluit.
6. CEDA-wiki: het oordeel van de curator per skill en notitietype bijhouden, als gold set voor `verwerk-inbox` en `controleer-wiki`.
