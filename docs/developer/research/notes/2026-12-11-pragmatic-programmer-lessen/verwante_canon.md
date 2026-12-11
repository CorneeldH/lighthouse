# Verwante canon naast The Pragmatic Programmer: DORA, Unix-filosofie, Ousterhout, Gall/Gabriel/Nygard

Onderzocht op 2026-12-11. Scope: bouwen van *nieuwe* software met agents; legacy-literatuur
(Feathers e.d.) bewust weggelaten. Impatient Programming staat al in
`docs/developer/planning/specs/2026-11-22-issue-372-richting-verslag.md` (§8) en wordt hier niet
herhaald. Eerdere DORA-notities: `research_notes/Kwaliteitstelemetrie coding agents/ai_impact_en_outcome.md`
(regel 114: DORA 2025 kort, zonder 2026).

Bronkwaliteit vooraf:
- DORA: primaire bronnen gelezen (Google Cloud-blogs van DORA-onderzoekers, dora.dev). Het
  2025-rapport-PDF zelf niet integraal gelezen; cijfers komen uit de aankondigingsblog en RedMonk.
- Raymond: primaire tekst gelezen via plain HTTP op catb.org (HTTPS-certificaat van catb.org is
  ongeldig; inhoud is wel de originele TAOUP-pagina).
- Ousterhout: **alleen secundair** (interview-samenvatting, boeknotities) plus het primaire
  Ousterhout–Martin-debat op GitHub. Bewust licht gehouden.
- Nygard: alleen slides/studienotities; lijst kan per editie (2007/2018) verschillen.

---

## 1. Wat zijn de kern-, verifieerbare principes van elke bron?

### Takeaway
Vier lagen: DORA meet (correlationeel, enquête) welke *praktijken en omstandigheden* leveringsprestaties
voorspellen en noemt AI sinds 2025 een "amplifier"; de Unix-filosofie geeft *interfaceregels* voor
kleine, samenstelbare, stille-maar-luid-falende programma's; Ousterhout geeft één *ontwerpmaat*
(complexiteit, diepe modules, strategisch programmeren); Gall/Gabriel/Nygard geven *evolutie- en
stabiliteitsregels*. Alleen DORA is empirisch; de rest is vakmanschap-canon.

### Cited Findings

**DORA / Accelerate (Forsgren, Humble, Kim; nu Google Cloud DORA-team)**
- DORA 2024 (gepubliceerd 2024-10-23): "As AI adoption increased, it was accompanied by an estimated decrease in delivery throughput by 1.5%, and an estimated reduction in delivery stability by 7.2%." — [Google Cloud, Announcing the 2024 DORA report](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report)
- DORA 2024: "A 25% increase in AI adoption is associated with" 7,5% betere documentatiekwaliteit, 3,4% betere codekwaliteit, 3,1% snellere code review. Let op: de blog koppelt de −1,5%/−7,2% níet expliciet aan die 25%; secundaire bronnen doen dat wel. — [Google Cloud 2024](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report)
- DORA 2024 over platform engineering: interne platforms verhogen productiviteit, kunnen eerst een "temporary decrease in performance" geven, en vragen "user-centered design, developer independence, and a product-oriented approach". Instabiele prioriteiten "can significantly hinder progress", zelfs met sterk leiderschap en goede documentatie. — [Google Cloud 2024](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report)
- Rework rate kwam in 2024 als vijfde (stabiliteits)metriek: ongeplande deployments door productieproblemen gedeeld door alle deployments. — [RedMonk, 2025-12-18](https://redmonk.com/rstephens/2025/12/18/dora2025/); DORA zelf: "evolved the four software delivery performance metrics into five metrics" — [dora.dev, DORA 2025: Year in review (2026-01-07)](https://dora.dev/insights/dora-2025-year-in-review/)
- DORA 2025 (*State of AI-assisted Software Development*, 2025-09-23; ~5.000 respondenten + 100 uur kwalitatief): 90% gebruikt AI op het werk; >80% denkt productiever te zijn; 30% heeft "little or no trust" in AI-code; "Unlike last year, we observe a positive relationship between AI adoption on both software delivery throughput and product performance"; "AI adoption does continue to have a negative relationship with software delivery stability"; "AI doesn't fix a team; it amplifies what's already there"; 90% van de organisaties heeft minstens één intern platform, met "a direct correlation between a high quality internal platform and an organization's ability to unlock the value of AI". — [Google Cloud, Announcing the 2025 DORA Report](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report)
- DORA 2025-rapportpagina: "AI's primary role is as an amplifier, magnifying an organization's existing strengths and weaknesses." — [dora.dev 2025 report](https://dora.dev/research/2025/dora-report/)
- DORA 2025 verving low/medium/high/elite door zeven team-archetypen op acht maten (throughput, stabiliteit, teamprestatie, productprestatie, individuele effectiviteit, tijd aan waardevol werk, frictie, burn-out); mediaan 2 uur AI-gebruik per dag; citaat: "AI adoption not only fails to fix instability, it is currently associated with increasing instability." — [RedMonk 2025-12-18](https://redmonk.com/rstephens/2025/12/18/dora2025/)
- DORA 2025 was een trilogie: *Impact of Generative AI in Software Development* (maart), *State of AI-assisted Software Development* (september), *DORA AI Capabilities Model*-rapport (december). — [dora.dev Year in review](https://dora.dev/insights/dora-2025-year-in-review/)
- **DORA AI Capabilities Model** (blog 2025-09-23, Storer & DeBellis), zeven capabilities met hun versterkte uitkomst:
  1. *Clear and communicated AI stance* — versterkt individuele effectiviteit en organisatieprestatie, vermindert frictie; "does not measure the specific content of AI use policies … as long as that stance is clear and communicated."
  2. *Healthy data ecosystems* — versterkt organisatieprestatie.
  3. *AI-accessible internal data* — versterkt individuele effectiviteit en codekwaliteit.
  4. *Strong version control practices* — "frequent commits amplify AI's positive influence on individual effectiveness, while the frequent use of rollback features boosts the performance of AI-assisted teams."
  5. *Working in small batches* — versterkt productprestatie, vermindert frictie.
  6. *User-centric focus* — versterkt teamprestatie; "in the absence of a user-centric focus, AI adoption can have a negative impact on team performance … AI-assisted development teams may just be moving quickly in the wrong direction."
  7. *Quality internal platforms* — versterkt organisatieprestatie.
  — [Google Cloud, Introducing DORA's inaugural AI Capabilities Model](https://cloud.google.com/blog/products/ai-machine-learning/introducing-doras-inaugural-ai-capabilities-model)
- De AI-stance wordt gemeten op vier percepties van ontwikkelaars: Expectation, Support, Permission, Applicability. — [dora.dev, Clear and communicated AI stance](https://dora.dev/capabilities/clear-and-communicated-ai-stance/) (via zoekresultaat-samenvatting; pagina niet integraal gelezen)

**Unix-filosofie**
- McIlroy (1978, BSTJ-voorwoord): "(i) Make each program do one thing well. To do a new job, build afresh rather than complicate old programs by adding new features. (ii) Expect the output of every program to become the input to another, as yet unknown, program. Don't clutter output with extraneous information. Avoid stringently columnar or binary input formats. Don't insist on interactive input. (iii) Design and build software, even operating systems, to be tried early, ideally within weeks. Don't hesitate to throw away the clumsy parts and rebuild them. (iv) Use tools in preference to unskilled help to lighten a programming task, even if you have to detour to build the tools and expect to throw some of them out after you've finished using them." — [Raymond, TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- McIlroy via Salus (1994): "Write programs that do one thing and do it well. Write programs to work together. Write programs to handle text streams, because that is a universal interface." — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Pike's regels (o.a.): "Rule 2. Measure. Don't tune for speed until you've measured"; "Rule 5. Data dominates." — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Raymond's 17 regels (2003), letterlijk: Modularity ("Write simple parts connected by clean interfaces"), Clarity ("Clarity is better than cleverness"), Composition ("Design programs to be connected to other programs"), Separation ("Separate policy from mechanism; separate interfaces from engines"), Simplicity ("Design for simplicity; add complexity only where you must"), Parsimony ("Write a big program only when it is clear by demonstration that nothing else will do"), Transparency ("Design for visibility to make inspection and debugging easier"), Robustness ("Robustness is the child of transparency and simplicity"), Representation ("Fold knowledge into data so program logic can be stupid and robust"), Least Surprise ("In interface design, always do the least surprising thing"), Silence ("When a program has nothing surprising to say, it should say nothing"), Repair ("Repair what you can — but when you must fail, fail noisily and as soon as possible"), Economy ("Programmer time is expensive; conserve it in preference to machine time"), Generation ("Avoid hand-hacking; write programs to write programs when you can"), Optimization ("Prototype before polishing. Get it working before you optimize it"), Diversity ("Distrust all claims for 'one true way'"), Extensibility ("Design for the future, because it will be here sooner than you think"). — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Rule of Silence, toelichting: "When your program's output becomes another's input, it should be easy to pick out the needed bits"; "important information should not be mixed in with verbosity about internal program behavior"; "Well-designed programs treat the user's attention and concentration as a precious and limited resource, only to be claimed when necessary." — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Rule of Repair, toelichting: "the worst kinds of bugs are those in which the repair doesn't succeed and the problem quietly causes corruption that doesn't show up until much later"; bij falen "make it fail in a way that makes diagnosis of the problem as easy as possible." — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Rule of Separation, reden: "policy and mechanism tend to mutate on different timescales, with policy changing much faster than mechanism"; ze samen hardcoden "makes policy rigid" en "trying to change policy has a strong tendency to destabilize the mechanisms." — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Rule of Transparency: een systeem is "discoverable when it has facilities for monitoring and display of internal state so that your program not only functions well but can be seen to function well"; debugopties "should not be minimal afterthoughts". — [TAOUP ch. 1.6](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html)
- Gancarz (1994), negen tenets, o.a. "Small is beautiful", "Build a prototype as soon as possible", "Store data in flat text files", "Avoid captive user interfaces", "Make every program a filter". — [Wikipedia, Unix philosophy](https://en.wikipedia.org/wiki/Unix_philosophy)
- Kritiek: Don Norman (1981) "The user interface is horrid" (gebruikers vormen geen juist mentaal model); Jonathan Blow: ketens van modulaire tools worden ineffectief "without overall supervision". — [Wikipedia, Unix philosophy](https://en.wikipedia.org/wiki/Unix_philosophy)

**Ousterhout, A Philosophy of Software Design (licht; deels secundair)**
- Kernideeën: complexiteit is de vijand; tactisch (werkend resultaat) versus strategisch programmeren (goed ontwerp als doel); diepe modules (veel functionaliteit achter een eenvoudige interface) versus ondiepe; "design it twice" (minstens twee radicaal verschillende ontwerpen); red flags zoals Shallow module, Information leakage, Temporal decomposition, Overexposure, Pass-through methods. — [lethain, notes](https://lethain.com/notes-philosophy-software-design/); [Pragmatic Engineer review](https://blog.pragmaticengineer.com/a-philosophy-of-software-design-review/)
- Interview 2025-04-09: ontwerp wordt mogelijk belangrijker nu AI meer code schrijft ("software design could be more important than before"); AI-agents beschreven als "tactical tornadoes" (formulering van de samenvatter, niet zeker letterlijk Ousterhout); TDD "works against good software design", behalve bij een bugfix (eerst falende test). — [Pragmatic Engineer, The Philosophy of Software Design – with John Ousterhout](https://newsletter.pragmaticengineer.com/p/the-philosophy-of-software-design)
- Ousterhout–Martin-debat (sep 2024–feb 2025): oneens over methodelengte (kleine methodes geven "shallow" interfaces), commentaar ("Comments are crucially important and add enormous value to software" vs. Martin: "I look at every comment as potential misinformation") en TDD (Ousterhout "not a fan"). — [GitHub, johnousterhout/aposd-vs-clean-code](https://github.com/johnousterhout/aposd-vs-clean-code)

**Gall, Gabriel, Nygard**
- Gall (*Systemantics*, 1975/1977): "A complex system that works is invariably found to have evolved from a simple system that worked. A complex system designed from scratch never works and cannot be patched up to make it work. You have to start over, beginning with a working simple system." Voorafgegaan door: "A simple system may or may not work." Gall noemde het zelf geen "law". — [Wikipedia, John Gall](https://en.wikipedia.org/wiki/John_Gall_(author)); [Wikipedia, Systemantics](https://en.wikipedia.org/wiki/Systemantics)
- Gabriel, "worse is better" (1989/1991): New Jersey-stijl: "Simplicity is the most important consideration in a design"; "It is slightly better to be simple than correct"; "Completeness can be sacrificed in favor of any other quality"; "It is better to get half of the right thing available so that it spreads like a virus"; "Unix and C are the ultimate computer viruses." — [dreamsongs.com, The Rise of Worse is Better](https://www.dreamsongs.com/RiseOfWorseIsBetter.html)
- Nygard, *Release It!* stabiliteitspatronen: Use Timeouts, Circuit Breaker, Bulkheads, Steady State, Fail Fast, Handshaking, Decoupling Middleware, Test Harness; antipatronen o.a. Integration Points, Chain Reactions, Cascading Failures, Blocked Threads, Unbounded Result Sets; "every out of process call can and will eventually kill your system"; Fail Fast: "If can't meet SLA, tell callers fast." — [Nygard, Stability Patterns slides (2012)](https://www.slideshare.net/slideshow/stability-patterns-presentation/13497628); [studienotities](https://github.com/nishantsbi/notes/blob/master/%5Bbook%5D%20release_it.md)

### Inferences
- DORA is de enige bron met data, maar het is enquête + correlatie; de andere bronnen zijn ambachtelijke stellingen. Een lighthouse-tenet die zich op DORA beroept moet "geassocieerd met" zeggen, niet "veroorzaakt".
- Unix (McIlroy iii, Raymond Optimization, Gancarz 3), Gall en TPP (tracer bullets, prototypes) zeggen hetzelfde: begin klein en werkend, gooi weg wat lomp is. Met agents is "weggooien en opnieuw" goedkoper dan ooit; dat maakt deze regel sterker, niet zwakker.
- McIlroy (iv) "Use tools in preference to unskilled help" leest in 2026 bijna letterlijk als lighthouse's patroon "deterministisch boven modeloordeel": bouw een deterministisch subcommando liever dan een agent iets te laten doen dat een tool kan.

### Gaps
- Het 2025-rapport-PDF niet integraal gelezen: namen van vijf van de zeven archetypen, de exacte instabiliteitseffectgroottes en eventuele value-stream-management-bevinding ontbreken.
- Ousterhout-boek niet primair gelezen; de red-flag-lijst en definities komen uit secundaire notities.
- Release It!-lijsten verschillen mogelijk tussen 1e (2007) en 2e (2018) editie; boek niet ingezien.

---

## 2. Wat zegt DORA's nieuwste onderzoek (2025–2026) over AI-ondersteunde ontwikkeling, en welke capabilities tellen het meest?

### Takeaway
Stand 2026-12: het laatste empirische DORA-onderzoek is 2025 (AI verhoogt throughput, nog steeds
geassocieerd met lagere stabiliteit; AI versterkt wat er al is). 2026 bracht alleen een
*modelmatig* ROI-rapport (v2026.01, voorjaar 2026) en in september 2026 het bericht dat er géén
2026-survey en géén 2026 State-rapport komt. Voor een tool als lighthouse tellen vooral small
batches, versiebeheer (vaak committen, terugdraaien), user-centric focus en een duidelijke
AI-stance, met de "verification tax" (review-capaciteit) als bottleneck.

### Cited Findings
- **2024 → 2025 omslag**: 2024 associeerde AI met lagere throughput (−1,5%) en stabiliteit (−7,2%) — [Google Cloud 2024](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report); 2025 ziet een positieve relatie met throughput en productprestatie, maar nog steeds een negatieve met stabiliteit — [Google Cloud 2025](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report). DORA vat het samen als: AI "improves throughput, but often at the cost of stability if your foundation isn't solid" — [dora.dev Year in review, 2026-01-07](https://dora.dev/insights/dora-2025-year-in-review/)
- RedMonk: AI verbetert "outcomes at nearly every level except system stability"; tijd aan waardevol werk keerde ook om van negatief naar positief; burn-out en frictie bleven gelijk. — [RedMonk 2025-12-18](https://redmonk.com/rstephens/2025/12/18/dora2025/)
- **Amplifier**: "AI doesn't fix a team; it amplifies what's already there." — [Google Cloud 2025](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report)
- **Vertrouwen**: 30% weinig of geen vertrouwen in AI-code (iets lager dan 2024) — [Google Cloud 2025](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report); barrières voor vertrouwen zijn naast juistheid ook deskilling, baanverlies en misbruik — [dora.dev Year in review](https://dora.dev/insights/dora-2025-year-in-review/)
- **ROI-rapport 2026** ("The ROI of AI-assisted Software Development", v2026.01): financieel waardemodel, geen enquête; waarde loopt van AI-adoptie via de zeven capabilities naar DORA-metrieken naar ontwikkelaars-/gebruikerservaring naar geld. Voorbeeld: 500 engineers, ~$11,6M opbrengst jaar 1 tegen $8,4M investering, 39% ROI, terugverdientijd ~8 maanden. J-curve met drie oorzaken: leercurve, "the verification tax of reviewing AI-generated code", en aanpassen van stroomafwaartse processen (testen, change approval). Rekenmodel neemt aan dat change failure rate stijgt van 5% naar 6%; mitigatie: geautomatiseerd testen, CI, small batches. Citaten: "We don't measure AI by the code it writes but by the bottlenecks it clears"; Harvey: "Without this foundation, AI creates localized pockets of productivity that are often lost in downstream chaos." — [InfoQ, 2026-05-11](https://www.infoq.com/news/2026/05/dora-roi-ai-assisted-dev-report/)
- Publicatiedatum ROI-rapport is onzeker: meeste bronnen 2026-04-22, één 2026-04-30, één februari 2026. Het rapport zegt zelf: "Treat these calculations as a high-uncertainty estimate". — [InfoQ](https://www.infoq.com/news/2026/05/dora-roi-ai-assisted-dev-report/); datumconflict via [ingenire samenvatting](https://ingenire.com/blog/dora-2026-ai-amplifier) en [zenn.dev](https://zenn.dev/inspector/articles/dora-roi-of-ai-2026-yomitoki?locale=en)
- Kritiek op het ROI-rapport: de capabilities zijn, op enkele na (AI-toegankelijke interne data), grotendeels AI-agnostisch. — [makemeacto.cc](https://makemeacto.cc/p/what-should-one-think-of-the-2026)
- **Geen 2026-survey**: DORA meldde op 2026-09-03 via LinkedIn geen jaarlijkse survey te houden en geen 2026 State of AI-Assisted Software Development-rapport te publiceren; het verkent hoe andere vormen "help us respond more quickly to changes in the landscape". Nathen Harvey: vendors (Jellyfish, Multitudes, Opsera, Harness) hebben telemetrie die DORA "has never had access to"; een mix van kwalitatief onderzoek en telemetrie werkt het best. — [LeadDev, What's next for DORA](https://leaddev.com/reporting/whats-next-for-dora). Officiële aankondiging zelf niet gevonden, alleen secundaire dekking.
- Methodische kanttekening: zelfrapportage ("Would employees honestly report lagging individual effectiveness?"), subjectieve maten (frictie, burn-out), clusters niet stabiel tussen jaren; DORA "was never meant as a performance scorecard". Forsgren: "we need new frameworks for measuring DevEx in the age of AI." — [RedMonk 2025-12-18](https://redmonk.com/rstephens/2025/12/18/dora2025/)

**Welke capabilities lighthouse kan ondersteunen of meten** (koppeling aan wat lighthouse nu heeft: het Telemetry-tabblad meet al per traject *Recovered* (hersteld na merge), *Cost*, *Questions*, *Active*, *Human wait*, met filters op plan- en PR-grootte — [docs/telemetry-ui.md](../../../../telemetry-ui.md); `lighthouse report` zet gedaan werk uit de forge op een rij — [docs/report.md](../../../../report.md)):

| DORA-capability | Wat lighthouse al doet | Wat erbij kan (soort) |
|---|---|---|
| Clear and communicated AI stance | `AGENTS.md`-managed block, levels/stands, `level-check` die waarschuwt per gate die niet `on` staat | Product-claim: lighthouse ís een geschreven, afgedwongen AI-stance per repo; de vier percepties (Expectation, Support, Permission, Applicability) als checklist voor `init`-uitleg (doc, geen gate) |
| Healthy data ecosystem | één SQLite-db, "één bron boven een kopie" (richting-verslag §9) | niets nieuws nodig |
| AI-accessible internal data | skills lezen forge, architectuurdocs, richtingdocs via deterministische subcommando's | niets; eventueel meten hoe vaak een skill een "kon niet lezen" heeft |
| Strong version control | worktrees, atomic commits, merge-not-rebase, `main-commit-gate`, `no-verify-check` | metriek: commits per traject en aandeel reverts/rollbacks; DORA: vaak committen ↔ individuele effectiviteit |
| Working in small batches | PR-grootte-filter in Telemetry; Shape Up/issues | metriek: PR-grootte tegen *Recovered* (is herstel vaker bij grote PR's?); eventueel waarschuwende gate bij PR boven drempel |
| User-centric focus | richtingdocs met doelgroepen; acceptatiecriteria + Evidence-tabel; `close-issue` controleert AC na merge | metriek: aandeel trajecten waarvan AC na merge standhoudt (bestaat deels als *Recovered*) |
| Quality internal platform | lighthouse is zelf een intern platform voor agents | DORA 2024: platform moet "user-centered" zijn en tijdelijke dip verwachten — onboarding-dip meten na `init` |

DORA-vijf-metrieken vertaald naar lighthouse-trajecten (inferentie, zie hieronder): deployment
frequency ≈ merges per week (report); lead time ≈ issue-start tot merge (*Active* + *Human wait*);
change failure/rework rate ≈ *Recovered*; recovery time ≈ tijd van herstel-issue tot herstel-merge
(nog niet gemeten).

### Inferences
- De amplifier-bevinding is de sterkste rechtvaardiging voor lighthouse als product: als AI versterkt wat er is, dan is "de basis afdwingen in elke repo" (gates, kleine PR's, tests, AC) precies de hefboom. Dat is een betere pitch dan "agents sneller maken".
- De "verification tax" (ROI 2026) en DORA's stabiliteitsdaling wijzen op review-capaciteit als knelpunt. Lighthouse meet *Human wait* al; dat is DORA's bottleneck in lighthouse-termen. Adversariële spec/plan-review verplaatst verificatie naar vóór de code, waar ze goedkoper is.
- Nu DORA zelf geen survey meer doet en Harvey telemetrie+kwalitatief aanraadt, is lighthouse's eigen, per-traject telemetrie (met labels "Observed, not caused" vs "Assigned by lighthouse") methodisch sterker dan DORA's zelfrapportage voor lighthouse's eigen vragen. Dat is een reden om DORA-*namen* te gebruiken voor herkenbaarheid, maar lighthouse's eigen causaliteitslabels te behouden.
- "Frequent use of rollback features" is dubbelzinnig (IDE-undo, `git revert`, deploy-rollback?). Lighthouse's regel "fix red in a new commit" is fix-forward; dat staat niet haaks op DORA zolang een revert-commit ook als nieuwe commit telt.
- User-centric focus is de enige capability waarvan DORA een *negatief* AI-effect meldt als hij ontbreekt. Voor lighthouse is het equivalent: een issue zonder toetsbare acceptatiecriteria of zonder plaats in de richting. Dat versterkt de bestaande `write-issue`-stap 3f en de AC-controle na merge.

### Gaps
- Geen primaire tekst van het ROI-rapport 2026 gelezen; vier van de zeven capabilities worden in InfoQ niet genoemd (aangenomen dat het dezelfde zeven zijn als in het 2025-model; niet bevestigd).
- Geen officiële DORA-aankondiging van de survey-pauze gevonden, alleen LeadDev/Waydev.
- Geen DORA-bevinding gevonden die specifiek over *autonome* agents (headless runs, zelf-merge) gaat; DORA 2025 meet AI-adoptie door mensen.
- Exacte DORA-definitie van "rollback features" niet gevonden.

---

## 3. Welke principes kunnen een lighthouse-tenet, gate, skill of telemetrie-metriek worden — en welke vragen niets?

### Takeaway
Veel zit er al in (luid falen, beleid/mechanisme gescheiden, klein beginnen, diepe modules in
architecture-scan). De nieuwe winst zit in: (a) een expliciete *output-conventie* volgens
Silence/Repair/Composition voor elk subcommando en elke hook, (b) DORA-metrieken (batchgrootte,
commits, reverts, hersteltijd) in Telemetry, (c) "design it twice" als vaste stap in specs, en
(d) een tenet over menselijke aandacht als schaarse grondstof.

### Cited Findings
- Rule of Silence: "When a program has nothing surprising to say, it should say nothing" en aandacht is "a precious and limited resource". — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html). Lighthouse doet dit al deels: `lighthouse direction check` "prints nothing and exits 0" bij opt-out — [docs/richting.md](../../../../richting.md); maar `init --upgrade` print bij elke run per bestaand richtingdocument "direction: … exists; left as it is", met de uitleg "That is expected, not a problem." — [docs/richting.md](../../../../richting.md)
- Rule of Repair: "fail noisily and as soon as possible"; het ergste is stille corruptie. — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html). Lighthouse: hooks die niet kunnen controleren blokkeren met `COULD NOT CHECK`; `direction check` exit 2 = `COULD NOT CHECK` — [CLAUDE.md](../../../../../CLAUDE.md), [docs/richting.md](../../../../richting.md); patroon "Luid 'kon niet controleren' boven stil groen" in minstens vier specs — [richting-verslag §9](../../../planning/specs/2026-11-22-issue-372-richting-verslag.md)
- Composition/text streams: McIlroy (ii) "Expect the output of every program to become the input to another … Don't insist on interactive input." — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html). Lighthouse: `direction check` print `path:line: message` (grep/editor-compatibel) — [docs/richting.md](../../../../richting.md); de AGENTS.md-regel draait `init --upgrade </dev/null` om interactieve vragen te vermijden — [AGENTS.md](../../../../../AGENTS.md)
- Rule of Separation: beleid verandert sneller dan mechanisme. — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html). Lighthouse: gates zijn Go-code in de binary (mechanisme); `[test_gate] command`, stands en `lighthouse.toml` zijn beleid — [docs/architecture/README.md](../../../../architecture/README.md)
- Rule of Transparency: "can be seen to function well". — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html). Lighthouse: `serve`-UI, Telemetry, Coverage-deel dat "not measured" onderscheidt van 0 — [docs/telemetry-ui.md](../../../../telemetry-ui.md)
- Nygard Fail Fast/Timeouts/Circuit Breaker: "every out of process call can and will eventually kill your system". — [Nygard slides](https://www.slideshare.net/slideshow/stability-patterns-presentation/13497628). Lighthouse's dispatcher en `usage-gate` (rem op abonnementsvensters) zijn functioneel een circuit breaker/steady-state op een externe afhankelijkheid — [CLAUDE.md](../../../../../CLAUDE.md), [docs/architecture/README.md](../../../../architecture/README.md)
- Ousterhout "design it twice": minstens twee radicaal verschillende ontwerpen. — [lethain](https://lethain.com/notes-philosophy-software-design/); [Pragmatic Engineer 2025-04-09](https://newsletter.pragmaticengineer.com/p/the-philosophy-of-software-design)
- DORA: small batches, frequente commits, rollback-gebruik en user-centric focus versterken AI-effecten. — [Google Cloud AI Capabilities Model](https://cloud.google.com/blog/products/ai-machine-learning/introducing-doras-inaugural-ai-capabilities-model)

### Inferences

Voorstellen per vorm (oordeel van de onderzoeker; elk te toetsen aan de richtingdocs):

**Tenets ("X boven Y")**
- *Menselijke aandacht boven machinetijd.* Raymond's Rule of Economy ("programmer time … in preference to machine time") verschuift: agenttijd is goedkoop, de mens die reviewt is schaars (DORA verification tax, *Human wait*). Bewijs in lighthouse: usage-gate, tick-merget (#294). Echte tegenhanger: "mens keurt elke PR".
- *Stil bij succes, luid bij twijfel boven altijd-praten.* Combineert Silence en Repair; formaliseert het bestaande patroon "Luid kon niet controleren boven stil groen" en voegt de Silence-kant toe. Echte tegenhanger: uitgebreide statusuitvoer "voor de zekerheid".
- *Klein en werkend boven groot en compleet* (Gall, McIlroy iii, DORA small batches). Waarschijnlijk al impliciet in "Weinig onderdelen boven machinerie"; alleen toevoegen als het iets anders beslist.

**Gates**
- *Batchgrootte-waarschuwing*: een niet-blokkerende melding bij een PR boven een drempel (regels/bestanden), naar analogie van `worktree-check`. Pas invoeren nadat Telemetry laat zien dat grote PR's vaker *Recovered* zijn (eerst meten, Pike's Rule 2).
- *Geen nieuwe gate voor Silence/Repair*; wel een **test/lint in de lighthouse-repo zelf** (meta-gebied): elk subcommando heeft exitcodes 0/1/2 met 2 = `COULD NOT CHECK`, schrijft diagnose naar stderr en data naar stdout, en vraagt niets bij een niet-TTY stdin. Dat is goedkoop deterministisch te controleren.

**Skills**
- *Design it twice* als verplichte sectie in een spec ("verworpen alternatief"), en de adversariële spec-review laat vragen of het alternatief echt radicaal verschilt. Raakt aan Salkini's "verworpen aanpakken bijhouden" (al in richting-verslag §8), dus samen nemen, niet dubbel.
- `architecture-scan` dekt Ousterhout's shallow modules al; overweeg twee extra red flags uit hetzelfde boek: *information leakage* en *pass-through methods*. Niets anders nodig.

**Telemetrie-metrieken (DORA-afgeleid)**
- Batchgrootte per traject (PR-regels, aantal commits) naast *Recovered* — test DORA's small-batch-claim op eigen data.
- Aandeel trajecten met een revert-commit, en hersteltijd (herstel-issue → herstel-merge) als analoog van DORA's recovery time.
- Onboarding-dip (DORA 2024 platform-dip, ROI 2026 J-curve): kosten/herstel per traject in de eerste weken na `init` in een nieuwe repo vs. later.
- Benoem in de UI de DORA-analogen ("≈ rework rate") voor herkenbaarheid, maar houd de eigen causaliteitslabels.

**Niets nodig**
- Rule of Representation, Pike's rules, Extensibility, Least Surprise: algemene ambachtsregels die agents al kennen; als tenet beslissen ze niets (vergelijk de "platitudes" in richting-verslag §9).
- DORA *healthy data ecosystem* en *AI-accessible internal data*: lighthouse voldoet al via één db en deterministische subcommando's.
- Nygard's productie-stabiliteitspatronen voor *gebruikerscode*: lighthouse levert geen runtime; alleen relevant voor de eigen dispatcher (timeouts op forge-calls en agent-runs), en daar is het een implementatiecontrole, geen tenet.

### Gaps
- Niet gecontroleerd of alle lighthouse-subcommando's al de 0/1/2-conventie en stdout/stderr-scheiding volgen; alleen `direction check` en `report` gelezen.
- Niet gecontroleerd of de dispatcher timeouts/circuit breakers op forge-calls heeft.
- Geen eigen data over de relatie PR-grootte ↔ herstel in lighthouse; de metriek-voorstellen zijn hypotheses.

---

## 4. Waar spreken deze bronnen elkaar of The Pragmatic Programmer tegen?

### Takeaway
De grootste spanningen: Ousterhout tegen TDD en kleine methodes (tegen Clean Code en tegen
lighthouse's eigen TDD-skill); Gabriel's "simpel boven correct" tegen DORA's stabiliteitszorg en
lighthouse's correcte gates; Gall/McIlroy (eerst laten werken, dan weggooien) tegen Ousterhout's
strategisch vooraf ontwerpen; Rule of Economy en Rule of Generation die door agents van teken
veranderen; en DORA's eigen omslag tussen 2024 en 2025.

### Cited Findings
- Ousterhout tegen TDD: TDD "works against good software design" (uitzondering: bugfix) — [Pragmatic Engineer 2025-04-09](https://newsletter.pragmaticengineer.com/p/the-philosophy-of-software-design); "not a fan of Test-Driven Development" — [aposd-vs-clean-code](https://github.com/johnousterhout/aposd-vs-clean-code). TPP: Tip #66 "Testing Is Not About Finding Bugs", Tip #42 "Take Small Steps—Always" — [pragprog.com/tips](https://pragprog.com/tips/). Lighthouse gebruikt `superpowers:test-driven-development` naast `lighthouse-test-standard` (skill-lijst van deze repo).
- Ousterhout tegen Martin over kleine methodes en commentaar — [aposd-vs-clean-code](https://github.com/johnousterhout/aposd-vs-clean-code).
- Gabriel: "It is slightly better to be simple than correct"; "Completeness can be sacrificed in favor of any other quality." — [dreamsongs](https://www.dreamsongs.com/RiseOfWorseIsBetter.html). Tegenover DORA: stabiliteit daalt met AI-adoptie — [Google Cloud 2025](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report); en TPP Tip #38 "Crash Early", Tip #39 "Use Assertions to Prevent the Impossible" — [pragprog.com/tips](https://pragprog.com/tips/).
- Gall: complex systeem "designed from scratch never works" — [Wikipedia Systemantics](https://en.wikipedia.org/wiki/Systemantics); McIlroy (iii) "tried early … throw away the clumsy parts"; Raymond "Prototype before polishing" — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html); TPP Tip #20 "Use Tracer Bullets to Find the Target", Tip #21 "Prototype to Learn", Tip #43 "Avoid Fortune-Telling" — [pragprog.com/tips](https://pragprog.com/tips/). Tegenover Ousterhout: strategisch programmeren en "design it twice" vóór committen — [lethain](https://lethain.com/notes-philosophy-software-design/).
- Raymond Rule of Economy ("Programmer time is expensive; conserve it in preference to machine time") en Rule of Generation ("write programs to write programs") — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html) — tegenover DORA ROI 2026: verification tax, J-curve, CFR 5%→6% — [InfoQ](https://www.infoq.com/news/2026/05/dora-roi-ai-assisted-dev-report/); en Ousterhout's "tactical tornadoes" — [Pragmatic Engineer](https://newsletter.pragmaticengineer.com/p/the-philosophy-of-software-design).
- Unix "do one thing well" / Rule of Parsimony ("Write a big program only when … nothing else will do") — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html) — tegenover Ousterhout's kritiek op ondiepe, kleine eenheden — [aposd-vs-clean-code](https://github.com/johnousterhout/aposd-vs-clean-code); en Blow's kritiek dat ketens van tools "without overall supervision" ineffectief worden — [Wikipedia Unix philosophy](https://en.wikipedia.org/wiki/Unix_philosophy).
- Unix tekst als universele interface (McIlroy/Salus; Gancarz "Store data in flat text files") en TPP Tip #25 "Keep Knowledge in Plain Text", Tip #26 "Use the Power of Command Shells" — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html); [pragprog.com/tips](https://pragprog.com/tips/) — stemmen overeen; Norman's kritiek op de Unix-UI — [Wikipedia](https://en.wikipedia.org/wiki/Unix_philosophy).
- Rule of Diversity "Distrust all claims for 'one true way'" — [TAOUP](http://www.catb.org/~esr/writings/taoup/html/ch01s06.html) — tegenover lighthouse's patroon "Eén bron boven een kopie" — [richting-verslag §9](../../../planning/specs/2026-11-22-issue-372-richting-verslag.md).
- DORA tegen zichzelf: throughput-effect van AI negatief in 2024, positief in 2025 — [Google Cloud 2024](https://cloud.google.com/blog/products/devops-sre/announcing-the-2024-dora-report); [Google Cloud 2025](https://cloud.google.com/blog/products/ai-machine-learning/announcing-the-2025-dora-report); clusters verschillen per jaar — [RedMonk](https://redmonk.com/rstephens/2025/12/18/dora2025/).
- DORA rollback-gebruik versterkt AI-teams — [Google Cloud AI Capabilities Model](https://cloud.google.com/blog/products/ai-machine-learning/introducing-doras-inaugural-ai-capabilities-model) — tegenover lighthouse "fix red in a new commit" en "never rebase plus force-push" — [AGENTS.md](../../../../../AGENTS.md).

### Inferences
- **TDD-spanning is echt en raakt lighthouse direct.** Ousterhout's bezwaar is dat TDD tactisch werk aanmoedigt; bij agents wordt een test eerder een *specificatie* die het model niet kan wegpraten. Lighthouse's mutatiecheck en "welke productieverandering laat deze test falen" in `lighthouse-test-standard` vangen een deel van Ousterhout's zorg (tests die niets bewijzen). Advies: de spanning benoemen, niet kiezen; Ousterhout's eigen uitzondering (bugfix: eerst falende test) is precies waar lighthouse TDD het hardst nodig heeft.
- **Worse is better vs. correcte gates is een schijntegenstelling op twee niveaus.** Gabriel gaat over de *interface en implementatie van het product*; lighthouse's gates gaan over het *proces*. Voor lighthouse's eigen ontwerp past Gabriel goed (weinig onderdelen, half het juiste ding dat zich verspreidt via `init`); voor een gate is "simpel maar soms fout" juist wat stil groen veroorzaakt. Combineer: simpel ontwerp, maar een gate is nooit stil fout (Rule of Repair).
- **Gall vs. Ousterhout lost op met de kosten van code.** Met agents is een werkend prototype goedkoper dan een tweede ontwerp op papier; "design it twice" kan dus letterlijk "build it twice" worden (twee spikes, de slechtste weggooien). Dat verzoent McIlroy (iii), TPP tracer bullets en Ousterhout.
- **Rule of Economy en Rule of Generation keren om.** Raymond's tijd: mensentijd schaars, machinetijd goedkoop, dus genereer code. 2026: gegenereerde code is bijna gratis, maar elke regel kost menselijke verificatie (DORA verification tax) en voegt complexiteit toe (Ousterhout). De schaarse grondstof is nu aandacht, wat Raymond zelf al zegt bij de Rule of Silence. Dat maakt Silence belangrijker dan Economy voor een agent-toolchain.
- **"Do one thing well" vs. diepe modules is geen echte tegenspraak**: Unix-tools als `grep` zijn klein van interface en diep van functionaliteit. De tegenspraak zit tussen Unix-*compositie* (veel kleine programma's, coördinatie bij de gebruiker) en Blow/Ousterhout (zonder toezicht wordt de keten ondoorzichtig). Lighthouse zit in het midden: veel kleine hooks en subcommando's, maar met één binary, één manifest en één db als toezicht. Dat is een bewuste keuze die als tenet kan.
- **Rule of Diversity vs. "één bron"**: Raymond waarschuwt tegen één ware *ontwerpaanpak*; lighthouse's "één bron" gaat over *data* (geen kopieën). Geen conflict, maar lighthouse's eis van één harness-neutrale pack zou met Diversity in gesprek moeten blijven (Codex/OpenCode krijgen geen hooks, alleen regels).
- **Silence vs. Transparency** is een interne spanning bij Raymond zelf, en voor agents scherper: een stille hook is voor een agent niet te onderscheiden van een hook die niet draaide. Oplossing in lighthouse-geest: stil op stdout bij succes, maar telemetrie/log registreert dat er gecontroleerd is (Transparency via de UI, niet via de terminal).
- **DORA rollback vs. fix-forward**: geen echte tegenspraak; een `git revert` is ook een nieuwe commit. Wel een aanbeveling: maak revert een expliciete, gemeten route in `fix-pr`/herstel, in plaats van alleen fix-forward.

### Gaps
- TPP's eigen standpunt over TDD in de 20th-anniversary-editie (sectie "Test to Code") niet primair gelezen; alleen tiptitels.
- TPP's positie op commentaar (DRY en commentaar dat code herhaalt) niet gecontroleerd tegen Ousterhout's pleidooi voor veel commentaar.
- Of Ousterhout in het boek Unix-bestands-I/O als voorbeeld van een diepe module gebruikt, niet geverifieerd in deze sessie (wel vaak zo geciteerd).
- Geen bron gevonden waarin Raymond, Gall of Gabriel zelf over LLM-agents spreken; alle toepassingen op agents zijn inferenties.
