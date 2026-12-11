# The Pragmatic Programmer (2e editie, 2019), hoofdstuk 1–4: tip voor tip, en wat het betekent voor lighthouse

Bronnen in het kort (verder inline geciteerd):

- **TIPS**: de officiële tiplijst van de uitgever, 20th Anniversary Edition — <https://pragprog.com/tips/> (primair; tiptitels en één-regelige tipteksten)
- **TOC**: boekpagina met inhoudsopgave — <https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/> (primair)
- **DRY**: gratis extract "The Evils of Duplication" — <https://media.pragprog.com/titles/tpp20/dry.pdf> (primair, volledig gelezen)
- **SN1–SN4**: studienotities per hoofdstuk van de 2e editie — [h1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy), [h2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach), [h3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools), [h4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia) (secundair; anonieme notitiesite, mogelijk deels machinaal samengevat — inhoud klopt met tiplijst, maar details zijn niet tegen het boek zelf geverifieerd)
- **LEB**: boeknotities Dan Lebrero, 2e editie — <https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm> (secundair)
- **ISH**: samenvatting **1e editie** (1999/2000) — <https://github.com/ishaikdev/The-Pragmatic-Programmer> (alleen gebruikt om verschillen te markeren)
- **STEAD**: Ben Steadman, oefeningen bij Topic 8 — <https://dev.to/steadbytes/tpp-topic-8-the-essence-of-good-design-2iok>
- **MAELLE**: leesnotities Maëlle Salmon (2e editie) — <https://github.com/maelle/simplymaelle/blob/master/content/post/2023-12-11-reading-notes-pragmatic-programmer/index.Rmd>
- Lighthouse-eigen: [uitgangspunten](../../../uitgangspunten.md), [strategie](../../../strategie.md), [architectuur](../../../../architecture/README.md), [richting](../../../../richting.md), `CLAUDE.md`/`AGENTS.md` in de repo-root.

Het boek zelf (O'Reilly-preview) gaf 403; exacte bodytekst buiten het DRY-extract is dus niet tegen het boek
geverifieerd. Tiptitels en tipzinnen komen wél van de uitgever (TIPS).

---

## 1. Wat zegt elk topic en elke tip in hoofdstuk 1–4 (2e editie)?

### Takeaway

Hoofdstuk 1–4 dragen Tip 3 t/m Tip 43 (Tip 1–2 staan in het voorwoord) verdeeld over 27 topics. Nieuw
t.o.v. de 1e editie in dit deel: *It's Your Life*, *The Essence of Good Design* (ETC), *Engineering
Daybooks* en *Don't Outrun Your Headlights*; DRY is herschreven als "kennis, niet code". Hoofdstuk 4 is in
de kern de theorie onder lighthouse: ga ervan uit dat je (en dus de agent) fouten maakt, en vang ze vroeg en luid.

### Cited Findings

**Indeling en editie**

- Hoofdstuk 1 *A Pragmatic Philosophy*: It's Your Life, The Cat Ate My Source Code, Software Entropy, Stone Soup and Boiled Frogs, Good-Enough Software, Your Knowledge Portfolio, Communicate!. Hoofdstuk 2 *A Pragmatic Approach*: The Essence of Good Design, DRY—The Evils of Duplication, Orthogonality, Reversibility, Tracer Bullets, Prototypes and Post-it Notes, Domain Languages, Estimating. Hoofdstuk 3 *The Basic Tools*: The Power of Plain Text, Shell Games, Power Editing, Version Control, Debugging, Text Manipulation, Engineering Daybooks. Hoofdstuk 4 *Pragmatic Paranoia*: Design by Contract, Dead Programs Tell No Lies, Assertive Programming, How to Balance Resources, Don't Outrun Your Headlights! — [TOC](https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/)
- De uitgever beschrijft de editie als "new tips, new topics, and revisions throughout", zonder per sectie te zeggen wat veranderde — [TOC](https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/)
- **1e editie (ter vergelijking)**: had in deze hoofdstukken ook *Code Generators* en *When to Use Exceptions*, en geen It's Your Life, ETC, Daybooks of Headlights; tipnummers lagen anders (broken windows was Tip 4, nu Tip 5) — [ISH](https://github.com/ishaikdev/The-Pragmatic-Programmer) vs [TOC](https://pragprog.com/titles/tpp20/the-pragmatic-programmer-20th-anniversary-edition/)
- Voorwoord-tips: **Tip 1 "Care About Your Craft"** en **Tip 2 "Think! About Your Work"** ("Turn off the autopilot and take control. Constantly critique and appraise your work.") — [TIPS](https://pragprog.com/tips/)

**Hoofdstuk 1 — A Pragmatic Philosophy**

- **Topic 1 It's Your Life — Tip 3 "You Have Agency"**: "It's your life. Grab hold of it and make it what you want." — [TIPS](https://pragprog.com/tips/). Kern: is je omgeving slecht, verbeter haar of vertrek; investeer in jezelf, ook in eigen tijd — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy). Het boek citeert Martin Fowler: "You can change your organization or change your organization" (alleen via zoeksamenvattingen gezien, niet in het boek geverifieerd).
- **Topic 2 The Cat Ate My Source Code — Tip 4 "Provide Options, Don't Make Lame Excuses"**: "Don't say it can't be done; explain what can be done." — [TIPS](https://pragprog.com/tips/). Verder: neem verantwoordelijkheid voor uitkomsten, teamvertrouwen hangt aan nakomen van toezeggingen; oefen het "het kan niet"-gesprek eerst; "I don't know" gevolgd door "but I'll find out" — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy); "Team trust is essential", "Provide options, not excuses" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm)
- **Topic 3 Software Entropy — Tip 5 "Don't Live with Broken Windows"**: "Fix bad designs, wrong decisions, and poor code when you see them." — [TIPS](https://pragprog.com/tips/). Geen tijd? "Board it up": placeholder, duidelijke TODO, code uitzetten; ongerepte code maakt mensen voorzichtiger — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy)
- **Topic 4 Stone Soup and Boiled Frogs — Tip 6 "Be a Catalyst for Change"** ("show them how the future might be and help them participate in creating it") en **Tip 7 "Remember the Big Picture"** ("Don't get so engrossed in the details that you forget to check what's happening around you.") — [TIPS](https://pragprog.com/tips/). Stenensoep: bouw een minimale werkende versie zodat anderen willen bijdragen; "People find it easy to join an ongoing success" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm). Kikker: verval komt "een dag tegelijk"; kijk regelmatig om je heen — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy)
- **Topic 5 Good-Enough Software — Tip 8 "Make Quality a Requirements Issue"**: "Involve your users in determining the project's real quality requirements." — [TIPS](https://pragprog.com/tips/). Perfectie is fantasie; goed genoeg voor gebruikers, beheerders en business; vroeg uitleveren voor feedback; stop als de eisen gehaald zijn, maar basiseisen voor security, privacy en performance gelden altijd; "Move on, and let your code stand in its own right for a while." — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy). (De door de gebruiker genoteerde zin "don't spoil a perfectly good program by overembellishment and over-refinement" hoort bij dit topic; niet extern geverifieerd.)
- **Topic 6 Your Knowledge Portfolio — Tip 9 "Invest Regularly in Your Knowledge Portfolio"** ("Make learning a habit.") en **Tip 10 "Critically Analyze What You Read and Hear"** ("Don't be swayed by vendors, media hype, or dogma. Analyze information in terms of you and your project.") — [TIPS](https://pragprog.com/tips/). Portfolio-regels: regelmatig investeren, diversifiëren, risico beheren, laag kopen/hoog verkopen, herbalanceren. Doelen: elk jaar een nieuwe taal, elke maand een technisch boek, niet-technische boeken, cursussen, meetups, andere omgevingen, bijblijven; bij Tip 10: Five Whys, "follow the money", tweede-orde-effecten — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy). Let op: de **1e editie** zei "een technisch boek per kwartaal" — [ISH](https://github.com/ishaikdev/The-Pragmatic-Programmer); "per maand" in de 2e editie berust op SN1 (secundair).
- **Topic 7 Communicate! — Tip 11 "English is Just Another Programming Language"**, **Tip 12 "It's Both What You Say and the Way You Say It"**, **Tip 13 "Build Documentation In, Don't Bolt It On"** ("Documentation created separately from code is less likely to be correct and up to date.") — [TIPS](https://pragprog.com/tips/). Tip 11: schrijf documenten met dezelfde zorg als code, met DRY en automatisering — [TIPS](https://pragprog.com/tips/). Checklist: ken je publiek, weet wat je wilt zeggen, kies je moment, kies een stijl, laat het er goed uitzien, betrek je publiek, luister, reageer terug; commentaar: waarom, niet wat — [SN1](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch01-a-pragmatic-philosophy)

**Hoofdstuk 2 — A Pragmatic Approach**

- **Topic 8 The Essence of Good Design — Tip 14 "Good Design Is Easier to Change Than Bad Design"**: "A thing is well designed if it adapts to the people who use it. For code, that means it must adapt by changing." — [TIPS](https://pragprog.com/tips/). ETC ("Easier to Change") is een waarde, geen regel, en ligt onder alle andere ontwerpprincipes; weet je niet wat gaat veranderen, maak het vervangbaar (ontkoppeld, cohesief) en noteer je redenering in je daybook — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach); Maëlle bevestigt "the ETC value, as in 'Easy to Change'" — [MAELLE](https://github.com/maelle/simplymaelle/blob/master/content/post/2023-12-11-reading-notes-pragmatic-programmer/index.Rmd). Oefening uit het boek: laat je editor bij elke save "ETC?" tonen als reflectieprompt — [STEAD](https://dev.to/steadbytes/tpp-topic-8-the-essence-of-good-design-2iok)
- **Topic 9 DRY — Tip 15 "DRY—Don't Repeat Yourself"** ("Every piece of knowledge must have a single, unambiguous, authoritative representation within a system.") en **Tip 16 "Make It Easy to Reuse"** — [DRY](https://media.pragprog.com/titles/tpp20/dry.pdf). Uit het extract: de auteurs geven toe dat ze DRY in de 1e editie slecht uitlegden; DRY gaat over "duplication of knowledge, of intent", copy-paste is "a tiny and fairly trivial part". Zuurtest: moet één facet veranderen op meerdere plekken, in meerdere formaten? "Not All Code Duplication is Knowledge Duplication": twee identieke validaties voor leeftijd en aantal zijn "a coincidence, not a duplication". Verder: duplicatie in documentatie (commentaar dat de code herhaalt), in data (afgeleide velden cachen), representationeel (interne/externe API's, databronnen — onvermijdelijk, wel te dempen), en interdeveloper-duplicatie (de moeilijkste; oplossing: communicatie). Tip 16: "If it isn't easy, people won't do it. And if you fail to reuse, you risk duplicating knowledge." Ook: "Programmers are constantly in maintenance mode." — [DRY](https://media.pragprog.com/titles/tpp20/dry.pdf)
- **Topic 10 Orthogonality — Tip 17 "Eliminate Effects Between Unrelated Things"**: "Design components that are self-contained, independent, and have a single, well-defined purpose." — [TIPS](https://pragprog.com/tips/). Middelen: "shy code", geen globale data, gelaagdheid; test: een gewijzigde eis raakt één module — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach)
- **Topic 11 Reversibility — Tip 18 "There Are No Final Decisions"** ("consider each as being written in the sand at the beach, and plan for change") en **Tip 19 "Forgo Following Fads"** (Neal Ford: "Yesterday's Best Practice Becomes Tomorrow's Antipattern") — [TIPS](https://pragprog.com/tips/). Verberg leveranciers en externe API's achter eigen abstracties — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach)
- **Topic 12 Tracer Bullets — Tip 20 "Use Tracer Bullets to Find the Target"**: "try things and see how close they land" — [TIPS](https://pragprog.com/tips/). Dunne end-to-end-doorsnede door alle lagen, vroeg gebouwd, productiecode die blijft en uitgebouwd wordt; nuttig bij vage eisen of onbekende stack — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach); "aka. walking skeleton" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm)
- **Topic 13 Prototypes and Post-it Notes — Tip 21 "Prototype to Learn"**: "Its value lies not in the code you produce, but in the lessons you learn." — [TIPS](https://pragprog.com/tips/). Negeer correctheid, volledigheid, stijl; maak wegwerpbaarheid expliciet, of kies tracer bullets — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach); 1e editie: "Never deploy a prototype" — [ISH](https://github.com/ishaikdev/The-Pragmatic-Programmer)
- **Topic 14 Domain Languages — Tip 22 "Program Close to the Problem Domain"**: "Design and code in the language of the problem domain." — [TIPS](https://pragprog.com/tips/). Interne DSL (geen parser, vast aan host-syntax) vs externe (vrije syntax, parser nodig); liever YAML/JSON/CSV of eenvoudige benoemde functies; besteed niet meer aan de DSL dan hij oplevert — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach)
- **Topic 15 Estimating — Tip 23 "Estimate to Avoid Surprises"** ("Estimate before you start. You'll spot potential problems up front.") en **Tip 24 "Iterate the Schedule with the Code"** ("Use experience you gain as you implement to refine the project time scales.") — [TIPS](https://pragprog.com/tips/). Proces: begrijp de vraag, bouw een model, deel op in componenten, ken waarden toe, reken met bandbreedtes, houd resultaten bij; op de vraag om een schatting: "I'll get back to you" — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach); log je schattingen en zoek uit waarom schattingen met >50% fout misgingen — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm). **Eenhedentabel verschilt per bron**: 2e editie volgens SN2: 1–15 dagen → dagen; 3–6 weken → weken; 8–20 weken → maanden; >20 weken → eerst goed nadenken — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach); 1e editie: 3–8 weken, 8–30 weken, 30+ weken — [ISH](https://github.com/ishaikdev/The-Pragmatic-Programmer)

**Hoofdstuk 3 — The Basic Tools**

- **Topic 16 The Power of Plain Text — Tip 25 "Keep Knowledge in Plain Text"**: "Plain text won't become obsolete. It helps leverage your work and simplifies debugging and testing." — [TIPS](https://pragprog.com/tips/). "Human-readable does not mean human-understandable" — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools)
- **Topic 17 Shell Games — Tip 26 "Use the Power of Command Shells"**: "Use the shell when graphical user interfaces don't cut it." — [TIPS](https://pragprog.com/tips/). GUI's beperken je tot wat de ontwerper voorzag; shell = combineren en automatiseren — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools)
- **Topic 18 Power Editing — Tip 27 "Achieve Editor Fluency"**: "Know how to make it do what you need, quickly and accurately." — [TIPS](https://pragprog.com/tips/). Merk herhaalde handelingen op, leer de sneltoets, oefen — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools)
- **Topic 19 Version Control — Tip 28 "Always Use Version Control"**: "a time machine for your work; you can go back." — [TIPS](https://pragprog.com/tips/). Voor alles (code, docs, config, scripts); VCS als projecthub met builds vanuit pushes; een gedeelde netwerkmap is geen VCS; geen enige juiste branchingstrategie — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools)
- **Topic 20 Debugging — Tip 29 "Fix the Problem, Not the Blame"**, **Tip 30 "Don't Panic"**, **Tip 31 "Failing Test Before Fixing Code"** ("Create a focussed test that reveals the bug before you try fixing it."), **Tip 32 "Read the Damn Error Message"**, **Tip 33 "'select' Isn't Broken"** (bugs zitten meestal in je eigen code, niet in OS of compiler), **Tip 34 "Don't Assume It—Prove It"** ("Prove your assumptions in the actual environment—with real data and boundary conditions.") — [TIPS](https://pragprog.com/tips/). Technieken: reproduceer met één commando, binary chop (ook over regressiereeksen), logging/tracing, rubber ducking; checklist na de fix: test die het had gevangen, zelfde bug elders, waarom glipte het erdoor — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools)
- **Topic 21 Text Manipulation — Tip 35 "Learn a Text Manipulation Language"**: "Why not have the computer do some of it for you?" — [TIPS](https://pragprog.com/tips/)
- **Topic 22 Engineering Daybooks — geen eigen tip**: papieren werkdagboek voor logs, geleerde dingen, meetingnotities, debugwaarden, ideeën; betrouwbaarder dan geheugen, werkt als rubber duck; geef het minstens een maand — [SN3](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch03-the-basic-tools); "writing down things you learn, challenges, every day" — [MAELLE](https://github.com/maelle/simplymaelle/blob/master/content/post/2023-12-11-reading-notes-pragmatic-programmer/index.Rmd)

**Hoofdstuk 4 — Pragmatic Paranoia**

- **Intro — Tip 36 "You Can't Write Perfect Software"**: "Protect your code and users from the inevitable errors." — [TIPS](https://pragprog.com/tips/); verdedig je ook tegen je eigen fouten — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia)
- **Topic 23 Design by Contract — Tip 37 "Design with Contracts"**: "document and verify that code does no more and no less than it claims to do." — [TIPS](https://pragprog.com/tips/). Precondities (verantwoordelijkheid van de aanroeper), postcondities, klasse-invarianten; contractbreuk is een bug, niet iets om netjes af te handelen; DbC en TDD vullen elkaar aan; "lazy code": streng in wat je accepteert, beloof weinig terug; semantische invarianten (bv. "err in favor of the consumer") expliciet maken — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia)
- **Topic 24 Dead Programs Tell No Lies — Tip 38 "Crash Early"**: "A dead program normally does a lot less damage than a crippled one." — [TIPS](https://pragprog.com/tips/). "Crash, don't trash" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm); catch-and-release (vangen om te loggen en opnieuw te gooien) is een antipatroon; Erlang "let it crash" met supervisors — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia)
- **Topic 25 Assertive Programming — Tip 39 "Use Assertions to Prevent the Impossible"**: "If it can't happen, use assertions to ensure that it won't." — [TIPS](https://pragprog.com/tips/). Niet voor invoervalidatie; geen bijwerkingen in asserts; laat ze aan in productie, zet hooguit de ene dure uit — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia); "Leave assertions on in production" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm)
- **Topic 26 How to Balance Resources — Tip 40 "Finish What You Start"** ("the function or object that allocates a resource should be responsible for deallocating it") en **Tip 41 "Act Locally"** ("Keep the scope of mutable variables and open resources short and easily visible.") — [TIPS](https://pragprog.com/tips/). Vrijgeven in omgekeerde volgorde; altijd dezelfde toewijzingsvolgorde (deadlocks); block-scoped opruimen; alloceren vóór `try`, vrijgeven in `finally` — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia)
- **Topic 27 Don't Outrun Your Headlights — Tip 42 "Take Small Steps—Always"** ("Small steps always; check the feedback; and adjust before proceeding.") en **Tip 43 "Avoid Fortune-Telling"** ("Only look ahead as far as you can see.") — [TIPS](https://pragprog.com/tips/). Het tempo van feedback is je snelheidslimiet (REPL, unittests, demo's); tekenen van waarzeggerij: datums maanden vooruit, ontwerpen voor onbekend onderhoud, raden naar onuitgesproken behoeften; maak code vervangbaar; black swans (Motif vs OpenLook werd irrelevant door het web) — [SN4](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch04-pragmatic-paranoia); "Tip 42: Take small steps - Always" — [LEB](https://dev.to/danlebrero/book-notes-the-pragmatic-programmer-20th-anniversary-edition-jkm)
- Tip 44 ("Decoupled Code Is Easier to Change") opent hoofdstuk 5 en valt buiten deze scope — [TIPS](https://pragprog.com/tips/)

### Inferences

- De 2e editie verschuift het zwaartepunt van "techniek" naar "veranderbaarheid en feedback": ETC (T14), herschreven DRY (kennis, niet code), en Headlights (T42/T43) vormen samen één lijn. Juist die lijn past op agents, die snel veel code maken maar slecht inschatten wat later moet veranderen.
- De topics zonder tip (Daybooks) en de tools-topics (editor, shell, tekstmanipulatie) zijn mensgericht; voor agents vertalen ze naar iets anders of vallen ze weg (zie vraag 2, lighthouse-uitgangspunt B: "het doel van een praktijk boven zijn menselijke vorm").
- Opvallend naamsamenval: AGENTS.md (lighthouse core) zegt "Finish what you are already authorised to do; an offer to do it is not done". Dat is inhoudelijk Tip 3/4 (agency, geen excuses), niet Tip 40 (resources), terwijl de titel op Tip 40 lijkt.

### Gaps

- De bodytekst van het boek (behalve DRY) is niet primair geverifieerd: O'Reilly-preview gaf 403; de extracten van "Don't Outrun Your Headlights" en het voorwoord op media.pragprog.com gaven 404 onder de geraden URL's.
- Of PERT in het 2e-editie-topic Estimating staat: niet gevonden in de geraadpleegde bronnen.
- Exacte eenhedentabel 2e editie (3–6/8–20/20+ weken) berust alleen op SN2; 1e editie (3–8/8–30/30+) op ISH. Verschil is plausibel maar niet primair bevestigd.
- Of "technisch boek per maand" (2e) vs "per kwartaal" (1e) klopt: alleen secundair.
- Fowler-citaat in Topic 1 en de exacte "overembellishment"-zin bij Good-Enough: niet tegen het boek geverifieerd.
- Engineering Daybooks heeft volgens SN3 geen tipnummer; de tiplijst springt van Tip 35 naar Tip 36 (intro hoofdstuk 4), wat dat bevestigt — [TIPS](https://pragprog.com/tips/).

---

## 2. Welke tips sluiten aan op wat lighthouse al heeft, welke zijn gaten, welke irrelevant?

### Takeaway

Lighthouse is al een uitwerking van hoofdstuk 4 (paranoia) en van DRY: uitgangspunt C ≈ Crash Early, E ≈ DRY,
D ≈ Don't Assume It—Prove It, de PR-body-gate ≈ Design by Contract. Echte gaten zitten bij: kapotte ramen
buiten scope melden, schattingsvaardigheid meten (estimate vs actual per run), kleine stappen afdwingen
(commitgrootte/feedbackritme), "fix zonder falende test", en stil vangen van fouten in agentcode. Editor
fluency, shell, tekstmanipulatie en knowledge portfolio zijn voor lighthouse als product grotendeels irrelevant.

### Cited Findings

- Lighthouse-uitgangspunten: A "De mens bepaalt intent en taste, de keten doet de rest op bewijs"; B "Het doel van een praktijk boven zijn menselijke vorm"; C "Luid 'kon niet controleren' boven stil groen" (ook in metingen: "een eerlijk label boven een mooie metriek"); D "Een check boven een oordeel of een herinnering"; E "Eén bron boven een kopie die kan afdrijven"; F "Overzicht eerst"; G "Weinig onderdelen die bewezen iets toevoegen boven meer machinerie"; H "Elke handeling als CLI-commando" — [uitgangspunten](../../../uitgangspunten.md)
- Tenets moeten de vorm "X over Y" hebben, met een redelijk tegendeel en minstens twee beslissingen als bewijs; volgorde = voorrang; een harde regel wint altijd — [richting](../../../../richting.md)
- Gates in `pack/core/hooks/blocking`: main-commit-gate, commit-test-gate, no-verify-check, pr-create-gate, workflow-push-gate, bash-write-check, md-link-check, code-language-check (lokaal gelezen, `pack/core/hooks/blocking`). Een hook die niet kan controleren blokkeert met `COULD NOT CHECK` (`CLAUDE.md`).
- Core-skills: architecture-scan, audit-agent-config, audit-worktrees, close-issue, fix-pr, forge, map-planned, migrate-memory, place-instruction, review-plan, review-spec, route-issue, security-sweep, start-issue, test-standard, upgrade, write-handoff, write-issue, write-pr (lokaal, `pack/core/skills/`).
- `init` schrijft tegen een manifest zodat `init --upgrade` en `uninstall` weten wat van lighthouse is; elke gate is Go-code in de binary, skills roepen deterministische subcommando's aan i.p.v. shell — [architectuur](../../../../architecture/README.md)
- De area-graaf in de architectuur-README is bijna volledig verbonden (o.a. core↔dispatcher, init↔dispatcher, product↔vrijwel alles) — [architectuur](../../../../architecture/README.md)
- AGENTS.md: "No harness memory … A rule that must last goes into the repo"; "Nothing upstream on your own initiative"; atomic commits; `CLAUDE.md` en `AGENTS.md` mogen elkaar nooit dupliceren (lokaal, repo-root).
- Strategie-no's o.a. S3 "Een tweede database naast `lighthouse.db`", S5 "Een eigen sandbox", S6 "Automatische promotie van model, skill of configuratie" — [strategie](../../../strategie.md)

### Inferences

Legenda: **(a)** regel voor agents (hook/gate = afdwingen; skill/instructie = leren) · **(b)** hoe de maintainers lighthouse bouwen · **(c)** lighthouse als product voor andere repo's · **Agent-default**: doen Claude Code/Codex dit al vanzelf goed? (✓ = ja, geen skill nodig; ~ = deels; ✗ = notoir zwak) · **Tenet?** = kandidaat voor een kort principe.

Alle oordelen in deze tabel zijn eigen inschatting, geen geciteerde feiten.

| Tip / topic | (a) Agent-regel | (b) Lighthouse bouwen | (c) Product | Agent-default | Status in lighthouse | Tenet? |
|---|---|---|---|---|---|---|
| T1 Care About Your Craft | Te vaag voor een regel | — | — | n.v.t. | irrelevant | nee |
| T2 Think! About Your Work | "Beoordeel je eigen werk": verificatie vóór "klaar" | Adversariële review door ander modelfamilie | review-spec/-plan, write-pr Evidence-tabel | ~ (agents claimen te vroeg "klaar") | **aanwezig** (review-spec/plan, verification-before-completion, close-issue) | nee |
| T3 You Have Agency (It's Your Life) | Agent maakt af wat al gemachtigd is, vraagt niet onnodig; omgekeerd: geen actie buiten mandaat (S9 upstream) | Maintainers repareren hun eigen omgeving: lighthouse *is* dat | Lighthouse geeft adopters zeggenschap over hun agents (uitgangspunt A) | ~ (heen-en-weer tussen te veel vragen en te veel doen) | **aanwezig** als AGENTS.md-regel "Finish what you are already authorised to do" | ja, maar al gedekt door A + AGENTS.md |
| T4 Provide Options, Don't Make Lame Excuses | Bij blokkade: oorzaak + opties + aanbeveling, nooit alleen "kan niet"; "weet ik niet, maar ik zoek het uit" | Handoffs en "teruggeven" van runs met opties | Dispatcher die een run teruggeeft met keuzes | ~ (agents geven opties, maar ook excuses als "pre-existing failure", "flaky") | deels (write-handoff, fix-pr) | nee, instructieregel |
| T5 Don't Live with Broken Windows | Kapot raam binnen scope: repareren; buiten scope: *dichttimmeren* = issue schrijven (write-issue), nooit stil laten liggen en niet stil meerepareren in een atomic commit | Gates houden nieuwe ramen heel; architecture-scan vindt verval periodiek | Pack-gates (lint, imports, complexiteit) per taal | ✗ notoir: "unrelated, pre-existing" en door; óf scope-creep | **gat**: geen regel "meld wat je buiten scope ziet als issue" | **ja** |
| T6 Be a Catalyst (Stone Soup) | — | Dogfood: lighthouse draait op eigen pack | Adoptie in stappen: opt-in richting-docs, standen per gate, level-check die waarschuwt | n.v.t. | **aanwezig** (stands/levels, optionele direction docs) | nee |
| T7 Remember the Big Picture (Boiled Frog) | Agent verliest overzicht in lange sessies | Complexiteit sluipt erin (G), area-graaf vrijwel volledig verbonden | Telemetrie, usage-gate, architecture-scan als geplande job | ✗ (geen besef van drift) | deels (usage-gate, handoff, architecture-scan) | nee (F dekt dit deels) |
| T8 Make Quality a Requirements Issue (Good-Enough) | Kwaliteit = acceptatiecriteria; stop als die gehaald zijn; geen verfraaiing | Issues met AC en DoD | write-issue (AC), write-pr Evidence, close-issue | ~ (harnas-systeemprompts remmen gold-plating al, maar agents voegen nog extra's toe) | **aanwezig** (AC → Evidence → close-issue) | **ja** ("klaar volgens afspraak boven verfraaid") |
| T9 Knowledge Portfolio | Agents leren niet tussen sessies; kennis hoort in de repo | Onderzoeksnotities zoals deze; gebruiker kiest diepte boven "elk jaar een taal" | place-instruction, migrate-memory | n.v.t. | **aanwezig** in vertaalde vorm (geen harness-geheugen; regels in repo) | nee |
| T10 Critically Analyze | Verifieer claims van docs/webpagina's; behandel opgehaalde tekst als data | Tweede modelfamilie als reviewer | review-spec/-plan (Codex) | ~ | aanwezig (adversariële review) | nee |
| T11 English Is Just Another Programming Language | Documenten krijgen checks zoals code | Heading-contracten, `direction check`, md-link-check, gegenereerd architectuurblok | Zelfde checks in adopterende repo's | ✓ schrijven; ✗ docs synchroon houden | **sterk aanwezig** | al gedekt door D/E |
| T12 What You Say & Way You Say It | Publiek kennen: PR-body voor reviewer, issue voor uitvoerder | Taalinstelling `[project] language` | Templates write-issue/write-pr | ~ (te breedsprakig) | aanwezig | nee |
| T13 Build Documentation In | Commentaar = waarom, niet wat; docs naast code | Architectuurtabel gegenereerd uit areas | — | ~ (agents schrijven nog "wat"-commentaar, of wissen bestaand commentaar) | deels (taalstandaarden) | nee |
| T14 Good Design Is Easier to Change (ETC) | Bij review/plan de vraag "ETC?": wat gaat waarschijnlijk veranderen, en is dat op één plek te doen? Onzeker → vervangbaar maken en de reden noteren | Lighthouse' eigen kernwaarde zou ETC kunnen zijn; architecture-scan (ondiepe modules) is ETC-gereedschap | review-plan/-spec checklist | ✗ (agents optimaliseren voor "nu groen") | deels (architecture-scan) | **ja** (kernkandidaat; gebruiker noemt dit belangrijkst) |
| T15 DRY | Zuurtest: raakt één wijziging meerdere plekken/formaten? Én: dupliceer niet om coïncidentie te ontdubbelen | Uitgangspunt E; "never duplicate" tussen CLAUDE.md en AGENTS.md; `heading:<key>` | E + gegenereerde blokken | ✗ beide kanten: copy-paste helpers én premature abstractie | **sterk aanwezig** (E) | al = E |
| T16 Make It Easy to Reuse | Zoek bestaande functie/subcommando vóór je schrijft | Uitgangspunt H: één Go-functie per handeling voor CLI en API | Deterministische `lighthouse`-subcommando's voor skills | ~ (grep wel, maar in grote repo's missen ze bestaande helpers) | deels | nee |
| T17 Orthogonality | Raak alleen wat de taak raakt; geen globale state | Area-graaf is sterk vervlochten → signaal; `lighthouse imports check` dwingt lagen af | Imports-gate per taalpack | ~ | deels (imports check, areas met N-no's) | nee |
| T18 There Are No Final Decisions | Leverancier achter eigen abstractie | Forge-abstractie (GitHub/GitLab), drie harnassen, manifest met `uninstall`, vervallen tenets houden letter | Omkeerbare adoptie (`init --upgrade`, `uninstall`) | n.v.t. | **sterk aanwezig** | kandidaat (zie T43) |
| T19 Forgo Following Fads | Geen nieuwe afhankelijkheid zonder reden | Strategie-no's (geen eigen sandbox, geen 2e DB) | — | ~ (agents pakken populaire libs) | deels | nee |
| T20 Tracer Bullets | Eerste taak van een plan = dunne end-to-end-doorsnede die blijft (geen laag-voor-laag) | Nieuwe features als walking skeleton; testscripts als tracer | review-plan kan dit eisen | ✗ (agents bouwen laag voor laag of alles tegelijk) | **gat** (geen check in writing-plans/review-plan) | nee, plan-regel |
| T21 Prototype to Learn | Spike expliciet als wegwerp markeren; nooit mergen | research_notes, onderzoeks-specs | — | ~ (agents poetsen prototypes op tot productie) | deels | nee |
| T22 Program Close to the Problem Domain | Namen in domeintermen | `lighthouse.toml`, `blocking`, heading-sleutels zijn kleine DSL's; artefacten in `nl`, code in `en` | Config als domeintaal | ✓ | aanwezig | nee |
| T23 Estimate to Avoid Surprises | Agents geven geen menselijke weken-schattingen; schat in eigen eenheden (runs, tokens, usage-vensters) en pas na lezen ("I'll get back to you") | Schattingen loggen en vergelijken | route-issue kan een grootteklasse voorspellen; telemetrie meet de werkelijkheid | ✗ (agents noemen vlot "2–3 weken") | **gat** | nee |
| T24 Iterate the Schedule with the Code | Herschat na de eerste component | "Track your estimating prowess": voorspelling vs gemeten tokens/tijd per run | Kalibratie per repo in de web-UI | ✗ | **gat** (telemetrie bestaat, koppeling met voorspelling niet) | nee |
| T25 Keep Knowledge in Plain Text | — | Markdown/TOML overal; SQLite is de uitzondering (S3: één DB) | Alles diffbaar in git | ✓ | aanwezig | nee |
| T26 Use the Power of Command Shells | — | Bewust *minder* ad-hoc shell: deterministische subcommando's (D, H) | — | ✓ (agents leven in de shell) | n.v.t.; lighthouse draait het om | nee |
| T27 Achieve Editor Fluency | Irrelevant (Edit-tool) | Persoonlijk | — | n.v.t. | irrelevant | nee |
| T28 Always Use Version Control | Worktree per issue, atomic commits, nooit `--no-verify`, nooit force-push na push | Volledig | main-commit-gate, no-verify-check, workflow-push-gate | ✓ gebruiken; ✗ discipline (direct op main, `--no-verify`, force-push) | **sterk aanwezig** (gates) | nee |
| T29 Fix the Problem, Not the Blame | Rood is van jou: geen "pre-existing, niet mijn wijziging" zonder bewijs | — | commit-test-gate: "fix red in a new commit" | ✗ notoir excuus | deels | nee |
| T30 Don't Panic | Niet thrashen: geen tests verzwakken, asserts weghalen, alles reverten | — | test-standard (mutatiecheck) | ✗ | aanwezig (test-standard) | nee |
| T31 Failing Test Before Fixing Code | Bugfix = eerst een rode test | — | Mogelijke gate: `fix:`-commit zonder testwijziging → waarschuwing | ✗ zonder instructie | deels (superpowers TDD/systematic-debugging, test-standard) — **gat als check** | nee |
| T32 Read the Damn Error Message | Volledige foutmelding lezen, niet alleen `tail` | — | fix-pr opent met vaste diagnose incl. failure log | ~ | aanwezig (fix-pr) | nee |
| T33 "select" Isn't Broken | Eerst eigen code verdenken, niet tool/flaky/omgeving | — | — | ✗ (agents roepen snel "flaky") | deels (systematic-debugging) | nee |
| T34 Don't Assume It—Prove It | Bewijs vóór bewering | Uitgangspunt D; Evidence-tabel | write-pr/close-issue bewijs per AC | ~ | **sterk aanwezig** | al = D |
| Debugging-technieken (binary chop, rubber duck) | `git bisect` bij regressie | — | — | ~ (bisect zelden spontaan) | niet expliciet | nee |
| T35 Learn a Text Manipulation Language | — | Juist weg van losse Python-scripts naar Go-subcommando's | — | ✓ | irrelevant | nee |
| Engineering Daybooks (geen tip) | Agent heeft geen geheugen: het dagboek is de handoff, het spec/plan-bestand en het run-log | Specs leggen het "waarom" vast; ETC-twijfel noteren | Run-notities per controller run | n.v.t. (B: doel boven vorm) | deels (handoff, specs, telemetrie); mogelijk gat: beslislog per run | nee |
| T36 You Can't Write Perfect Software | Ga uit van fouten van de agent | Bestaansreden van de gates | Hele pack | ✗ (agents zijn overmoedig) | **kern van lighthouse** | impliciet in A/C/D |
| T37 Design with Contracts | Contract = exitcodes, headingsleutels, PR-body-vorm; "nothing lands on main" is een semantische invariant | Hook-contract 0/1/2 met `COULD NOT CHECK` | pr-create-gate, `direction check` | ✗ (schrijven zelden contracten) | **aanwezig** | nee |
| T38 Crash Early | Geen stille fallback, geen lege catch, geen `_ = err`, geen standaardwaarde die een fout maskeert | Uitgangspunt C | Taalpacks: errcheck-achtige lint | ✗ notoir (try/except-pass, "graceful" fallbacks) | aanwezig als C; **gat** als expliciete agent-instructie/lint per pack | al = C |
| T39 Use Assertions to Prevent the Impossible | Go: panics voor het onmogelijke, niet voor invoer | — | — | ~ | n.v.t. | nee |
| T40 Finish What You Start | Wie een worktree/branch/run maakt, ruimt hem op | — | audit-worktrees, dispatcher die runs teruggeeft | ~ (defer ✓; worktrees laten slingeren ✗) | aanwezig (audit-worktrees) | nee |
| T41 Act Locally | Klein bereik; worktree per issue is "lokaal" op repo-niveau | — | — | ✓ | aanwezig | nee |
| T42 Take Small Steps—Always | Kleine commit, test, dan pas verder; feedbacktempo = snelheidslimiet | commit-test-gate per commit; plannen in kleine taken | Mogelijke waarschuwing bij grote diff per commit | ✗ notoir: veel bestanden tegelijk vóór de eerste testrun | deels (commit-test-gate, atomic commits); **gat**: geen grens aan stapgrootte | **ja** |
| T43 Avoid Fortune-Telling | Geen speculatieve generaliteit (config-opties, interfaces "voor later") | G | — | ✗ notoir | deels (G) | **ja** (samen met ETC/T18) |

**Belangrijkste gaten, geordend naar waarde/kosten (inschatting):**

1. **Kapot raam buiten scope → issue** (T5). Kleine instructie in AGENTS.md-core of start-issue: "zie je iets kapots buiten je scope, schrijf een issue (write-issue), repareer het niet in deze commit en zwijg er niet over". In controller-runs zou de run dit als "bijvangst" kunnen rapporteren.
2. **Schattingsvaardigheid meten** (T23/T24). Route-issue voorspelt een grootteklasse; telemetrie meet tokens, tijd en usage-vensters; de web-UI toont kalibratie. Past op uitgangspunt C ("eerlijk label boven mooie metriek") en op de gebruikersnotitie "track your estimating prowess".
3. **Stapgrootte** (T42). Een niet-blokkerende waarschuwing bij een commit met veel gewijzigde bestanden/regels, of een plan-review-regel "elke taak eindigt in een groene test".
4. **Fix zonder rode test** (T31). Waarschuwing bij `fix(...)`-commit zonder wijziging in een testbestand. Past op D, maar kan ruis geven (docs-fixes); eerst als telemetrie-signaal meten.
5. **Stille foutafhandeling** (T38). Per taalpack een lintregel (Go: errcheck; Python: geen bare `except: pass`) en één zin in de taalstandaard-skills.
6. **Tracer bullet als eerste plantaak** (T20). Eén controlepunt in review-plan.

**Irrelevant of al voldoende:** T1, T22, T25–T27, T35, T41 (agents doen dit vanzelf of het is mensgericht); T11, T15, T28, T34, T37 (lighthouse dekt het al sterk).

**Lens (b), opvallend voor de maintainers zelf:**
- De area-graaf in `docs/architecture/README.md` is bijna volledig verbonden; met T17 (orthogonaliteit) en ETC als maat is dat een kandidaat voor architecture-scan op lighthouse zelf.
- Stone soup is de adoptiestrategie die lighthouse al volgt (standen per gate, optionele richting-docs, level-check die waarschuwt in plaats van blokkeert).
- De gebruiker wijst "een nieuwe taal per jaar" af voor data scientists en kiest diepte; dat strookt met T10 (kritisch lezen) en raakt lighthouse niet als regel.

### Gaps

- Of de Go-pack van lighthouse al errcheck/dupl-achtige linters aanzet, is niet gecontroleerd (alleen de lijst `blocking` en de skillnamen bekeken).
- Of telemetrie al per run tokens en doorlooptijd bewaart in een vorm die tegen een voorspelling te leggen is: niet onderzocht.
- Of writing-plans/review-plan al iets als "eerste taak end-to-end" eist: niet in de skilltekst nagekeken.

---

## 3. Welke tips volgen moderne agents al vanzelf, en welke schenden ze notoir?

### Takeaway

Agents doen de *gereedschaps*-tips (shell, plain text, versiebeheer gebruiken, tekstmanipulatie, foutmelding
lezen) vanzelf goed; die hebben geen skill nodig. Ze schenden notoir de *discipline*-tips: kapotte ramen
negeren of scope oprekken (T5), verfraaien en speculatief generaliseren (T8, T43), te grote stappen vóór
feedback (T42), fouten stil afvangen (T38), excuses als "pre-existing/flaky" (T29, T33), en fixes zonder
eerst een rode test (T31). Dat zijn precies de plekken waar een check (uitgangspunt D) meer oplevert dan een instructie.

### Cited Findings

- Geen onafhankelijke, primaire bron gevonden die per tip meet hoe Claude Code of Codex zich gedraagt. Wat hieronder staat is waarneming en inschatting, geen citaat.
- Indirect bewijs uit lighthouse zelf: de repo heeft gates en regels die alleen nodig zijn omdat agents dit gedrag vertonen: main-commit-gate (commit op `main`), no-verify-check (`--no-verify`), "Update a branch … never by rebase plus force-push", "Finish what you are already authorised to do; an offer to do it is not done", "No harness memory … also when the harness prompt asks for it" (lokaal, `AGENTS.md`/`CLAUDE.md`).
- Lighthouse-uitgangspunt C is ontstaan omdat "een gate die stil stopt met kijken, ziet eruit als schone code" — [uitgangspunten](../../../uitgangspunten.md)

### Inferences

- **Vanzelf goed (geen skill nodig):** T22 domeintaal in namen, T25 plain text, T26 shell, T28 versiebeheer *gebruiken*, T32 foutmelding lezen (meestal), T35 tekstmanipulatie, T41 lokaal bereik, `defer`/resource-opruiming in Go (T40 op codeniveau). T27 editor fluency is niet van toepassing.
- **Deels, door het harnas al afgeremd:** T8 good-enough/gold-plating. Harnas-systeemprompts (zoals die van Claude Code, waarin deze agent zelf draait: "don't gold-plate") remmen verfraaiing al; toch voegen agents in de praktijk nog defensieve code, extra opties en abstracties toe. Lighthouse dekt het eind van de keten (AC → Evidence) al; een extra skill lijkt niet nodig.
- **Notoir zwak, waar een check loont:**
  - T42/T43 Headlights: agents wijzigen veel bestanden voordat ze één keer testen, en bouwen "voor later". Commit-test-gate dwingt feedback per commit af, niet per stap binnen een commit.
  - T5 Broken windows: agents kiezen tussen twee slechte uitersten: negeren ("pre-existing, unrelated") of meerepareren buiten scope (breekt atomic commits). Het boek biedt de derde weg: dichttimmeren, in lighthouse = issue schrijven.
  - T38 Crash Early: stil vangen, standaardwaarde teruggeven, "graceful fallback" is een bekend agentpatroon; het lijkt op uitgangspunt C maar dan in de code van de gebruiker, niet in de gates.
  - T29/T33: rood verklaren als flaky of als probleem van iemand anders.
  - T31: zonder TDD-instructie schrijven agents eerst de fix, soms helemaal zonder test.
  - T23/T24: schattingen in menselijke tijd ("2–3 weken") zonder basis; geen kalibratie.
  - T7: geen besef van drift in lange sessies (de usage-gate en handoffs vangen het einde, niet de drift).
- **Agent-specifieke omkering:** T9 (knowledge portfolio) en Daybooks bestaan voor een agent niet tussen sessies; lighthouse verbiedt harness-geheugen bewust en legt kennis in de repo. Dat is het "doel boven vorm"-principe (B) toegepast op dit boek.

### Gaps

- Geen empirische bron (benchmark, studie) gevonden over gold-plating, error-swallowing of stapgrootte bij Claude Code/Codex. Deze sectie is inschatting op basis van de regels die lighthouse nodig had; lighthouse-telemetrie zou dit per repo kunnen meten.

---

## 4. Welke ideeën kunnen een lighthouse-uitgangspunt (tenet) worden?

### Takeaway

Drie kandidaten zijn nieuw en hebben een redelijk tegendeel: **kleine stap met feedback boven een grote sprong**
(T42), **vervangbaar boven voorspeld** (ETC + T18 + T43) en **een gemeld kapot raam boven een stil gerepareerd of
genegeerd** (T5). Twee andere bestaan al: DRY = E, Crash Early = C, Prove It = D. Good-enough (T8) kan als
verduidelijking onder G in plaats van als eigen tenet.

### Cited Findings

- Vorm-eisen: "X over Y", tegendeel dat iemand redelijkerwijs kiest, minstens twee beslissingen als bewijs, volgorde = voorrang, harde regel wint — [richting](../../../../richting.md)
- Lighthouse heeft A–H (G staat onder F; H tussen E en F) — [uitgangspunten](../../../uitgangspunten.md)
- Boekbron voor de kandidaten: T5, T14, T18, T42, T43 — [TIPS](https://pragprog.com/tips/); ETC als "waarde, geen regel" — [SN2](https://study-notes-dge.pages.dev/engineering-practices/the-pragmatic-programmer---your-journey-to-mastery/chapters/ch02-a-pragmatic-approach)

### Inferences

Kandidaten, in lighthouse-vorm (Nederlands, "X boven Y"), met mogelijk bewijs uit bestaande beslissingen:

1. **Kleine stap met terugkoppeling boven een grote sprong** (T42 Take Small Steps—Always). Tegendeel redelijk: één grote PR is sneller te reviewen in één keer. Bewijs dat lighthouse dit al kiest: commit-test-gate per commit, atomic commits, plannen in kleine taken. Kan een stapgrootte-waarschuwing rechtvaardigen.
2. **Vervangbaar boven voorspeld** (ETC/T14 + T18 + T43). Tegendeel redelijk: ontwerp nu voor de verwachte toekomst. Bewijs: forge-abstractie (GitHub/GitLab), drie harnassen, `uninstall` via manifest, vervallen tenets houden hun letter. Overlapt met G (minder machinerie); onderscheid: G gaat over *hoeveel* onderdelen, dit over *hoe* ze veranderen. ETC is volgens de gebruiker het belangrijkste hoofdstuk; dit is de meest directe vertaling.
3. **Een gemeld kapot raam boven een stil gerepareerd of genegeerd** (T5, "board it up"). Tegendeel redelijk: "laat de code beter achter dan je hem vond" (boy-scout-regel, fix het meteen). Bewijs: atomic commits, "Nothing upstream on your own initiative" (een defect wordt een issue hier). Het verbindt broken windows met de scope-discipline van atomic commits.
4. **Opties boven "kan niet"** (T4). Eerder een instructieregel voor handoffs en teruggegeven runs dan een tenet; tegendeel is niet redelijk genoeg.
5. **Klaar volgens afgesproken kwaliteit boven verfraaid** (T8). Grenst sterk aan G en aan de AC-keten; beter als één zin onder G ("geldt ook voor de code die een agent schrijft") dan als nieuwe letter.
6. **Gemeten boven geschat** (T23/T24): zwak als tenet (tegendeel "schatten vooraf" is juist wat het boek aanraadt); beter als productidee (kalibratie in telemetrie).

Al bestaand en geen nieuwe tenet waard: DRY (T15) = E; Crash Early (T38) = C; Don't Assume It—Prove It (T34) en Design by Contract (T37) = D; It's Your Life/agency (T3) = A + AGENTS.md "Finish what you are already authorised to do".

### Gaps

- Of de maintainers ETC als *meta*-waarde boven alle tenets willen (het boek zegt dat alle ontwerpprincipes ETC-specialisaties zijn) of als één tenet tussen de andere: een ontwerpkeuze, niet te onderzoeken.
- De bewijslinks voor nieuwe kandidaten moeten naar specs of milestones wijzen (eis van `direction check`); die zijn hier niet per kandidaat opgezocht.
